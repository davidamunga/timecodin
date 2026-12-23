package api

import (
	"net/http"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Times are stored as seconds since 1970, which are the same everywhere. A
// zone only decides where days and weeks begin, and that is up to the person
// whose time it is, never to where the server stands.

// zoneFor is the zone for what someone asked for: ?timezone=, then the one
// their browser saved, then the server's. It answers the request itself when
// the zone they sent doesn't exist.
func (s *Server) zoneFor(w http.ResponseWriter, r *http.Request, userID int64) (*time.Location, bool) {
	if tz := r.URL.Query().Get("timezone"); tz != "" {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid timezone")
		}
		return loc, err == nil
	}
	return s.savedZone(r, userID), true
}

func (s *Server) savedZone(r *http.Request, userID int64) *time.Location {
	if p, err := s.store.Prefs(r.Context(), userID); err == nil && p.Timezone != "" {
		return zoneOf(p.Timezone)
	}
	return time.Local
}

// putTimezone remembers where someone is. The dashboard sends it when it
// differs from what is saved, for emails, editors and public pages, which
// can't ask a browser.
func (s *Server) putTimezone(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Timezone string `json:"timezone"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil || in.Timezone == "" || in.Timezone == "Local" || len(in.Timezone) > 64 {
		writeErr(w, http.StatusBadRequest, "invalid timezone")
		return
	}
	if err := s.store.SetTimezone(r.Context(), u.ID, in.Timezone); err != nil {
		s.fail(w, err, "timezone")
		return
	}
	s.forgetInsights(u.ID)
	w.WriteHeader(http.StatusNoContent)
}
