package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// More of WakaTime's read API, so dashboards, README widgets and editor
// features that call these work against TimeCodin unchanged.

// statsRanges maps WakaTime's range names to a number of days back.
var statsRanges = map[string]int{
	"last_7_days":   7,
	"last_30_days":  30,
	"last_6_months": 183,
	"last_year":     365,
	"all_time":      0,
}

type wakaItem struct {
	Name         string  `json:"name"`
	TotalSeconds float64 `json:"total_seconds"`
	Percent      float64 `json:"percent"`
	Digital      string  `json:"digital"`
	Text         string  `json:"text"`
	Hours        int     `json:"hours"`
	Minutes      int     `json:"minutes"`
}

func wakaItems(in []heartbeat.Item) []wakaItem {
	out := make([]wakaItem, 0, len(in))
	for _, it := range in {
		s := int(it.TotalSeconds)
		out = append(out, wakaItem{it.Name, it.TotalSeconds, it.Percent, digital(it.TotalSeconds), humanText(it.TotalSeconds), s / 3600, s % 3600 / 60})
	}
	return out
}

// userZone is the time zone for a user's stats: ?timezone=, then their saved
// one, then the server's.
func (s *Server) userZone(r *http.Request, userID int64) (*time.Location, bool) {
	if tz := r.URL.Query().Get("timezone"); tz != "" {
		l, err := time.LoadLocation(tz)
		return l, err == nil
	}
	if p, err := s.store.Prefs(r.Context(), userID); err == nil && p.Timezone != "" {
		if l, err := time.LoadLocation(p.Timezone); err == nil {
			return l, true
		}
	}
	return time.Local, true
}

func (s *Server) getStats(w http.ResponseWriter, r *http.Request, u store.User) {
	name := r.PathValue("range")
	if name == "" {
		name = "last_7_days"
	}
	days, ok := statsRanges[name]
	if !ok {
		writeErr(w, http.StatusBadRequest, "range must be one of last_7_days, last_30_days, last_6_months, last_year, all_time")
		return
	}
	loc, ok := s.userZone(r, u.ID)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid timezone")
		return
	}
	now := time.Now().In(loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var start time.Time
	if days > 0 {
		start = end.AddDate(0, 0, -(days - 1))
	} else {
		ps, err := s.store.ProjectSpans(r.Context(), u.ID)
		if err != nil {
			s.fail(w, err, "stats first day")
			return
		}
		first := now
		for _, p := range ps {
			if t := time.Unix(int64(p.First), 0).In(loc); t.Before(first) {
				first = t
			}
		}
		start = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
	}
	from, to := float64(start.Unix()), float64(end.AddDate(0, 0, 1).Unix())
	spans, _, err := s.activity(r.Context(), u.ID, from-s.timeout, to, s.timeout, false)
	if err != nil {
		s.fail(w, err, "stats")
		return
	}
	// Everything in range, as one big "day".
	var inRange []heartbeat.Span
	for day, sp := range heartbeat.SplitByDay(spans, loc) {
		if day >= start.Format(time.DateOnly) && day <= end.Format(time.DateOnly) {
			inRange = append(inRange, sp...)
		}
	}
	sum := heartbeat.Summarize("", inRange)
	coded := map[string]bool{}
	for day, sp := range heartbeat.SplitByDay(inRange, loc) {
		if len(sp) > 0 {
			coded[day] = true
		}
	}
	n := int(end.Sub(start).Hours()/24+0.5) + 1
	avg := sum.TotalSeconds / float64(max(1, len(coded)))
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"id":                                     strconv.FormatInt(u.ID, 10),
		"user_id":                                strconv.FormatInt(u.ID, 10),
		"username":                               u.Username,
		"range":                                  name,
		"start":                                  start.UTC().Format(time.RFC3339),
		"end":                                    end.AddDate(0, 0, 1).UTC().Format(time.RFC3339),
		"timezone":                               loc.String(),
		"timeout":                                int(s.timeout / 60),
		"status":                                 "ok",
		"is_up_to_date":                          true,
		"is_including_today":                     true,
		"percent_calculated":                     100,
		"days_including_holidays":                n,
		"days_minus_holidays":                    len(coded),
		"holidays":                               n - len(coded),
		"total_seconds":                          sum.TotalSeconds,
		"total_seconds_including_other_language": sum.TotalSeconds,
		"human_readable_total":                   humanText(sum.TotalSeconds),
		"daily_average":                          avg,
		"human_readable_daily_average":           humanText(avg),
		"projects":                               wakaItems(sum.Projects),
		"languages":                              wakaItems(sum.Languages),
		"editors":                                wakaItems(sum.Editors),
		"operating_systems":                      wakaItems(sum.OperatingSystems),
		"categories":                             wakaItems(sum.Categories),
		"machines":                               wakaItems(sum.Machines),
	}})
}

func (s *Server) getAllTime(w http.ResponseWriter, r *http.Request, u store.User) {
	now := time.Now()
	spans, _, err := s.activity(r.Context(), u.ID, 0, float64(now.Unix())+1, s.timeout, false)
	if err != nil {
		s.fail(w, err, "all time")
		return
	}
	var total float64
	first := now
	for _, sp := range spans {
		total += sp.Duration
		if t := time.Unix(int64(sp.Start), 0); t.Before(first) {
			first = t
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"total_seconds":      total,
		"text":               humanText(total),
		"decimal":            strconv.FormatFloat(total/3600, 'f', 2, 64),
		"digital":            digital(total),
		"daily_average":      total / max(1, now.Sub(first).Hours()/24),
		"is_up_to_date":      true,
		"percent_calculated": 100,
		"timeout":            int(s.timeout / 60),
		"range": map[string]any{
			"start":      first.UTC().Format(time.RFC3339),
			"start_date": first.Format(time.DateOnly),
			"end":        now.UTC().Format(time.RFC3339),
			"end_date":   now.Format(time.DateOnly),
		},
	}})
}

// getWakaProjects lists projects as the user's rules show them, with when
// each was first and last worked on. ?q= filters by name.
func (s *Server) getWakaProjects(w http.ResponseWriter, r *http.Request, u store.User) {
	raw, err := s.store.ProjectSpans(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "projects")
		return
	}
	rules, err := s.userRules(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "projects rules")
		return
	}
	merged := map[string]*store.ProjectSpan{}
	for _, p := range raw {
		name, ok := rules.Project(p.Name)
		if !ok {
			continue
		}
		if m := merged[name]; m != nil {
			m.First, m.Last = min(m.First, p.First), max(m.Last, p.Last)
			continue
		}
		merged[name] = &store.ProjectSpan{Name: name, First: p.First, Last: p.Last}
	}
	q := strings.ToLower(r.URL.Query().Get("q"))
	out := []map[string]any{}
	for _, p := range merged {
		if q != "" && !strings.Contains(strings.ToLower(p.Name), q) {
			continue
		}
		last := time.Unix(int64(p.Last), 0).UTC()
		out = append(out, map[string]any{
			"id":                               p.Name,
			"name":                             p.Name,
			"created_at":                       time.Unix(int64(p.First), 0).UTC().Format(time.RFC3339),
			"first_heartbeat_at":               time.Unix(int64(p.First), 0).UTC().Format(time.RFC3339),
			"last_heartbeat_at":                last.Format(time.RFC3339),
			"human_readable_last_heartbeat_at": ago(last),
			"has_public_url":                   false,
			"badge":                            nil,
			"color":                            nil,
			"repository":                       nil,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["last_heartbeat_at"].(string) > out[j]["last_heartbeat_at"].(string)
	})
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// getLeaders ranks the last 7 days of everyone with a public profile; no one
// else ever appears. ?language= limits it to one language.
func (s *Server) getLeaders(w http.ResponseWriter, r *http.Request) {
	me, ok := s.authenticateEditor(w, r)
	if !ok {
		return
	}
	users, err := s.store.PublicUsers(r.Context())
	if err != nil {
		s.fail(w, err, "leaders")
		return
	}
	lang := strings.ToLower(r.URL.Query().Get("language"))
	end := time.Now()
	from := float64(end.AddDate(0, 0, -7).Unix())
	type row struct {
		user  store.PublicUser
		total float64
		langs []heartbeat.Item
	}
	var rows []row
	for _, pu := range users {
		spans, _, err := s.activity(r.Context(), pu.ID, from, float64(end.Unix()), s.timeout, false)
		if err != nil {
			s.fail(w, err, "leaders spans")
			return
		}
		langTotals := map[string]float64{}
		var total float64
		for _, sp := range spans {
			// Clip to the window.
			d := sp.Start + sp.Duration - max(sp.Start, from)
			if d <= 0 {
				continue
			}
			langTotals[sp.Language] += d
			if lang == "" || strings.ToLower(sp.Language) == lang {
				total += d
			}
		}
		if total > 0 {
			var all float64
			for _, v := range langTotals {
				all += v
			}
			rows = append(rows, row{pu, total, heartbeat.Breakdown(langTotals, all)})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].total > rows[j].total })
	data := make([]map[string]any, 0, len(rows))
	var mine any
	for i, rw := range rows {
		langs := rw.langs
		if len(langs) > 5 {
			langs = langs[:5]
		}
		entry := map[string]any{
			"rank": i + 1,
			"running_total": map[string]any{
				"total_seconds":                rw.total,
				"human_readable_total":         humanText(rw.total),
				"daily_average":                rw.total / 7,
				"human_readable_daily_average": humanText(rw.total / 7),
				"languages":                    wakaItems(langs),
			},
			"user": map[string]any{"id": strconv.FormatInt(rw.user.ID, 10), "username": rw.user.Username, "display_name": rw.user.Username},
		}
		data = append(data, entry)
		if rw.user.ID == me.ID {
			mine = entry
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":         data,
		"current_user": mine,
		"language":     r.URL.Query().Get("language"),
		"range":        map[string]any{"start_date": end.AddDate(0, 0, -7).Format(time.DateOnly), "end_date": end.Format(time.DateOnly), "name": "last_7_days"},
		"page":         1,
		"total_pages":  1,
	})
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 2*time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " minutes ago"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " hours ago"
	default:
		return strconv.Itoa(int(d.Hours()/24)) + " days ago"
	}
}
