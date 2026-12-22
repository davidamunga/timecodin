package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWakaTimeReadAPI(t *testing.T) {
	srv := accountServer(t)
	register := func(name string) (*client, string) {
		c := newClient(t, srv)
		var reg struct {
			APIKey string `json:"api_key"`
		}
		json.Unmarshal([]byte(c.must(201, "POST", "/api/auth/register", fmt.Sprintf(`{"username":%q,"password":"long-password"}`, name))), &reg)
		return c, reg.APIKey
	}
	ingest := func(key string, mins int, project, lang string) {
		start := time.Now().Add(-3 * time.Hour)
		var hb []string
		for i := 0; i <= mins; i += 2 {
			hb = append(hb, fmt.Sprintf(`{"entity":"/x/%s/a","type":"file","time":%d,"project":%q,"language":%q,"editor":"vscode"}`, project, start.Add(time.Duration(i)*time.Minute).Unix(), project, lang))
		}
		if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, "["+strings.Join(hb, ",")+"]"); code != 201 {
			t.Fatalf("ingest: %d %s", code, out)
		}
	}
	ana, anaKey := register("ana")
	ben, benKey := register("ben")
	_, carlKey := register("carl")
	ingest(anaKey, 60, "app-main", "Go")
	ingest(benKey, 30, "web", "TypeScript")
	ingest(carlKey, 90, "secret", "Rust") // never public

	ana.must(201, "POST", "/api/account/rules", `{"kind":"rename","match":"app-*","target":"app"}`)

	var stats struct {
		Data struct {
			Range        string
			TotalSeconds float64 `json:"total_seconds"`
			Projects     []struct {
				Name, Text string
			}
			Editors []struct{ Name string }
		}
	}
	if code, out := do(t, "GET", srv.URL+"/api/v1/users/current/stats/last_7_days", anaKey, ""); code != 200 {
		t.Fatalf("stats: %d %s", code, out)
	} else {
		json.Unmarshal([]byte(out), &stats)
	}
	if stats.Data.Range != "last_7_days" || stats.Data.TotalSeconds < 3600 || len(stats.Data.Projects) != 1 || stats.Data.Projects[0].Name != "app" || stats.Data.Editors[0].Name != "vscode" {
		t.Fatalf("stats: %+v", stats.Data)
	}
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/stats/forever", anaKey, ""); code != 400 {
		t.Fatalf("bad range accepted: %d", code)
	}
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/stats/all_time", anaKey, ""); code != 200 {
		t.Fatalf("all_time stats: %d", code)
	}

	var all struct {
		Data struct {
			TotalSeconds float64 `json:"total_seconds"`
			Digital      string
		}
	}
	_, out := do(t, "GET", srv.URL+"/api/compat/wakatime/v1/users/current/all_time_since_today", anaKey, "")
	json.Unmarshal([]byte(out), &all)
	if all.Data.TotalSeconds < 3600 || all.Data.Digital != "1:00" {
		t.Fatalf("all time: %s", out)
	}

	var projects struct {
		Data []struct{ Name string }
	}
	_, out = do(t, "GET", srv.URL+"/api/v1/users/current/projects", anaKey, "")
	json.Unmarshal([]byte(out), &projects)
	if len(projects.Data) != 1 || projects.Data[0].Name != "app" {
		t.Fatalf("projects: %s", out)
	}

	// Only people who chose to be on the leaderboard are ranked: carl shares
	// nothing, and a public page alone is not enough.
	ana.must(200, "PUT", "/api/account/profile", `{"public":true}`)
	if _, out := do(t, "GET", srv.URL+"/api/v1/leaders", benKey, ""); strings.Contains(out, "ana") {
		t.Fatalf("a public page alone is ranked: %s", out)
	}
	ana.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true}`)
	ben.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true}`)
	var leaders struct {
		Data []struct {
			Rank int
			User struct{ Username string }
		}
		CurrentUser *struct{ Rank int } `json:"current_user"`
	}
	_, out = do(t, "GET", srv.URL+"/api/v1/leaders", benKey, "")
	json.Unmarshal([]byte(out), &leaders)
	if len(leaders.Data) != 2 || leaders.Data[0].User.Username != "ana" || leaders.CurrentUser == nil || leaders.CurrentUser.Rank != 2 || strings.Contains(out, "carl") {
		t.Fatalf("leaders: %s", out)
	}
	_, out = do(t, "GET", srv.URL+"/api/v1/leaders?language=TypeScript", benKey, "")
	json.Unmarshal([]byte(out), &leaders)
	if len(leaders.Data) != 1 || leaders.Data[0].User.Username != "ben" {
		t.Fatalf("leaders by language: %s", out)
	}
}
