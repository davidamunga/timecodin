package api

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

const (
	maxAgentBatch = 1000
	// A turn with no stop is treated as still running for this long; after
	// that it counts only up to its last event.
	agentLiveWindow = 2 * 3600.0
	maxAgentTurn    = 12 * 3600.0
)

var agentName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)

func (s *Server) agentRoutes(mux *http.ServeMux) {
	for _, p := range []string{"/api", "/api/v1", "/api/compat/wakatime/v1"} {
		mux.HandleFunc("POST "+p+"/users/{user}/agent-events", s.auth(s.limitIngest(s.postAgentEvents)))
	}
	mux.HandleFunc("GET /api/agents", s.signedIn(s.getAgents))
	mux.HandleFunc("GET /api/orgs/{org}/agents", s.withOrg(store.RoleMember, s.getOrgAgents))
	mux.HandleFunc("GET /api/orgs/{org}/spend", s.withOrg(store.RoleMember, s.getOrgSpend))
}

// agentEventIn is what an agent hook sends. Tools, Usage and Cost are the
// session's running totals; leave them out when not known.
type agentEventIn struct {
	Agent   string                      `json:"agent"`
	Session string                      `json:"session"`
	Event   string                      `json:"event"`
	Time    float64                     `json:"time"`
	Project string                      `json:"project"`
	Branch  string                      `json:"branch"`
	Tools   *int64                      `json:"tools"`
	Usage   map[string]store.AgentUsage `json:"usage"`
	Cost    *float64                    `json:"cost"`
}

func (e *agentEventIn) check(now float64) bool {
	e.Agent = strings.ToLower(strings.TrimSpace(e.Agent))
	e.Session, e.Project, e.Branch = strings.TrimSpace(e.Session), strings.TrimSpace(e.Project), strings.TrimSpace(e.Branch)
	if e.Time == 0 {
		e.Time = now
	}
	switch {
	case !agentName.MatchString(e.Agent), e.Session == "", len(e.Session) > 200,
		len(e.Project) > 200, len(e.Branch) > 200,
		e.Time < 946684800, e.Time > now+300:
		return false
	}
	switch e.Event {
	case "prompt", "stop", "end", "tool":
	default:
		return false
	}
	if e.Tools != nil && *e.Tools < 0 || e.Cost != nil && (*e.Cost < 0 || *e.Cost > 1e6 || math.IsNaN(*e.Cost)) || len(e.Usage) > 20 {
		return false
	}
	for m, u := range e.Usage {
		if m == "" || len(m) > 100 || u.Input < 0 || u.Output < 0 || u.CacheWrite < 0 || u.CacheRead < 0 {
			return false
		}
	}
	return true
}

// postAgentEvents takes one event or an array of them.
func (s *Server) postAgentEvents(w http.ResponseWriter, r *http.Request, u store.User) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "body too large")
		return
	}
	body = trimSpace(body)
	var in []agentEventIn
	if len(body) > 0 && body[0] == '[' {
		err = json.Unmarshal(body, &in)
	} else {
		var one agentEventIn
		err = json.Unmarshal(body, &one)
		in = []agentEventIn{one}
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(in) > maxAgentBatch {
		writeErr(w, http.StatusBadRequest, "too many events (max 1000)")
		return
	}
	now := float64(time.Now().Unix())
	var res struct {
		Stored     int `json:"stored"`
		Duplicates int `json:"duplicates"`
		Invalid    int `json:"invalid"`
	}
	// Oldest first, so each event is compared with the one before it.
	sort.SliceStable(in, func(i, j int) bool { return in[i].Time < in[j].Time })
	for _, e := range in {
		if !e.check(now) {
			res.Invalid++
			continue
		}
		ev := store.AgentEvent{Agent: e.Agent, Session: e.Session, Kind: e.Event, Time: e.Time, Project: e.Project, Branch: e.Branch, Usage: e.Usage}
		added, err := s.store.RecordAgentEvent(r.Context(), u.ID, ev, e.Tools, e.Cost)
		if err != nil {
			s.fail(w, err, "agent event")
			return
		}
		if added {
			s.addStored(u.ID, 1)
			res.Stored++
		} else {
			res.Duplicates++
		}
	}
	status := http.StatusCreated
	if res.Stored == 0 && res.Invalid > 0 {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, res)
}

// agentTurn is one stretch of an agent working: from a prompt until it
// stopped. Tokens that arrive outside any turn (a late session end, say)
// form a turn with no length and Prompted false.
type agentTurn struct {
	Agent, Session, Project, Branch string
	Start, End                      float64
	Prompted, Open                  bool
	Tools                           int64
	Usage                           map[string]store.AgentUsage
	Cost                            float64 // reported by the agent; 0 when not
}

func (t *agentTurn) add(e store.AgentEvent) {
	// "Start on X" is often asked on main, or on the branch before it. The work
	// belongs to the branch it ended on, but not to main after a merge.
	if e.Branch != "" && e.Project == t.Project && (t.Branch == "" || !mainBranch(e.Branch)) {
		t.Branch = e.Branch
	}
	t.Tools += e.Tools
	t.Cost += e.Cost
	for m, u := range e.Usage {
		if t.Usage == nil {
			t.Usage = map[string]store.AgentUsage{}
		}
		p := t.Usage[m]
		t.Usage[m] = store.AgentUsage{Input: p.Input + u.Input, Output: p.Output + u.Output, CacheWrite: p.CacheWrite + u.CacheWrite, CacheRead: p.CacheRead + u.CacheRead}
	}
}

func mainBranch(name string) bool {
	switch name {
	case "main", "master", "trunk", "develop":
		return true
	}
	return false
}

// cost is the reported cost, or else an estimate; unpriced counts tokens
// from models with no known price.
func (t agentTurn) cost() (cost float64, unpriced int64) {
	if t.Cost > 0 {
		return t.Cost, 0
	}
	for m, u := range t.Usage {
		c, ok := usageCost(m, u)
		if !ok {
			unpriced += u.Total()
		}
		cost += c
	}
	return cost, unpriced
}

func (t agentTurn) tokens() (n int64) {
	for _, u := range t.Usage {
		n += u.Total()
	}
	return n
}

// model is the model that wrote the most in the turn.
func (t agentTurn) model() string {
	best, most := "", int64(-1)
	for m, u := range t.Usage {
		if u.Output > most || u.Output == most && m < best {
			best, most = m, u.Output
		}
	}
	return best
}

// agentTurns rebuilds turns from events ordered by session and time.
func agentTurns(events []store.AgentEvent, now float64) []agentTurn {
	var out []agentTurn
	var cur *agentTurn
	var last float64
	closeAt := func(end float64) {
		if cur == nil {
			return
		}
		cur.End = min(max(end, cur.Start), cur.Start+maxAgentTurn)
		out = append(out, *cur)
		cur = nil
	}
	finish := func() {
		if cur == nil {
			return
		}
		if now-cur.Start < agentLiveWindow {
			cur.Open = true
			closeAt(now)
			return
		}
		closeAt(last)
	}
	orphan := func(e store.AgentEvent) {
		if e.Tools == 0 && e.Cost == 0 && len(e.Usage) == 0 {
			return
		}
		t := agentTurn{Agent: e.Agent, Session: e.Session, Project: e.Project, Branch: e.Branch, Start: e.Time, End: e.Time}
		t.add(e)
		out = append(out, t)
	}
	for i, e := range events {
		if i > 0 && (e.Agent != events[i-1].Agent || e.Session != events[i-1].Session) {
			finish()
		}
		switch e.Kind {
		case "prompt":
			closeAt(last)
			cur = &agentTurn{Agent: e.Agent, Session: e.Session, Project: e.Project, Branch: e.Branch, Start: e.Time, Prompted: true}
			cur.add(e)
		case "stop", "end":
			if cur != nil {
				cur.add(e)
				closeAt(e.Time)
			} else {
				orphan(e)
			}
		default:
			if cur != nil {
				cur.add(e)
			} else {
				orphan(e)
			}
		}
		last = e.Time
	}
	finish()
	return out
}

// iv is a time interval [a, b).
type iv struct{ a, b float64 }

func mergeIv(xs []iv) []iv {
	sort.Slice(xs, func(i, j int) bool { return xs[i].a < xs[j].a })
	var out []iv
	for _, x := range xs {
		if x.b <= x.a {
			continue
		}
		if n := len(out); n > 0 && x.a <= out[n-1].b {
			out[n-1].b = max(out[n-1].b, x.b)
			continue
		}
		out = append(out, x)
	}
	return out
}

// clipLen is how much of merged intervals xs falls in [a, b).
func clipLen(xs []iv, a, b float64) (n float64) {
	for _, x := range xs {
		if x.b <= a {
			continue
		}
		if x.a >= b {
			break
		}
		n += min(x.b, b) - max(x.a, a)
	}
	return n
}

func intersectIv(x, y []iv) []iv {
	var out []iv
	for i, j := 0, 0; i < len(x) && j < len(y); {
		a, b := max(x[i].a, y[j].a), min(x[i].b, y[j].b)
		if a < b {
			out = append(out, iv{a, b})
		}
		if x[i].b < y[j].b {
			i++
		} else {
			j++
		}
	}
	return out
}

type agentDay struct {
	Date      string  `json:"date"`
	Agent     float64 `json:"agent_seconds"`
	Alongside float64 `json:"alongside_seconds"`
	You       float64 `json:"you_seconds"`
	Turns     int     `json:"turns"`
	Tokens    int64   `json:"tokens"`
	Cost      float64 `json:"cost"`
}

type agentGroup struct {
	Name   string  `json:"name"`
	Agent  float64 `json:"agent_seconds"`
	You    float64 `json:"you_seconds,omitempty"`
	Turns  int     `json:"turns"`
	Tools  int64   `json:"tools"`
	Tokens int64   `json:"tokens"`
	Cost   float64 `json:"cost"`
}

type agentModel struct {
	Name string `json:"name"`
	store.AgentUsage
	Cost   float64 `json:"cost"`
	Priced bool    `json:"priced"`
}

type agentTurnOut struct {
	Agent   string  `json:"agent"`
	Project string  `json:"project"`
	Branch  string  `json:"branch,omitempty"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Tools   int64   `json:"tools"`
	Tokens  int64   `json:"tokens"`
	Cost    float64 `json:"cost"`
	Model   string  `json:"model,omitempty"`
	Open    bool    `json:"open,omitempty"`
}

type agentTotals struct {
	Agent     float64 `json:"agent_seconds"`
	Session   float64 `json:"session_seconds"`
	Alongside float64 `json:"alongside_seconds"`
	You       float64 `json:"you_seconds"`
	Turns     int     `json:"turns"`
	Tools     int64   `json:"tools"`
	Tokens    int64   `json:"tokens"`
	Cost      float64 `json:"cost"`
	Unpriced  int64   `json:"unpriced_tokens"`
	Longest   float64 `json:"longest_turn"`
}

// agentMember is one person's line in the team view.
type agentMember struct {
	Username  string  `json:"username"`
	Agent     float64 `json:"agent_seconds"`
	Alongside float64 `json:"alongside_seconds"`
	You       float64 `json:"you_seconds"`
	Turns     int     `json:"turns"`
	Tokens    int64   `json:"tokens"`
	Cost      float64 `json:"cost"`
	Hidden    bool    `json:"hidden,omitempty"`
}

// agentReport adds up one or more people. Time is merged per person, then
// summed: two people's agents running at once count twice.
type agentReport struct {
	rg               dateRange
	from, to         float64
	dayStarts        []float64
	Totals           agentTotals `json:"totals"`
	Days             []agentDay  `json:"days"`
	Hours            []float64   `json:"hours"`
	projects, agents map[string]*agentGroup
	models           map[string]*agentModel
	Live, Recent     []agentTurnOut
	Members          []agentMember
}

func newAgentReport(rg dateRange) *agentReport {
	a := &agentReport{rg: rg, from: float64(rg.start.Unix()), to: float64(rg.end.AddDate(0, 0, 1).Unix()),
		Hours: make([]float64, 24), projects: map[string]*agentGroup{}, agents: map[string]*agentGroup{}, models: map[string]*agentModel{}}
	for d := rg.start; !d.After(rg.end); d = d.AddDate(0, 0, 1) {
		a.Days = append(a.Days, agentDay{Date: d.Format("2006-01-02")})
		a.dayStarts = append(a.dayStarts, float64(d.Unix()))
	}
	return a
}

// userAgentData loads a person's agent turns and their own tracked time.
func (s *Server) userAgentData(ctx context.Context, userID int64, rg dateRange, timeout float64) ([]agentTurn, []heartbeat.Span, error) {
	turns, err := s.userTurns(ctx, userID, rg)
	if err != nil {
		return nil, nil, err
	}
	spans, _, err := s.userActivity(ctx, userID, rg, timeout, false)
	return turns, spans, err
}

// userTurns loads a person's agent turns, with their rules applied.
func (s *Server) userTurns(ctx context.Context, userID int64, rg dateRange) ([]agentTurn, error) {
	from, to := float64(rg.start.Unix()), float64(rg.end.AddDate(0, 0, 1).Unix())
	events, err := s.store.AgentEvents(ctx, userID, from-maxAgentTurn, to)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	rules, err := s.userRules(ctx, userID)
	if err != nil {
		return nil, err
	}
	var turns []agentTurn
	for _, t := range agentTurns(events, float64(time.Now().Unix())) {
		if t.End <= from || t.Start >= to || !t.Prompted && t.Start < from {
			continue
		}
		if t.Project != "" {
			p, ok := rules.Project(t.Project)
			if !ok {
				continue
			}
			t.Project = p
		}
		turns = append(turns, t)
	}
	return turns, nil
}

func (a *agentReport) dayOf(t float64) int {
	i := sort.Search(len(a.dayStarts), func(i int) bool { return a.dayStarts[i] > t }) - 1
	return max(0, min(i, len(a.Days)-1))
}

// add folds one person in and returns their line.
func (a *agentReport) add(username string, turns []agentTurn, spans []heartbeat.Span) agentMember {
	from, to := a.from, a.to
	me := agentMember{Username: username}
	var youIv []iv
	youBy := map[string][]iv{}
	for _, sp := range spans {
		x := iv{sp.Start, sp.Start + sp.Duration}
		youIv = append(youIv, x)
		youBy[sp.Project] = append(youBy[sp.Project], x)
	}
	youIv = mergeIv(youIv)

	var agentIv []iv
	projIv, agentByIv := map[string][]iv{}, map[string][]iv{}
	group := func(m map[string]*agentGroup, name string) *agentGroup {
		g := m[name]
		if g == nil {
			g = &agentGroup{Name: name}
			m[name] = g
		}
		return g
	}
	for _, t := range turns {
		x := iv{max(t.Start, from), min(t.End, to)}
		agentIv = append(agentIv, x)
		a.Totals.Session += max(0, x.b-x.a)
		cost, up := t.cost()
		tokens := t.tokens()
		a.Totals.Cost += cost
		a.Totals.Unpriced += up
		a.Totals.Tools += t.Tools
		a.Totals.Tokens += tokens
		me.Cost += cost
		me.Tokens += tokens
		name := t.Project
		if name == "" {
			name = "(no project)"
		}
		projIv[name] = append(projIv[name], x)
		agentByIv[t.Agent] = append(agentByIv[t.Agent], x)
		for _, g := range []*agentGroup{group(a.projects, name), group(a.agents, t.Agent)} {
			g.Tools += t.Tools
			g.Tokens += tokens
			g.Cost += cost
			if t.Prompted {
				g.Turns++
			}
		}
		for m, u := range t.Usage {
			am := a.models[m]
			if am == nil {
				_, priced := priceFor(m)
				am = &agentModel{Name: m, Priced: priced}
				a.models[m] = am
			}
			am.Input += u.Input
			am.Output += u.Output
			am.CacheWrite += u.CacheWrite
			am.CacheRead += u.CacheRead
			c, _ := usageCost(m, u)
			am.Cost += c
		}
		d := &a.Days[a.dayOf(max(t.Start, from))]
		d.Tokens += tokens
		d.Cost += cost
		if t.Prompted {
			a.Totals.Turns++
			me.Turns++
			d.Turns++
			a.Totals.Longest = max(a.Totals.Longest, t.End-t.Start)
			out := agentTurnOut{Agent: t.Agent, Project: t.Project, Branch: t.Branch, Start: t.Start, Seconds: t.End - t.Start,
				Tools: t.Tools, Tokens: tokens, Cost: cost, Model: t.model(), Open: t.Open}
			a.Recent = append(a.Recent, out)
			if t.Open {
				a.Live = append(a.Live, out)
			}
		}
	}
	agentIv = mergeIv(agentIv)
	along := intersectIv(agentIv, youIv)
	for i := range a.Days {
		lo, hi := a.dayStarts[i], to
		if i+1 < len(a.dayStarts) {
			hi = a.dayStarts[i+1]
		}
		a.Days[i].Agent += clipLen(agentIv, lo, hi)
		a.Days[i].Alongside += clipLen(along, lo, hi)
		a.Days[i].You += clipLen(youIv, lo, hi)
	}
	for _, x := range agentIv {
		for t := max(x.a, from); t < min(x.b, to); {
			lt := time.Unix(int64(t), 0).In(a.rg.loc)
			next := float64(time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour()+1, 0, 0, 0, a.rg.loc).Unix())
			end := min(next, x.b, to)
			a.Hours[lt.Hour()] += end - t
			t = end
		}
	}
	for name, xs := range projIv {
		g := a.projects[name]
		g.Agent += clipLen(mergeIv(xs), from, to)
		g.You += clipLen(mergeIv(youBy[name]), from, to)
	}
	for name, xs := range agentByIv {
		a.agents[name].Agent += clipLen(mergeIv(xs), from, to)
	}
	me.Agent = clipLen(agentIv, from, to)
	me.Alongside = clipLen(along, from, to)
	me.You = clipLen(youIv, from, to)
	a.Totals.Agent += me.Agent
	a.Totals.Alongside += me.Alongside
	a.Totals.You += me.You
	return me
}

func (a *agentReport) json() map[string]any {
	groups := func(m map[string]*agentGroup) []agentGroup {
		out := make([]agentGroup, 0, len(m))
		for _, g := range m {
			out = append(out, *g)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Agent != out[j].Agent {
				return out[i].Agent > out[j].Agent
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	models := make([]agentModel, 0, len(a.models))
	for _, m := range a.models {
		models = append(models, *m)
	}
	sort.Slice(models, func(i, j int) bool { return models[i].Total() > models[j].Total() })
	sort.Slice(a.Recent, func(i, j int) bool { return a.Recent[i].Start > a.Recent[j].Start })
	if len(a.Recent) > 15 {
		a.Recent = a.Recent[:15]
	}
	out := map[string]any{
		"start":    a.rg.start.Format("2006-01-02"),
		"end":      a.rg.end.Format("2006-01-02"),
		"timezone": a.rg.loc.String(),
		"totals":   a.Totals,
		"days":     a.Days,
		"hours":    a.Hours,
		"projects": groups(a.projects),
		"agents":   groups(a.agents),
		"models":   models,
		"live":     orEmpty(a.Live),
		"recent":   orEmpty(a.Recent),
	}
	if a.Members != nil {
		out["members"] = a.Members
	}
	return out
}

// getAgents reports what your coding agents did over a date range, next to
// the time you spent yourself. Query: start, end, timezone, as for summaries.
func (s *Server) getAgents(w http.ResponseWriter, r *http.Request, u store.User) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	turns, spans, err := s.userAgentData(r.Context(), u.ID, rg, s.timeout)
	if err != nil {
		s.fail(w, err, "agent events")
		return
	}
	rep := newAgentReport(rg)
	rep.add(u.Username, turns, spans)
	writeJSON(w, http.StatusOK, rep.json())
}

// getOrgAgents is the team view: everyone the caller may see, added up,
// with a line per person in alphabetical order rather than a ranking.
// People who keep off the leaderboard count toward the totals but are not
// named. Prompt by prompt detail stays personal: recent prompts and what
// is running now are only the caller's own.
func (s *Server) getOrgAgents(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	members, scope, err := s.visibleMembers(r, u, org, role)
	if err != nil {
		s.fail(w, err, "members")
		return
	}
	optOut, err := s.store.LeaderboardOptOuts(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "members")
		return
	}
	timeout := float64(org.Settings.TimeoutMinutes * 60)
	rep := newAgentReport(rg)
	rep.Members = []agentMember{}
	var live, recent []agentTurnOut
	for _, m := range members {
		turns, spans, err := s.userAgentData(r.Context(), m.UserID, rg, timeout)
		if err != nil {
			s.fail(w, err, "agent events")
			return
		}
		rep.Live, rep.Recent = nil, nil
		line := rep.add(m.Username, turns, spans)
		if m.UserID == u.ID {
			live, recent = rep.Live, rep.Recent
		}
		if optOut[m.UserID] {
			if m.UserID != u.ID {
				continue
			}
			line.Hidden = true
		}
		rep.Members = append(rep.Members, line)
	}
	rep.Live, rep.Recent = live, recent
	sort.Slice(rep.Members, func(i, j int) bool { return rep.Members[i].Username < rep.Members[j].Username })
	out := rep.json()
	out["scope"] = scope
	writeJSON(w, http.StatusOK, out)
}

// getOrgSpend is what coding agents cost, by day and by project, to show
// beside the time. It is the cost from getOrgAgents without the time, which
// is what takes long to add up, and covers the same people.
func (s *Server) getOrgSpend(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	members, _, err := s.visibleMembers(r, u, org, role)
	if err != nil {
		s.fail(w, err, "members")
		return
	}
	type day struct {
		Date string  `json:"date"`
		Cost float64 `json:"cost"`
	}
	rep := newAgentReport(rg)
	var total float64
	var unpriced int64
	projects := map[string]float64{}
	for _, m := range members {
		turns, err := s.userTurns(r.Context(), m.UserID, rg)
		if err != nil {
			s.fail(w, err, "agent events")
			return
		}
		for _, t := range turns {
			cost, up := t.cost()
			unpriced += up
			if cost == 0 {
				continue
			}
			total += cost
			rep.Days[rep.dayOf(max(t.Start, rep.from))].Cost += cost
			if t.Project != "" {
				projects[t.Project] += cost
			}
		}
	}
	days := make([]day, len(rep.Days))
	for i, d := range rep.Days {
		days[i] = day{d.Date, d.Cost}
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "unpriced_tokens": unpriced, "days": days, "projects": projects})
}

func orEmpty[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}
