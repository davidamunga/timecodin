package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/davidamunga/timecodin/internal/store"
)

// Groups are people who compare coding time, outside any organization. Their
// members see each other's name, picture, time, days coded and top languages,
// and nothing else: no projects, files or hours of the day.

const (
	groupsOwned  = 10 // groups one account may own
	groupsListed = 50

	newGroupsWindow = 24 * time.Hour
)

func (s *Server) groupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/groups", s.signedIn(s.listGroups))
	mux.HandleFunc("POST /api/groups", s.signedIn(s.createGroup))
	mux.HandleFunc("GET /api/groups/{group}", s.signedIn(s.getGroup))
	mux.HandleFunc("PATCH /api/groups/{group}", s.signedIn(s.patchGroup))
	mux.HandleFunc("DELETE /api/groups/{group}", s.signedIn(s.deleteGroup))
	mux.HandleFunc("POST /api/groups/{group}/join", s.signedIn(s.joinGroup))
	mux.HandleFunc("POST /api/groups/{group}/leave", s.signedIn(s.leaveGroup))
	mux.HandleFunc("POST /api/groups/{group}/link", s.signedIn(s.newGroupLink))
	mux.HandleFunc("DELETE /api/groups/{group}/members/{user}", s.signedIn(s.removeFromGroup))
	mux.HandleFunc("POST /api/groups/{group}/members/{user}/allow", s.signedIn(s.allowInGroup))
	mux.HandleFunc("GET /api/public/groups/{group}", s.peekGroup)
	mux.HandleFunc("GET /api/group-invites/{token}", s.peekGroupInvite)
	mux.HandleFunc("POST /api/group-invites/{token}/accept", s.signedIn(s.acceptGroupInvite))
}

// cleanLine tidies text that strangers will read: one line, without the
// invisible characters that can hide or reorder what is around them.
func cleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\u200c' || r == '\u200d': // joiners that some scripts need
			return r
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs) || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// readable says whether there is something to see in a name.
func readable(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

func groupText(w http.ResponseWriter, name, about string) (string, string, bool) {
	name, about = cleanLine(name), cleanLine(about)
	if n := len([]rune(name)); n < 2 || n > 50 || !readable(name) {
		writeErr(w, http.StatusBadRequest, "Give the group a name of 2 to 50 characters")
		return "", "", false
	}
	if len([]rune(about)) > 200 {
		writeErr(w, http.StatusBadRequest, "Keep the description under 200 characters")
		return "", "", false
	}
	return name, about, true
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, u store.User) {
	mine, err := s.store.UserGroups(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "groups")
		return
	}
	public, err := s.store.PublicGroups(r.Context(), cleanLine(r.URL.Query().Get("q")), groupsListed)
	if err != nil {
		s.fail(w, err, "groups")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mine": mine, "public": public})
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Private     *bool  `json:"private"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name, about, ok := groupText(w, in.Name, in.Description)
	if !ok {
		return
	}
	if n, err := s.store.OwnedGroups(r.Context(), u.ID); err != nil {
		s.fail(w, err, "groups")
		return
	} else if n >= groupsOwned {
		writeErr(w, http.StatusConflict, "You already own "+strconv.Itoa(groupsOwned)+" groups. Delete one first.")
		return
	}
	if !s.newGroups.try(strconv.FormatInt(u.ID, 10)) {
		writeErr(w, http.StatusTooManyRequests, "That's a lot of new groups. Try again tomorrow.")
		return
	}
	g := store.Group{Name: name, Description: about, Private: in.Private == nil || *in.Private}
	base := slugify(name)
	if g.Private {
		// The name of a private group stays out of its address, where a
		// taken one would tell others it exists.
		base = ""
	}
	made, err := s.newGroup(r, u, g, base)
	if err != nil {
		s.fail(w, err, "group")
		return
	}
	writeJSON(w, http.StatusCreated, made)
}

func (s *Server) newGroup(r *http.Request, u store.User, g store.Group, base string) (store.Group, error) {
	for i := range 6 {
		g.Slug = base
		if base == "" || i > 0 || !store.ValidSlug(base) {
			tail := strings.ToLower(strings.NewReplacer("-", "x", "_", "y").Replace(randomToken(9)))
			g.Slug = strings.Trim(base[:min(len(base), 19)]+"-"+tail, "-")
		}
		made, err := s.store.CreateGroup(r.Context(), u.ID, g)
		if !errors.Is(err, store.ErrConflict) {
			return made, err
		}
	}
	return store.Group{}, store.ErrConflict
}

// group loads a group and what the caller is in it. A private group looks
// missing to anyone who isn't a member.
func (s *Server) group(w http.ResponseWriter, r *http.Request, u store.User) (store.Group, string, bool) {
	g, err := s.store.GroupBySlug(r.Context(), r.PathValue("group"))
	if err != nil {
		s.fail(w, err, "group")
		return g, "", false
	}
	role, err := s.store.GroupRole(r.Context(), g.ID, u.ID)
	if err != nil {
		s.fail(w, err, "group")
		return g, "", false
	}
	if g.Private && role != store.GroupOwner && role != store.GroupMember {
		s.fail(w, store.ErrNotFound, "group")
		return g, "", false
	}
	return g, role, true
}

func (s *Server) ownGroup(w http.ResponseWriter, r *http.Request, u store.User) (store.Group, bool) {
	g, role, ok := s.group(w, r, u)
	if ok && role != store.GroupOwner {
		writeErr(w, http.StatusForbidden, "Only the group's owner can do this")
		return g, false
	}
	return g, ok
}

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.tooMany(w, "user "+strconv.FormatInt(u.ID, 10)) {
		return
	}
	g, role, ok := s.group(w, r, u)
	if !ok {
		return
	}
	all, err := s.store.GroupPeople(r.Context(), g.ID)
	if err != nil {
		s.fail(w, err, "group")
		return
	}
	var people []store.Person
	removed := []string{}
	for _, p := range all {
		if p.Role == store.GroupRemoved {
			removed = append(removed, p.Username)
			continue
		}
		people = append(people, p)
	}
	days := boardPeriod(r)
	got, pending := s.daysOf(r.Context(), people)
	resp := map[string]any{"group": g, "role": role, "days": days, "pending": pending, "data": rank(people, got, days, "", true, u.ID),
		"can_delete": role == store.GroupOwner || s.isAdmin(r.Context(), u)}
	if role == store.GroupOwner {
		resp["removed"] = removed
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) patchGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	g, ok := s.ownGroup(w, r, u)
	if !ok {
		return
	}
	in := struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Private     bool   `json:"private"`
	}{g.Name, g.Description, g.Private}
	if !readJSON(w, r, &in) {
		return
	}
	if g.Private && !in.Private {
		writeErr(w, http.StatusBadRequest, "A private group can't become public: its members joined to be seen by each other only")
		return
	}
	if g.Name, g.Description, ok = groupText(w, in.Name, in.Description); !ok {
		return
	}
	g.Private = in.Private
	if err := s.store.UpdateGroup(r.Context(), g); err != nil {
		s.fail(w, err, "group")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// deleteGroup is for the owner, and for the server's admins, who answer for
// what is listed on it.
func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	g, role, ok := s.group(w, r, u)
	if !ok {
		return
	}
	if role != store.GroupOwner {
		if !s.isAdmin(r.Context(), u) {
			writeErr(w, http.StatusForbidden, "Only the group's owner can do this")
			return
		}
		if !s.adminUnlocked(w, r, u) {
			return
		}
	}
	if err := s.store.DeleteGroup(r.Context(), g.ID); err != nil {
		s.fail(w, err, "group")
		return
	}
	if role != store.GroupOwner {
		s.log.Info("admin deleted group", "admin", u.Username, "group", g.Slug)
		s.adminDid(r, u, store.User{}, "group.delete", g.Slug)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) enterGroup(w http.ResponseWriter, r *http.Request, g store.Group, u store.User) {
	err := s.store.JoinGroup(r.Context(), g.ID, u.ID)
	switch {
	case errors.Is(err, store.ErrGroupFull), errors.Is(err, store.ErrGroupRemoved):
		msg := err.Error()
		writeErr(w, http.StatusConflict, strings.ToUpper(msg[:1])+msg[1:])
	case err != nil:
		s.fail(w, err, "group")
	default:
		writeJSON(w, http.StatusOK, g)
	}
}

func (s *Server) joinGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	g, _, ok := s.group(w, r, u)
	if !ok {
		return
	}
	s.enterGroup(w, r, g, u) // a private group only gets here for its members
}

func (s *Server) leaveGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	g, _, ok := s.group(w, r, u)
	if !ok {
		return
	}
	if err := s.store.LeaveGroup(r.Context(), g.ID, u.ID); err != nil {
		s.fail(w, err, "membership")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// newGroupLink makes a private group's invite link. The one before it stops
// working.
func (s *Server) newGroupLink(w http.ResponseWriter, r *http.Request, u store.User) {
	g, ok := s.ownGroup(w, r, u)
	if !ok {
		return
	}
	if !g.Private {
		writeErr(w, http.StatusBadRequest, "Anyone can join a public group; share its address")
		return
	}
	tok, err := s.store.NewGroupInvite(r.Context(), g.ID)
	if err != nil {
		s.fail(w, err, "link")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"token": tok})
}

func (s *Server) changeGroupMember(w http.ResponseWriter, r *http.Request, u store.User, removed bool) {
	g, ok := s.ownGroup(w, r, u)
	if !ok {
		return
	}
	id, err := s.store.UserIDByUsername(r.Context(), r.PathValue("user"))
	if err == nil {
		err = s.store.SetGroupRemoved(r.Context(), g.ID, id, removed)
	}
	if err != nil {
		s.fail(w, err, "member")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeFromGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	s.changeGroupMember(w, r, u, true)
}

func (s *Server) allowInGroup(w http.ResponseWriter, r *http.Request, u store.User) {
	s.changeGroupMember(w, r, u, false)
}

// peekGroup shows a public group's name, what it is for and its size to
// someone who isn't signed in, so its address can be shared as an invite. Who
// is in it stays for people with an account.
func (s *Server) peekGroup(w http.ResponseWriter, r *http.Request) {
	if s.tooMany(w, s.visitor(r)) {
		return
	}
	g, err := s.store.GroupBySlug(r.Context(), r.PathValue("group"))
	if err == nil && g.Private {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, err, "group")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) peekGroupInvite(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GroupByInvite(r.Context(), r.PathValue("token"))
	if err != nil {
		s.fail(w, err, "invite")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) acceptGroupInvite(w http.ResponseWriter, r *http.Request, u store.User) {
	g, err := s.store.GroupByInvite(r.Context(), r.PathValue("token"))
	if err != nil {
		s.fail(w, err, "invite")
		return
	}
	s.enterGroup(w, r, g, u)
}
