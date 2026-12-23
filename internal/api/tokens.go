package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/davidamunga/timecodin/internal/store"
)

const maxTokens = 25

func (s *Server) tokenRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account/tokens", s.signedIn(s.listTokens))
	mux.HandleFunc("POST /api/account/tokens", s.signedIn(s.createToken))
	mux.HandleFunc("DELETE /api/account/tokens/{id}", s.signedIn(s.deleteToken))
}

// readOnlyToken lets a read-only token read, and nothing else. It also keeps
// it away from the account's secrets: the API key, tokens, sign-in methods.
func readOnlyToken(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusForbidden, "This token is read-only")
		return false
	}
	p := r.URL.Path
	private := p == "/api/account" || strings.HasPrefix(p, "/api/account/") || strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/admin")
	if private && p != "/api/account/export" {
		writeErr(w, http.StatusForbidden, "Read-only tokens can’t open account settings")
		return false
	}
	return true
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request, u store.User) {
	list, err := s.store.Tokens(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "tokens")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.isDemo(u) {
		writeErr(w, http.StatusForbidden, "The demo account is read-only. Sign up to try changes.")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) || !s.confirmed(w, r, u, "") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 60 {
		writeErr(w, http.StatusBadRequest, "Give the token a name of up to 60 characters")
		return
	}
	list, err := s.store.Tokens(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "tokens")
		return
	}
	if len(list) >= maxTokens {
		writeErr(w, http.StatusConflict, "You have 25 tokens. Revoke one first.")
		return
	}
	tok, t, err := s.store.CreateToken(r.Context(), u.ID, in.Name)
	if err != nil {
		s.fail(w, err, "create token")
		return
	}
	s.secured(r, u, "token.new", "")
	s.notify(r, u.ID, "new read-only token", fmt.Sprintf("A read-only token named %q was made. It can read your coding time and export your data.", t.Name))
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "data": t})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request, u store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err := s.store.DeleteToken(r.Context(), u.ID, id); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	} else if err != nil {
		s.fail(w, err, "delete token")
		return
	}
	s.secured(r, u, "token.remove", "")
	w.WriteHeader(http.StatusNoContent)
}
