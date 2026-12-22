package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

const (
	maxRules         = 200
	maxManualMinutes = 12 * 60
)

const (
	activityPage = 2000
	activityTime = 45 * time.Second
	longActivity = 32 * 24 * 3600.0
	// maxSpans is far more than years of real work makes: it stops an account
	// stuffed with made-up heartbeats from using up the server's memory.
	maxSpans = 300_000
)

var errTooMuch = errors.New("too much activity to add up at once")

// activity is the one place a user's time is read: heartbeats with their
// rules applied, turned into spans, with manual entries laid over the top.
// Heartbeats that carry line changes are returned too (renamed and filtered),
// for line counts. Spans name their file and branch only when files is set.
//
// It reads a page at a time and keeps only the spans, so years of history fit
// in a small server's memory, and other requests get a turn at the database
// between pages.
func (s *Server) activity(ctx context.Context, userID int64, from, to, timeout float64, files bool) ([]heartbeat.Span, []heartbeat.Heartbeat, error) {
	spans, hbs, rules, err := s.recorded(ctx, userID, from, to, timeout, files)
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.store.ManualEntries(ctx, userID, from, to)
	if err != nil {
		return nil, nil, err
	}
	manual := make([]heartbeat.Span, 0, len(entries))
	for _, m := range entries {
		sp := m.Span()
		p, ok := rules.Project(sp.Project)
		if !ok {
			continue
		}
		sp.Project = p
		manual = append(manual, sp)
	}
	return heartbeat.Overlay(spans, manual), hbs, nil
}

// recorded is activity without the time typed in by hand. It also returns the
// user's rules.
func (s *Server) recorded(ctx context.Context, userID int64, from, to, timeout float64, files bool) ([]heartbeat.Span, []heartbeat.Heartbeat, *heartbeat.Rules, error) {
	rules, err := s.userRules(ctx, userID)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, activityTime)
	defer cancel()
	if to-from > longActivity {
		select {
		case s.historySlots <- struct{}{}:
			defer func() { <-s.historySlots }()
		case <-ctx.Done():
			return nil, nil, nil, errBusy
		}
	}
	build := heartbeat.NewSpanBuilder(timeout)
	build.Files = files
	var hbs []heartbeat.Heartbeat // only the ones with line changes
	for at, after := from, int64(-1); ; {
		page, err := s.store.HeartbeatsPage(ctx, userID, at, after, to, activityPage)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, h := range rules.Apply(page) {
			build.Add(h)
			if h.AILineChange != nil || h.HumanLineChg != nil {
				hbs = append(hbs, heartbeat.Heartbeat{Time: h.Time, Project: h.Project, Language: h.Language, AILineChange: h.AILineChange, HumanLineChg: h.HumanLineChg})
			}
		}
		if len(page) < activityPage {
			break
		}
		if build.Len()+len(hbs) > maxSpans {
			return nil, nil, nil, errTooMuch
		}
		last := page[len(page)-1]
		at, after = last.Time, last.ID
	}
	return build.Spans(), hbs, rules, nil
}

func (s *Server) userRules(ctx context.Context, userID int64) (*heartbeat.Rules, error) {
	rs, err := s.store.Rules(ctx, userID)
	if err != nil {
		return nil, err
	}
	return heartbeat.CompileRules(rs), nil
}

// shownProjects is the user's project list as their rules show it.
func (s *Server) shownProjects(ctx context.Context, userID int64) ([]string, error) {
	raw, err := s.store.UserProjects(ctx, userID)
	if err != nil {
		return nil, err
	}
	rules, err := s.userRules(ctx, userID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range raw {
		if shown, ok := rules.Project(p); ok && !seen[shown] {
			seen[shown] = true
			out = append(out, shown)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (s *Server) rulesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account/rules", s.signedIn(s.getRules))
	mux.HandleFunc("POST /api/account/rules", s.signedIn(s.postRule))
	mux.HandleFunc("DELETE /api/account/rules/{id}", s.signedIn(s.deleteRule))
	mux.HandleFunc("GET /api/account/entries", s.signedIn(s.getEntries))
	mux.HandleFunc("POST /api/account/entries", s.signedIn(s.postEntry))
	mux.HandleFunc("DELETE /api/account/entries/{id}", s.signedIn(s.deleteEntry))
}

type projectView struct {
	Name   string `json:"name"`
	Shown  string `json:"shown"`
	Hidden bool   `json:"hidden"`
}

// getRules returns the rules and every project name as stored, with what
// the rules make of it, so the page can show each rule's effect.
func (s *Server) getRules(w http.ResponseWriter, r *http.Request, u store.User) {
	rules, err := s.store.Rules(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "rules")
		return
	}
	raw, err := s.store.UserProjects(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "rules projects")
		return
	}
	compiled := heartbeat.CompileRules(rules)
	projects := make([]projectView, 0, len(raw))
	for _, p := range raw {
		shown, ok := compiled.Project(p)
		projects = append(projects, projectView{Name: p, Shown: shown, Hidden: !ok})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "projects": projects})
}

func (s *Server) postRule(w http.ResponseWriter, r *http.Request, u store.User) {
	var in heartbeat.Rule
	if !readJSON(w, r, &in) {
		return
	}
	in.ID, in.Match, in.Target = 0, strings.TrimSpace(in.Match), strings.TrimSpace(in.Target)
	if in.Kind != heartbeat.RuleRename {
		in.Target = ""
	}
	if err := heartbeat.CheckRule(in); err != nil {
		writeErr(w, http.StatusBadRequest, capitalize(err.Error()))
		return
	}
	existing, err := s.store.Rules(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "rules")
		return
	}
	if len(existing) >= maxRules {
		writeErr(w, http.StatusConflict, "You have the most rules allowed; remove one first")
		return
	}
	for _, e := range existing {
		if e.Kind == in.Kind && strings.EqualFold(e.Match, in.Match) {
			writeErr(w, http.StatusConflict, "There is already a rule for that")
			return
		}
	}
	rule, err := s.store.AddRule(r.Context(), u.ID, in)
	if err != nil {
		s.fail(w, err, "add rule")
		return
	}
	s.forgetInsights(u.ID)
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request, u store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err := s.store.DeleteRule(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		s.fail(w, err, "delete rule")
		return
	}
	s.forgetInsights(u.ID)
	w.WriteHeader(http.StatusNoContent)
}

// getEntries lists manual entries between from and to (unix seconds);
// the default is the last 30 days.
func (s *Server) getEntries(w http.ResponseWriter, r *http.Request, u store.User) {
	to := float64(time.Now().Add(24 * time.Hour).Unix())
	from := to - 31*86400
	if v, err := strconv.ParseFloat(r.URL.Query().Get("from"), 64); err == nil {
		from = v
	}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("to"), 64); err == nil {
		to = v
	}
	es, err := s.store.ManualEntries(r.Context(), u.ID, from, to)
	if err != nil {
		s.fail(w, err, "entries")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": es})
}

func (s *Server) postEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Start   float64 `json:"start"`
		Minutes int     `json:"minutes"`
		Project string  `json:"project"`
		Note    string  `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Project, in.Note = strings.TrimSpace(in.Project), strings.TrimSpace(in.Note)
	now := float64(time.Now().Unix())
	switch {
	case in.Project == "" || len(in.Project) > 200:
		writeErr(w, http.StatusBadRequest, "Enter a project")
		return
	case in.Minutes < 1 || in.Minutes > maxManualMinutes:
		writeErr(w, http.StatusBadRequest, "An entry is between 1 minute and 12 hours")
		return
	case len(in.Note) > 500:
		writeErr(w, http.StatusBadRequest, "Keep the note under 500 characters")
		return
	case in.Start < 946684800 || in.Start+float64(in.Minutes*60) > now+60:
		writeErr(w, http.StatusBadRequest, "Entries can't end in the future")
		return
	}
	end := in.Start + float64(in.Minutes*60)
	overlap, err := s.store.ManualEntries(r.Context(), u.ID, in.Start, end)
	if err != nil {
		s.fail(w, err, "entries")
		return
	}
	if len(overlap) > 0 {
		writeErr(w, http.StatusConflict, "That overlaps another entry")
		return
	}
	m, err := s.store.AddManualEntry(r.Context(), u.ID, store.ManualEntry{Start: in.Start, Duration: float64(in.Minutes * 60), Project: in.Project, Note: in.Note})
	if err != nil {
		s.fail(w, err, "add entry")
		return
	}
	s.forgetInsights(u.ID)
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request, u store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err := s.store.DeleteManualEntry(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		s.fail(w, err, "delete entry")
		return
	}
	s.forgetInsights(u.ID)
	w.WriteHeader(http.StatusNoContent)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
