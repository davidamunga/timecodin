package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestExportCarriesRulesAndManualTime(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats", reg.APIKey, `{"entity":"/x.go","type":"file","time":1700000000,"project":"app-web"}`)
	a.must(201, "POST", "/api/account/rules", `{"kind":"rename","match":"app-*","target":"app"}`)
	a.must(201, "POST", "/api/account/rules", `{"kind":"ignore_path","match":"vendor/"}`)
	start := time.Now().Add(-26 * time.Hour).Unix()
	a.must(201, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":45,"project":"app","note":"pairing"}`, start))

	if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/agent-events", reg.APIKey,
		fmt.Sprintf(`{"agent":"claude-code","session":"s","event":"stop","time":%d,"tools":3,"usage":{"claude-opus-5-5":{"output":10}}}`, start)); code != 201 {
		t.Fatalf("agent event: %d %s", code, out)
	}

	export := a.must(200, "GET", "/api/account/export", "")
	var doc struct {
		Version       int
		Rules         []map[string]any
		ManualEntries []map[string]any `json:"manual_entries"`
		AgentEvents   []map[string]any `json:"agent_events"`
		Heartbeats    []map[string]any
	}
	if err := json.Unmarshal([]byte(export), &doc); err != nil {
		t.Fatalf("export is not JSON: %v", err)
	}
	if doc.Version != 2 || len(doc.Rules) != 2 || len(doc.ManualEntries) != 1 || len(doc.Heartbeats) != 1 || len(doc.AgentEvents) != 1 {
		t.Fatalf("export: %+v", doc)
	}
	if _, ok := doc.Rules[0]["id"]; ok || doc.ManualEntries[0]["note"] != "pairing" {
		t.Fatalf("export leaks ids or loses the note: %s", export)
	}

	// Into a new account: everything arrives, and the rename applies.
	b := newClient(t, srv)
	b.must(201, "POST", "/api/auth/register", `{"username":"ben","password":"ben-password"}`)
	var res struct {
		Stored  int
		Rules   struct{ Added, Skipped int }
		Entries struct{ Added, Skipped int } `json:"manual_entries"`
		Agents  struct{ Added, Skipped int } `json:"agent_events"`
	}
	json.Unmarshal([]byte(b.must(200, "POST", "/api/account/import", export)), &res)
	if res.Stored != 1 || res.Rules.Added != 2 || res.Entries.Added != 1 || res.Agents.Added != 1 {
		t.Fatalf("first import: %+v", res)
	}
	if out := b.must(200, "GET", "/api/account/rules", ""); !strings.Contains(out, `"shown":"app"`) {
		t.Fatalf("rules after import: %s", out)
	}
	if out := b.must(200, "GET", "/api/account/entries", ""); !strings.Contains(out, `"note":"pairing"`) {
		t.Fatalf("entries after import: %s", out)
	}

	// The same file again changes nothing.
	json.Unmarshal([]byte(b.must(200, "POST", "/api/account/import", export)), &res)
	if res.Stored != 0 || res.Rules.Added != 0 || res.Rules.Skipped != 2 || res.Entries.Added != 0 || res.Entries.Skipped != 1 || res.Agents.Skipped != 1 {
		t.Fatalf("second import: %+v", res)
	}

	// A file with only rules is still a valid import.
	c := newClient(t, srv)
	c.must(201, "POST", "/api/auth/register", `{"username":"cyd","password":"cyd-password"}`)
	c.must(200, "POST", "/api/account/import", `{"format":"timecodin-export","rules":[{"kind":"ignore_project","match":"scratch"},{"kind":"rename","match":"*"}]}`)
	if out := c.must(200, "GET", "/api/account/rules", ""); strings.Count(out, `"kind"`) != 1 {
		t.Fatalf("an invalid rule got in: %s", out)
	}
}
