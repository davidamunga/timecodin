package agenthook

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	codexMeta   = `{"timestamp":"t","type":"session_meta","payload":{"id":"me","session_id":"me","cwd":"/x"}}`
	codexFork   = `{"timestamp":"t","type":"session_meta","payload":{"id":"me","forked_from_id":"old","cwd":"/x"}}`
	codexTurn   = `{"timestamp":"t","type":"turn_context","payload":{"model":"gpt-5.4","cwd":"/x"}}`
	codexCall   = `{"timestamp":"t","type":"response_item","payload":{"type":"function_call","call_id":"c","name":"shell"}}`
	codexOutput = `{"timestamp":"t","type":"response_item","payload":{"type":"function_call_output","call_id":"c","output":"secret _call\""}}`
	codexTotal1 = `{"timestamp":"t","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":40,"output_tokens":10,"reasoning_output_tokens":5,"total_tokens":110}}}}`
	codexTotal2 = `{"timestamp":"t","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300,"cached_input_tokens":140,"output_tokens":30,"total_tokens":330}}}}`
	codexLimits = `{"timestamp":"t","type":"event_msg","payload":{"type":"token_count","info":null}}`
)

func codexRecord(thread, model string) string {
	return `{"timestamp":"t","type":"token_usage_record","payload":{"thread_id":"` + thread + `","model":"` + model + `","usage":{"input_tokens":100,"cached_input_tokens":40,"cache_write_input_tokens":50,"output_tokens":10,"total_tokens":110}}}`
}

func TestReadCodexSession(t *testing.T) {
	mini := strings.Replace(codexTurn, "gpt-5.4", "gpt-5.4-mini", 1)
	one := Usage{Input: 10, Output: 10, CacheWrite: 50, CacheRead: 40}
	for name, c := range map[string]struct {
		lines []string
		tools int64
		usage map[string]Usage
	}{
		"running total, two models": {
			[]string{codexMeta, codexTurn, codexCall, codexOutput, codexTotal1, codexTotal1, codexLimits, mini, codexTotal2, "not json _call\""}, 1,
			map[string]Usage{"gpt-5.4": {60, 10, 0, 40}, "gpt-5.4-mini": {100, 20, 0, 100}}},
		"the total starts again": {
			[]string{codexMeta, codexTurn, codexTotal2, codexTotal1}, 0,
			map[string]Usage{"gpt-5.4": {220, 40, 0, 180}}},
		"records win over totals": {
			[]string{codexMeta, codexTurn, codexRecord("me", "gpt-6.2-sol"), codexTotal1, codexRecord("me", "gpt-6.2-sol"), codexTotal2}, 0,
			map[string]Usage{"gpt-6.2-sol": {20, 20, 100, 80}}},
		"started in an older version": {
			[]string{codexMeta, codexTurn, codexTotal1, codexRecord("me", ""), codexTotal2}, 0,
			map[string]Usage{"gpt-5.4": {70, 20, 50, 80}}},
		"a fork leaves out what it copied": {
			[]string{codexFork, codexMeta, codexTurn, codexCall, codexRecord("old", "gpt-5.4"), codexTotal1, codexRecord("me", "gpt-5.4"), codexTotal2, codexCall}, 1,
			map[string]Usage{"gpt-5.4": one}},
	} {
		path := filepath.Join(t.TempDir(), "rollout.jsonl")
		write(t, path, strings.Join(c.lines, "\n"))
		tools, usage, err := ReadCodexSession(path)
		if err != nil || tools != c.tools || !maps.Equal(usage, c.usage) {
			t.Errorf("%s: %d %+v %v", name, tools, usage, err)
		}
	}
}

func TestBuildCodex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	write(t, path, strings.Join([]string{codexMeta, codexTurn, codexTotal1}, "\n"))
	for event, want := range map[string]string{"UserPromptSubmit": "prompt", "Stop": "stop", "Interrupt": "stop", "SessionEnd": "end", "SubagentStop": "", "PreToolUse": ""} {
		var in Input
		raw, _ := json.Marshal(map[string]any{"session_id": "s", "turn_id": "1", "transcript_path": path, "cwd": t.TempDir(),
			"hook_event_name": event, "model": "gpt-5.4", "prompt": "a secret", "last_assistant_message": "a secret"})
		if err := json.Unmarshal(raw, &in); err != nil {
			t.Fatal(err)
		}
		e, ok := Build("codex", in, time.Now())
		if ok != (want != "") || e.Event != want {
			t.Errorf("%s: %+v %v", event, e, ok)
		}
		if ok && e.Usage["gpt-5.4"].Input != 60 {
			t.Errorf("%s: usage %+v", event, e.Usage)
		}
		if out, _ := json.Marshal(e); strings.Contains(string(out), "secret") {
			t.Errorf("%s sends the text: %s", event, out)
		}
	}
	if _, ok := Build("codex", Input{SessionID: "s", AgentID: "helper", HookEventName: "UserPromptSubmit"}, time.Now()); ok {
		t.Error("a helper's prompt ends its parent's turn")
	}
	// Codex may have no file yet.
	var in Input
	if err := json.Unmarshal([]byte(`{"session_id":"s","transcript_path":null,"hook_event_name":"UserPromptSubmit"}`), &in); err != nil {
		t.Fatal(err)
	}
	if e, ok := Build("codex", in, time.Now()); !ok || e.Usage != nil {
		t.Errorf("%+v %v", e, ok)
	}
}

func TestInstallCodex(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	tool := Tools()[1]
	if tool.Settings != filepath.Join(home, "hooks.json") || !tool.Installed() || tool.HasHooks() {
		t.Fatalf("%+v", tool)
	}
	if added, err := tool.Install("/opt/timecodin"); err != nil || !added || !tool.HasHooks() {
		t.Fatal(added, err)
	}
	b, _ := os.ReadFile(tool.Settings)
	var got map[string]map[string][]struct {
		Hooks []struct {
			Type, Command string
			Timeout       int
		}
	}
	// Codex refuses a file with other keys beside "hooks".
	if err := json.Unmarshal(b, &got); err != nil || len(got) != 1 || len(got["hooks"]) != 4 {
		t.Fatalf("%v %s", err, b)
	}
	if h := got["hooks"]["SessionEnd"][0].Hooks[0]; h.Type != "command" || h.Command != "/opt/timecodin hook codex" || h.Timeout > 3 {
		t.Errorf("%+v", h)
	}
	if removed, err := tool.Uninstall(); err != nil || !removed || tool.HasHooks() {
		t.Fatal(removed, err)
	}
}
