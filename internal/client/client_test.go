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

// repo makes a git repository with a worktree next to it.
func repo(t *testing.T) (root, worktree string) {
	t.Helper()
	t.Setenv("TIMECODIN_CONFIG", filepath.Join(t.TempDir(), "config"))
	base := t.TempDir()
	root, worktree = filepath.Join(base, "acme-merger"), filepath.Join(base, "wt")
	meta := filepath.Join(root, ".git", "worktrees", "wt")
	for _, d := range []string{meta, filepath.Join(root, "src", "deep"), filepath.Join(worktree, "src")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range map[string]string{
		filepath.Join(root, ".git", "HEAD"): "ref: refs/heads/main\n", filepath.Join(meta, "HEAD"): "ref: refs/heads/fix\n",
		filepath.Join(worktree, ".git"): "gitdir: " + meta + "\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, worktree
}

func TestFilesAreNamedFromTheirProject(t *testing.T) {
	root, wt := repo(t)
	loose := t.TempDir()
	billing := filepath.Join(root, "packages", "billing")
	os.MkdirAll(filepath.Join(billing, "lib"), 0o755)
	os.WriteFile(filepath.Join(billing, ".timecodin-project"), []byte("Billing\n"), 0o644)
	for file, want := range map[string]Place{
		filepath.Join(root, "src", "deep", "a.go"):  {Project: "acme-merger", Branch: "main", File: "src/deep/a.go"},
		filepath.Join(root, "main.go"):              {Project: "acme-merger", Branch: "main", File: "main.go"},
		filepath.Join(root, "gone", "x", "a.go"):    {Project: "acme-merger", Branch: "main", File: "gone/x/a.go"},
		filepath.Join(root, "src", "..odd", "a.go"): {Project: "acme-merger", Branch: "main", File: "src/..odd/a.go"},
		filepath.Join(wt, "src", "a.go"):            {Project: "acme-merger", Branch: "fix", File: "src/a.go"},
		filepath.Join(billing, "lib", "a.go"):       {Project: "Billing", Branch: "main", File: "lib/a.go"},
		filepath.Join(loose, "notes.md"):            {Project: filepath.Base(loose), File: "notes.md"},
	} {
		if got, err := Locate(file); err != nil || got != want {
			t.Errorf("%s: got %+v %v, want %+v", file, got, err, want)
		}
	}
}

func TestPrivateProject(t *testing.T) {
	root, wt := repo(t)
	real, madeUp, err := MakePrivate(filepath.Join(root, "src"), "")
	if err != nil || real != "acme-merger" || madeUp == "" {
		t.Fatalf("%q %q %v", real, madeUp, err)
	}
	link := filepath.Join(t.TempDir(), "link")
	files := []string{filepath.Join(root, "src", "deep", "a.go"), filepath.Join(root, "gone", "a.go"), filepath.Join(wt, "src", "a.go")}
	if os.Symlink(root, link) == nil { // Windows may not allow it
		files = append(files, filepath.Join(link, "src", "a.go"))
	}
	want := Place{Project: madeUp, File: "HIDDEN", Private: true}
	for _, f := range files {
		if got, err := Locate(f); err != nil || got != want {
			t.Errorf("%s: got %+v %v", f, got, err)
		}
	}
	if p, b := Project(root); p != madeUp || b != "" {
		t.Errorf("agents would send %q %q", p, b)
	}
	if got, _ := Locate(filepath.Join(filepath.Dir(root), "acme-merger-2", "a.go")); got.Private {
		t.Error("a folder that starts with the same name became private")
	}
	// Again keeps the name, unless another one is asked for.
	if _, again, err := MakePrivate(wt, ""); err != nil || again != madeUp {
		t.Errorf("got %q %v, want %q", again, err, madeUp)
	}
	if _, name, err := MakePrivate(root, "quiet-harbor-41"); err != nil || name != "quiet-harbor-41" {
		t.Errorf("got %q %v", name, err)
	}
	if list, _ := PrivateProjects(); len(list) != 1 {
		t.Errorf("want one private project: %v", list)
	}

	// A list that can't be read must not let names out.
	good, _ := os.ReadFile(privatePath())
	os.WriteFile(privatePath(), []byte("{"), 0o600)
	if got, err := Locate(files[0]); err == nil || got.Project != "" || got.Branch != "" || got.File != "HIDDEN" {
		t.Errorf("broken list: %+v %v", got, err)
	}
	if _, _, err := MakePrivate(root, ""); err == nil {
		t.Error("a broken list was overwritten")
	}
	os.WriteFile(privatePath(), good, 0o600)

	if folder, err := MakePublic(wt); err != nil || folder != root {
		t.Errorf("off: %q %v", folder, err)
	}
	if got, _ := Locate(files[0]); got.Project != "acme-merger" {
		t.Errorf("still private: %+v", got)
	}
}

func TestWhatWaitsIsHiddenToo(t *testing.T) {
	s := Sender{Queue: filepath.Join(t.TempDir(), "q.jsonl"), Client: http.DefaultClient}
	line := 3
	s.Send([]heartbeat.Heartbeat{
		{Entity: "src/a.go", Type: "file", Time: 1766463000.123, Project: "acme-merger", Branch: "main", Language: "Go", LineNo: &line},
		{Entity: "b.go", Type: "file", Time: 2, Project: "other", Branch: "main"},
	})
	if err := HideQueued(s.Queue, "acme-merger", "calm-fern-10"); err != nil {
		t.Fatal(err)
	}
	got := s.take()
	if len(got) != 2 || got[0].Project != "calm-fern-10" || got[0].Entity != "HIDDEN" || got[0].Branch != "" || got[0].Time != 1766463000.123 || *got[0].LineNo != 3 {
		t.Errorf("got %+v", got)
	}
	if len(got) == 2 && (got[1].Project != "other" || got[1].Entity != "b.go" || got[1].Branch != "main") {
		t.Errorf("another project changed: %+v", got[1])
	}
	if err := HideQueued(filepath.Join(t.TempDir(), "none"), "a", "b"); err != nil {
		t.Error(err)
	}
}
