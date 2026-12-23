package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// How a request proved who it is. Each kind reaches a different part of the
// API:
//
//   - viaSession, the browser's sign-in cookie, reaches everything the person
//     may do. Risky changes also need a recent confirmation (see confirmed).
//   - viaKey, the API key that editors, the timecodin program, agent hooks and
//     WakaTime plugins send, reaches only the WakaTime routes: sending
//     heartbeats and agent events, and reading time. A key copied off one
//     laptop cannot read the dashboard, change settings or act as an admin.
//   - viaToken, a read-only token for scripts, reads and never changes.
type via int

const (
	viaSession via = iota + 1
	viaKey
	viaToken
)

// keyFailures and keyWindow limit wrong API keys and tokens per address. The
// limit is apart from the sign-in lockout and much higher, because an editor
// left with an old key retries every few minutes, and that must not lock its
// owner out of signing in to fix it.
const (
	keyFailures = 100
	keyWindow   = 15 * time.Minute
)

// writeSuspended answers someone who proved who they are but whom a server
// admin keeps out.
func writeSuspended(w http.ResponseWriter) {
	writeErr(w, http.StatusForbidden, "This account is suspended. Ask the person who runs this server about it.")
}

// identify works out who sent the request and how. It writes the 401 or 429
// itself when it cannot.
func (s *Server) identify(w http.ResponseWriter, r *http.Request) (store.User, via, bool) {
	if key := apiKeyFrom(r); key != "" {
		ip := s.visitor(r)
		if s.keyFails.blocked(ip) {
			writeErr(w, http.StatusTooManyRequests, "too many wrong keys from this address, try again later")
			return store.User{}, 0, false
		}
		if strings.HasPrefix(key, store.TokenPrefix) {
			u, err := s.store.UserByToken(r.Context(), key)
			if errors.Is(err, store.ErrSuspended) {
				writeSuspended(w)
				return store.User{}, 0, false
			}
			if err != nil {
				s.keyFails.fail(ip)
				writeErr(w, http.StatusUnauthorized, "invalid token")
				return store.User{}, 0, false
			}
			return u, viaToken, true
		}
		u, err := s.store.UserByAPIKey(r.Context(), key)
		if errors.Is(err, store.ErrSuspended) {
			writeSuspended(w)
			return store.User{}, 0, false
		}
		if err != nil {
			s.keyFails.fail(ip)
			writeErr(w, http.StatusUnauthorized, "invalid api key")
			return store.User{}, 0, false
		}
		return u, viaKey, true
	}
	if tok := sessionToken(r); tok != "" {
		if u, err := s.store.UserBySession(r.Context(), tok); err == nil {
			s.touchSession(r, tok)
			return u, viaSession, true
		}
	}
	writeErr(w, http.StatusUnauthorized, "authentication required")
	return store.User{}, 0, false
}

// authenticate is for the dashboard's routes: a browser sign-in, or a
// read-only token for reading. The API key is refused.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, how, ok := s.identify(w, r)
	if !ok {
		return u, false
	}
	switch how {
	case viaToken:
		return u, readOnlyToken(w, r)
	case viaKey:
		writeErr(w, http.StatusForbidden, "This API key is for editors and the timecodin program. Sign in to TimeCodin in your browser for the rest.")
		return u, false
	}
	return u, s.demoReadOnly(w, r, u)
}

// authenticateEditor is for the WakaTime routes, which editors and the
// dashboard both use: any kind of sign-in.
func (s *Server) authenticateEditor(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, how, ok := s.identify(w, r)
	if !ok {
		return u, false
	}
	if how == viaToken {
		return u, readOnlyToken(w, r)
	}
	return u, s.demoReadOnly(w, r, u)
}

func sessionToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

// confirmWindow is how long a confirmation lasts. Within it, risky changes go
// through without asking again.
const confirmWindow = 10 * time.Minute

// clock is the time confirmations are judged by; tests move it forward.
var clock = time.Now

// errConfirm is what risky changes answer when the person has not proved who
// they are recently. The dashboard sees "confirm": true, asks for a password,
// a code or a fresh outside sign-in, then tries again.
func writeConfirm(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{
		"error":   "Confirm it’s you to continue.",
		"confirm": true,
	})
}

// fresh says whether the request's browser sign-in was confirmed within
// confirmWindow.
func (s *Server) fresh(r *http.Request) (bool, error) {
	tok := sessionToken(r)
	if tok == "" {
		return false, nil
	}
	at, err := s.store.SessionConfirmedAt(r.Context(), tok)
	if err != nil {
		return false, err
	}
	return clock().Sub(at) < confirmWindow, nil
}

// confirmed guards risky changes: forwarding, webhooks, tokens, keys, 2FA,
// sign-in methods, deleting things and every admin action. They need a
// browser sign-in confirmed in the last few minutes, or the right password in
// the request itself. It writes the error itself.
func (s *Server) confirmed(w http.ResponseWriter, r *http.Request, u store.User, password string) bool {
	if sessionToken(r) == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return false
	}
	if password != "" {
		return s.confirmPassword(w, r, u, password)
	}
	ok, err := s.fresh(r)
	if err != nil {
		s.fail(w, err, "confirm")
		return false
	}
	if !ok {
		writeConfirm(w)
	}
	return ok
}

// confirmPassword checks the current password for a sensitive change and
// counts as a confirmation. An account without a password confirms another
// way (a code, or signing in again through its provider), so it needs a
// recent confirmation instead. It writes the error itself.
func (s *Server) confirmPassword(w http.ResponseWriter, r *http.Request, u store.User, password string) bool {
	_, hash, err := s.store.UserForLogin(r.Context(), u.Username)
	if err != nil {
		s.fail(w, err, "account")
		return false
	}
	if hash == "" {
		return s.confirmed(w, r, u, "")
	}
	right, allowed := s.guess(r, s.passwordGuesses, "account:"+strconv.FormatInt(u.ID, 10), 0)
	if !allowed {
		writeGuesses(w)
		return false
	}
	ok, err := s.checkPassword(r.Context(), hash, password)
	if err != nil {
		right()
		writeBusy(w)
		return false
	}
	if !ok {
		writeErr(w, http.StatusForbidden, "current password is incorrect")
		return false
	}
	right()
	if tok := sessionToken(r); tok != "" {
		_ = s.store.ConfirmSession(r.Context(), tok, clock())
	}
	return true
}

func (s *Server) confirmRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/confirm", s.signedIn(s.getConfirm))
	mux.HandleFunc("POST /api/auth/confirm", s.signedIn(s.postConfirm))
}

// getConfirm says whether the browser sign-in is fresh, and which ways of
// confirming the account has.
func (s *Server) getConfirm(w http.ResponseWriter, r *http.Request, u store.User) {
	ok, err := s.fresh(r)
	if err != nil {
		s.fail(w, err, "confirm")
		return
	}
	_, hash, err := s.store.UserForLogin(r.Context(), u.Username)
	if err != nil {
		s.fail(w, err, "confirm")
		return
	}
	twoFactor, err := s.needsTwoFactor(r, u)
	if err != nil {
		s.fail(w, err, "confirm")
		return
	}
	ids, err := s.store.Identities(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "confirm")
		return
	}
	providers := []map[string]string{}
	for _, id := range ids {
		if p := s.provider(id.Provider); p != nil {
			providers = append(providers, map[string]string{"id": p.ID, "name": p.Name})
		}
	}
	keys, err := s.store.Passkeys(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "confirm")
		return
	}
	_, rp := s.relyingParty(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"fresh": ok, "password": hash != "", "two_factor": twoFactor, "providers": providers,
		"passkey": rp && len(keys) > 0,
	})
}

// postConfirm takes the password or a 2FA code (or a recovery code) and marks
// the browser sign-in as confirmed.
func (s *Server) postConfirm(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	tok := sessionToken(r)
	if tok == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return
	}
	switch {
	case in.Password != "":
		_, hash, err := s.store.UserForLogin(r.Context(), u.Username)
		if err != nil {
			s.fail(w, err, "confirm")
			return
		}
		if hash == "" {
			writeErr(w, http.StatusBadRequest, "This account has no password. Use a code or sign in again.")
			return
		}
		if !s.confirmPassword(w, r, u, in.Password) {
			return
		}
	case in.Code != "":
		on, err := s.needsTwoFactor(r, u)
		if err != nil {
			s.fail(w, err, "confirm")
			return
		}
		if !on {
			writeErr(w, http.StatusBadRequest, "Two-factor sign-in is not on for this account.")
			return
		}
		right, allowed := s.guess(r, s.codeGuesses, "account:"+strconv.FormatInt(u.ID, 10), 0)
		if !allowed {
			writeGuesses(w)
			return
		}
		ok, err := s.checkCode(r, u.ID, in.Code)
		if err != nil {
			s.fail(w, err, "confirm")
			return
		}
		if !ok {
			writeErr(w, http.StatusForbidden, "That code didn’t work. Try the newest one.")
			return
		}
		right()
		if err := s.store.ConfirmSession(r.Context(), tok, clock()); err != nil {
			s.fail(w, err, "confirm")
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "Enter your password or a code.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// safeReturn keeps a redirect on this site: a path, never another host.
func safeReturn(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") || strings.ContainsAny(p, "\r\n") {
		return "/"
	}
	return p
}

// sessionTouchEvery is how often a browser's "last seen" is written: often
// enough for the sessions list, rarely enough to cost nothing.
const sessionTouchEvery = 5 * time.Minute

// touchSession notes that a browser sign-in is in use, at most once every
// few minutes per sign-in.
func (s *Server) touchSession(r *http.Request, tok string) {
	now := time.Now()
	s.touchMu.Lock()
	if now.Sub(s.touched[tok]) < sessionTouchEvery {
		s.touchMu.Unlock()
		return
	}
	if len(s.touched) > 10_000 {
		clear(s.touched)
	}
	s.touched[tok] = now
	s.touchMu.Unlock()
	if err := s.store.TouchSession(r.Context(), tok, s.clientIP(r), now); err != nil {
		s.log.Warn("touch session", "err", err)
	}
}
