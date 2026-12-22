package api

import (
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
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

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	p, err := s.store.Profile(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "profile")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) putProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	var p store.Profile
	if !readJSON(w, r, &p) {
		return
	}
	if !p.Public {
		p.ShowProjects = false
	}
	if err := s.store.SetProfile(r.Context(), u.ID, p); err != nil {
		s.fail(w, err, "profile")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

var errNotPublic = errors.New("not public")

// publicUser resolves a username whose owner made their profile public.
// Private and unknown users look the same from outside.
func (s *Server) publicUser(r *http.Request) (store.User, store.Profile, error) {
	u, _, err := s.store.UserForLogin(r.Context(), r.PathValue("user"))
	if err != nil {
		return store.User{}, store.Profile{}, errNotPublic
	}
	p, err := s.store.Profile(r.Context(), u.ID)
	if err != nil {
		return store.User{}, store.Profile{}, err
	}
	if !p.Public {
		return store.User{}, store.Profile{}, errNotPublic
	}
	return u, p, nil
}

// publicRange is the last n days ending today, in the visitor's timezone
// when they send one.
func publicRange(r *http.Request, def int) (dateRange, int) {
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
	loc := time.Local
	if tz := r.URL.Query().Get("timezone"); tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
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
	rg, days := publicRange(r, 30)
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
	if p.ShowProjects {
		resp["projects"] = heartbeat.Breakdown(projects, total)
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, resp)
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
	rg, days := publicRange(r, 30)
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
