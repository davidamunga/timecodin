package api

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// Insights are the caller's own gamified metrics: streak, focus, goal,
// records, rhythm and milestones. They read the user's whole history, so the
// result is kept for a short while.

const (
	insightsTTL       = 30 * time.Second
	publicInsightsTTL = 10 * time.Minute
)

type insightsCache struct {
	mu      sync.Mutex
	ttl     time.Duration // insightsTTL when zero
	entries map[string]cachedInsights
	seq     uint64
	changes map[int64]uint64 // when a user's results were last dropped
}

// version tells put whether a user's results were dropped while new ones were
// being worked out.
func (c *insightsCache) version(userID int64) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changes[userID]
}

type cachedInsights struct {
	at   time.Time
	data heartbeat.Insights
}

func (c *insightsCache) get(key string) (heartbeat.Insights, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	ttl := c.ttl
	if ttl == 0 {
		ttl = insightsTTL
	}
	if !ok || time.Since(e.at) > ttl {
		return heartbeat.Insights{}, false
	}
	return e.data, true
}

func (c *insightsCache) put(key string, v heartbeat.Insights, userID int64, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes[userID] != version {
		return // worked out from what counted before
	}
	if c.entries == nil || len(c.entries) > 5000 {
		c.entries = map[string]cachedInsights{}
	}
	c.entries[key] = cachedInsights{time.Now(), v}
}

// forget drops a user's cached insights, after they change their prefs.
func (c *insightsCache) forget(userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes == nil || len(c.changes) > 5000 {
		c.changes = map[int64]uint64{}
	}
	c.seq++
	c.changes[userID] = c.seq
	p := strconv.FormatInt(userID, 10) + "|"
	for k := range c.entries {
		if len(k) >= len(p) && k[:len(p)] == p {
			delete(c.entries, k)
		}
	}
}

// forgetInsights drops everything kept about a user's time, after they
// changed what counts.
func (s *Server) forgetInsights(userID int64) {
	s.insightCache.forget(userID)
	s.publicCache.forget(userID)
	s.board.mu.Lock()
	defer s.board.mu.Unlock()
	delete(s.board.people, userID)
	if s.board.filling == userID {
		s.board.changed = true
	}
}

func (s *Server) insightsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/insights", s.signedIn(s.getInsights))
	mux.HandleFunc("GET /api/account/prefs", s.signedIn(s.getPrefs))
	mux.HandleFunc("PUT /api/account/prefs", s.signedIn(s.putPrefs))
	mux.HandleFunc("POST /api/account/prefs/digest-test", s.signedIn(s.postDigestTest))
}

func (s *Server) getInsights(w http.ResponseWriter, r *http.Request, u store.User) {
	loc := time.Local
	if tz := r.URL.Query().Get("timezone"); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid timezone")
			return
		}
		loc = l
	}
	in, err := s.insights(r, u, loc)
	if err != nil {
		s.fail(w, err, "insights")
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) insights(r *http.Request, u store.User, loc *time.Location) (heartbeat.Insights, error) {
	key := strconv.FormatInt(u.ID, 10) + "|" + loc.String()
	if in, ok := s.insightCache.get(key); ok {
		return in, nil
	}
	version := s.insightCache.version(u.ID)
	in, err := s.computeInsights(r.Context(), u.ID, loc, time.Now())
	if err != nil {
		return in, err
	}
	s.insightCache.put(key, in, u.ID, version)
	return in, nil
}

func (s *Server) computeInsights(ctx context.Context, userID int64, loc *time.Location, now time.Time) (heartbeat.Insights, error) {
	prefs, err := s.store.Prefs(ctx, userID)
	if err != nil {
		return heartbeat.Insights{}, err
	}
	spans, _, err := s.activity(ctx, userID, 0, float64(now.Unix())+1, s.timeout, false)
	if err != nil {
		return heartbeat.Insights{}, err
	}
	goals, err := s.store.ProjectGoals(ctx, userID)
	if err != nil {
		return heartbeat.Insights{}, err
	}
	perProject := make(map[string]float64, len(goals))
	for p, mins := range goals {
		perProject[p] = float64(mins * 60)
	}
	return heartbeat.ComputeInsights(spans, heartbeat.Options{
		Now:          now,
		Loc:          loc,
		WeekendsOff:  prefs.WeekendsOff,
		WeeklyGoal:   float64(prefs.WeeklyGoalMinutes * 60),
		ProjectGoals: perProject,
	}), nil
}

// prefsView is what the browser sees: the digest address is masked, since
// a webhook URL is a secret that lets anyone post to the channel.
type prefsView struct {
	WeeklyGoalMinutes int            `json:"weekly_goal_minutes"`
	WeekendsOff       bool           `json:"weekends_off"`
	Timezone          string         `json:"timezone"`
	DigestEnabled     bool           `json:"digest_enabled"`
	DigestHost        string         `json:"digest_host"` // host of the saved webhook, or ""
	GoalAlerts        bool           `json:"goal_alerts"`
	ProjectGoals      map[string]int `json:"project_goals"`
}

func (s *Server) prefsView(r *http.Request, u store.User) (prefsView, error) {
	p, err := s.store.Prefs(r.Context(), u.ID)
	if err != nil {
		return prefsView{}, err
	}
	goals, err := s.store.ProjectGoals(r.Context(), u.ID)
	if err != nil {
		return prefsView{}, err
	}
	alertsOff, _, err := s.store.GoalAlerts(r.Context(), u.ID)
	if err != nil {
		return prefsView{}, err
	}
	return prefsView{
		GoalAlerts:        !alertsOff,
		WeeklyGoalMinutes: p.WeeklyGoalMinutes,
		WeekendsOff:       p.WeekendsOff,
		Timezone:          p.Timezone,
		DigestEnabled:     p.DigestEnabled,
		DigestHost:        hostOf(p.DigestURL),
		ProjectGoals:      goals,
	}, nil
}

func (s *Server) getPrefs(w http.ResponseWriter, r *http.Request, u store.User) {
	v, err := s.prefsView(r, u)
	if err != nil {
		s.fail(w, err, "prefs")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// putPrefs changes only the fields sent.
func (s *Server) putPrefs(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		WeeklyGoalMinutes *int    `json:"weekly_goal_minutes"`
		WeekendsOff       *bool   `json:"weekends_off"`
		Timezone          *string `json:"timezone"`
		DigestURL         *string `json:"digest_url"`
		DigestEnabled     *bool   `json:"digest_enabled"`
		GoalAlerts        *bool   `json:"goal_alerts"`
		ProjectGoal       *struct {
			Project       string `json:"project"`
			WeeklyMinutes int    `json:"weekly_minutes"`
		} `json:"project_goal"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p, err := s.store.Prefs(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "prefs")
		return
	}
	// The digest webhook receives your week's summary: changing where it
	// goes is a risky change. Clearing it is not.
	if v := req.DigestURL; v != nil && *v != "" && *v != p.DigestURL && !s.confirmed(w, r, u, "") {
		return
	}
	if v := req.WeeklyGoalMinutes; v != nil {
		if *v < 0 || *v > 100*60 {
			writeErr(w, http.StatusBadRequest, "weekly goal must be between 0 and 100 hours")
			return
		}
		p.WeeklyGoalMinutes = *v
	}
	if v := req.WeekendsOff; v != nil {
		p.WeekendsOff = *v
	}
	if v := req.Timezone; v != nil {
		if _, err := time.LoadLocation(*v); err != nil || len(*v) > 64 {
			writeErr(w, http.StatusBadRequest, "invalid timezone")
			return
		}
		p.Timezone = *v
	}
	if v := req.DigestURL; v != nil {
		if *v != "" {
			if err := s.checkDigestURL(*v); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		p.DigestURL = *v
		if *v == "" {
			p.DigestEnabled = false
		}
	}
	if v := req.DigestEnabled; v != nil {
		if *v && p.DigestURL == "" {
			writeErr(w, http.StatusBadRequest, "add a webhook address first")
			return
		}
		// The first digest goes out the Monday after it's switched on, not
		// straight away for a week the user never signed up for.
		if *v && !p.DigestEnabled {
			p.DigestSentWeek = weekStart(time.Now().In(zoneOf(p.Timezone))).Format(time.DateOnly)
		}
		p.DigestEnabled = *v
	}
	if g := req.ProjectGoal; g != nil {
		if g.Project == "" || len(g.Project) > 200 || g.WeeklyMinutes < 0 || g.WeeklyMinutes > 100*60 {
			writeErr(w, http.StatusBadRequest, "a project goal needs a project and 0 to 100 hours")
			return
		}
		if err := s.store.SetProjectGoal(r.Context(), u.ID, g.Project, g.WeeklyMinutes); err != nil {
			s.fail(w, err, "prefs")
			return
		}
	}
	if err := s.store.SetPrefs(r.Context(), u.ID, p); err != nil {
		s.fail(w, err, "prefs")
		return
	}
	if v := req.GoalAlerts; v != nil {
		_, sent, err := s.store.GoalAlerts(r.Context(), u.ID)
		if err == nil {
			err = s.store.SetGoalAlerts(r.Context(), u.ID, !*v, sent)
		}
		if err != nil {
			s.fail(w, err, "prefs")
			return
		}
	}
	s.forgetInsights(u.ID)
	s.getPrefs(w, r, u)
}
