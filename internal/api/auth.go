package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookie = "timecodin_session"
	sessionTTL    = 30 * 24 * time.Hour
	maxFailures   = 10
	failureWindow = 15 * time.Minute
)

// A valid bcrypt hash compared against when the username is unknown, so login
// takes the same time whether or not the account exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timecodin-dummy"), bcrypt.DefaultCost)

func (s *Server) authRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	s.orgRoutes(mux)
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if u, ok := s.authenticate(w, r); ok {
			writeJSON(w, http.StatusOK, map[string]any{"username": u.Username, "signup": s.signupOpen(r.Context()), "demo": s.isDemo(u), "admin": s.isAdmin(r.Context(), u)})
		}
	})
	// Lets the login page know whether to offer "create account".
	mux.HandleFunc("GET /api/auth/config", func(w http.ResponseWriter, r *http.Request) {
		cfg := map[string]any{"signup": s.signupOpen(r.Context()), "providers": s.providerList()}
		if s.cfg.Demo != nil {
			cfg["demo"] = s.cfg.Demo
		}
		writeJSON(w, http.StatusOK, cfg)
	})
}

// DemoAccount is the public, read-only account offered on the login page.
type DemoAccount struct {
	Username string `json:"username"`
	Password string `json:"password"`
	// Org is where the login page sends people after a demo sign-in.
	Org string `json:"org"`
}

func (s *Server) isDemo(u store.User) bool {
	return s.cfg.Demo != nil && u.Username == s.cfg.Demo.Username
}

// demoReadOnly refuses changes from the demo account. It writes the 403 itself.
func (s *Server) demoReadOnly(w http.ResponseWriter, r *http.Request, u store.User) bool {
	if !s.isDemo(u) || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	writeErr(w, http.StatusForbidden, "The demo account is read-only. Sign up to try changes.")
	return false
}

// authenticate resolves the caller from an API key or a session cookie and
// writes a 401 itself when it cannot.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	if key := apiKeyFrom(r); strings.HasPrefix(key, store.TokenPrefix) {
		u, err := s.store.UserByToken(r.Context(), key)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid token")
			return store.User{}, false
		}
		return u, readOnlyToken(w, r)
	} else if key != "" {
		u, err := s.store.UserByAPIKey(r.Context(), key)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid api key")
			return store.User{}, false
		}
		return u, s.demoReadOnly(w, r, u)
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if u, err := s.store.UserBySession(r.Context(), c.Value); err == nil {
			return u, s.demoReadOnly(w, r, u)
		}
	}
	writeErr(w, http.StatusUnauthorized, "authentication required")
	return store.User{}, false
}

func apiKeyFrom(r *http.Request) string {
	key := r.URL.Query().Get("api_key")
	if h := r.Header.Get("Authorization"); key == "" && h != "" {
		scheme, val, _ := strings.Cut(h, " ")
		switch strings.ToLower(scheme) {
		case "basic":
			if b, err := base64.StdEncoding.DecodeString(val); err == nil {
				key = strings.TrimSuffix(string(b), ":")
			}
		case "bearer":
			key = val
		}
	}
	return strings.TrimPrefix(key, "waka_")
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	APIKey   string `json:"api_key"`
}

// readCreds enforces JSON bodies (a cross-site form cannot send these without
// a CORS preflight) and size limits.
func readCreds(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var c credentials
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "content-type must be application/json")
		return c, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return c, false
	}
	c.Username = strings.ToLower(strings.TrimSpace(c.Username))
	return c, true
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if !s.signupOpen(r.Context()) {
		writeErr(w, http.StatusForbidden, "signup is disabled on this server")
		return
	}
	c, ok := readCreds(w, r)
	if !ok {
		return
	}
	if !store.ValidSlug(c.Username) {
		writeErr(w, http.StatusBadRequest, "username must be 3-32 chars: lowercase letters, digits, - or _")
		return
	}
	if n := len(c.Password); n < 8 || n > 72 { // bcrypt ignores bytes past 72
		writeErr(w, http.StatusBadRequest, "password must be 8-72 characters")
		return
	}
	if !s.signupAllowed(r) {
		writeErr(w, http.StatusTooManyRequests, "too many new accounts from this address, try again later")
		return
	}
	hash, err := s.hashPassword(r.Context(), c.Password)
	if errors.Is(err, errBusy) {
		writeBusy(w)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}
	u, apiKey, err := s.store.CreateUser(r.Context(), c.Username)
	if errors.Is(err, store.ErrConflict) {
		// Usernames share a namespace with organization slugs.
		writeErr(w, http.StatusConflict, "username is taken")
		return
	}
	if err != nil {
		s.log.Error("create user", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}
	if err := s.store.SetPassword(r.Context(), u.ID, string(hash)); err != nil {
		s.log.Error("set password", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}
	if !s.startSession(w, r, u) {
		return
	}
	// The API key is shown exactly once; only its hash is stored.
	writeJSON(w, http.StatusCreated, map[string]any{"username": u.Username, "api_key": apiKey})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	c, ok := readCreds(w, r)
	if !ok {
		return
	}
	ip := s.clientIP(r)
	if s.limiter.blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}

	var u store.User
	var authed bool
	switch {
	case c.APIKey != "": // local/self-hosted convenience: sign in with the API key
		var err error
		u, err = s.store.UserByAPIKey(r.Context(), strings.TrimPrefix(c.APIKey, "waka_"))
		authed = err == nil
	case c.Username != "":
		user, hash, err := s.store.UserForLogin(r.Context(), c.Username)
		switch {
		case err != nil && !errors.Is(err, store.ErrNotFound):
			writeErr(w, http.StatusInternalServerError, "login failed")
			return
		case errors.Is(err, store.ErrNotFound) || hash == "":
			// Check against a dummy so a missing user takes as long as a wrong password.
			if _, herr := s.checkPassword(r.Context(), string(dummyHash), c.Password); herr != nil {
				writeBusy(w)
				return
			}
		default:
			ok, herr := s.checkPassword(r.Context(), hash, c.Password)
			if herr != nil {
				writeBusy(w)
				return
			}
			authed, u = ok, user
		}
	}
	if !authed {
		s.limiter.fail(ip)
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	s.limiter.reset(ip)
	s.finishLogin(w, r, u, false)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User) bool {
	tok, err := s.store.CreateSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		s.log.Error("create session", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not start session")
		return false
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/",
		MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	return true
}

func isSecure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// failureLimiter blocks an IP after too many failed logins in a window. It is
// in-memory, so it resets on restart and is per-instance; adequate for brute
// force protection on a single node.
type failureLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
}

func newLimiter() *failureLimiter { return newWindowLimiter(maxFailures, failureWindow) }

// newWindowLimiter allows max hits per key in a sliding window.
func newWindowLimiter(max int, window time.Duration) *failureLimiter {
	return &failureLimiter{hits: map[string][]time.Time{}, max: max, window: window}
}

func (l *failureLimiter) recent(ip string) []time.Time {
	cutoff := time.Now().Add(-l.window)
	kept := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, ip)
	} else {
		l.hits[ip] = kept
	}
	return kept
}

func (l *failureLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(ip)) >= l.max
}

func (l *failureLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits[ip] = append(l.recent(ip), time.Now())
}

func (l *failureLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, ip)
}
