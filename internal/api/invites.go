package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

func (s *Server) inviteRoutes(mux *http.ServeMux) {
	h := s.withOrg
	mux.HandleFunc("GET /api/orgs/{org}/invites", h(store.RoleAdmin, s.listInvites))
	mux.HandleFunc("POST /api/orgs/{org}/invites", h(store.RoleAdmin, s.createInvite))
	mux.HandleFunc("DELETE /api/orgs/{org}/invites/{id}", h(store.RoleAdmin, s.deleteInvite))
	mux.HandleFunc("GET /api/invites/{token}", s.peekInvite)
	mux.HandleFunc("POST /api/invites/{token}/accept", s.signedIn(s.acceptInvite))

	mux.HandleFunc("GET /api/orgs/{org}/me", h(store.RoleMember, s.getMembership))
	mux.HandleFunc("PUT /api/orgs/{org}/me", h(store.RoleMember, s.putMembership))
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	invs, err := s.store.Invites(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "invites")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": invs})
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, actor store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "a personal organization has a single member; create a shared organization instead")
		return
	}
	var in struct {
		Role    store.Role `json:"role"`
		Days    int        `json:"days"`
		MaxUses int        `json:"max_uses"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role == "" {
		in.Role = store.RoleMember
	}
	if in.Role != store.RoleMember && in.Role != store.RoleAdmin {
		writeErr(w, http.StatusBadRequest, "an invite can make members or admins")
		return
	}
	if in.Role.Rank() >= actor.Rank() && actor != store.RoleOwner {
		writeErr(w, http.StatusForbidden, "you cannot grant a role equal to or above your own")
		return
	}
	if in.Days == 0 {
		in.Days = 7
	}
	if in.Days < 1 || in.Days > 30 || in.MaxUses < 0 || in.MaxUses > 1000 {
		writeErr(w, http.StatusBadRequest, "an invite lasts 1 to 30 days and allows up to 1000 uses (0 for no limit)")
		return
	}
	inv, tok, err := s.store.CreateInvite(r.Context(), org.ID, u.ID, in.Role, time.Duration(in.Days)*24*time.Hour, in.MaxUses)
	if err != nil {
		s.fail(w, err, "invite")
		return
	}
	inv.CreatedBy = u.Username
	uses := "unlimited uses"
	if in.MaxUses > 0 {
		uses = fmt.Sprintf("%d uses", in.MaxUses)
	}
	s.audit(r, org.ID, u, "invite.create", "", fmt.Sprintf("%s, %d days, %s", in.Role, in.Days, uses))
	writeJSON(w, http.StatusCreated, map[string]any{"invite": inv, "token": tok})
}

func (s *Server) deleteInvite(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, _ store.Role) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "invite not found")
		return
	}
	if err := s.store.DeleteInvite(r.Context(), org.ID, id); err != nil {
		s.fail(w, err, "invite")
		return
	}
	s.audit(r, org.ID, u, "invite.revoke", "", "")
	w.WriteHeader(http.StatusNoContent)
}

// peekInvite tells the join page which organization a link is for, before
// the visitor signs in. It reveals only the name.
func (s *Server) peekInvite(w http.ResponseWriter, r *http.Request) {
	inv, err := s.store.InviteByToken(r.Context(), r.PathValue("token"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "this invite link is not valid")
		return
	}
	resp := map[string]any{"role": inv.Role, "expires_at": inv.ExpiresAt, "invited_by": inv.CreatedBy, "usable": err == nil}
	if err != nil {
		if !errors.Is(err, store.ErrInviteExpired) && !errors.Is(err, store.ErrInviteUsedUp) {
			s.fail(w, err, "invite")
			return
		}
		resp["reason"] = err.Error()
	}
	if org, err := s.orgByID(r, inv.OrgID); err == nil {
		resp["org"] = map[string]any{"name": org.Name, "slug": org.Slug}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request, u store.User) {
	inv, joined, err := s.store.AcceptInvite(r.Context(), r.PathValue("token"), u.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "this invite link is not valid")
		return
	case errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteUsedUp):
		writeErr(w, http.StatusGone, err.Error())
		return
	case err != nil:
		s.fail(w, err, "invite")
		return
	}
	org, err := s.orgByID(r, inv.OrgID)
	if err != nil {
		s.fail(w, err, "organization")
		return
	}
	if joined {
		s.audit(r, org.ID, u, "member.join", "", string(inv.Role))
	}
	writeJSON(w, http.StatusOK, map[string]any{"org": map[string]any{"name": org.Name, "slug": org.Slug}, "joined": joined})
}

func (s *Server) orgByID(r *http.Request, id int64) (store.Org, error) {
	return s.store.OrgByID(r.Context(), id)
}

func (s *Server) getMembership(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	out, err := s.store.LeaderboardOptOuts(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "membership")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"role": role, "on_leaderboard": !out[u.ID]})
}

func (s *Server) putMembership(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	var in struct {
		OnLeaderboard bool `json:"on_leaderboard"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.store.SetLeaderboardOptOut(r.Context(), org.ID, u.ID, !in.OnLeaderboard); err != nil {
		s.fail(w, err, "membership")
		return
	}
	s.getMembership(w, r, u, org, role)
}
