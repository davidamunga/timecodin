package api

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/davidamunga/timecodin/internal/store"
)

// The instance admin runs the server: they see every account and can turn
// signups off, reset a password or remove an account. They are the users
// named with -admin, or else the first account made.

// adminName says whether a username belongs to a server admin. Nobody can sign
// up with one: whoever runs the server makes the account on the server itself,
// with "timecodin user create".
func (s *Server) adminName(name string) bool { return slices.Contains(s.cfg.Admins, name) }

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin", s.admin(s.getAdmin))
	mux.HandleFunc("PATCH /api/admin/settings", s.admin(s.patchAdminSettings))
	mux.HandleFunc("POST /api/admin/users/{id}/password", s.admin(s.adminResetPassword))
	mux.HandleFunc("DELETE /api/admin/users/{id}/2fa", s.admin(s.adminResetTwoFactor))
	mux.HandleFunc("PUT /api/admin/users/{id}/leaderboard", s.admin(s.adminLeaderboard))
	mux.HandleFunc("PUT /api/admin/users/{id}/suspended", s.admin(s.adminSuspend))
	mux.HandleFunc("GET /api/admin/health", s.admin(s.getHealth))
	mux.HandleFunc("DELETE /api/admin/users/{id}", s.admin(s.adminDeleteUser))
}

func (s *Server) isAdmin(ctx context.Context, u store.User) bool {
	if s.isDemo(u) {
		return false
	}
	if len(s.cfg.Admins) > 0 {
		return s.adminName(u.Username)
	}
	first, err := s.store.FirstUserID(ctx)
	return err == nil && first == u.ID
}

func (s *Server) admin(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return s.signedIn(func(w http.ResponseWriter, r *http.Request, u store.User) {
		if !s.isAdmin(r.Context(), u) {
			writeErr(w, http.StatusForbidden, "Only the server admin can do this")
			return
		}
		if sessionToken(r) == "" {
			writeErr(w, http.StatusForbidden, "Admin pages need a browser sign-in.")
			return
		}
		if !s.adminUnlocked(w, r, u) {
			return
		}
		// Every admin change can reach other people's accounts.
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !s.confirmed(w, r, u, "") {
			return
		}
		next(w, r, u)
	})
}

// adminTwoFactor says whether admins must sign in with two steps, as an
// organization can ask of its own. Off until an admin who does so turns it on.
func (s *Server) adminTwoFactor(ctx context.Context) (bool, error) {
	v, _, err := s.store.Setting(ctx, "admin_two_factor")
	return v == "on", err
}

// lacksTwoFactor says whether an admin is kept out until they turn on
// two-step sign-in or add a passkey.
func (s *Server) lacksTwoFactor(r *http.Request, u store.User) (bool, error) {
	if must, err := s.adminTwoFactor(r.Context()); err != nil || !must {
		return false, err
	}
	on, err := s.hasSecondStep(r, u.ID)
	return !on, err
}

// adminUnlocked writes the error itself.
func (s *Server) adminUnlocked(w http.ResponseWriter, r *http.Request, u store.User) bool {
	lacks, err := s.lacksTwoFactor(r, u)
	if err != nil {
		s.fail(w, err, "admin")
		return false
	}
	if lacks {
		writeJSON(w, http.StatusForbidden, map[string]any{"need_2fa": true,
			"error": "This server asks its admins to sign in with two steps. Turn on two-step sign-in or add a passkey on your account page first."})
	}
	return !lacks
}

// signupOpen is the admin's setting if they made one, else the -signup flag.
func (s *Server) signupOpen(ctx context.Context) bool {
	if v, ok, err := s.store.Setting(ctx, "signup"); err == nil && ok {
		return v == "on"
	}
	return s.cfg.AllowSignup
}

// frontPage says whether visitors see what TimeCodin is before the sign-in
// form. It is off until an admin turns it on: most servers are for people who
// already know.
func (s *Server) frontPage(ctx context.Context) bool {
	v, ok, err := s.store.Setting(ctx, "front_page")
	return err == nil && ok && v == "on"
}

func (s *Server) getAdmin(w http.ResponseWriter, r *http.Request, me store.User) {
	users, err := s.store.UserStats(r.Context())
	if err != nil {
		s.fail(w, err, "admin users")
		return
	}
	disk, err := s.store.DiskUsage(r.Context())
	if err != nil {
		s.fail(w, err, "admin disk")
		return
	}
	var heartbeats int64
	type row struct {
		store.UserStat
		Admin bool `json:"admin"`
		Demo  bool `json:"demo"`
		You   bool `json:"you"`
		Off   bool `json:"off_leaderboard"`
	}
	off, err := s.store.BoardBans(r.Context())
	if err != nil {
		s.fail(w, err, "admin")
		return
	}
	must, err := s.adminTwoFactor(r.Context())
	if err != nil {
		s.fail(w, err, "admin")
		return
	}
	rows := make([]row, 0, len(users))
	for _, u := range users {
		heartbeats += u.Heartbeats
		su := store.User{ID: u.ID, Username: u.Username}
		rows = append(rows, row{UserStat: u, Admin: s.isAdmin(r.Context(), su), Demo: s.isDemo(su), You: u.ID == me.ID, Off: off[u.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":            rows,
		"heartbeats":       heartbeats,
		"disk_bytes":       disk,
		"signup":           s.signupOpen(r.Context()),
		"signup_flag":      s.cfg.AllowSignup,
		"front_page":       s.frontPage(r.Context()),
		"admin_two_factor": must,
		"admins_flag":      len(s.cfg.Admins) > 0,
		"version":          s.cfg.Version,
		"update":           s.newer.Load(),
		"update_check":     s.cfg.LatestRelease != nil,
		"update_command":   s.cfg.UpdateCommand,
	})
}

func (s *Server) patchAdminSettings(w http.ResponseWriter, r *http.Request, me store.User) {
	var in struct {
		Signup         *bool `json:"signup"`
		FrontPage      *bool `json:"front_page"`
		AdminTwoFactor *bool `json:"admin_two_factor"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	must, err := s.adminTwoFactor(r.Context())
	if err != nil {
		s.fail(w, err, "admin settings")
		return
	}
	if in.AdminTwoFactor != nil && *in.AdminTwoFactor != must {
		must = *in.AdminTwoFactor
		if on, err := s.hasSecondStep(r, me.ID); err != nil {
			s.fail(w, err, "admin settings")
			return
		} else if must && !on {
			writeErr(w, http.StatusConflict, "Turn on two-step sign-in or add a passkey for your own account first, or this would keep you out.")
			return
		}
		v := "off"
		if must {
			v = "on"
		}
		if err := s.store.SetSetting(r.Context(), "admin_two_factor", v); err != nil {
			s.fail(w, err, "admin settings")
			return
		}
		s.adminDid(r, me, store.User{}, "admin.two_factor", v)
	}
	if in.Signup != nil && *in.Signup != s.signupOpen(r.Context()) {
		v := "off"
		if *in.Signup {
			v = "on"
		}
		if err := s.store.SetSetting(r.Context(), "signup", v); err != nil {
			s.fail(w, err, "admin settings")
			return
		}
		s.adminDid(r, me, store.User{}, "admin.signup", v)
	}
	if in.FrontPage != nil && *in.FrontPage != s.frontPage(r.Context()) {
		v := "off"
		if *in.FrontPage {
			v = "on"
		}
		if err := s.store.SetSetting(r.Context(), "front_page", v); err != nil {
			s.fail(w, err, "admin settings")
			return
		}
		s.adminDid(r, me, store.User{}, "admin.front_page", v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"signup": s.signupOpen(r.Context()), "front_page": s.frontPage(r.Context()), "admin_two_factor": must})
}

// target loads the account an admin action is for. Admins act on others;
// their own account is changed from the account page.
func (s *Server) target(w http.ResponseWriter, r *http.Request, me store.User) (store.User, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return store.User{}, false
	}
	u, err := s.store.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return store.User{}, false
	}
	if err != nil {
		s.fail(w, err, "admin user")
		return store.User{}, false
	}
	if u.ID == me.ID {
		writeErr(w, http.StatusBadRequest, "Change your own account from the Account page")
		return store.User{}, false
	}
	return u, true
}

var passwordAlphabet = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// adminResetPassword sets a new random password, signs the user out
// everywhere and shows the password once, to pass on.
func (s *Server) adminResetPassword(w http.ResponseWriter, r *http.Request, me store.User) {
	u, ok := s.target(w, r, me)
	if !ok {
		return
	}
	b := make([]byte, 10)
	rand.Read(b)
	pw := passwordAlphabet.EncodeToString(b)[:16]
	pw = strings.Join([]string{pw[:4], pw[4:8], pw[8:12], pw[12:]}, "-")
	hash, err := s.hashPassword(r.Context(), pw)
	if errors.Is(err, errBusy) {
		writeBusy(w)
		return
	}
	if err != nil {
		s.fail(w, err, "admin password")
		return
	}
	if err := s.store.SetPassword(r.Context(), u.ID, hash); err != nil {
		s.fail(w, err, "admin password")
		return
	}
	s.store.DeleteOtherSessions(r.Context(), u.ID, "")
	s.adminDid(r, me, u, "user.password", "")
	s.log.Info("admin reset password", "admin", me.Username, "user", u.Username)
	writeJSON(w, http.StatusOK, map[string]any{"password": pw})
}

func (s *Server) adminResetTwoFactor(w http.ResponseWriter, r *http.Request, me store.User) {
	u, ok := s.target(w, r, me)
	if !ok {
		return
	}
	if err := s.store.DeleteTwoFactor(r.Context(), u.ID); err != nil {
		s.fail(w, err, "admin 2fa")
		return
	}
	s.adminDid(r, me, u, "user.2fa_off", "")
	s.log.Info("admin turned off 2fa", "admin", me.Username, "user", u.Username)
	w.WriteHeader(http.StatusNoContent)
}

// adminLeaderboard keeps someone off the global leaderboard, for made-up time
// or a name others shouldn't have to read, or lets them back on.
func (s *Server) adminLeaderboard(w http.ResponseWriter, r *http.Request, me store.User) {
	u, ok := s.target(w, r, me)
	if !ok {
		return
	}
	var in struct {
		Off bool `json:"off"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.store.SetBoardBan(r.Context(), u.ID, in.Off); err != nil {
		s.fail(w, err, "admin leaderboard")
		return
	}
	action := "user.board_on"
	if in.Off {
		action = "user.board_off"
	}
	s.adminDid(r, me, u, action, "")
	s.log.Info("admin changed leaderboard", "admin", me.Username, "user", u.Username, "off", in.Off)
	w.WriteHeader(http.StatusNoContent)
}

// adminSuspend keeps someone out without deleting anything, or lets them back
// in. While suspended nobody can sign in to the account, its keys and tokens
// are refused, and it is on no leaderboard or public page.
func (s *Server) adminSuspend(w http.ResponseWriter, r *http.Request, me store.User) {
	u, ok := s.target(w, r, me)
	if !ok {
		return
	}
	var in struct {
		Suspended bool `json:"suspended"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if s.isDemo(u) {
		writeErr(w, http.StatusBadRequest, "The demo account is shared by every visitor")
		return
	}
	was, err := s.store.Suspended(r.Context(), u.ID)
	if err == nil {
		err = s.store.SetSuspended(r.Context(), u.ID, in.Suspended)
	}
	if err != nil {
		s.fail(w, err, "admin suspend")
		return
	}
	if was != in.Suspended {
		action := "user.unsuspend"
		if in.Suspended {
			action = "user.suspend"
		}
		s.adminDid(r, me, u, action, "")
		s.log.Info("admin changed suspension", "admin", me.Username, "user", u.Username, "suspended", in.Suspended)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminDeleteUser(w http.ResponseWriter, r *http.Request, me store.User) {
	u, ok := s.target(w, r, me)
	if !ok {
		return
	}
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Confirm != u.Username {
		writeErr(w, http.StatusBadRequest, "Type the username to confirm")
		return
	}
	if err := s.store.DeleteUser(r.Context(), u.ID); err != nil {
		s.fail(w, err, "admin delete")
		return
	}
	s.forgetInsights(u.ID)
	s.adminDid(r, me, store.User{Username: u.Username}, "user.delete", "")
	s.log.Info("admin deleted account", "admin", me.Username, "user", u.Username)
	w.WriteHeader(http.StatusNoContent)
}
