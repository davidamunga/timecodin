package api

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/qr"
	"github.com/davidamunga/timecodin/internal/store"
	"github.com/davidamunga/timecodin/internal/totp"
)

const (
	challengeTTL      = 5 * time.Minute
	challengeAttempts = 5
	recoveryCount     = 10
)

func (s *Server) twoFactorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/2fa", s.completeTwoFactor)
	mux.HandleFunc("GET /api/account/2fa", s.signedIn(s.getTwoFactor))
	mux.HandleFunc("POST /api/account/2fa/setup", s.signedIn(s.setupTwoFactor))
	mux.HandleFunc("POST /api/account/2fa/enable", s.signedIn(s.enableTwoFactor))
	mux.HandleFunc("POST /api/account/2fa/disable", s.signedIn(s.disableTwoFactor))
	mux.HandleFunc("POST /api/account/2fa/recovery", s.signedIn(s.newRecoveryCodes))
}

// needsTwoFactor reports whether a sign-in must be finished with a code.
func (s *Server) needsTwoFactor(r *http.Request, u store.User) (bool, error) {
	t, err := s.store.TwoFactor(r.Context(), u.ID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return t.Enabled, err
}

// checkCode accepts a current authenticator code (once) or an unused
// recovery code (which is then used up).
func (s *Server) checkCode(r *http.Request, userID int64, code string) (bool, error) {
	t, err := s.store.TwoFactor(r.Context(), userID)
	if err != nil {
		return false, err
	}
	digits := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(digits) == totp.Digits && strings.Trim(digits, "0123456789") == "" {
		step, ok := totp.Verify(t.Secret, digits, time.Now(), t.LastStep)
		if !ok {
			return false, nil
		}
		return s.store.UseTwoFactorStep(r.Context(), userID, step)
	}
	if !t.Enabled {
		return false, nil
	}
	return s.store.UseRecoveryCode(r.Context(), userID, code)
}

func (s *Server) completeTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	userID, err := s.store.LoginChallenge(r.Context(), in.Challenge, challengeAttempts)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusUnauthorized, "This sign-in expired. Start again.")
		return
	}
	if err != nil {
		s.fail(w, err, "2fa challenge")
		return
	}
	right, allowed := s.guess(r, s.codeGuesses, "sign-in:"+strconv.FormatInt(userID, 10), userID)
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	ok, err := s.checkCode(r, userID, in.Code)
	if err != nil {
		s.fail(w, err, "2fa check")
		return
	}
	if !ok {
		if u, err := s.store.UserByID(r.Context(), userID); err == nil {
			s.wrongGuess(r, u, "signin.code_wrong", s.codeGuesses, "sign-in:"+strconv.FormatInt(userID, 10), noteWrongCodes)
		}
		writeErr(w, http.StatusUnauthorized, "That code didn’t work.")
		return
	}
	right()
	s.store.DeleteLoginChallenge(r.Context(), in.Challenge)
	u, err := s.store.UserByID(r.Context(), userID)
	if err != nil {
		s.fail(w, err, "2fa user")
		return
	}
	if s.startSession(w, r, u) {
		s.signIn(r, u)
		writeJSON(w, http.StatusOK, map[string]any{"username": u.Username})
	}
}

func (s *Server) getTwoFactor(w http.ResponseWriter, r *http.Request, u store.User) {
	t, err := s.store.TwoFactor(r.Context(), u.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err, "2fa")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": t.Enabled, "recovery_left": len(t.Recovery)})
}

// setupTwoFactor makes a new pending secret and shows it once, as a QR
// code and as text to type in.
func (s *Server) setupTwoFactor(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) || !s.confirmPassword(w, r, u, in.Password) {
		return
	}
	if on, err := s.needsTwoFactor(r, u); err != nil {
		s.fail(w, err, "2fa")
		return
	} else if on {
		writeErr(w, http.StatusConflict, "Two-factor sign-in is already on")
		return
	}
	secret := totp.NewSecret()
	if err := s.store.SetTwoFactor(r.Context(), u.ID, store.TwoFactor{Secret: secret}); err != nil {
		s.fail(w, err, "2fa setup")
		return
	}
	link := totp.URL("TimeCodin", u.Username, secret)
	code, err := qr.Encode(link)
	if err != nil {
		s.fail(w, err, "2fa qr")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "url": link, "qr_svg": code.SVG()})
}

func (s *Server) enableTwoFactor(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	t, err := s.store.TwoFactor(r.Context(), u.ID)
	if errors.Is(err, store.ErrNotFound) || t.Enabled {
		writeErr(w, http.StatusConflict, "Start the setup again")
		return
	}
	if err != nil {
		s.fail(w, err, "2fa")
		return
	}
	right, allowed := s.guess(r, s.codeGuesses, "account:"+strconv.FormatInt(u.ID, 10), 0)
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	step, ok := totp.Verify(t.Secret, in.Code, time.Now(), 0)
	if !ok {
		writeErr(w, http.StatusBadRequest, "That code didn’t match. Check the time on your phone and try the newest code.")
		return
	}
	right()
	codes, hashes := recoveryCodes()
	if err := s.store.SetTwoFactor(r.Context(), u.ID, store.TwoFactor{Secret: t.Secret, Enabled: true, LastStep: step, Recovery: hashes}); err != nil {
		s.fail(w, err, "2fa enable")
		return
	}
	s.secured(r, u, "2fa.on", "")
	s.notify(r, u.ID, "two-step sign-in on", "Two-step sign-in was turned on. Signing in now also asks for a code from your authenticator app.")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (s *Server) disableTwoFactor(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.requireCode(w, r, u, in.Code) {
		return
	}
	if err := s.store.DeleteTwoFactor(r.Context(), u.ID); err != nil {
		s.fail(w, err, "2fa disable")
		return
	}
	s.secured(r, u, "2fa.off", "")
	s.notify(r, u.ID, "two-step sign-in off", "Two-step sign-in was turned off. Signing in no longer asks for a code.")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) newRecoveryCodes(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) || !s.requireCode(w, r, u, in.Code) {
		return
	}
	t, err := s.store.TwoFactor(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "2fa")
		return
	}
	codes, hashes := recoveryCodes()
	t.Recovery = hashes
	if err := s.store.SetTwoFactor(r.Context(), u.ID, t); err != nil {
		s.fail(w, err, "2fa recovery")
		return
	}
	s.secured(r, u, "2fa.recovery", "")
	s.notify(r, u.ID, "new recovery codes", "New recovery codes were made. The old ones stopped working.")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

// requireCode checks a code for changes to two-factor itself.
func (s *Server) requireCode(w http.ResponseWriter, r *http.Request, u store.User, code string) bool {
	if on, err := s.needsTwoFactor(r, u); err != nil {
		s.fail(w, err, "2fa")
		return false
	} else if !on {
		writeErr(w, http.StatusConflict, "Two-factor sign-in is off")
		return false
	}
	right, allowed := s.guess(r, s.codeGuesses, "account:"+strconv.FormatInt(u.ID, 10), 0)
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return false
	}
	ok, err := s.checkCode(r, u.ID, code)
	if err != nil {
		s.fail(w, err, "2fa check")
		return false
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "That code didn’t work.")
		return false
	}
	right()
	return true
}

var recoveryAlphabet = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// recoveryCodes makes one-time codes like "k7pq-x2mt-9a", with their hashes.
func recoveryCodes() (codes, hashes []string) {
	for range recoveryCount {
		b := make([]byte, 7)
		rand.Read(b)
		c := recoveryAlphabet.EncodeToString(b)[:10]
		c = c[:4] + "-" + c[4:8] + "-" + c[8:]
		codes = append(codes, c)
		hashes = append(hashes, store.HashRecovery(c))
	}
	return codes, hashes
}
