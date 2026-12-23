package api

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// Every way a prompt can move between branches, each one hour apart and ten
// minutes long, and 50,000 tokens out on Opus 5.5: one dollar.
func TestBranchWork(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)
	day := time.Now().UTC().AddDate(0, 0, -1)
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	d := day.Format(time.DateOnly)
	send := func(path, body string) {
		t.Helper()
		if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/"+path, reg.APIKey, body); code != 201 {
			t.Fatalf("%s: %d %s", path, code, out)
		}
	}
	prompt := func(session string, hour int, project, from, stopProject, to, model string) {
		t.Helper()
		at := float64(day.Add(time.Duration(hour) * time.Hour).Unix())
		send("agent-events", fmt.Sprintf(`[{"agent":"claude-code","session":%[1]q,"event":"prompt","time":%[2]v,"project":%[3]q,"branch":%[4]q},
			{"agent":"claude-code","session":%[1]q,"event":"stop","time":%[5]v,"project":%[6]q,"branch":%[7]q,"usage":{%[8]q:{"output":50000}}}]`,
			session, at, project, from, at+600, stopProject, to, model))
	}
	type work struct {
		Name     string
		You      float64 `json:"you_seconds"`
		Agent    float64 `json:"agent_seconds"`
		Turns    int
		Cost     float64
		Unpriced int64 `json:"unpriced_tokens"`
	}
	get := func() map[string]work {
		t.Helper()
		var p struct {
			Work []work `json:"branch_work"`
		}
		json.Unmarshal([]byte(a.must(200, "GET", "/api/orgs/ana/projects/app?timezone=UTC&start="+d+"&end="+d, "")), &p)
		out := map[string]work{}
		for _, w := range p.Work {
			out[w.Name] = w
		}
		return out
	}

	at := float64(day.Add(3 * time.Hour).Unix())
	send("heartbeats.bulk", fmt.Sprintf(`[{"entity":"/a.go","type":"file","time":%v,"project":"app","branch":"feat/new"},{"entity":"/a.go","type":"file","time":%v,"project":"app","branch":"feat/new"}]`, at, at+300))
	if w := get(); len(w) != 0 {
		t.Fatalf("no agent worked here, but got %+v", w)
	}

	const opus = "claude-opus-5-5"
	prompt("a", 1, "app", "main", "app", "feat/new", opus)      // made the branch
	prompt("b", 2, "app", "feat/old", "app", "feat/new", opus)  // left an old one for it
	prompt("c", 2, "app", "feat/new", "app", "feat/new", opus)  // beside b: the time counts once
	prompt("e", 4, "app", "feat/new", "app", "main", opus)      // merged it
	prompt("f", 5, "app", "main", "app", "main", opus)          // stayed on main
	prompt("g", 6, "app", "fix/b", "other", "feat/zzz", "nope") // ended in another project, unknown model
	prompt("h", 7, "other", "main", "other", "main", opus)      // not this project
	prompt("i", 8, "app", "", "app", "", opus)                  // no branch known

	got := get()
	for name, want := range map[string]work{
		"feat/new": {You: 300, Agent: 1800, Turns: 4, Cost: 4},
		"main":     {Agent: 600, Turns: 1, Cost: 1},
		"fix/b":    {Agent: 600, Turns: 1, Unpriced: 50000},
		"Other":    {Agent: 600, Turns: 1, Cost: 1},
	} {
		g := got[name]
		if g.You != want.You || g.Agent != want.Agent || g.Turns != want.Turns || math.Abs(g.Cost-want.Cost) > 1e-9 || g.Unpriced != want.Unpriced {
			t.Errorf("%s: got %+v, want %+v", name, g, want)
		}
	}
	if len(got) != 4 {
		t.Errorf("branches: %+v", got)
	}
}

func TestWhoSeesBranches(t *testing.T) {
	srv := accountServer(t)
	at := float64(time.Now().UTC().Add(-26 * time.Hour).Unix())
	people := map[string]*client{}
	for _, name := range []string{"ana", "ben", "eve"} {
		c := newClient(t, srv)
		var reg struct {
			APIKey string `json:"api_key"`
		}
		json.Unmarshal([]byte(c.must(201, "POST", "/api/auth/register", `{"username":"`+name+`","password":"`+name+`-password"}`)), &reg)
		people[name] = c
		if name != "ben" {
			continue
		}
		for path, body := range map[string]string{
			"heartbeats.bulk": fmt.Sprintf(`[{"entity":"/a.go","type":"file","time":%v,"project":"app","branch":"coded"},{"entity":"/a.go","type":"file","time":%v,"project":"app","branch":"coded"}]`, at, at+300),
			"agent-events": fmt.Sprintf(`[{"agent":"claude-code","session":"s","event":"prompt","time":%v,"project":"app","branch":"agent-only"},{"agent":"claude-code","session":"s","event":"stop","time":%v,"usage":{"claude-opus-5-5":{"output":50000}}},
				{"agent":"claude-code","session":"s2","event":"prompt","time":%v,"project":"app","branch":"coded"},{"agent":"claude-code","session":"s2","event":"stop","time":%v,"usage":{"claude-opus-5-5":{"output":50000}}}]`, at, at+600, at+700, at+900),
		} {
			if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/"+path, reg.APIKey, body); code != 201 {
				t.Fatalf("%s: %d %s", path, code, out)
			}
		}
	}
	ana, ben, eve := people["ana"], people["ben"], people["eve"]
	ana.must(201, "POST", "/api/orgs", `{"slug":"team","name":"Team"}`)
	ana.must(201, "POST", "/api/orgs/team/members", `{"username":"ben","role":"member"}`)
	ben.must(200, "POST", "/api/account/requests/team/accept", `{}`)

	q := "/projects/app?timezone=UTC&start=" + time.Now().UTC().AddDate(0, 0, -3).Format(time.DateOnly) + "&end=" + time.Now().UTC().Format(time.DateOnly)
	mine := ben.must(200, "GET", "/api/orgs/ben"+q, "")
	if !strings.Contains(mine, `"agent-only"`) || !strings.Contains(mine, `"coded"`) {
		t.Errorf("ben should see both of his branches: %s", mine)
	}
	team := ana.must(200, "GET", "/api/orgs/team"+q, "")
	if strings.Contains(team, "agent-only") {
		t.Errorf("a teammate sees a branch only ben's agent worked on: %s", team)
	}
	if !strings.Contains(team, `{"name":"Other","you_seconds":0,"agent_seconds":600,"turns":1,"cost":1,`) {
		t.Errorf("its cost should count without the name: %s", team)
	}
	for who, c := range map[string]*client{"eve": eve, "a visitor": newClient(t, srv)} {
		for _, org := range []string{"ben", "team"} {
			if code, out := c.call("GET", "/api/orgs/"+org+q, ""); code < 400 || strings.Contains(out, "coded") {
				t.Errorf("%s got into %s: %d %s", who, org, code, out)
			}
		}
	}
	// Not even the server's admin, unless they share a team.
	if code, _ := ana.call("GET", "/api/orgs/ben"+q, ""); code < 400 {
		t.Errorf("ana, the server's admin, opened ben's own account: %d", code)
	}
}
