package client

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

// Privates are the projects whose names stay on this computer: each one's
// folder, and the made-up name the server gets.
type Privates map[string]string

func privatePath() string {
	return filepath.Join(filepath.Dir(ConfigPath()), "private.json")
}

func loadPrivate() (Privates, error) {
	b, err := os.ReadFile(privatePath())
	if errors.Is(err, fs.ErrNotExist) {
		return Privates{}, nil
	}
	p := Privates{}
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	for _, name := range p {
		if name == "" && err == nil {
			err = errors.New("a project has no name")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("the list of private projects, %s, can't be read, so no project names are sent: %w", privatePath(), err)
	}
	return p, nil
}

// PrivateProjects lists them.
func PrivateProjects() (Privates, error) { return loadPrivate() }

func (p Privates) save() error {
	path := privatePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// match finds the closest private folder that holds f, there or in the main
// repository of its worktree. It compares the folders themselves and not
// only their names, which can differ in case or go through a link.
func (p Privates) match(f found) (folder, name string) {
	if len(p) == 0 {
		return "", ""
	}
	known := map[string]os.FileInfo{}
	for folder := range p {
		if fi, err := os.Stat(folder); err == nil {
			known[folder] = fi
		}
	}
	for _, start := range []string{f.dir, f.mainDir} {
		for d := start; ; d = filepath.Dir(d) {
			if name := p[d]; name != "" {
				return d, name
			}
			if here, err := os.Stat(d); err == nil {
				for folder, fi := range known {
					if os.SameFile(here, fi) {
						return folder, p[folder]
					}
				}
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return "", ""
}

// PrivateFolder says which private folder dir is in, and its made-up name.
// Both are empty when it isn't in one.
func PrivateFolder(dir string) (folder, name string, err error) {
	p, err := loadPrivate()
	if err != nil {
		return "", "", err
	}
	folder, name = p.match(find(dir))
	return folder, name, nil
}

// MakePrivate keeps the name of dir's project on this computer from now on.
// The server gets name instead, or a made-up one when that is empty. It
// returns the real name too.
func MakePrivate(dir, name string) (realName, madeUp string, err error) {
	if fi, err := os.Stat(dir); err != nil {
		return "", "", err
	} else if !fi.IsDir() {
		return "", "", fmt.Errorf("%s is not a folder", dir)
	}
	p, err := loadPrivate()
	if err != nil {
		return "", "", err
	}
	f := find(dir)
	folder, old := p.match(f)
	if folder == "" {
		folder = f.mainTop
	}
	if name = strings.TrimSpace(name); name == "" {
		name = old
	}
	if name == "" {
		name = p.madeUp()
	}
	if len(name) > 100 || strings.ContainsAny(name, "\r\n") {
		return "", "", errors.New("the name must be one line of at most 100 characters")
	}
	p[folder] = name
	if err := p.save(); err != nil {
		return "", "", err
	}
	return f.project, name, nil
}

// MakePublic undoes MakePrivate and returns the folder it was for, or ""
// when dir isn't in a private project.
func MakePublic(dir string) (folder string, err error) {
	p, err := loadPrivate()
	if err != nil {
		return "", err
	}
	folder, _ = p.match(find(dir))
	if folder == "" {
		return "", nil
	}
	delete(p, folder)
	return folder, p.save()
}

var (
	madeUpFirst  = strings.Fields("amber brisk calm clever cosy dusty eager fancy gentle golden happy hidden jolly kind lively lucky mellow misty nimble plucky quiet rapid rusty silver sunny swift tidy velvet warm witty")
	madeUpSecond = strings.Fields("acorn anchor badger beacon canyon cedar comet falcon fern harbor heron island kettle lantern maple meadow otter pebble pepper pigeon planet puffin quartz raven river saddle teapot thistle tulip walnut")
)

// madeUp picks a name at random. It says nothing about the real one, which
// a name worked out from it could.
func (p Privates) madeUp() string {
	pick := func(n int) int {
		i, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
		return int(i.Int64())
	}
	for {
		name := fmt.Sprintf("%s-%s-%d", madeUpFirst[pick(len(madeUpFirst))], madeUpSecond[pick(len(madeUpSecond))], 10+pick(90))
		taken := false
		for _, other := range p {
			taken = taken || other == name
		}
		if !taken {
			return name
		}
	}
}

// HideQueued gives a project its made-up name in a file of things that wait
// to be sent, and takes out its branches and files.
func HideQueued(queue, project, madeUp string) error {
	taken := fmt.Sprintf("%s.%d", queue, os.Getpid())
	if err := os.Rename(queue, taken); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	in, err := os.ReadFile(taken)
	if err != nil {
		return err
	}
	// Added to the end, as an editor may have queued something meanwhile.
	f, err := os.OpenFile(queue, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for line := range strings.Lines(string(in)) {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["project"] == project {
			m["project"] = madeUp
			delete(m, "branch")
			delete(m, "dependencies")
			if m["entity"] != nil {
				m["entity"] = hidden
			}
			b, _ := json.Marshal(m)
			line = string(b) + "\n"
		}
		w.WriteString(line)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return os.Remove(taken)
}
