package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/davidamunga/timecodin/internal/store"
)

// Organizations, members, teams and folders.
//
// Permissions by org role:
//   - member: read the org, its members, visible teams and folders
//   - admin:  manage members (not owners), teams, folders and settings
//   - owner:  everything, including owners and deleting the org
//
// A user who is not in an org gets 404, never 403, so slugs cannot be probed.

type orgHandler func(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role)

func (s *Server) orgRoutes(mux *http.ServeMux) {
	h := s.withOrg
	mux.HandleFunc("GET /api/orgs", s.listOrgs)
	mux.HandleFunc("POST /api/orgs", s.createOrg)
	mux.HandleFunc("GET /api/projects", s.listProjects)

	mux.HandleFunc("GET /api/orgs/{org}", h(store.RoleMember, s.getOrg))
	mux.HandleFunc("PATCH /api/orgs/{org}", h(store.RoleAdmin, s.patchOrg))
	mux.HandleFunc("DELETE /api/orgs/{org}", h(store.RoleOwner, s.deleteOrg))
	mux.HandleFunc("GET /api/orgs/{org}/summaries", h(store.RoleMember, s.getOrgSummaries))
	mux.HandleFunc("GET /api/orgs/{org}/projects/{project}", h(store.RoleMember, s.getOrgProject))
	mux.HandleFunc("GET /api/orgs/{org}/report.csv", h(store.RoleMember, s.getOrgReport))

	mux.HandleFunc("GET /api/orgs/{org}/members", h(store.RoleMember, s.listMembers))
	mux.HandleFunc("POST /api/orgs/{org}/members", h(store.RoleAdmin, s.addMember))
	mux.HandleFunc("PATCH /api/orgs/{org}/members/{username}", h(store.RoleAdmin, s.patchMember))
	mux.HandleFunc("DELETE /api/orgs/{org}/members/{username}", h(store.RoleMember, s.removeMember))

	mux.HandleFunc("GET /api/orgs/{org}/teams", h(store.RoleMember, s.listTeams))
	mux.HandleFunc("POST /api/orgs/{org}/teams", h(store.RoleAdmin, s.createTeam))
	mux.HandleFunc("GET /api/orgs/{org}/teams/{team}", h(store.RoleMember, s.getTeam))
	mux.HandleFunc("PATCH /api/orgs/{org}/teams/{team}", h(store.RoleMember, s.patchTeam))
	mux.HandleFunc("DELETE /api/orgs/{org}/teams/{team}", h(store.RoleAdmin, s.deleteTeam))
	mux.HandleFunc("POST /api/orgs/{org}/teams/{team}/members", h(store.RoleMember, s.addTeamMember))
	mux.HandleFunc("DELETE /api/orgs/{org}/teams/{team}/members/{username}", h(store.RoleMember, s.removeTeamMember))

	mux.HandleFunc("GET /api/orgs/{org}/folders", h(store.RoleMember, s.listFolders))
	mux.HandleFunc("POST /api/orgs/{org}/folders", h(store.RoleAdmin, s.createFolder))
	mux.HandleFunc("PATCH /api/orgs/{org}/folders/{id}", h(store.RoleAdmin, s.patchFolder))
	mux.HandleFunc("DELETE /api/orgs/{org}/folders/{id}", h(store.RoleAdmin, s.deleteFolder))
	mux.HandleFunc("PUT /api/orgs/{org}/folders/{id}/projects", h(store.RoleAdmin, s.setFolderProjects))
}

// withOrg authenticates, loads the {org} and enforces a minimum role.
func (s *Server) withOrg(min store.Role, next orgHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		org, err := s.store.OrgBySlug(r.Context(), r.PathValue("org"))
		if err != nil {
			writeErr(w, http.StatusNotFound, "organization not found")
			return
		}
		role, err := s.store.MemberRole(r.Context(), org.ID, u.ID)
		if err != nil {
			writeErr(w, http.StatusNotFound, "organization not found")
			return
		}
		if role.Rank() < min.Rank() {
			writeErr(w, http.StatusForbidden, "you need the "+string(min)+" role for this")
			return
		}
		if min.Rank() >= store.RoleAdmin.Rank() && !s.adminReady(w, r, u, org) {
			return
		}
		next(w, r, u, org, role)
	}
}

// adminReady holds admins to the organization's two-step rule. Routes open to
// members call it too, before doing something there that only an admin may. It
// writes the error itself.
func (s *Server) adminReady(w http.ResponseWriter, r *http.Request, u store.User, org store.Org) bool {
	if !org.Settings.AdminsNeed2FA {
		return true
	}
	on, err := s.hasSecondStep(r, u.ID)
	if err != nil {
		s.fail(w, err, "2fa")
		return false
	}
	if !on {
		writeJSON(w, http.StatusForbidden, map[string]any{"need_2fa": true,
			"error": org.Name + " asks admins to sign in with two steps. Turn on two-step sign-in or add a passkey on your account page first."})
	}
	return on
}

// maxOwnedOrgs is how many shared organizations one account may own.
const maxOwnedOrgs = 20

// readJSON enforces a JSON content type (so a cross-site form cannot drive
// cookie-authenticated writes) and a small body.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "content-type must be application/json")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func (s *Server) fail(w http.ResponseWriter, err error, what string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, what+" not found")
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, what+" already exists")
	case errors.Is(err, store.ErrForbidden):
		writeErr(w, http.StatusConflict, "an organization needs at least one owner")
	default:
		s.log.Error("store error", "what", what, "err", err)
		writeErr(w, http.StatusInternalServerError, "something went wrong")
	}
}

func validName(w http.ResponseWriter, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if n := len([]rune(name)); n < 1 || n > 64 {
		writeErr(w, http.StatusBadRequest, "name must be 1-64 characters")
		return "", false
	}
	return name, true
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	return s
}

// ---- organizations ----

func (s *Server) listOrgs(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	orgs, err := s.store.OrgsForUser(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "organizations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": orgs})
}

func (s *Server) createOrg(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	var in struct{ Slug, Name string }
	if !readJSON(w, r, &in) {
		return
	}
	name, ok := validName(w, in.Name)
	if !ok {
		return
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug == "" {
		slug = slugify(name)
	}
	if !store.ValidSlug(slug) {
		writeErr(w, http.StatusBadRequest, "slug must be 3-32 chars: lowercase letters, digits, - or _")
		return
	}
	if s.adminName(slug) {
		writeErr(w, http.StatusConflict, "that slug is taken") // it is that admin's own
		return
	}
	have, err := s.store.OrgsForUser(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "organizations")
		return
	}
	owned := 0
	for _, o := range have {
		if !o.Personal && o.Role == store.RoleOwner {
			owned++
		}
	}
	if owned >= maxOwnedOrgs {
		writeErr(w, http.StatusConflict, "You own 20 organizations, the most one account can. Delete one first.")
		return
	}
	org, err := s.store.CreateOrg(r.Context(), u, slug, name)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "that slug is taken")
		return
	}
	if err != nil {
		s.fail(w, err, "organization")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"org": org, "role": store.RoleOwner})
}

func (s *Server) getOrg(w http.ResponseWriter, _ *http.Request, _ store.User, org store.Org, role store.Role) {
	writeJSON(w, http.StatusOK, map[string]any{"org": org, "role": role})
}

func (s *Server) patchOrg(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	var in struct {
		Name     *string            `json:"name"`
		Settings *store.OrgSettings `json:"settings"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		n, ok := validName(w, *in.Name)
		if !ok {
			return
		}
		in.Name = &n
	}
	if in.Settings != nil {
		if err := in.Settings.Validate(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if in.Settings.AdminsNeed2FA != org.Settings.AdminsNeed2FA && !s.confirmed(w, r, u, "") {
			return
		}
		if in.Settings.AdminsNeed2FA && !org.Settings.AdminsNeed2FA {
			// Whoever turns it on must meet it, or they'd lock themselves out.
			on, err := s.hasSecondStep(r, u.ID)
			if err != nil {
				s.fail(w, err, "2fa")
				return
			}
			if !on {
				writeErr(w, http.StatusConflict, "Turn on two-step sign-in or add a passkey for yourself first.")
				return
			}
		}
	}
	if err := s.store.UpdateOrg(r.Context(), org.ID, in.Name, in.Settings); err != nil {
		s.fail(w, err, "organization")
		return
	}
	if in.Name != nil && *in.Name != org.Name {
		s.audit(r, org.ID, u, "org.rename", "", org.Name+" → "+*in.Name)
	}
	if in.Settings != nil {
		if d := settingsChanges(org.Settings, *in.Settings); d != "" {
			s.audit(r, org.ID, u, "org.settings", "", d)
		}
	}
	updated, _ := s.store.OrgBySlug(r.Context(), org.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"org": updated, "role": role})
}

func (s *Server) deleteOrg(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, _ store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "a personal organization cannot be deleted")
		return
	}
	if !s.confirmed(w, r, u, "") {
		return
	}
	if err := s.store.DeleteOrg(r.Context(), org.ID); err != nil {
		s.fail(w, err, "organization")
		return
	}
	// Its own log went with it.
	s.event(r, store.Event{Kind: store.EventSecurity, UserID: u.ID, Actor: u.Username, Action: "org.delete", Target: org.Slug})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	ps, err := s.shownProjects(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "projects")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": ps})
}

// ---- members ----

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	ms, err := s.store.Members(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "members")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": ms})
}

// addMember asks someone to join (see requests.go).
func (s *Server) addMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, actor store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "a personal organization has a single member; create a shared organization instead")
		return
	}
	var in struct {
		Username string     `json:"username"`
		Role     store.Role `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role == "" {
		in.Role = store.RoleMember
	}
	if !in.Role.Valid() {
		writeErr(w, http.StatusBadRequest, "role must be owner, admin or member")
		return
	}
	if in.Role.Rank() >= actor.Rank() && actor != store.RoleOwner {
		writeErr(w, http.StatusForbidden, "you cannot grant a role equal to or above your own")
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	uid, err := s.store.UserIDByUsername(r.Context(), name)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "no user with that username")
		return
	}
	if err != nil {
		s.fail(w, err, "user")
		return
	}
	s.askMember(w, r, u, org, uid, name, in.Role)
}

func (s *Server) patchMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, actor store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "roles cannot change in a personal organization")
		return
	}
	var in struct {
		Role store.Role `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !in.Role.Valid() {
		writeErr(w, http.StatusBadRequest, "role must be owner, admin or member")
		return
	}
	uid, err := s.store.UserIDByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		s.fail(w, err, "user")
		return
	}
	cur, err := s.store.MemberRole(r.Context(), org.ID, uid)
	if err != nil {
		s.fail(w, err, "member")
		return
	}
	// Only owners make admins, here as in addMember and createInvite.
	if in.Role == store.RoleAdmin && cur != in.Role && actor != store.RoleOwner {
		writeErr(w, http.StatusForbidden, "only an owner can make someone an admin")
		return
	}
	// Only owners may touch the owner role, in either direction.
	if (cur == store.RoleOwner || in.Role == store.RoleOwner) && actor != store.RoleOwner {
		writeErr(w, http.StatusForbidden, "only an owner can grant or change the owner role")
		return
	}
	if err := s.store.SetMemberRole(r.Context(), org.ID, uid, in.Role); err != nil {
		s.fail(w, err, "member")
		return
	}
	if cur != in.Role {
		s.audit(r, org.ID, u, "member.role", r.PathValue("username"), string(cur)+" → "+string(in.Role))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, actor store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "you cannot leave your personal organization")
		return
	}
	uid, err := s.store.UserIDByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		s.fail(w, err, "user")
		return
	}
	self := uid == u.ID
	cur, _ := s.store.MemberRole(r.Context(), org.ID, uid)
	if !self {
		// Removing someone else needs admin, and admins cannot remove owners.
		if actor.Rank() < store.RoleAdmin.Rank() || (cur == store.RoleOwner && actor != store.RoleOwner) {
			writeErr(w, http.StatusForbidden, "you cannot remove this member")
			return
		}
		if !s.adminReady(w, r, u, org) {
			return
		}
	}
	if err := s.store.RemoveMember(r.Context(), org.ID, uid); err != nil {
		s.fail(w, err, "member")
		return
	}
	if self {
		s.audit(r, org.ID, u, "member.leave", "", string(cur))
	} else {
		s.audit(r, org.ID, u, "member.remove", r.PathValue("username"), string(cur))
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- teams ----

// canSeeTeam: org teams are visible to all members; private ones only to
// their own members and org admins.
func (s *Server) canSeeTeam(r *http.Request, t store.Team, u store.User, role store.Role) bool {
	if t.Visibility == "org" || role.Rank() >= store.RoleAdmin.Rank() {
		return true
	}
	in, _ := s.store.IsTeamMember(r.Context(), t.ID, u.ID)
	return in
}

// canManageTeam: org admins, or a lead of that team.
func (s *Server) canManageTeam(r *http.Request, t store.Team, u store.User, role store.Role) bool {
	if role.Rank() >= store.RoleAdmin.Rank() {
		return true
	}
	ms, err := s.store.TeamMembers(r.Context(), t.ID)
	if err != nil {
		return false
	}
	for _, m := range ms {
		if m.UserID == u.ID && m.Role == "lead" {
			return true
		}
	}
	return false
}

func (s *Server) loadTeam(w http.ResponseWriter, r *http.Request, org store.Org, u store.User, role store.Role) (store.Team, bool) {
	t, err := s.store.TeamBySlug(r.Context(), org.ID, r.PathValue("team"))
	if err != nil || !s.canSeeTeam(r, t, u, role) {
		writeErr(w, http.StatusNotFound, "team not found")
		return store.Team{}, false
	}
	return t, true
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	all, err := s.store.Teams(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "teams")
		return
	}
	out := []store.Team{}
	for _, t := range all {
		if s.canSeeTeam(r, t, u, role) {
			out = append(out, t)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, _ store.Role) {
	if org.Personal {
		writeErr(w, http.StatusConflict, "teams need a shared organization")
		return
	}
	var in struct{ Slug, Name, Description string }
	if !readJSON(w, r, &in) {
		return
	}
	name, ok := validName(w, in.Name)
	if !ok {
		return
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug == "" {
		slug = slugify(name)
	}
	if !store.ValidSlug(slug) {
		writeErr(w, http.StatusBadRequest, "slug must be 3-32 chars: lowercase letters, digits, - or _")
		return
	}
	if len(in.Description) > 280 {
		writeErr(w, http.StatusBadRequest, "description is limited to 280 characters")
		return
	}
	t, err := s.store.CreateTeam(r.Context(), org.ID, slug, name, strings.TrimSpace(in.Description))
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "a team with that slug already exists")
		return
	}
	if err != nil {
		s.fail(w, err, "team")
		return
	}
	s.audit(r, org.ID, u, "team.create", t.Name, "")
	writeJSON(w, http.StatusCreated, map[string]any{"team": t})
}

func (s *Server) getTeam(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	t, ok := s.loadTeam(w, r, org, u, role)
	if !ok {
		return
	}
	ms, err := s.store.TeamMembers(r.Context(), t.ID)
	if err != nil {
		s.fail(w, err, "team")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"team": t, "members": ms, "can_manage": s.canManageTeam(r, t, u, role)})
}

func (s *Server) patchTeam(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	t, ok := s.loadTeam(w, r, org, u, role)
	if !ok {
		return
	}
	if !s.canManageTeam(r, t, u, role) {
		writeErr(w, http.StatusForbidden, "only org admins and team leads can edit a team")
		return
	}
	if role != store.RoleMember && !s.adminReady(w, r, u, org) {
		return
	}
	var in struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Visibility  *string `json:"visibility"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		n, ok := validName(w, *in.Name)
		if !ok {
			return
		}
		in.Name = &n
	}
	if in.Description != nil && len(*in.Description) > 280 {
		writeErr(w, http.StatusBadRequest, "description is limited to 280 characters")
		return
	}
	if in.Visibility != nil {
		if *in.Visibility != "org" && *in.Visibility != "private" {
			writeErr(w, http.StatusBadRequest, `visibility must be "org" or "private"`)
			return
		}
		if role.Rank() < store.RoleAdmin.Rank() {
			writeErr(w, http.StatusForbidden, "only org admins can change team visibility")
			return
		}
	}
	if err := s.store.UpdateTeam(r.Context(), t.ID, in.Name, in.Description, in.Visibility); err != nil {
		s.fail(w, err, "team")
		return
	}
	updated, _ := s.store.TeamBySlug(r.Context(), org.ID, t.Slug)
	writeJSON(w, http.StatusOK, map[string]any{"team": updated})
}

func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	t, ok := s.loadTeam(w, r, org, u, role)
	if !ok {
		return
	}
	if err := s.store.DeleteTeam(r.Context(), t.ID); err != nil {
		s.fail(w, err, "team")
		return
	}
	s.audit(r, org.ID, u, "team.delete", t.Name, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addTeamMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	t, ok := s.loadTeam(w, r, org, u, role)
	if !ok {
		return
	}
	if !s.canManageTeam(r, t, u, role) {
		writeErr(w, http.StatusForbidden, "only org admins and team leads can add members")
		return
	}
	if role != store.RoleMember && !s.adminReady(w, r, u, org) {
		return
	}
	var in struct{ Username, Role string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role == "" {
		in.Role = "member"
	}
	if in.Role != "member" && in.Role != "lead" {
		writeErr(w, http.StatusBadRequest, `role must be "member" or "lead"`)
		return
	}
	uid, err := s.store.UserIDByUsername(r.Context(), strings.ToLower(strings.TrimSpace(in.Username)))
	if err != nil {
		writeErr(w, http.StatusNotFound, "no user with that username")
		return
	}
	if _, err := s.store.MemberRole(r.Context(), org.ID, uid); err != nil {
		writeErr(w, http.StatusBadRequest, "add them to the organization first")
		return
	}
	if err := s.store.AddTeamMember(r.Context(), t.ID, uid, in.Role); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "already on this team")
			return
		}
		s.fail(w, err, "team member")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *Server) removeTeamMember(w http.ResponseWriter, r *http.Request, u store.User, org store.Org, role store.Role) {
	t, ok := s.loadTeam(w, r, org, u, role)
	if !ok {
		return
	}
	uid, err := s.store.UserIDByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		s.fail(w, err, "user")
		return
	}
	if uid != u.ID && !s.canManageTeam(r, t, u, role) {
		writeErr(w, http.StatusForbidden, "only org admins and team leads can remove members")
		return
	}
	if uid != u.ID && role != store.RoleMember && !s.adminReady(w, r, u, org) {
		return
	}
	if err := s.store.RemoveTeamMember(r.Context(), t.ID, uid); err != nil {
		s.fail(w, err, "team member")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- folders ----

func folderID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "folder not found")
		return 0, false
	}
	return id, true
}

func (s *Server) listFolders(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	fs, err := s.store.Folders(r.Context(), org.ID)
	if err != nil {
		s.fail(w, err, "folders")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": fs})
}

func (s *Server) createFolder(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	var in struct {
		Name     string `json:"name"`
		Color    string `json:"color"`
		ParentID *int64 `json:"parent_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name, ok := validName(w, in.Name)
	if !ok {
		return
	}
	if in.Color == "" {
		in.Color = "slate"
	}
	if !store.FolderColors[in.Color] {
		writeErr(w, http.StatusBadRequest, "unknown folder color")
		return
	}
	f, err := s.store.CreateFolder(r.Context(), org.ID, in.ParentID, name, in.Color)
	if err != nil {
		s.fail(w, err, "parent folder")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"folder": f})
}

func (s *Server) patchFolder(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	id, ok := folderID(w, r)
	if !ok {
		return
	}
	if err := s.store.FolderInOrg(r.Context(), org.ID, id); err != nil {
		s.fail(w, err, "folder")
		return
	}
	var in struct{ Name, Color *string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		n, ok := validName(w, *in.Name)
		if !ok {
			return
		}
		in.Name = &n
	}
	if in.Color != nil && !store.FolderColors[*in.Color] {
		writeErr(w, http.StatusBadRequest, "unknown folder color")
		return
	}
	if err := s.store.UpdateFolder(r.Context(), id, in.Name, in.Color); err != nil {
		s.fail(w, err, "folder")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteFolder(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	id, ok := folderID(w, r)
	if !ok {
		return
	}
	if err := s.store.FolderInOrg(r.Context(), org.ID, id); err != nil {
		s.fail(w, err, "folder")
		return
	}
	if err := s.store.DeleteFolder(r.Context(), id); err != nil {
		s.fail(w, err, "folder")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setFolderProjects(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	id, ok := folderID(w, r)
	if !ok {
		return
	}
	if err := s.store.FolderInOrg(r.Context(), org.ID, id); err != nil {
		s.fail(w, err, "folder")
		return
	}
	var in struct {
		Projects []string `json:"projects"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Projects) > 500 {
		writeErr(w, http.StatusBadRequest, "too many projects")
		return
	}
	for _, p := range in.Projects {
		if len(p) > 128 {
			writeErr(w, http.StatusBadRequest, "project names are limited to 128 characters")
			return
		}
	}
	if err := s.store.SetFolderProjects(r.Context(), org.ID, id, in.Projects); err != nil {
		s.fail(w, err, "folder")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
