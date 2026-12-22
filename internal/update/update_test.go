package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "0.1.9", true}, {"v0.10.0", "v0.9.0", true}, {"v0.2.0", "0.2.0", false},
		{"v0.1.0", "v0.2.0", false}, {"v1.0.0", "v1.0.0-rc.1", true}, {"v1.0.0-rc.1", "v1.0.0", false},
		{"v0.2.0", "dev", true}, {"dev", "v0.2.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
	for _, bad := range []string{"", "latest", "../../x", "v1.2", "v1.2.3/x"} {
		if _, err := Tag(bad); err == nil {
			t.Errorf("Tag(%q) passed", bad)
		}
	}
}

func archive(t *testing.T, name, body string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	w.Write([]byte(body))
	w.Close()
	gz.Close()
	return b.Bytes()
}

// github acts as GitHub: the API wants the token and sends downloads on to
// another host, which must never see it.
func github(t *testing.T, packed []byte, sum string) Source {
	t.Helper()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the token was sent to the file storage")
		}
		if r.URL.Path == "/sums" {
			fmt.Fprintf(w, "%s  timecodin_0.2.0_linux_amd64.tar.gz\n", sum)
			return
		}
		w.Write(packed)
	}))
	t.Cleanup(files.Close)
	storage := strings.Replace(files.URL, "127.0.0.1", "localhost", 1)
	var api *httptest.Server
	api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case "/repos/o/r/releases/latest", "/repos/o/r/releases/tags/v0.2.0":
			json.NewEncoder(w).Encode(Release{Tag: "v0.2.0", Assets: []Asset{
				{Name: "timecodin_0.2.0_linux_amd64.tar.gz", URL: api.URL + "/a/1"}, {Name: "SHA256SUMS", URL: api.URL + "/a/2"}}})
		case "/a/1":
			http.Redirect(w, r, storage+"/program", http.StatusFound)
		case "/a/2":
			http.Redirect(w, r, storage+"/sums", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(api.Close)
	return Source{API: api.URL, Repo: "o/r", Token: "secret", HTTP: http.DefaultClient}
}

func TestFetch(t *testing.T) {
	good := archive(t, "timecodin", "new program")
	sum := fmt.Sprintf("%x", sha256.Sum256(good))
	s, dir := github(t, good, sum), t.TempDir()
	r, err := s.Find(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	path, err := s.Fetch(t.Context(), r, "linux", "amd64", dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new program" {
		t.Errorf("got %q", b)
	}
	if info, _ := os.Stat(path); info.Mode().Perm()&0o100 == 0 {
		t.Error("the program can't be run")
	}
	if _, err := s.Fetch(t.Context(), r, "plan9", "mips", dir); err == nil {
		t.Error("found a program for a system without one")
	}
	if _, err := s.Find(t.Context(), "v9.9.9"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing release: %v", err)
	}
	s.Token = ""
	if _, err := s.Find(t.Context(), ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("private repository without a token: %v", err)
	}
}

// Nothing may be left behind from a download that can't be trusted.
func TestFetchRefusesBadDownloads(t *testing.T) {
	good := archive(t, "timecodin", "x")
	other := archive(t, "../../etc/passwd", "x")
	for name, s := range map[string]Source{
		"wrong checksum": github(t, good, strings.Repeat("0", 64)),
		"no checksum":    github(t, good, ""),
		"other file":     github(t, other, fmt.Sprintf("%x", sha256.Sum256(other))),
	} {
		dir := t.TempDir()
		r, err := s.Find(t.Context(), "v0.2.0")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Fetch(t.Context(), r, "linux", "amd64", dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

// fakeService is healthy only while the program on disk is a good one.
type fakeService struct {
	program  string
	restarts int
}

func (f *fakeService) Restart(context.Context) error { f.restarts++; return nil }
func (f *fakeService) Healthy(ctx context.Context) error {
	if b, _ := os.ReadFile(f.program); strings.HasPrefix(string(b), "bad") {
		return errors.New("no answer")
	}
	return ctx.Err()
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "timecodin")
	put := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	is := func(path, want string) {
		t.Helper()
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s holds %q, want %q", filepath.Base(path), b, want)
		}
	}
	next := filepath.Join(dir, "next")
	svc := &fakeService{program: program}
	put(program, "one")
	put(next, "two")
	if err := Install(t.Context(), program, next, svc); err != nil {
		t.Fatal(err)
	}
	is(program, "two")
	is(Previous(program), "one")

	put(next, "bad three")
	if err := Install(t.Context(), program, next, svc); err == nil || !strings.Contains(err.Error(), "old one is running again") {
		t.Fatalf("a version that doesn't start: %v", err)
	}
	is(program, "two")
	if svc.restarts != 3 {
		t.Errorf("%d restarts, want 3", svc.restarts)
	}

	// Ctrl-C while the new version starts still puts the old one back.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	put(next, "four")
	if err := Install(ctx, program, next, svc); err == nil {
		t.Fatal("an interrupted update passed")
	}
	is(program, "two")
}
