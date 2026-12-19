package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRulesAndManualEntries(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)

	// 30 minutes on acme-main, 30 on devtime (same repo, other folder),
	// 30 in scratch, and 30 in node_modules of acme-main.
	start := time.Now().Add(-3 * time.Hour).Truncate(time.Minute)
	var hb []string
	add := func(off int, project, file string) {
		for i := 0; i <= 30; i += 2 {
			hb = append(hb, fmt.Sprintf(`{"entity":%q,"type":"file","time":%d,"project":%q,"language":"Go"}`, file, start.Add(time.Duration(off+i)*time.Minute).Unix(), project))
		}
	}
	add(0, "acme-main", "/src/acme-main/main.go")
	add(32, "devtime", "/src/devtime/main.go")
	add(64, "scratch", "/src/scratch/a.go")
	add(96, "acme-main", "/src/acme-main/node_modules/x/index.js")
	if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, "["+strings.Join(hb, ",")+"]"); code != 201 {
		t.Fatalf("ingest: %d %s", code, out)
	}

	projects := func() []string {
		var p struct{ Data []string }
		json.Unmarshal([]byte(a.must(200, "GET", "/api/projects", "")), &p)
		return p.Data
	}
	if got := strings.Join(projects(), ","); got != "acme-main,devtime,scratch" {
		t.Fatalf("projects before rules: %s", got)
	}

	a.must(201, "POST", "/api/account/rules", `{"kind":"rename","match":"acme-*","target":"acme"}`)
	a.must(201, "POST", "/api/account/rules", `{"kind":"rename","match":"devtime","target":"acme"}`)
	a.must(201, "POST", "/api/account/rules", `{"kind":"ignore_project","match":"scratch"}`)
	a.must(201, "POST", "/api/account/rules", `{"kind":"ignore_path","match":"node_modules/"}`)
	a.must(409, "POST", "/api/account/rules", `{"kind":"ignore_project","match":"SCRATCH"}`)
	a.must(400, "POST", "/api/account/rules", `{"kind":"rename","match":"*","target":"x"}`)
	if got := strings.Join(projects(), ","); got != "acme" {
		t.Fatalf("projects after rules: %s", got)
	}

	day := time.Now().Format(time.DateOnly)
	var sum struct {
		Total struct{ Seconds float64 } `json:"cumulative_total"`
		Data  []struct {
			Projects []struct {
				Name         string
				TotalSeconds float64 `json:"total_seconds"`
			}
		}
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/ana/summaries?start="+day+"&end="+day, "")), &sum)
	// About an hour of TimeCodin: two 30-minute runs plus the gaps between them.
	if sum.Total.Seconds < 3600 || sum.Total.Seconds > 3900 {
		t.Fatalf("total with rules: %v", sum.Total.Seconds)
	}
	if ps := sum.Data[len(sum.Data)-1].Projects; len(ps) != 1 || ps[0].Name != "acme" {
		t.Fatalf("projects in summary: %+v", ps)
	}

	// Rules can be listed with their effect, and removed.
	var rl struct {
		Rules    []struct{ ID int64 }
		Projects []struct {
			Name, Shown string
			Hidden      bool
		}
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/account/rules", "")), &rl)
	if len(rl.Rules) != 4 || len(rl.Projects) != 3 || !rl.Projects[2].Hidden || rl.Projects[1].Shown != "acme" {
		t.Fatalf("rules view: %+v", rl)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/account/rules/%d", rl.Rules[2].ID), "")
	if got := strings.Join(projects(), ","); got != "acme,scratch" {
		t.Fatalf("after removing the hide rule: %s", got)
	}

	// A manual hour laid over tracked time replaces it, never adds to it.
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/ana/summaries?start="+day+"&end="+day, "")), &sum)
	before := sum.Total.Seconds
	over := start.Add(10 * time.Minute).Unix()
	a.must(201, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":60,"project":"pairing","note":"with ben"}`, over))
	a.must(409, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":10,"project":"x"}`, over+600))
	a.must(400, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":10,"project":"x"}`, time.Now().Add(time.Hour).Unix()))
	a.must(400, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":0,"project":"x"}`, over-7200))
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/ana/summaries?start="+day+"&end="+day, "")), &sum)
	var pairing, total float64
	for _, p := range sum.Data[len(sum.Data)-1].Projects {
		total += p.TotalSeconds
		if p.Name == "pairing" {
			pairing = p.TotalSeconds
		}
	}
	if pairing != 3600 || total != before {
		t.Fatalf("pairing %v, total %v, before %v (tracked time under it should be cut)", pairing, total, before)
	}

	var es struct {
		Data []struct {
			ID   int64
			Note string
		}
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/account/entries", "")), &es)
	if len(es.Data) != 1 || es.Data[0].Note != "with ben" {
		t.Fatalf("entries: %+v", es)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/account/entries/%d", es.Data[0].ID), "")
	a.must(404, "DELETE", fmt.Sprintf("/api/account/entries/%d", es.Data[0].ID), "")

	// The raw export is untouched by rules.
	if out := a.must(200, "GET", "/api/account/export", ""); !strings.Contains(out, "acme-main") || !strings.Contains(out, "node_modules") {
		t.Fatal("export should keep the original data")
	}
}
