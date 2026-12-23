package api

import (
	"encoding/csv"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// getOrgReport is a time report for spreadsheets and invoices: one row per
// day, member and project, in hours. It shows only the members the summaries
// show, and leaves out those who opted out of the leaderboard (other than you).
func (s *Server) getOrgReport(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	rg, ok := s.parseRange(w, r, u)
	if !ok {
		return
	}
	members, _, err := s.visibleMembers(r, u, org, role)
	if err != nil {
		s.fail(w, err, "report members")
		return
	}
	optOut, err := s.store.LeaderboardOptOuts(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "report opt-outs")
		return
	}
	timeout := float64(org.Settings.TimeoutMinutes * 60)
	lo, hi := rg.start.Format(time.DateOnly), rg.end.Format(time.DateOnly)

	type row struct {
		date, member, project string
		secs                  float64
	}
	var rows []row
	for _, m := range members {
		if optOut[m.UserID] && m.UserID != u.ID {
			continue
		}
		spans, err := s.userSpans(r.Context(), m.UserID, rg, timeout)
		if err != nil {
			s.fail(w, err, "report spans")
			return
		}
		for day, daySpans := range heartbeat.SplitByDay(spans, rg.loc) {
			if day < lo || day > hi {
				continue
			}
			byProject := map[string]float64{}
			for _, sp := range daySpans {
				byProject[sp.Project] += sp.Duration
			}
			for p, secs := range byProject {
				if p == "" {
					p = "Unknown"
				}
				rows = append(rows, row{day, m.Username, p, secs})
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.date != b.date {
			return a.date < b.date
		}
		if a.member != b.member {
			return a.member < b.member
		}
		return a.project < b.project
	})

	name := org.Slug + "-" + lo + "-to-" + hi + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"date", "member", "project", "hours", "minutes"})
	for _, rw := range rows {
		cw.Write([]string{rw.date, rw.member, safeCell(rw.project), strconv.FormatFloat(rw.secs/3600, 'f', 2, 64), strconv.Itoa(int(rw.secs/60 + 0.5))})
	}
	cw.Flush()
}

// safeCell stops a spreadsheet from treating a project name as a formula.
func safeCell(v string) string {
	if v != "" && (v[0] == '=' || v[0] == '+' || v[0] == '-' || v[0] == '@' || v[0] == '\t' || v[0] == '\r') {
		return "'" + v
	}
	return v
}
