package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestImportExport(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	a.must(201, "POST", "/api/auth/register", `{"username":"pat","password":"pat-password"}`)

	// The shape of a WakaTime "Export my data" heartbeats file, with one bad entry.
	waka := `{"user":{"username":"pat"},"range":{"start":1},"days":[
	  {"date":"2026-11-02","heartbeats":[
	    {"entity":"/src/app/main.go","type":"file","time":1793606400.5,"project":"app","language":"Go","category":"coding",
	     "user_agent":"wakatime/v1.102.1 (darwin-23.4.0-arm64) go1.22.2 vscode/1.89.0 vscode-wakatime/24.4.1"},
	    {"entity":"/src/app/main.go","type":"file","time":1793606520,"project":"app","language":"Go"},
	    {"entity":"","time":1793606600}
	  ]},
	  {"date":"2026-11-03","heartbeats":[]}
	]}`
	var res importResult
	json.Unmarshal([]byte(a.must(200, "POST", "/api/account/import", waka)), &res)
	if res.Read != 3 || res.Stored != 2 || res.Skipped != 1 || res.Invalid != 1 || res.Duplicates != 0 {
		t.Fatalf("import: %+v", res)
	}
	// Importing the same file twice stores nothing new, and says so.
	res = importResult{}
	json.Unmarshal([]byte(a.must(200, "POST", "/api/account/import", waka)), &res)
	if res.Read != 3 || res.Stored != 0 || res.Skipped != 3 || res.Duplicates != 2 || res.Invalid != 1 {
		t.Fatalf("reimport: %+v", res)
	}
	if out := a.must(200, "GET", "/api/account/data", ""); !strings.Contains(out, `"heartbeats":2`) {
		t.Fatalf("stats after reimport: %s", out)
	}

	export := a.must(200, "GET", "/api/account/export", "")
	var doc struct {
		Format     string `json:"format"`
		Heartbeats []struct {
			Entity, Editor, Project string
		} `json:"heartbeats"`
	}
	if err := json.Unmarshal([]byte(export), &doc); err != nil {
		t.Fatalf("export is not JSON: %v\n%s", err, export)
	}
	if doc.Format != "timecodin-export" || len(doc.Heartbeats) != 2 || doc.Heartbeats[0].Editor != "vscode" {
		t.Fatalf("export: %+v", doc)
	}

	// A TimeCodin export imports into another account.
	b := newClient(t, srv)
	b.must(201, "POST", "/api/auth/register", `{"username":"sam","password":"sam-password"}`)
	json.Unmarshal([]byte(b.must(200, "POST", "/api/account/import", export)), &res)
	if res.Stored != 2 {
		t.Fatalf("round trip: %+v", res)
	}

	// Files that are not exports are refused with a reason.
	b.must(400, "POST", "/api/account/import", `{"days":[{"date":"2026-11-02","grand_total":{}}]}`)
	b.must(400, "POST", "/api/account/import", `"hello"`)
	b.must(400, "POST", "/api/account/import", `{"heartbeats":[{"entity":"x","time":1}`)
	// An empty account exports a valid, empty document.
	c := newClient(t, srv)
	c.must(201, "POST", "/api/auth/register", `{"username":"nadia","password":"nadia-password"}`)
	if out := c.must(200, "GET", "/api/account/export", ""); !strings.Contains(out, `"heartbeats":[]`) {
		t.Fatalf("empty export: %s", out)
	}
}
