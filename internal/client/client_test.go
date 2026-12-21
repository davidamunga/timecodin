package client

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

func TestConfigRoundTrip(t *testing.T) {
	t.Setenv("TIMECODIN_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv("TIMECODIN_API_URL", "")
	t.Setenv("TIMECODIN_API_KEY", "")
	if c := LoadConfig(); c != (Config{}) {
		t.Fatalf("no file should load empty, got %+v", c)
	}
	want := Config{APIURL: "http://localhost:8090/api/v1", APIKey: "k1", HideFileNames: true}
	if err := want.Save(); err != nil {
		t.Fatal(err)
	}
	if got := LoadConfig(); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	t.Setenv("TIMECODIN_API_KEY", "from-env")
	if got := LoadConfig(); got.APIKey != "from-env" {
		t.Fatalf("env should win, got %q", got.APIKey)
	}
}

func TestNormalizeURL(t *testing.T) {
	cases := map[string]string{
		"localhost:8090":                    "http://localhost:8090/api/v1",
		"time.example.com":                  "https://time.example.com/api/v1",
		"https://time.example.com/":         "https://time.example.com/api/v1",
		"http://127.0.0.1:8090/api/v1/":     "http://127.0.0.1:8090/api/v1",
		"https://example.com/timecodin?x=1": "https://example.com/timecodin/api/v1",
	}
	for in, want := range cases {
		if got, err := NormalizeURL(in); err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeURL(" "); err == nil {
		t.Error("an empty address should fail")
	}
}

func TestLanguage(t *testing.T) {
	cases := map[string]string{
		"/src/main.go": "Go", "App.TSX": "TSX", "/x/Dockerfile": "Docker", "Dockerfile.dev": "Docker",
		"Makefile": "Makefile", "notes.unknownext": "", "/a/b/styles.css": "CSS",
	}
	for in, want := range cases {
		if got := Language(in); got != want {
			t.Errorf("Language(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSendQueuesWhileTheServerIsAway(t *testing.T) {
	var mu sync.Mutex
	var got []heartbeat.Heartbeat
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/v1/users/current/heartbeats.bulk" || r.Header.Get("Authorization") == "" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		if r.Header.Get("X-Machine-Name") != "laptop" {
			t.Errorf("machine header = %q", r.Header.Get("X-Machine-Name"))
		}
		if status == http.StatusCreated {
			var in []heartbeat.Heartbeat
			json.NewDecoder(r.Body).Decode(&in)
			got = append(got, in...)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	s := Sender{
		Config:  Config{APIURL: srv.URL + "/api/v1/", APIKey: "k"},
		Queue:   filepath.Join(t.TempDir(), "q.jsonl"),
		Client:  srv.Client(),
		Machine: "laptop",
	}
	hb := func(name string, at float64) heartbeat.Heartbeat {
		return heartbeat.Heartbeat{Entity: name, Type: "file", Time: at}
	}

	if n, err := s.Send([]heartbeat.Heartbeat{hb("a.go", 1)}); err == nil || n != 0 {
		t.Fatalf("a down server should fail and send nothing: %d %v", n, err)
	}
	if s.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", s.Pending())
	}

	status = http.StatusUnauthorized
	if _, err := s.Send([]heartbeat.Heartbeat{hb("b.go", 2)}); !errors.Is(err, ErrRefused) {
		t.Fatalf("want ErrRefused, got %v", err)
	}
	if s.Pending() != 2 {
		t.Fatalf("a refused key must keep heartbeats: pending = %d", s.Pending())
	}

	status = http.StatusCreated
	batch := []heartbeat.Heartbeat{hb("c.go", 3)}
	for i := range 150 {
		batch = append(batch, hb("d.go", float64(10+i)))
	}
	n, err := s.Send(batch)
	if err != nil || n != 153 {
		t.Fatalf("send = %d, %v; want 153", n, err)
	}
	if s.Pending() != 0 || len(got) != 153 || got[0].Entity != "a.go" || got[1].Entity != "b.go" {
		t.Fatalf("pending %d, got %d, first %v", s.Pending(), len(got), got[:2])
	}
}

func TestSendWithoutLoginKeepsHeartbeats(t *testing.T) {
	s := Sender{Queue: filepath.Join(t.TempDir(), "q.jsonl"), Client: http.DefaultClient}
	if _, err := s.Send([]heartbeat.Heartbeat{{Entity: "a.go", Type: "file", Time: 1}}); err == nil {
		t.Fatal("want an error without a config")
	}
	if s.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", s.Pending())
	}
}

func TestUserAgentParses(t *testing.T) {
	ua := UserAgent("0.1.0", "darwin", "arm64", "go1.26.0", "vscode/1.96.0 timecodin-vscode/0.1.0")
	if editor, os := heartbeat.ParseUserAgent(ua); editor != "vscode" || os != "darwin" {
		t.Fatalf("ParseUserAgent(%q) = %q, %q", ua, editor, os)
	}
}

func TestProjectFileOutsideGit(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "src", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if p, _ := Project(sub); p != "pkg" {
		t.Fatalf("no git and no file: got %q, want the folder name", p)
	}
	os.WriteFile(filepath.Join(dir, ".timecodin-project"), []byte("Billing\n"), 0o644)
	if p, b := Project(sub); p != "Billing" || b != "" {
		t.Fatalf("got %q %q, want Billing from the file above", p, b)
	}
}

func TestHiddenName(t *testing.T) {
	for in, want := range map[string]string{"/src/clients/acme/billing.go": "HIDDEN.go", "/x/Makefile": "HIDDEN", "/a/b.test.ts": "HIDDEN.ts"} {
		if got := HiddenName(in); got != want {
			t.Errorf("HiddenName(%q) = %q, want %q", in, got, want)
		}
	}
}
