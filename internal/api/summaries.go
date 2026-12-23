package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

const maxSummaryDays = 366

// getSummaries serves per-day breakdowns by project, language, editor, OS,
// category and machine. Query: start and end (YYYY-MM-DD, inclusive; default
// the last 7 days) and timezone (IANA name; default the person's own).
func (s *Server) getSummaries(w http.ResponseWriter, r *http.Request, u store.User) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	days, err := s.daySummaries(r.Context(), []int64{u.ID}, rg, s.timeout)
	if err != nil {
		s.log.Error("summaries query", "err", err)
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, rangeResponse(rg, days))
}

type dateRange struct {
	start, end time.Time
	loc        *time.Location
}

// parseRange reads start, end (YYYY-MM-DD, inclusive; default the last 7
// days) and timezone (IANA name; default the person's own).
func (s *Server) parseRange(w http.ResponseWriter, r *http.Request, u store.User) (dateRange, bool) {
	loc, ok := s.zoneFor(w, r, u.ID)
	if !ok {
		return dateRange{}, false
	}
	today := time.Now().In(loc)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	start, end := today.AddDate(0, 0, -6), today

	parse := func(name string, dst *time.Time) bool {
		v := r.URL.Query().Get(name)
		if v == "" {
			return true
		}
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			writeErr(w, http.StatusBadRequest, name+" must be YYYY-MM-DD")
			return false
		}
		*dst = t
		return true
	}
	if !parse("start", &start) || !parse("end", &end) {
		return dateRange{}, false
	}
	if end.Before(start) {
		writeErr(w, http.StatusBadRequest, "end is before start")
		return dateRange{}, false
	}
	if end.Sub(start) > maxSummaryDays*24*time.Hour {
		writeErr(w, http.StatusBadRequest, "range too large (max 366 days)")
		return dateRange{}, false
	}
	return dateRange{start, end, loc}, true
}

// daySummaries combines the given users' activity into one summary per day.
func (s *Server) daySummaries(ctx context.Context, userIDs []int64, rg dateRange, timeout float64) ([]heartbeat.DaySummary, error) {
	var spans []heartbeat.Span
	for _, id := range userIDs {
		sp, err := s.userSpans(ctx, id, rg, timeout)
		if err != nil {
			return nil, err
		}
		spans = append(spans, sp...)
	}
	return heartbeat.Summaries(spans, rg.start, rg.end, rg.loc), nil
}

// userSpans fetches a little before the range so a span that began just
// before midnight still lands in the first day.
func (s *Server) userSpans(ctx context.Context, userID int64, rg dateRange, timeout float64) ([]heartbeat.Span, error) {
	spans, _, err := s.userActivity(ctx, userID, rg, timeout, false)
	return spans, err
}

// userActivity returns the spans and also the raw heartbeats, for callers
// that need fields spans do not carry (such as line changes).
func (s *Server) userActivity(ctx context.Context, userID int64, rg dateRange, timeout float64, files bool) ([]heartbeat.Span, []heartbeat.Heartbeat, error) {
	from := float64(rg.start.Unix()) - timeout
	to := float64(rg.end.AddDate(0, 0, 1).Unix())
	return s.activity(ctx, userID, from, to, timeout, files)
}

func rangeResponse(rg dateRange, days []heartbeat.DaySummary) map[string]any {
	var total float64
	for _, d := range days {
		total += d.TotalSeconds
	}
	return map[string]any{
		"data":               days,
		"start":              rg.start.Format("2006-01-02"),
		"end":                rg.end.Format("2006-01-02"),
		"timezone":           rg.loc.String(),
		"cumulative_total":   map[string]any{"seconds": total, "text": humanText(total), "digital": digital(total)},
		"daily_average_secs": total / float64(len(days)),
	}
}

type memberTotal struct {
	Username     string  `json:"username"`
	TotalSeconds float64 `json:"total_seconds"`
	TopLanguage  string  `json:"top_language"`
	Days         int     `json:"active_days"`
	Focus        int     `json:"focus_sessions"`
	// Move is places gained (+) or lost (−) since the period before; New marks
	// someone with no time in that period.
	Move int  `json:"move"`
	New  bool `json:"new,omitempty"`
	// Hidden marks the caller's own row when they keep off the leaderboard;
	// other people who opted out are left out entirely.
	Hidden bool `json:"hidden,omitempty"`
}

// getOrgSummaries combines every visible member's time for the organization,
// using the organization's own timeout setting, and ranks the members. When
// the org restricts member stats to admins, a plain member sees only
// themselves.
func (s *Server) getOrgSummaries(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	members, scope, err := s.visibleMembers(r, u, org, role)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	optOut, err := s.store.LeaderboardOptOuts(r.Context(), org.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	timeout := float64(org.Settings.TimeoutMinutes * 60)

	// The period before, of the same length, gives each member's movement.
	length := int(rg.end.Sub(rg.start).Hours()/24+0.5) + 1
	prevRg := dateRange{rg.start.AddDate(0, 0, -length), rg.start.AddDate(0, 0, -1), rg.loc}
	both := dateRange{prevRg.start, rg.end, rg.loc}

	var all []heartbeat.Span
	var beats []heartbeat.Heartbeat
	standings := make([]memberTotal, 0, len(members))
	before := make([]memberTotal, 0, len(members))
	for _, m := range members {
		spans, hbs, err := s.userActivity(r.Context(), m.UserID, both, timeout, false)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "query failed")
			return
		}
		mt, langs := tally(m.Username, spans, rg)
		prev, _ := tally(m.Username, spans, prevRg)
		var best float64
		for name, secs := range langs {
			if secs > best && name != "Other" {
				best, mt.TopLanguage = secs, name
			}
		}
		all = append(all, spans...) // their time still counts toward the org's total
		beats = append(beats, hbs...)
		if len(all)+len(beats) > maxSpans {
			s.log.Warn("organization summaries: too much activity", "org", org.Slug)
			writeErr(w, http.StatusUnprocessableEntity, "That’s too much activity to add up at once. Pick a shorter range.")
			return
		}
		if optOut[m.UserID] {
			if m.UserID != u.ID {
				continue
			}
			mt.Hidden = true
		}
		standings = append(standings, mt)
		before = append(before, prev)
	}
	rankByConsistency(standings)
	rankByConsistency(before)
	place := map[string]int{}
	for i, m := range before {
		if m.Days > 0 {
			place[m.Username] = i
		}
	}
	for i := range standings {
		if p, ok := place[standings[i].Username]; ok {
			standings[i].Move = p - i
		} else if standings[i].Days > 0 {
			standings[i].New = true
		}
	}

	resp := rangeResponse(rg, heartbeat.Summaries(all, rg.start, rg.end, rg.loc))
	resp["members"] = standings
	resp["scope"] = scope
	resp["lines"] = heartbeat.CountLines(beats, rg.start, rg.end, rg.loc)
	writeJSON(w, http.StatusOK, resp)
}

// tally sums one member's spans over a range: time, days coded, focus
// sessions, and time per language.
func tally(username string, spans []heartbeat.Span, rg dateRange) (memberTotal, map[string]float64) {
	mt := memberTotal{Username: username}
	langs := map[string]float64{}
	for _, d := range heartbeat.Summaries(spans, rg.start, rg.end, rg.loc) {
		mt.TotalSeconds += d.TotalSeconds
		if d.TotalSeconds >= heartbeat.CodedDaySeconds {
			mt.Days++
		}
		for _, l := range d.Languages {
			langs[l.Name] += l.TotalSeconds
		}
	}
	lo, hi := float64(rg.start.Unix()), float64(rg.end.AddDate(0, 0, 1).Unix())
	for _, sess := range heartbeat.Sessions(heartbeat.Segments(spans)) {
		for _, f := range sess.Focus() {
			if f.Start >= lo && f.Start < hi {
				mt.Focus++
			}
		}
	}
	return mt, langs
}

// rankByConsistency orders the leaderboard by days coded, then focus
// sessions, and only then time: showing up steadily beats a single marathon.
func rankByConsistency(ms []memberTotal) {
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if a.Days != b.Days {
			return a.Days > b.Days
		}
		if a.Focus != b.Focus {
			return a.Focus > b.Focus
		}
		return a.TotalSeconds > b.TotalSeconds
	})
}

// visibleMembers is who the caller may see totals for: everyone, or only
// themselves when the org keeps member stats to admins.
func (s *Server) visibleMembers(r *http.Request, u store.User, org store.Org, role store.Role) ([]store.Member, string, error) {
	members, err := s.store.Members(r.Context(), org.ID)
	if err != nil {
		return nil, "", err
	}
	if org.Settings.MemberStats == "admins" && role.Rank() < store.RoleAdmin.Rank() {
		self := members[:0:0]
		for _, m := range members {
			if m.UserID == u.ID {
				self = append(self, m)
			}
		}
		return self, "self", nil
	}
	return members, "all", nil
}

const maxProjectFiles = 15

// getOrgProject breaks one project down: time per day, branches, files,
// languages and people, over the visible members.
func (s *Server) getOrgProject(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	project := r.PathValue("project")
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	members, scope, err := s.visibleMembers(r, u, org, role)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	optOut, err := s.store.LeaderboardOptOuts(r.Context(), org.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	timeout := float64(org.Settings.TimeoutMinutes * 60)
	lo, hi := float64(rg.start.Unix()), float64(rg.end.AddDate(0, 0, 1).Unix())

	var spans []heartbeat.Span
	branches, files := map[string]float64{}, map[string]float64{}
	lives := map[string]*branchLife{}
	work := branchWorks{}
	people := make([]memberTotal, 0, len(members))
	for _, m := range members {
		all, _, err := s.userActivity(r.Context(), m.UserID, rg, timeout, true)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "query failed")
			return
		}
		mt := memberTotal{Username: m.Username}
		days := map[string]bool{}
		coded := map[string]bool{} // the branches they coded on themselves
		for _, sp := range all {
			if sp.Project != project || sp.Start+sp.Duration <= lo || sp.Start >= hi {
				continue
			}
			spans = append(spans, sp)
			// Clip to the range for the totals below; the day split clips itself.
			d := min(sp.Start+sp.Duration, hi) - max(sp.Start, lo)
			mt.TotalSeconds += d
			days[time.Unix(int64(sp.Start), 0).In(rg.loc).Format(time.DateOnly)] = true
			branches[sp.Branch] += d
			work.of(sp.Branch).You += d
			coded[sp.Branch] = true
			if sp.Branch != "" {
				bl := lives[sp.Branch]
				if bl == nil {
					bl = &branchLife{Name: sp.Branch, First: sp.Start, Days: map[string]float64{}}
					lives[sp.Branch] = bl
				}
				bl.First = min(bl.First, max(sp.Start, lo))
				bl.Last = max(bl.Last, min(sp.Start+sp.Duration, hi))
				bl.Seconds += d
				bl.Days[time.Unix(int64(max(sp.Start, lo)), 0).In(rg.loc).Format(time.DateOnly)] += d
			}
			// File names stay private to their owner when the org asks.
			if !org.Settings.HideFileNames || m.UserID == u.ID {
				files[projectPath(sp.Entity, project)] += d
			}
		}
		turns, err := s.userTurns(r.Context(), m.UserID, rg)
		if err != nil {
			s.fail(w, err, "agent events")
			return
		}
		// What someone's agents do stays theirs, as in getOrgAgents: others see the
		// name of a branch only when the person coded on it too.
		if m.UserID != u.ID {
			for i := range turns {
				if !coded[turns[i].Branch] {
					turns[i].Branch = ""
				}
			}
		}
		work.addTurns(turns, project, lo, hi)
		mt.Days = len(days)
		if optOut[m.UserID] {
			if m.UserID != u.ID {
				continue
			}
			mt.Hidden = true
		}
		if mt.TotalSeconds > 0 {
			people = append(people, mt)
		}
	}
	sort.SliceStable(people, func(i, j int) bool { return people[i].TotalSeconds > people[j].TotalSeconds })

	days := heartbeat.Summaries(spans, rg.start, rg.end, rg.loc)
	resp := rangeResponse(rg, days)
	var total float64
	for _, d := range days {
		total += d.TotalSeconds
	}
	topFiles := heartbeat.Breakdown(files, total)
	if len(topFiles) > maxProjectFiles {
		topFiles = topFiles[:maxProjectFiles]
	}
	resp["project"] = project
	resp["branches"] = heartbeat.Breakdown(branches, total)
	resp["branch_lives"] = topLives(lives, maxBranchLives)
	resp["branch_work"] = work.list()
	resp["files"] = topFiles
	resp["tree"] = heartbeat.FileTree(files, 16)
	resp["files_hidden"] = org.Settings.HideFileNames
	resp["members"] = people
	resp["scope"] = scope
	writeJSON(w, http.StatusOK, resp)
}

// projectPath shortens an absolute path to the part inside the project
// folder when it can find it: /home/kim/src/app/cmd/main.go -> cmd/main.go.
// TimeCodin's own editor plugins send that part only.
func projectPath(entity, project string) string {
	if !heartbeat.FullPath(entity) {
		return entity
	}
	if i := strings.LastIndex(entity, "/"+project+"/"); i >= 0 && project != "" {
		return entity[i+len(project)+2:]
	}
	if i := strings.LastIndexAny(entity, "/\\"); i >= 0 {
		return entity[i+1:]
	}
	return entity
}

const maxBranchLives = 12

// branchLife is one branch over the period: when work on it started and
// stopped, and how much happened each day in between.
type branchLife struct {
	Name    string             `json:"name"`
	First   float64            `json:"first"`
	Last    float64            `json:"last"`
	Seconds float64            `json:"seconds"`
	Days    map[string]float64 `json:"days"`
}

// topLives keeps the branches with the most time, ordered by when they
// started, so they read like a timeline.
func topLives(m map[string]*branchLife, n int) []*branchLife {
	out := make([]*branchLife, 0, len(m))
	for _, b := range m {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seconds > out[j].Seconds })
	if len(out) > n {
		out = out[:n]
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].First < out[j].First })
	return out
}
