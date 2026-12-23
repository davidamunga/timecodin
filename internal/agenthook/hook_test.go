package agenthook

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "shop")
	write(t, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/feat/cart\n")
	write(t, filepath.Join(root, "web", "x.ts"), "")
	if p, b := Project(filepath.Join(root, "web")); p != "shop" || b != "feat/cart" {
		t.Fatalf("got %q %q", p, b)
	}
	// A worktree reports the main repository's name and its own branch.
	wt := filepath.Join(filepath.Dir(root), "shop-wt")
	write(t, filepath.Join(root, ".git", "worktrees", "shop-wt", "HEAD"), "ref: refs/heads/fix/tax\n")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(root, ".git", "worktrees", "shop-wt")+"\n")
	if p, b := Project(wt); p != "shop" || b != "fix/tax" {
		t.Fatalf("worktree: %q %q", p, b)
	}
	write(t, filepath.Join(root, ".wakatime-project"), "Storefront\n")
	if p, _ := Project(root); p != "Storefront" {
		t.Fatalf(".wakatime-project: %q", p)
	}
	if p, b := Project(t.TempDir()); p == "" || b != "" {
		t.Fatalf("no repo: %q %q", p, b)
	}
}

func TestReadTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	write(t, path, strings.Join([]string{
		`{"type":"user","message":{"content":"secret prompt text"}}`,
		`{"type":"assistant","message":{"id":"m1","model":"claude-opus-5-5","content":[{"type":"text"}],"usage":{"input_tokens":10,"output_tokens":1,"cache_read_input_tokens":100}}}`,
		`{"type":"assistant","message":{"id":"m1","model":"claude-opus-5-5","content":[{"type":"tool_use","id":"t1"}],"usage":{"input_tokens":10,"output_tokens":50,"cache_read_input_tokens":100}}}`,
		`{"type":"assistant","message":{"id":"m2","model":"claude-haiku-5-5","content":[{"type":"tool_use","id":"t2"}],"usage":{"input_tokens":5,"output_tokens":5,"cache_creation_input_tokens":7}}}`,
		`{"type":"assistant","message":{"id":"m3","model":"<synthetic>","content":[],"usage":{"input_tokens":0,"output_tokens":0}}}`,
		`not json`,
	}, "\n"))
	tools, usage, err := ReadTranscript(path)
	if err != nil || tools != 2 || len(usage) != 2 {
		t.Fatalf("%d %v %v", tools, usage, err)
	}
	if usage["claude-opus-5-5"] != (Usage{10, 50, 0, 100}) || usage["claude-haiku-5-5"] != (Usage{5, 5, 7, 0}) {
		t.Fatalf("usage %+v", usage)
	}
}

func TestBuild(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	if _, ok := Build("claude-code", Input{SessionID: "s", HookEventName: "PreToolUse"}, now); ok {
		t.Fatal("PreToolUse should be ignored")
	}
	e, ok := Build("cursor", Input{ConversationID: "c", HookEventName: "beforeSubmitPrompt", WorkspaceRoots: []string{t.TempDir()}}, now)
	if !ok || e.Event != "prompt" || e.Session != "c" || e.Project == "" || e.Time != 1_800_000_000 {
		t.Fatalf("%+v %v", e, ok)
	}
}

func TestSendQueuesWhenDown(t *testing.T) {
	var got [][]Event
	up := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", 503)
			return
		}
		if r.URL.Path != "/api/v1/users/current/agent-events" || !strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
			http.Error(w, "bad", 404)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var evs []Event
		json.Unmarshal(b, &evs)
		got = append(got, evs)
		w.WriteHeader(201)
	}))
	defer srv.Close()
	c := Config{APIURL: srv.URL + "/api/v1/", APIKey: "k"}
	queue := filepath.Join(t.TempDir(), "q.jsonl")
	ev := func(kind string) Event { return Event{Agent: "claude-code", Session: "s", Event: kind, Time: 1} }

	up = false
	if err := Send(c, ev("prompt"), queue, srv.Client()); err == nil {
		t.Fatal("expected an error while the server is down")
	}
	up = true
	if err := Send(c, ev("stop"), queue, srv.Client()); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0]) != 2 || got[0][0].Event != "prompt" || got[0][1].Event != "stop" {
		t.Fatalf("got %+v", got)
	}
	if _, err := os.Stat(queue); !os.IsNotExist(err) {
		t.Fatal("the queue should be empty after a send")
	}
	if err := Send(Config{APIURL: "https://api.wakatime.com/api/v1", APIKey: "k"}, ev("stop"), queue, srv.Client()); err == nil {
		t.Fatal("events must not go to WakaTime")
	}
}

func TestInstallKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	write(t, path, `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"say done"}]}]}}`)
	const exe = "/opt/dev log/timecodin"
	tool := Tools()[0]
	tool.Settings = path
	if added, err := tool.Install(exe); err != nil || !added {
		t.Fatal(added, err)
	}
	if added, _ := tool.Install(exe); added {
		t.Fatal("installed twice")
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"say done"`) || !strings.Contains(string(b), `"model": "opus"`) || strings.Count(string(b), "hook claude-code") != 3 {
		t.Fatalf("settings: %s", b)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("no backup")
	}
	if removed, err := tool.Uninstall(); err != nil || !removed {
		t.Fatal(removed, err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "hook claude-code") || !strings.Contains(string(b), `"say done"`) {
		t.Fatalf("after uninstall: %s", b)
	}
	write(t, path, `{not json`)
	if _, err := tool.Install(exe); err == nil {
		t.Fatal("broken settings were overwritten")
	}
}
