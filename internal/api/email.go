package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// How long email links work, and how many emails one person can cause.
const (
	verifyTTL       = 24 * time.Hour
	resetTTL        = 30 * time.Minute
	emailSendMax    = 5 // per address, account or visitor
	emailSendWindow = time.Hour
)

var errNoMail = "This server can’t send email. Ask whoever runs it to set -smtp."

func (s *Server) emailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/account/email", s.signedIn(s.putEmail))
	mux.HandleFunc("POST /api/account/email/resend", s.signedIn(s.resendEmail))
	mux.HandleFunc("DELETE /api/account/email", s.signedIn(s.deleteEmail))
	mux.HandleFunc("POST /api/auth/verify", s.verifyEmail)
	mux.HandleFunc("POST /api/auth/forgot", s.forgotPassword)
	mux.HandleFunc("POST /api/auth/reset/peek", s.peekReset)
	mux.HandleFunc("POST /api/auth/reset", s.resetPassword)
}

// parseEmail accepts a bare address, like ada@example.com.
func parseEmail(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	a, err := mail.ParseAddress(raw)
	if err != nil || a.Address != raw || len(raw) > 254 || !strings.Contains(raw[strings.LastIndexByte(raw, '@'):], ".") {
		return "", false
	}
	return store.NormalEmail(raw), true
}

// mayEmail counts an email against every key; it says no once any of them
// has reached the limit, so one person cannot flood an inbox.
func (s *Server) mayEmail(keys ...string) bool {
	for _, k := range keys {
		if s.emailSends.blocked(k) {
			return false
		}
	}
	for _, k := range keys {
		s.emailSends.fail(k)
	}
	return true
}

func (s *Server) host() string {
	if u, err := url.Parse(s.cfg.PublicURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "this server"
}

func (s *Server) putEmail(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.Mail == nil {
		writeErr(w, http.StatusConflict, errNoMail)
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	addr, ok := parseEmail(in.Email)
	if !ok {
		writeErr(w, http.StatusBadRequest, "That doesn’t look like an email address.")
		return
	}
	cur, err := s.store.UserEmail(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "email")
		return
	}
	if cur.Email == addr {
		writeErr(w, http.StatusBadRequest, "That’s already your email.")
		return
	}
	// Changing where resets go could hand the account to someone else.
	if !s.confirmed(w, r, u, "") {
		return
	}
	s.sendVerify(w, r, u, addr)
}

func (s *Server) resendEmail(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.Mail == nil {
		writeErr(w, http.StatusConflict, errNoMail)
		return
	}
	cur, err := s.store.UserEmail(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "email")
		return
	}
	if cur.Pending == "" {
		writeErr(w, http.StatusBadRequest, "There’s no email waiting to be confirmed.")
		return
	}
	s.sendVerify(w, r, u, cur.Pending)
}

func (s *Server) sendVerify(w http.ResponseWriter, r *http.Request, u store.User, addr string) {
	if !s.mayEmail("to:"+addr, fmt.Sprint("user:", u.ID)) {
		writeErr(w, http.StatusTooManyRequests, "That’s a lot of emails. Try again in an hour.")
		return
	}
	ctx := r.Context()
	// Asking for a link is asking to try the address again.
	if err := s.store.ClearBounce(ctx, addr); err != nil {
		s.fail(w, err, "email")
		return
	}
	if err := s.store.SetPendingEmail(ctx, u.ID, addr, time.Now()); err != nil {
		s.fail(w, err, "email")
		return
	}
	tok, err := s.store.CreateEmailToken(ctx, u.ID, store.PurposeVerify, addr, verifyTTL)
	if err != nil {
		s.fail(w, err, "email")
		return
	}
	if err := s.sendMail(ctx, addr, "Confirm your email for TimeCodin", letter{
		Intro: []string{"Hi " + u.Username + ",", fmt.Sprintf("Open this link to use %s for your TimeCodin account on %s:", addr, s.host())},
		Label: "Confirm email",
		Link:  s.emailLink("/verify", tok),
		Outro: []string{"The link works once and stops working in 24 hours. If you didn’t ask for this, you can ignore this email."},
	}); err != nil {
		s.fail(w, err, "email")
		return
	}
	cur, _ := s.store.UserEmail(ctx, u.ID)
	writeJSON(w, http.StatusAccepted, cur)
}

func (s *Server) deleteEmail(w http.ResponseWriter, r *http.Request, u store.User) {
	if !s.confirmed(w, r, u, "") {
		return
	}
	s.notify(r, u.ID, "email removed", "This address was removed from your account. It will no longer get password resets.")
	if err := s.store.DeleteEmail(r.Context(), u.ID); err != nil {
		s.fail(w, err, "email")
		return
	}
	s.secured(r, u, "email.remove", "")
	w.WriteHeader(http.StatusNoContent)
}

// verifyEmail opens a confirmation link. It needs no sign-in, since the
// link may open in a different browser; the token is the proof.
func (s *Server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	uid, addr, err := s.store.UseEmailToken(r.Context(), in.Token, store.PurposeVerify)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "This link has expired or was already used. Ask for a new one on your account page.")
		return
	}
	if err != nil {
		s.fail(w, err, "email")
		return
	}
	old, _ := s.store.UserEmail(r.Context(), uid)
	switch err := s.store.ConfirmEmail(r.Context(), uid, addr, time.Now()); {
	case errors.Is(err, store.ErrEmailTaken):
		writeErr(w, http.StatusConflict, "Another account already uses this email.")
		return
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "This email was changed since the link was sent. Use the newest link.")
		return
	case err != nil:
		s.fail(w, err, "email")
		return
	}
	if old.Email != addr {
		s.securedID(r, uid, "email.set")
	}
	if old.Email != "" && old.Email != addr {
		// The old address hears of it: it no longer gets the resets.
		if u, err := s.store.UserByID(r.Context(), uid); err == nil {
			s.notifyAt(r, u, old.Email, "email changed", "Your account’s email was changed to "+addr+". Password resets go there now.")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": addr})
}

// forgotPassword emails a reset link to the account's confirmed address.
// It answers the same whether or not the account exists, so it cannot be
// used to find out who has one.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Mail == nil {
		writeErr(w, http.StatusConflict, errNoMail)
		return
	}
	var in struct {
		Login string `json:"login"` // a username or an email
	}
	if !readJSON(w, r, &in) {
		return
	}
	login := strings.TrimSpace(in.Login)
	ip := s.visitor(r)
	if s.emailSends.blocked("ip:" + ip) {
		writeErr(w, http.StatusTooManyRequests, "That’s a lot of resets. Try again in an hour.")
		return
	}
	s.emailSends.fail("ip:" + ip)
	done := func() {
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
	}
	ctx := r.Context()
	var u store.User
	var err error
	if strings.Contains(login, "@") {
		u, err = s.store.UserByEmail(ctx, login)
	} else {
		u, _, err = s.store.UserForLogin(ctx, strings.ToLower(login))
	}
	if err != nil || s.isDemo(u) {
		done()
		return
	}
	e, err := s.store.UserEmail(ctx, u.ID)
	if err != nil || e.Email == "" || !s.mayEmail("to:"+e.Email, fmt.Sprint("user:", u.ID)) {
		done()
		return
	}
	tok, err := s.store.CreateEmailToken(ctx, u.ID, store.PurposeReset, e.Email, resetTTL)
	if err != nil {
		s.fail(w, err, "reset")
		return
	}
	if err := s.sendMail(ctx, e.Email, "Reset your TimeCodin password", letter{
		Intro: []string{"Hi " + u.Username + ",", fmt.Sprintf("Someone asked to reset the password for your TimeCodin account on %s. To choose a new one, open this link:", s.host())},
		Label: "Choose a new password",
		Link:  s.emailLink("/reset", tok),
		Outro: []string{"The link works once and stops working in 30 minutes. If you didn’t ask, ignore this email: your password stays the same."},
	}); err != nil {
		s.fail(w, err, "reset")
		return
	}
	done()
}

// peekReset tells the reset page whose password the link is for.
func (s *Server) peekReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := s.store.EmailTokenUser(r.Context(), in.Token, store.PurposeReset)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "This link has expired or was already used.")
		return
	}
	if err != nil {
		s.fail(w, err, "reset")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"username": u.Username})
}

// resetPassword sets a new password from a reset link and signs the account
// out everywhere. Two-step sign-in, if on, still applies afterwards.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if n := len(in.Password); n < 8 || n > 72 {
		writeErr(w, http.StatusBadRequest, "password must be 8-72 characters")
		return
	}
	ctx := r.Context()
	// A made-up link is turned away before the slow part.
	if _, err := s.store.EmailTokenUser(ctx, in.Token, store.PurposeReset); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "This link has expired or was already used. Ask for a new one.")
		return
	} else if err != nil {
		s.fail(w, err, "reset")
		return
	}
	// Then hash: the link is spent only when the new password can be set.
	hash, err := s.hashPassword(ctx, in.Password)
	if errors.Is(err, errBusy) {
		writeBusy(w)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not set password")
		return
	}
	uid, _, err := s.store.UseEmailToken(ctx, in.Token, store.PurposeReset)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "This link has expired or was already used. Ask for a new one.")
		return
	}
	if err != nil {
		s.fail(w, err, "reset")
		return
	}
	if err := s.store.SetPassword(ctx, uid, hash); err != nil {
		s.fail(w, err, "reset")
		return
	}
	if err := s.store.DeleteOtherSessions(ctx, uid, ""); err != nil {
		s.fail(w, err, "reset")
		return
	}
	s.securedID(r, uid, "password.reset")
	s.notify(r, uid, "password reset", "Your password was reset with a link sent to this address, and every device was signed out.")
	w.WriteHeader(http.StatusNoContent)
}

// notify tells an account's confirmed address about a change that protects
// the account, so someone who got in can't make it quietly. Without email,
// or without a confirmed address, it does nothing.
func (s *Server) notify(r *http.Request, uid int64, subject, what string) {
	if s.cfg.Mail == nil {
		return
	}
	ctx := r.Context()
	u, err := s.store.UserByID(ctx, uid)
	if err != nil {
		return
	}
	e, err := s.store.UserEmail(ctx, uid)
	if err != nil || e.Email == "" {
		return
	}
	s.notifyAt(r, u, e.Email, subject, what)
}

func (s *Server) notifyAt(r *http.Request, u store.User, to, subject, what string) {
	if err := s.sendMail(r.Context(), to, "TimeCodin: "+subject, letter{
		Intro: []string{
			"Hi " + u.Username + ",",
			what,
			"When: " + time.Now().UTC().Format("2 January 2006, 15:04 UTC"),
			"From: " + s.clientIP(r),
			"If this was you, there’s nothing to do. If it wasn’t, reset your password here:",
		},
		Label: "Reset password",
		Link:  strings.TrimRight(s.cfg.PublicURL, "/") + "/forgot",
		Outro: []string{"Then check the sign-ins and computers on your account page."},
	}); err != nil {
		s.log.Warn("notify", "user", u.ID, "err", err)
	}
}
