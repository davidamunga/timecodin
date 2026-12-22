package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestProjectBreakdown(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	b := newClient(t, srv)
	json.Unmarshal([]byte(b.must(201, "POST", "/api/auth/register", `{"username":"ben","password":"ben-password"}`)), &reg)
	a.must(201, "POST", "/api/orgs", `{"slug":"team","name":"Team"}`)
	a.must(201, "POST", "/api/orgs/team/members", `{"username":"ben","role":"member"}`)
	b.must(200, "POST", "/api/account/requests/team/accept", `{}`)

	// Ben: 20 minutes on app (feature branch, two files), then 10 on other.
	start := float64(time.Now().Add(-2 * time.Hour).Unix())
	var hb []string
	for i := 0; i <= 20; i++ {
		file := "/home/ben/src/app/cmd/main.go"
		if i >= 10 {
			file = "/home/ben/src/app/web/index.ts"
		}
		hb = append(hb, fmt.Sprintf(`{"entity":%q,"type":"file","time":%f,"project":"app","branch":"feat/x","language":"Go"}`, file, start+float64(i*60)))
	}
	for i := 0; i <= 10; i++ {
		hb = append(hb, fmt.Sprintf(`{"entity":"/x/other/a.py","type":"file","time":%f,"project":"other","language":"Python"}`, start+1260+float64(i*60)))
	}
	if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, "["+strings.Join(hb, ",")+"]"); code != 201 {
		t.Fatalf("ingest: %d %s", code, out)
	}

	day := time.Now().Format(time.DateOnly)
	var p struct {
		Total    struct{ Seconds float64 } `json:"cumulative_total"`
		Branches []struct {
			Name         string
			TotalSeconds float64 `json:"total_seconds"`
		}
		Files   []struct{ Name string }
		Members []struct{ Username string }
		Tree    struct {
			Children []struct{ Name string }
		}
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/team/projects/app?start="+day+"&end="+day, "")), &p)
	// 20 minutes plus the minute bridging to the next project's first heartbeat.
	if p.Total.Seconds < 1200 || p.Total.Seconds > 1260 {
		t.Fatalf("project total: %v", p.Total.Seconds)
	}
	if len(p.Branches) != 1 || p.Branches[0].Name != "feat/x" {
		t.Fatalf("branches: %+v", p.Branches)
	}
	if len(p.Files) != 2 || (p.Files[0].Name != "cmd/main.go" && p.Files[0].Name != "web/index.ts") {
		t.Fatalf("files: %+v", p.Files)
	}
	if len(p.Tree.Children) != 2 {
		t.Fatalf("tree: %+v", p.Tree)
	}
	if len(p.Members) != 1 || p.Members[0].Username != "ben" {
		t.Fatalf("members: %+v", p.Members)
	}

	// With file names hidden, Ana no longer sees Ben's files; Ben still does.
	a.must(200, "PATCH", "/api/orgs/team", `{"settings":{"timeout_minutes":15,"hide_file_names":true,"member_stats":"everyone"}}`)
	p.Files, p.Tree.Children = nil, nil
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/team/projects/app?start="+day+"&end="+day, "")), &p)
	if len(p.Files) != 0 || len(p.Tree.Children) != 0 {
		t.Fatalf("files should be hidden from ana: %+v %+v", p.Files, p.Tree)
	}
	p.Files = nil
	json.Unmarshal([]byte(b.must(200, "GET", "/api/orgs/team/projects/app?start="+day+"&end="+day, "")), &p)
	if len(p.Files) != 2 {
		t.Fatalf("ben should see his own files: %+v", p.Files)
	}

	// The time report has one row per day, member and project.
	report := a.must(200, "GET", "/api/orgs/team/report.csv?start="+day+"&end="+day, "")
	lines := strings.Split(strings.TrimSpace(report), "\n")
	if len(lines) != 3 || lines[0] != "date,member,project,hours,minutes" ||
		!strings.HasPrefix(lines[1], day+",ben,app,0.3") || !strings.HasPrefix(lines[2], day+",ben,other,") {
		t.Fatalf("report:\n%s", report)
	}
	if got := safeCell("=HYPERLINK(1)"); got != "'=HYPERLINK(1)" {
		t.Fatalf("formula cell not neutralized: %q", got)
	}
}
