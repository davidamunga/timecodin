// Package update fetches TimeCodin releases from GitHub and swaps the running
// program for one, keeping the old one to go back to.
package update

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Source is the GitHub repository releases come from.
type Source struct {
	API   string // "https://api.github.com"
	Repo  string // "owner/name"
	Token string // for a private repository
	HTTP  *http.Client
}

type Release struct {
	Tag    string  `json:"tag_name"`
	Page   string  `json:"html_url"`
	Notes  string  `json:"body"`
	Assets []Asset `json:"assets"`
}

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

var (
	ErrNotFound = errors.New("no such release")
	tagShape    = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(-[0-9A-Za-z.]+)?$`)
)

const maxProgram = 300 << 20 // no release comes near it

// Tag turns "0.2.0" or "v0.2.0" into the tag "v0.2.0".
func Tag(v string) (string, error) {
	if !tagShape.MatchString(v) {
		return "", fmt.Errorf("%q isn't a version like v0.2.0", v)
	}
	return "v" + strings.TrimPrefix(v, "v"), nil
}

// Newer says whether version a comes after b. A pre-release such as v1.0.0-rc.1
// comes before v1.0.0. Anything that isn't a version, like "dev", is oldest.
func Newer(a, b string) bool {
	x, y := tagShape.FindStringSubmatch(a), tagShape.FindStringSubmatch(b)
	if x == nil || y == nil {
		return x != nil
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	if x[4] == "" || y[4] == "" {
		return x[4] == "" && y[4] != ""
	}
	return x[4] > y[4]
}

// Find returns the release with a tag, or the newest one for "".
func (s Source) Find(ctx context.Context, tag string) (Release, error) {
	path := "/releases/latest"
	if tag != "" {
		path = "/releases/tags/" + url.PathEscape(tag)
	}
	var r Release
	body, err := s.get(ctx, s.API+"/repos/"+s.Repo+path, "application/vnd.github+json")
	if err != nil {
		return r, err
	}
	defer body.Close()
	if err := json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&r); err != nil {
		return r, fmt.Errorf("GitHub's answer made no sense: %w", err)
	}
	if r.Tag, err = Tag(r.Tag); err != nil {
		return r, err
	}
	return r, nil
}

func (s Source) get(ctx context.Context, u, accept string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "timecodin-update")
	if s.Token != "" {
		// Go leaves this out when GitHub sends us on to its file storage.
		req.Header.Set("Authorization", "Bearer "+s.Token)
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach GitHub: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusUnauthorized:
		return nil, errors.New("GitHub refused the token: it may have expired")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, errors.New("GitHub refused: too many requests from here, or the token may not read this repository. Try again later")
	}
	return nil, fmt.Errorf("GitHub said %s", resp.Status)
}

func (r Release) asset(name string) (Asset, error) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s has no file %s", r.Tag, name)
}

// Fetch downloads the program for a system into a new file in dir, after
// checking it against the release's checksums.
func (s Source) Fetch(ctx context.Context, r Release, goos, goarch, dir string) (path string, err error) {
	name := fmt.Sprintf("timecodin_%s_%s_%s.tar.gz", strings.TrimPrefix(r.Tag, "v"), goos, goarch)
	archive, err := r.asset(name)
	if err != nil {
		return "", err
	}
	sums, err := r.asset("SHA256SUMS")
	if err != nil {
		return "", err
	}
	want, err := s.checksum(ctx, sums, name)
	if err != nil {
		return "", err
	}

	packed, err := os.CreateTemp(dir, ".timecodin-download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(packed.Name())
	defer packed.Close()
	body, err := s.get(ctx, archive.URL, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(packed, h), io.LimitReader(body, maxProgram+1))
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	if n > maxProgram {
		return "", errors.New("the download is far too large")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("%s doesn't match its checksum, so it was thrown away", name)
	}
	if _, err := packed.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return unpack(packed, dir)
}

func (s Source) checksum(ctx context.Context, sums Asset, name string) (string, error) {
	body, err := s.get(ctx, sums.URL, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer body.Close()
	sc := bufio.NewScanner(io.LimitReader(body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("the release has no checksum for %s", name)
}

// unpack writes the program inside a release archive to a new file in dir.
func unpack(r io.Reader, dir string) (path string, err error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return "", err
	}
	t := tar.NewReader(gz)
	for {
		h, err := t.Next()
		if err != nil {
			return "", fmt.Errorf("no program in the download: %w", err)
		}
		if h.Typeflag == tar.TypeReg && (h.Name == "timecodin" || h.Name == "timecodin.exe") {
			break
		}
	}
	f, err := os.CreateTemp(dir, ".timecodin-new-*"+exe())
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	if _, err := io.Copy(f, io.LimitReader(t, maxProgram)); err != nil {
		return "", err
	}
	if err := f.Chmod(0o755); err != nil {
		return "", err
	}
	return f.Name(), f.Sync()
}

func exe() string {
	if filepath.Separator == '\\' {
		return ".exe"
	}
	return ""
}

// Previous is where Swap keeps the program it replaced.
func Previous(program string) string {
	return strings.TrimSuffix(program, ".exe") + ".previous" + exe()
}

// Swap puts next in program's place and keeps the old one as Previous.
func Swap(program, next string) error {
	old := Previous(program)
	if err := os.Rename(program, old); err != nil {
		return err
	}
	if err := os.Rename(next, program); err != nil {
		return errors.Join(err, os.Rename(old, program))
	}
	return nil
}

// Service is a server that runs the program being replaced.
type Service interface {
	Restart(context.Context) error
	// Healthy waits until the server answers, or says why it doesn't.
	Healthy(context.Context) error
}

// Install swaps in next and restarts the service, if there is one. When the
// new version doesn't start, it puts the old one back and starts that.
func Install(ctx context.Context, program, next string, svc Service) error {
	if err := Swap(program, next); err != nil {
		return err
	}
	if svc == nil {
		return nil
	}
	err := start(ctx, svc)
	if err == nil {
		return nil
	}
	// Even when the update was interrupted, finish going back.
	back, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	if rerr := os.Rename(Previous(program), program); rerr != nil {
		return fmt.Errorf("the new version didn't start (%w), and the old one could not be put back: %w", err, rerr)
	}
	if rerr := start(back, svc); rerr != nil {
		return fmt.Errorf("the new version didn't start (%w). The old one is back in place but didn't start either: %w", err, rerr)
	}
	return fmt.Errorf("the new version didn't start, so the old one is running again: %w", err)
}

func start(ctx context.Context, svc Service) error {
	if err := svc.Restart(ctx); err != nil {
		return err
	}
	return svc.Healthy(ctx)
}
