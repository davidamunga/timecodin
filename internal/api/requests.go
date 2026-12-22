package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Asking someone to join by username. Members of an organization can see each
// other's coding time, so the person has to say yes first: otherwise anyone
// could make an organization, add a stranger and read their time.

const (
	asksMax    = 30 // people one account may ask...
	asksWindow = time.Hour
)

func (s *Server) requestRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/orgs/{org}/requests", s.withOrg(store.RoleAdmin, s.listOrgRequests))
	mux.HandleFunc("DELETE /api/orgs/{org}/requests/{username}", s.withOrg(store.RoleAdmin, s.withdrawRequest))
	mux.HandleFunc("GET /api/account/requests", s.signedIn(s.listMyRequests))
	mux.HandleFunc("POST /api/account/requests/{org}/accept", s.signedIn(s.acceptRequest))
	mux.HandleFunc("DELETE /api/account/requests/{org}", s.signedIn(s.declineRequest))
}

func (s *Server) listOrgRequests(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	list, err := s.store.OrgJoinRequests(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "requests")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) withdrawRequest(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, _ store.Role) {
	name := strings.ToLower(r.PathValue("username"))
	uid, err := s.store.UserIDByUsername(r.Context(), name)
	if err == nil {
		err = s.store.DropJoinRequest(r.Context(), org.ID, uid)
	}
	if err != nil {
		s.fail(w, err, "request")
		return
	}
	s.audit(r, org.ID, u, "member.unask", name, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listMyRequests(w http.ResponseWriter, r *http.Request, u store.User) {
	list, err := s.store.UserJoinRequests(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "requests")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) acceptRequest(w http.ResponseWriter, r *http.Request, u store.User) {
	org, err := s.store.OrgBySlug(r.Context(), r.PathValue("org"))
	if err != nil {
		s.fail(w, err, "request")
		return
	}
	role, err := s.store.AcceptJoinRequest(r.Context(), org.ID, u.ID)
	if err != nil {
		s.fail(w, err, "request")
		return
	}
	s.audit(r, org.ID, u, "member.join", "", string(role))
	writeJSON(w, http.StatusOK, map[string]any{"org": map[string]any{"name": org.Name, "slug": org.Slug}, "role": role})
}

func (s *Server) declineRequest(w http.ResponseWriter, r *http.Request, u store.User) {
	org, err := s.store.OrgBySlug(r.Context(), r.PathValue("org"))
	if err == nil {
		err = s.store.DropJoinRequest(r.Context(), org.ID, u.ID)
	}
	if err != nil {
		s.fail(w, err, "request")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// askMember handles POST /members once the role and username are checked.
func (s *Server) askMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, uid int64, name string, role store.Role) {
	if _, err := s.store.MemberRole(r.Context(), org.ID, uid); err == nil {
		writeErr(w, http.StatusConflict, "already a member")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err, "member")
		return
	}
	if !s.asks.try(itoa64(u.ID)) {
		writeErr(w, http.StatusTooManyRequests, "That’s a lot of people at once. Try again in an hour, or share an invite link.")
		return
	}
	if err := s.store.AskToJoin(r.Context(), org.ID, uid, u.ID, role); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "already asked, waiting for their answer")
			return
		}
		s.fail(w, err, "member")
		return
	}
	s.audit(r, org.ID, u, "member.ask", name, string(role))
	writeJSON(w, http.StatusCreated, map[string]any{"pending": true})
}
