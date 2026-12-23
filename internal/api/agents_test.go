package api

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

func TestAgentTurns(t *testing.T) {
	ev := func(session, kind string, at float64, tools int64) store.AgentEvent {
		return store.AgentEvent{Agent: "claude-code", Session: session, Kind: kind, Time: at, Tools: tools}
	}
	now := 100000.0
	turns := agentTurns([]store.AgentEvent{
		ev("a", "prompt", 1000, 0),
		ev("a", "stop", 1600, 4),
		ev("a", "end", 1700, 1),    // after the stop: its tools still count
		ev("b", "prompt", 2000, 0), // never stopped, long ago: ends at its last event
		ev("b", "tool", 2300, 2),
		ev("c", "prompt", 5000, 0), // a new prompt before any stop
		ev("c", "prompt", 5100, 0),
		ev("c", "stop", 5400, 0),
		ev("d", "prompt", now-60, 0), // still running
	}, now)
	want := []struct {
		start, end float64
		prompted   bool
		tools      int64
		open       bool
	}{{1000, 1600, true, 4, false}, {1700, 1700, false, 1, false}, {2000, 2300, true, 2, false}, {5000, 5000, true, 0, false}, {5100, 5400, true, 0, false}, {now - 60, now, true, 0, true}}
	if len(turns) != len(want) {
		t.Fatalf("got %d turns: %+v", len(turns), turns)
	}
	for i, w := range want {
		g := turns[i]
		if g.Start != w.start || g.End != w.end || g.Prompted != w.prompted || g.Tools != w.tools || g.Open != w.open {
			t.Errorf("turn %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestPriceFor(t *testing.T) {
	for model, input := range map[string]float64{
		"claude-opus-5-5": 4, "claude-opus-5": 5, "claude-opus-5-20260101": 5, "us.anthropic.claude-sonnet-5-5": 2, "claude-haiku-4-5-20251001": 1,
		"claude-opus-5-6": 4, "claude-sonnet-5-6[1m]": 2, "claude-sonnet-4-20250514": 3, "claude-opus-4-1@20250805": 15,
	} {
		p, ok := priceFor(model)
		if !ok || p.input != input {
			t.Errorf("%s: %+v %v", model, p, ok)
		}
	}
	// A version that isn't listed has no price, not that of an earlier one.
	for _, model := range []string{"gpt-something", "claude-opus-5-9", "claude-opus-5-10-20270101", "claude-sonnet-50"} {
		if p, ok := priceFor(model); ok {
			t.Errorf("%s has a price: %+v", model, p)
		}
	}
	for model, input := range map[string]float64{"gpt-5.4": 2.5, "gpt-5.4-mini": 0.75, "gpt-5.4-2026-03-05": 2.5, "openai/gpt-6.2-sol": 2, "gpt-5.3-codex": 1.75,
		"gpt-5.4-pro": 0, "gpt-6": 0, "gpt-6.4-sol": 0, "gpt-5.44": 0} {
		if p, ok := priceFor(model); ok != (input > 0) || p.input != input {
			t.Errorf("%s: %+v %v", model, p, ok)
		}
	}
	c, _ := usageCost("claude-sonnet-5-5", store.AgentUsage{Input: 1e6, Output: 1e6, CacheWrite: 1e6, CacheRead: 1e6})
	if math.Abs(c-(2+10+2.5+0.1)) > 1e-9 {
		t.Errorf("cost %v", c)
	}
}

func TestAgentEventsReport(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)
	a.must(201, "POST", "/api/account/rules", `{"kind":"rename","match":"app-*","target":"app"}`)

	day := time.Now().UTC().AddDate(0, 0, -1)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	base := float64(day.Add(10 * time.Hour).Unix())
	batch := fmt.Sprintf(`[
	 {"agent":"claude-code","session":"s1","event":"prompt","time":%[1]v,"project":"app-web","branch":"feat/x"},
	 {"agent":"claude-code","session":"s1","event":"stop","time":%[2]v,"tools":10,"usage":{"claude-opus-5-5":{"input":1000000,"output":100000}}},
	 {"agent":"claude-code","session":"s1","event":"prompt","time":%[3]v,"project":"app-web"},
	 {"agent":"claude-code","session":"s1","event":"stop","time":%[4]v,"tools":15,"usage":{"claude-opus-5-5":{"input":2000000,"output":200000}}},
	 {"agent":"cursor","session":"c1","event":"prompt","time":%[5]v,"project":"app-web"},
	 {"agent":"cursor","session":"c1","event":"stop","time":%[6]v,"usage":{"other-model":{"output":1000}}}
	]`, base, base+600, base+3600, base+3900, base+100, base+400)
	url := srv.URL + "/api/v1/users/current/agent-events"
	if code, out := do(t, "POST", url, reg.APIKey, batch); code != 201 || !strings.Contains(out, `"stored":6`) {
		t.Fatalf("post: %d %s", code, out)
	}
	if code, out := do(t, "POST", url, reg.APIKey, batch); code != 201 || !strings.Contains(out, `"duplicates":6`) {
		t.Fatalf("repost: %d %s", code, out)
	}
	if code, _ := do(t, "POST", url, reg.APIKey, `{"agent":"Bad Name!","session":"x","event":"prompt"}`); code != 400 {
		t.Fatalf("a bad agent name was taken: %d", code)
	}
	hb := `[{"entity":"/a.go","type":"file","time":%v,"project":"app-web"},{"entity":"/a.go","type":"file","time":%v,"project":"app-web"}]`
	if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, fmt.Sprintf(hb, base+60, base+360)); code >= 300 {
		t.Fatalf("heartbeats: %d %s", code, out)
	}

	d := day.Format("2006-01-02")
	var rep struct {
		Totals struct {
			Agent     float64 `json:"agent_seconds"`
			Session   float64 `json:"session_seconds"`
			Alongside float64 `json:"alongside_seconds"`
			Turns     int
			Tools     int64
			Cost      float64
			Unpriced  int64 `json:"unpriced_tokens"`
		}
		Projects []struct {
			Name  string
			Agent float64 `json:"agent_seconds"`
			You   float64 `json:"you_seconds"`
		}
		Agents []struct{ Name string }
		Days   []struct {
			Agent float64 `json:"agent_seconds"`
			Turns int
		}
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/agents?timezone=UTC&start="+d+"&end="+d, "")), &rep)
	tot := rep.Totals
	if tot.Agent != 900 || tot.Session != 1200 || tot.Alongside != 300 || tot.Turns != 3 || tot.Tools != 15 || tot.Unpriced != 1000 {
		t.Fatalf("totals %+v", tot)
	}
	// Two turns of 1M input and 100k output on Opus 5.5: 2 x (4 + 2) dollars.
	if math.Abs(tot.Cost-12) > 1e-9 {
		t.Fatalf("cost %v", tot.Cost)
	}
	if len(rep.Projects) != 1 || rep.Projects[0].Name != "app" || rep.Projects[0].You != 300 {
		t.Fatalf("projects %+v", rep.Projects)
	}
	// The overview reads the same cost without the time.
	var spend struct {
		Total    float64
		Unpriced int64 `json:"unpriced_tokens"`
		Days     []struct {
			Date string
			Cost float64
		}
		Projects map[string]float64
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/ana/spend?timezone=UTC&start="+d+"&end="+d, "")), &spend)
	if math.Abs(spend.Total-12) > 1e-9 || spend.Unpriced != 1000 || len(spend.Days) != 1 || spend.Days[0].Date != d ||
		math.Abs(spend.Days[0].Cost-12) > 1e-9 || len(spend.Projects) != 1 || math.Abs(spend.Projects["app"]-12) > 1e-9 {
		t.Fatalf("spend %+v", spend)
	}
	if len(rep.Agents) != 2 || rep.Agents[0].Name != "claude-code" || len(rep.Days) != 1 || rep.Days[0].Turns != 3 {
		t.Fatalf("agents %+v days %+v", rep.Agents, rep.Days)
	}
}

func TestOrgAgents(t *testing.T) {
	srv := accountServer(t)
	day := time.Now().UTC().AddDate(0, 0, -1)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	base := float64(day.Add(10 * time.Hour).Unix())
	people := map[string]*client{}
	for i, name := range []string{"ana", "bob", "cyd"} {
		c := newClient(t, srv)
		var reg struct {
			APIKey string `json:"api_key"`
		}
		json.Unmarshal([]byte(c.must(201, "POST", "/api/auth/register", `{"username":"`+name+`","password":"`+name+`-password"}`)), &reg)
		people[name] = c
		// Everyone's agent runs ten minutes at the same time: the team total adds them up.
		batch := fmt.Sprintf(`[{"agent":"claude-code","session":"s","event":"prompt","time":%v,"project":"p%d","branch":"secret-%s"},
			{"agent":"claude-code","session":"s","event":"stop","time":%v,"usage":{"claude-opus-5-5":{"output":50000}}}]`, base, i, name, base+600)
		if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/agent-events", reg.APIKey, batch); code != 201 {
			t.Fatalf("%s: %d %s", name, code, out)
		}
	}
	ana := people["ana"]
	ana.must(201, "POST", "/api/orgs", `{"slug":"crew","name":"Crew"}`)
	ana.must(201, "POST", "/api/orgs/crew/members", `{"username":"bob"}`)
	ana.must(201, "POST", "/api/orgs/crew/members", `{"username":"cyd"}`)
	people["bob"].must(200, "POST", "/api/account/requests/crew/accept", `{}`)
	people["cyd"].must(200, "POST", "/api/account/requests/crew/accept", `{}`)
	people["cyd"].must(200, "PUT", "/api/orgs/crew/me", `{"on_leaderboard":false}`)

	type report struct {
		Scope  string
		Totals struct {
			Agent float64 `json:"agent_seconds"`
			Turns int
			Cost  float64
		}
		Members []struct {
			Username string
			Agent    float64 `json:"agent_seconds"`
		}
		Recent []struct{ Branch string }
	}
	d := day.Format("2006-01-02")
	q := "/api/orgs/crew/agents?timezone=UTC&start=" + d + "&end=" + d
	var rep report
	json.Unmarshal([]byte(people["bob"].must(200, "GET", q, "")), &rep)
	if rep.Scope != "all" || rep.Totals.Agent != 1800 || rep.Totals.Turns != 3 || math.Abs(rep.Totals.Cost-3) > 1e-9 {
		t.Fatalf("totals %+v", rep)
	}
	if len(rep.Members) != 2 || rep.Members[0].Username != "ana" || rep.Members[1].Username != "bob" {
		t.Fatalf("cyd kept off the leaderboard but is listed: %+v", rep.Members)
	}
	if len(rep.Recent) != 1 || rep.Recent[0].Branch != "secret-bob" {
		t.Fatalf("recent prompts must be the caller's own: %+v", rep.Recent)
	}

	// When the org keeps member stats to admins, a member sees only themselves.
	ana.must(200, "PATCH", "/api/orgs/crew", `{"settings":{"timeout_minutes":15,"member_stats":"admins"}}`)
	json.Unmarshal([]byte(people["bob"].must(200, "GET", q, "")), &rep)
	if rep.Scope != "self" || rep.Totals.Agent != 600 || len(rep.Members) != 1 {
		t.Fatalf("admins-only: %+v", rep)
	}
	if code, _ := newClient(t, srv).call("GET", q, ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}
