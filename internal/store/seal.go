package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

// Names that can give work away (projects, branches, files, computers) and
// secrets the server has to use again (authenticator secrets, forwarding
// keys) are encrypted before they reach the database. The key is kept apart
// from it, so a copy of the database alone doesn't tell them.

// KeySource says where the encryption key is. With both empty, a SQLite
// database uses the file next to it, made the first time, and Postgres isn't
// encrypted: several servers may share it, and each would make its own.
type KeySource struct {
	Value string // the key itself, in base64
	File  string // a file that holds it
}

const (
	keySize    = 32
	sealPrefix = "enc1:"
	ivSize     = 16
)

// What a sealed value is. It is mixed in with the owner, so a value moved to
// another column or another account doesn't open there.
const (
	labelEntity   = "entity"
	labelProject  = "project"
	labelBranch   = "branch"
	labelMachine  = "machine"
	labelDeps     = "dependencies"
	labelNote     = "note"
	labelRule     = "rule"
	labelFolder   = "folder"
	labelComputer = "computer"
	labelTOTP     = "two_factor"
	labelForward  = "forward"
	labelDigest   = "digest"
	labelMail     = "mail"
	labelCheck    = "check"
)

// box encrypts and decrypts single values. The same value of the same owner
// always gives the same result, so the database can still tell that two rows
// are about one project and refuse the same heartbeat twice. It is the
// SIV construction with HMAC-SHA256 and AES-256-CTR: the MAC of the value is
// both the IV and the proof that nothing was changed.
// A nil box leaves values as they are.
type box struct {
	mac   []byte
	block cipher.Block
}

func newBox(key []byte) (*box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("the encryption key must be %d bytes in base64", keySize)
	}
	mac, err := hkdf.Expand(sha256.New, key, "timecodin mac", keySize)
	if err != nil {
		return nil, err
	}
	enc, err := hkdf.Expand(sha256.New, key, "timecodin encrypt", keySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(enc)
	return &box{mac: mac, block: block}, err
}

func (b *box) iv(label string, owner int64, plain []byte) []byte {
	h := hmac.New(sha256.New, b.mac)
	h.Write([]byte(label + "\x00" + strconv.FormatInt(owner, 10) + "\x00"))
	h.Write(plain)
	return h.Sum(nil)[:ivSize]
}

// seal encrypts a value. An empty one stays empty, so queries can still ask
// whether there is one.
func (b *box) seal(label string, owner int64, plain string) string {
	if b == nil || plain == "" {
		return plain
	}
	out := make([]byte, ivSize+len(plain))
	iv := b.iv(label, owner, []byte(plain))
	copy(out, iv)
	cipher.NewCTR(b.block, iv).XORKeyStream(out[ivSize:], []byte(plain))
	return sealPrefix + base64.RawURLEncoding.EncodeToString(out)
}

var errSealed = errors.New("a value in the database can't be decrypted: it was changed, or encrypted with another key")

// unseal gives a value back. One that was never encrypted is returned as it
// is: an older version may have written it, until the next start converts it.
func (b *box) unseal(label string, owner int64, s string) (string, error) {
	enc, ok := strings.CutPrefix(s, sealPrefix)
	if b == nil || !ok {
		return s, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || len(raw) <= ivSize {
		return "", errSealed
	}
	iv, plain := raw[:ivSize], raw[ivSize:]
	cipher.NewCTR(b.block, iv).XORKeyStream(plain, plain)
	if !hmac.Equal(iv, b.iv(label, owner, plain)) {
		return "", errSealed
	}
	return string(plain), nil
}

// sealed says whether a value is one this box made for that place.
func (b *box) sealed(label string, owner int64, s string) bool {
	if s == "" {
		return true
	}
	if !strings.HasPrefix(s, sealPrefix) {
		return false
	}
	_, err := b.unseal(label, owner, s)
	return err == nil
}

// opener decrypts the rows of one query. The same few names come back again
// and again, so it works each out once.
type opener struct {
	b    *box
	seen map[[2]string]string
	err  error
}

func (b *box) opener() *opener { return &opener{b: b, seen: map[[2]string]string{}} }

// open replaces each value with what it says. The first failure is kept.
func (o *opener) open(label string, owner int64, vals ...*string) {
	if o.b == nil {
		return
	}
	for _, v := range vals {
		if *v == "" {
			continue
		}
		k := [2]string{label + strconv.FormatInt(owner, 10), *v}
		plain, ok := o.seen[k]
		if !ok {
			var err error
			if plain, err = o.b.unseal(label, owner, *v); err != nil {
				o.err = errors.Join(o.err, err)
				return
			}
			o.seen[k] = plain
		}
		*v = plain
	}
}

// heartbeat returns a heartbeat as it is stored, with its dependencies apart.
func (b *box) heartbeat(userID int64, h heartbeat.Heartbeat) (heartbeat.Heartbeat, []string) {
	deps := b.sealDeps(userID, h.Dependencies)
	h.Entity = b.seal(labelEntity, userID, h.Entity)
	h.Project = b.seal(labelProject, userID, h.Project)
	h.Branch = b.seal(labelBranch, userID, h.Branch)
	h.Machine = b.seal(labelMachine, userID, h.Machine)
	return h, deps
}

func (o *opener) heartbeat(userID int64, h *heartbeat.Heartbeat) {
	o.open(labelEntity, userID, &h.Entity)
	o.open(labelProject, userID, &h.Project)
	o.open(labelBranch, userID, &h.Branch)
	o.open(labelMachine, userID, &h.Machine)
	if o.b != nil && len(h.Dependencies) == 1 && strings.HasPrefix(h.Dependencies[0], sealPrefix) {
		list := h.Dependencies[0]
		o.open(labelDeps, userID, &list)
		h.Dependencies = unpackDeps(list)
	}
}

// sealDeps makes a list of dependencies one sealed value, still in a list.
func (b *box) sealDeps(owner int64, list []string) []string {
	if b == nil || len(list) == 0 {
		return append([]string{}, list...)
	}
	return []string{b.seal(labelDeps, owner, packDeps(list))}
}

func packDeps(list []string) string {
	b, _ := json.Marshal(append([]string{}, list...))
	return string(b)
}

func unpackDeps(s string) []string {
	var list []string
	_ = json.Unmarshal([]byte(s), &list)
	return list
}

func randomKey() []byte {
	key := make([]byte, keySize)
	rand.Read(key) // it never fails: the program stops instead
	return key
}

func parseKey(s string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(key) != keySize {
		return nil, fmt.Errorf("the encryption key must be %d bytes in base64, as `openssl rand -base64 32` makes", keySize)
	}
	return key, nil
}

func readKey(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := parseKey(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return key, nil
}

// makeKey writes a new key where only the server's own user can read it. It
// never replaces one: without the old key, what it encrypted is lost.
func makeKey(path string) ([]byte, error) {
	key := randomKey()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path) // another process was first
	}
	if err != nil {
		return nil, fmt.Errorf("make the encryption key: %w", err)
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n")
	// It must be on the disk before anything is encrypted with it.
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return nil, fmt.Errorf("make the encryption key: %w", err)
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync() // so its name survives a power cut too; not every system can
		dir.Close()
	}
	return key, nil
}
