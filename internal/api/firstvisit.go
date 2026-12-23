package api

import (
	"crypto/subtle"
	"errors"
	"net/http"

	"github.com/davidamunga/timecodin/internal/store"
)

// FirstVisit signs in the person who started a new server: its link, printed
// where only they can read it, holds the token. It works once, and only
// while the account has no password.
type FirstVisit struct {
	UserID int64
	Token  string
}

func (s *Server) startFirstVisit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	gone := func() {
		writeErr(w, http.StatusGone, "This link has been used, or the server has started again since. Its newest link is where you started it.")
	}
	first := s.firstVisit.Load()
	if first == nil || subtle.ConstantTimeCompare([]byte(in.Token), []byte(first.Token)) != 1 {
		gone()
		return
	}
	u, err := s.store.UserByID(r.Context(), first.UserID)
	if errors.Is(err, store.ErrNotFound) {
		gone()
		return
	}
	if err != nil {
		s.fail(w, err, "first visit")
		return
	}
	locked, err := store.LockedOut(r.Context(), s.store, u)
	if err != nil {
		s.fail(w, err, "first visit")
		return
	}
	// Two people following it at once: only one gets in.
	if !locked || !s.firstVisit.CompareAndSwap(first, nil) {
		gone()
		return
	}
	s.finishLogin(w, r, u, false)
}
