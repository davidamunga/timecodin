package api

import (
	"errors"
	"net/http"

	"github.com/davidamunga/timecodin/internal/store"
)

// Account routes act on the signed-in user: their API key, password,
// sessions, and the account itself.
func (s *Server) accountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account", s.signedIn(s.getAccount))
	mux.HandleFunc("POST /api/account/key", s.signedIn(s.rotateKey))
	mux.HandleFunc("PUT /api/account/password", s.signedIn(s.changePassword))
	mux.HandleFunc("POST /api/account/sessions/revoke", s.signedIn(s.revokeSessions))
	mux.HandleFunc("GET /api/account/sessions", s.signedIn(s.listSessions))
	mux.HandleFunc("DELETE /api/account/sessions/{id}", s.signedIn(s.deleteSessionByID))
	mux.HandleFunc("DELETE /api/account", s.signedIn(s.deleteAccount))
}

func (s *Server) signedIn(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u, ok := s.authenticate(w, r); ok {
			next(w, r, u)
		}
	}
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request, u store.User) {
	_, hash, err := s.store.UserForLogin(r.Context(), u.Username)
	if err != nil {
		s.fail(w, err, "account")
		return
	}
	email, err := s.store.UserEmail(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "account")
		return
	}
	mp, err := s.store.MailPrefs(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "account")
		return
	}
	var bounced string
	if email.Email != "" {
		if bounced, _, err = s.store.Bounce(r.Context(), email.Email); err != nil {
			s.fail(w, err, "account")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"username": u.Username, "has_password": hash != "", "email": email, "can_email": s.cfg.Mail != nil,
		"weekly_report": mp.Weekly, "bounced": bounced})
}

func (s *Server) rotateKey(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, r, u, body.Password) {
		return
	}
	key, err := s.store.RotateAPIKey(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "account")
		return
	}
	s.secured(r, u, "key.new", "")
	s.notify(r, u.ID, "new API key", "A new account API key was made. The old one stopped working.")
	writeJSON(w, http.StatusOK, map[string]any{"api_key": key})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if n := len(body.New); n < 8 || n > 72 {
		writeErr(w, http.StatusBadRequest, "password must be 8-72 characters")
		return
	}
	if !s.confirmPassword(w, r, u, body.Current) {
		return
	}
	hash, err := s.hashPassword(r.Context(), body.New)
	if errors.Is(err, errBusy) {
		writeBusy(w)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not set password")
		return
	}
	if err := s.store.SetPassword(r.Context(), u.ID, hash); err != nil {
		s.fail(w, err, "account")
		return
	}
	// Anyone who knew the old password is signed out; this browser stays in.
	_ = s.store.DeleteOtherSessions(r.Context(), u.ID, currentSession(r))
	s.secured(r, u, "password.change", "")
	s.notify(r, u.ID, "password changed", "Your password was changed, and every other device was signed out.")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) revokeSessions(w http.ResponseWriter, r *http.Request, u store.User) {
	if err := s.store.DeleteOtherSessions(r.Context(), u.ID, currentSession(r)); err != nil {
		s.fail(w, err, "sessions")
		return
	}
	s.own(r, u, "signout.others")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"` // must repeat the username
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Confirm != u.Username {
		writeErr(w, http.StatusBadRequest, "type your username to confirm")
		return
	}
	if !s.confirmPassword(w, r, u, body.Password) {
		return
	}
	orgs, err := s.store.OrgsForUser(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "account")
		return
	}
	// A shared organization must not be left without an owner.
	var personal *store.Org
	for _, o := range orgs {
		if o.Personal {
			personal = &o.Org
			continue
		}
		if o.Role != store.RoleOwner {
			continue
		}
		members, err := s.store.Members(r.Context(), o.ID)
		if err != nil {
			s.fail(w, err, "account")
			return
		}
		owners := 0
		for _, m := range members {
			if m.Role == store.RoleOwner {
				owners++
			}
		}
		if owners == 1 {
			writeErr(w, http.StatusConflict, "you are the only owner of "+o.Name+": make someone else an owner or delete it first")
			return
		}
	}
	if personal != nil {
		if err := s.store.DeleteOrg(r.Context(), personal.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			s.fail(w, err, "account")
			return
		}
	}
	if err := s.store.DeleteUser(r.Context(), u.ID); err != nil {
		s.fail(w, err, "account")
		return
	}
	s.forgetInsights(u.ID)
	s.secured(r, store.User{Username: u.Username}, "account.delete", "")
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	w.WriteHeader(http.StatusNoContent)
}

func currentSession(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request, u store.User) {
	list, err := s.store.Sessions(r.Context(), u.ID, sessionToken(r))
	if err != nil {
		s.fail(w, err, "sessions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) deleteSessionByID(w http.ResponseWriter, r *http.Request, u store.User) {
	switch err := s.store.DeleteSessionByID(r.Context(), u.ID, r.PathValue("id")); {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "That sign-in has already ended.")
	case err != nil:
		s.fail(w, err, "sessions")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
