package api

import (
	"context"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// Public profile and README badge. Both are off until the user turns their
// profile on, and project names stay hidden unless they allow those too.

func (s *Server) publicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account/profile", s.signedIn(s.getProfile))
	mux.HandleFunc("PUT /api/account/profile", s.signedIn(s.putProfile))
	mux.HandleFunc("GET /api/public/users/{user}", s.publicProfile)
	mux.HandleFunc("GET /api/public/users/{user}/badge.svg", s.badge)
}

// ownProfile is what someone set, whether an admin keeps them off the
// leaderboard, so they aren't told they are on it, and whether their picture
// is one they uploaded.
type ownProfile struct {
	store.Profile
	Off        bool `json:"off_leaderboard"`
	OwnPicture bool `json:"own_picture"`
}

func (s *Server) writeProfile(w http.ResponseWriter, r *http.Request, u store.User, p store.Profile) {
	off, err := s.store.BoardBans(r.Context())
	if err != nil {
		s.fail(w, err, "profile")
		return
	}
	own, err := s.store.HasOwnPicture(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "profile")
		return
	}
	writeJSON(w, http.StatusOK, ownProfile{p, off[u.ID], own})
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	p, err := s.store.Profile(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "profile")
		return
	}
	s.writeProfile(w, r, u, p)
}

func (s *Server) putProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	// What the request leaves out stays as it is.
	p, err := s.store.Profile(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "profile")
		return
	}
	if !readJSON(w, r, &p) {
		return
	}
	p.DisplayName, p.Bio, p.Country = cleanLine(p.DisplayName), cleanLine(p.Bio), strings.ToUpper(p.Country)
	switch {
	case len([]rune(p.DisplayName)) > 40 || (p.DisplayName != "" && !readable(p.DisplayName)):
		writeErr(w, http.StatusBadRequest, "Use a name of up to 40 characters, with a letter or number in it")
		return
	case len([]rune(p.Bio)) > 160:
		writeErr(w, http.StatusBadRequest, "Keep the introduction under 160 characters")
		return
	case p.Country != "" && countries[p.Country] == "":
		writeErr(w, http.StatusBadRequest, "Pick a country from the list")
		return
	}
	if !p.Public {
		p.ShowProjects, p.Leaderboard, p.Hireable = false, false, false
	}
	if err := s.store.SetProfile(r.Context(), u.ID, p); err != nil {
		s.fail(w, err, "profile")
		return
	}
	s.writeProfile(w, r, u, p)
}

var errNotPublic = errors.New("not public")

// publicUser resolves a username whose owner made their profile public.
// Private and unknown users look the same from outside.
func (s *Server) publicUser(r *http.Request) (store.User, store.Profile, error) {
	return s.publicUserNamed(r.Context(), r.PathValue("user"))
}

func (s *Server) publicUserNamed(ctx context.Context, name string) (store.User, store.Profile, error) {
	u, _, err := s.store.UserForLogin(ctx, name)
	if err != nil {
		return store.User{}, store.Profile{}, errNotPublic
	}
	p, err := s.store.Profile(ctx, u.ID)
	if err != nil {
		return store.User{}, store.Profile{}, err
	}
	off, err := s.store.Suspended(ctx, u.ID)
	if err != nil {
		return store.User{}, store.Profile{}, err
	}
	if !p.Public || off {
		return store.User{}, store.Profile{}, errNotPublic
	}
	return u, p, nil
}

// publicRange is the last n days ending today, in the visitor's timezone
// when they send one. A badge's visitor can't, so it follows its owner.
func (s *Server) publicRange(r *http.Request, userID int64, def int) (dateRange, int) {
	days := def
	if n, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil {
		days = n
	}
	switch {
	case days <= 7:
		days = 7
	case days <= 30:
		days = 30
	default:
		days = 365
	}
	tz := r.URL.Query().Get("timezone")
	loc, err := time.LoadLocation(tz)
	if tz == "" || err != nil {
		loc = s.savedZone(r, userID)
	}
	now := time.Now().In(loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	return dateRange{end.AddDate(0, 0, -(days - 1)), end, loc}, days
}

func (s *Server) publicProfile(w http.ResponseWriter, r *http.Request) {
	// Open to anyone, and a year of time takes some adding up.
	if !s.profileViews.try(s.visitor(r)) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "too many requests, try again in a minute")
		return
	}
	u, p, err := s.publicUser(r)
	if err != nil {
		if errors.Is(err, errNotPublic) {
			writeErr(w, http.StatusNotFound, "no public profile with that name")
		} else {
			s.fail(w, err, "profile")
		}
		return
	}
	rg, days := s.publicRange(r, u.ID, 30)
	spans, err := s.userSpans(r.Context(), u.ID, rg, heartbeat.DefaultTimeout)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	summaries := heartbeat.Summaries(spans, rg.start, rg.end, rg.loc)
	type day struct {
		Date         string  `json:"date"`
		TotalSeconds float64 `json:"total_seconds"`
	}
	var total float64
	daily := make([]day, len(summaries))
	langs, editors, projects := map[string]float64{}, map[string]float64{}, map[string]float64{}
	active := 0
	for i, d := range summaries {
		daily[i] = day{d.Date, d.TotalSeconds}
		total += d.TotalSeconds
		if d.TotalSeconds > 0 {
			active++
		}
		for _, it := range d.Languages {
			langs[it.Name] += it.TotalSeconds
		}
		for _, it := range d.Editors {
			editors[it.Name] += it.TotalSeconds
		}
		for _, it := range d.Projects {
			projects[it.Name] += it.TotalSeconds
		}
	}
	resp := map[string]any{
		"username":      u.Username,
		"days":          days,
		"start":         rg.start.Format(time.DateOnly),
		"end":           rg.end.Format(time.DateOnly),
		"total_seconds": total,
		"active_days":   active,
		"daily":         daily,
		"languages":     heartbeat.Breakdown(langs, total),
		"editors":       heartbeat.Breakdown(editors, total),
	}
	if p.DisplayName != "" {
		resp["display_name"] = p.DisplayName
	}
	if p.Bio != "" {
		resp["bio"] = p.Bio
	}
	if p.Country != "" {
		resp["country"] = p.Country
	}
	if p.Hireable {
		resp["hireable"] = true
	}
	if v, err := s.store.AvatarVersion(r.Context(), u.ID); err == nil && v != 0 {
		resp["avatar"] = v
	}
	// These look back over everything, so they are kept for a while. A page
	// without them is better than none.
	if in, err := s.publicInsights(r.Context(), u.ID); err == nil {
		resp["level"], resp["achievements"] = in.Level, in.Achievements
		resp["streak"] = map[string]int{"current": in.Streak.Current, "longest": in.Streak.Longest}
	} else {
		s.log.Warn("public insights", "user", u.ID, "err", err)
	}
	if p.ShowProjects {
		resp["projects"] = heartbeat.Breakdown(projects, total)
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, resp)
}

// publicInsights are someone's level, streak and achievements for others to
// see, in their own timezone when they set one.
func (s *Server) publicInsights(ctx context.Context, userID int64) (heartbeat.Insights, error) {
	key := strconv.FormatInt(userID, 10) + "|public"
	if in, ok := s.publicCache.get(key); ok {
		return in, nil
	}
	version := s.publicCache.version(userID)
	prefs, err := s.store.Prefs(ctx, userID)
	if err != nil {
		return heartbeat.Insights{}, err
	}
	loc := time.Local
	if prefs.Timezone != "" {
		loc = zoneOf(prefs.Timezone)
	}
	in, err := s.computeInsights(ctx, userID, loc, time.Now())
	if err != nil {
		return heartbeat.Insights{}, err
	}
	s.publicCache.put(key, in, userID, version)
	return in, nil
}

// badge draws a small two-part SVG, the shape README badges usually take.
func (s *Server) badge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	// Image proxies (GitHub's camo) honour this; keep it short so numbers move.
	w.Header().Set("Cache-Control", "public, max-age=600")

	u, p, err := s.publicUser(r)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		w.Write(badgeSVG("timecodin", "private"))
		return
	}
	rg, days := s.publicRange(r, u.ID, 30)
	project := r.URL.Query().Get("project")
	if project != "" && !p.ShowProjects {
		w.WriteHeader(http.StatusNotFound)
		w.Write(badgeSVG("timecodin", "private"))
		return
	}
	spans, err := s.userSpans(r.Context(), u.ID, rg, heartbeat.DefaultTimeout)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write(badgeSVG("timecodin", "unavailable"))
		return
	}
	var total float64
	for _, d := range heartbeat.Summaries(spans, rg.start, rg.end, rg.loc) {
		if project == "" {
			total += d.TotalSeconds
			continue
		}
		for _, it := range d.Projects {
			if it.Name == project {
				total += it.TotalSeconds
			}
		}
	}
	label := "timecodin"
	if project != "" {
		label = project
	}
	period := map[int]string{7: "week", 30: "30 days", 365: "year"}[days]
	w.Write(badgeSVG(label, badgeDuration(total)+" / "+period))
}

func badgeDuration(secs float64) string {
	switch {
	case secs < 60:
		return "0 mins"
	case secs < 3600:
		return fmt.Sprintf("%d mins", int(secs/60))
	case secs < 10*3600:
		return fmt.Sprintf("%.1f hrs", secs/3600)
	default:
		return fmt.Sprintf("%d hrs", int(math.Round(secs/3600)))
	}
}

// textWidth approximates Verdana 11px, the usual badge face, closely enough
// to size the boxes without measuring.
func textWidth(s string) int {
	w := 0.0
	for _, r := range s {
		switch {
		case r == ' ' || r == '.' || r == '/' || r == 'i' || r == 'l' || r == 'j':
			w += 3.9
		case r >= 'A' && r <= 'Z', r == 'm', r == 'w':
			w += 8.7
		default:
			w += 6.9
		}
	}
	return int(math.Ceil(w))
}

func badgeSVG(label, value string) []byte {
	lw, vw := textWidth(label)+12, textWidth(value)+12
	tw := lw + vw
	l, v := html.EscapeString(label), html.EscapeString(value)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s: %s">`+
		`<title>%s: %s</title>`+
		`<clipPath id="r"><rect width="%d" height="20" rx="3"/></clipPath>`+
		`<g clip-path="url(#r)"><rect width="%d" height="20" fill="#24262b"/><rect x="%d" width="%d" height="20" fill="#5b6070"/></g>`+
		`<g fill="#fff" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11" text-anchor="middle">`+
		`<text x="%d" y="14">%s</text><text x="%d" y="14">%s</text></g></svg>`,
		tw, l, v, l, v, tw, lw, lw, vw, lw/2, l, lw+vw/2, v)
}
