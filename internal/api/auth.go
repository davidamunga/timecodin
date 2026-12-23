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
	mux.HandleFunc("POST /api/auth/start", s.startFirstVisit)
	s.orgRoutes(mux)
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if u, ok := s.authenticate(w, r); ok {
			me := map[string]any{"username": u.Username, "signup": s.signupOpen(r.Context()), "demo": s.isDemo(u), "admin": s.isAdmin(r.Context(), u)}
			// Only the admin can do something about it, and nobody else needs
			// to know the server is behind.
			if n := s.newer.Load(); n != nil && me["admin"] == true {
				me["update"] = n.Tag
			}
			if me["admin"] == true {
				if lacks, err := s.lacksTwoFactor(r, u); err == nil && lacks {
					me["needs_two_factor"] = true
				}
			}
			if v, err := s.store.AvatarVersion(r.Context(), u.ID); err == nil && v != 0 {
				me["avatar"] = v
			}
			if p, err := s.store.Prefs(r.Context(), u.ID); err == nil {
				me["timezone"] = p.Timezone
			}
			writeJSON(w, http.StatusOK, me)
		}
	})
	// Lets the login page know whether to offer "create account".
	mux.HandleFunc("GET /api/auth/config", func(w http.ResponseWriter, r *http.Request) {
		cfg := map[string]any{"signup": s.signupOpen(r.Context()), "front_page": s.frontPage(r.Context()), "providers": s.providerList(), "key_sign_in": !s.cfg.NoKeySignIn, "email": s.cfg.Mail != nil}
		_, cfg["passkeys"] = s.relyingParty(r)
		if s.cfg.SourceURL != "" {
			cfg["source"] = s.cfg.SourceURL
		}
		if s.cfg.Version != "" {
			cfg["version"] = s.cfg.Version
		}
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
	if s.adminName(c.Username) {
		writeErr(w, http.StatusForbidden, "This name is kept for the person who runs this server.")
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
	s.secured(r, u, "account.create", "")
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

	var u, tried store.User
	var authed bool
	switch {
	case c.APIKey != "": // local/self-hosted convenience: sign in with the API key
		if s.cfg.NoKeySignIn {
			writeErr(w, http.StatusForbidden, "This server doesn’t take API keys to sign in. Use your password or an outside account.")
			return
		}
		right, ok := s.guess(r, nil, "", 0)
		if !ok {
			writeGuesses(w)
			return
		}
		var err error
		u, err = s.store.UserByAPIKey(r.Context(), strings.TrimPrefix(c.APIKey, "waka_"))
		if errors.Is(err, store.ErrSuspended) {
			right()
			writeSuspended(w)
			return
		}
		if authed = err == nil; authed {
			right()
		}
	case c.Username != "":
		user, hash, err := s.store.UserForLogin(r.Context(), c.Username)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusInternalServerError, "login failed")
			return
		}
		tried = user
		right, ok := s.guess(r, s.passwordGuesses, c.Username, user.ID)
		if !ok {
			writeGuesses(w)
			return
		}
		switch {
		case errors.Is(err, store.ErrNotFound) || hash == "":
			// Check against a dummy so a missing user takes as long as a wrong password.
			if _, herr := s.checkPassword(r.Context(), string(dummyHash), c.Password); herr != nil {
				right()
				writeBusy(w)
				return
			}
		default:
			ok, herr := s.checkPassword(r.Context(), hash, c.Password)
			if herr != nil {
				right()
				writeBusy(w)
				return
			}
			if authed, u = ok, user; authed {
				right()
			}
		}
	}
	if !authed {
		s.wrongGuess(r, tried, "signin.password_wrong", s.passwordGuesses, c.Username, noteWrongPasswords)
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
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

// startSession signs someone in, unless their account is suspended. It writes
// the error itself.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User) bool {
	if off, err := s.store.Suspended(r.Context(), u.ID); err != nil {
		s.fail(w, err, "sign-in")
		return false
	} else if off {
		writeSuspended(w)
		return false
	}
	tok, err := s.store.CreateSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		s.log.Error("create session", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not start session")
		return false
	}
	if err := s.store.NoteSession(r.Context(), tok, s.clientIP(r), r.UserAgent(), time.Now()); err != nil {
		s.log.Warn("note session", "err", err)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/",
		MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	return true
}

// failureLimiter counts hits per key, such as failed sign-ins from an
// address, and blocks the key after too many in a window. It is in-memory, so
// it resets on restart and is per-instance; adequate for brute force
// protection on a single node.
type failureLimiter struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	max     int
	window  time.Duration
	sweepAt int // clear out old keys when this many are held
}

const limiterSweep = 10_000

func newLimiter() *failureLimiter { return newWindowLimiter(maxFailures, failureWindow) }

// newWindowLimiter allows max hits per key in a sliding window.
func newWindowLimiter(max int, window time.Duration) *failureLimiter {
	return &failureLimiter{hits: map[string][]time.Time{}, max: max, window: window, sweepAt: limiterSweep}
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

// count is how many hits a key has in the window.
func (l *failureLimiter) count(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key))
}

func (l *failureLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.add(ip)
}

func (l *failureLimiter) add(ip string) {
	l.hits[ip] = append(l.recent(ip), time.Now())
	if len(l.hits) >= l.sweepAt {
		for k := range l.hits {
			l.recent(k)
		}
		l.sweepAt = max(limiterSweep, 2*len(l.hits))
	}
}

// try counts a hit and says whether it was within the limit. Counting before
// the work is done means many requests at once can't all slip past.
func (l *failureLimiter) try(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.recent(key)) >= l.max {
		return false
	}
	l.add(key)
	return true
}

// undo takes back one hit counted by try.
func (l *failureLimiter) undo(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.recent(key); len(h) > 1 {
		l.hits[key] = h[:len(h)-1]
	} else {
		delete(l.hits, key)
	}
}

// Guesses at one account, from any number of addresses.
const (
	accountPasswords = 50 // wrong passwords in failureWindow
	accountCodes     = 10 // wrong two-step codes in codeWindow
	codeWindow       = time.Hour
)

// guess counts one try at a password or code, before it is checked: against
// the visitor's address, and against the account in perAccount (nil for
// neither). Call right when the try was right, to take it back. Being right
// takes back only that try, so signing in to your own account buys no more
// guesses at someone else's.
//
// Someone could fill an account's limit on purpose to keep its owner out, so
// an address that account uid is signed in from is held only to its own limit.
// Pass 0 for uid to skip that.
func (s *Server) guess(r *http.Request, perAccount *failureLimiter, account string, uid int64) (right func(), ok bool) {
	addr := s.visitor(r)
	if !s.limiter.try(addr) {
		s.addressBlocked(r)
		return nil, false
	}
	if perAccount == nil {
		return func() { s.limiter.undo(addr) }, true
	}
	if perAccount.try(account) {
		return func() { s.limiter.undo(addr); perAccount.undo(account) }, true
	}
	if s.signedInFrom(r, addr, uid) {
		return func() { s.limiter.undo(addr) }, true
	}
	s.limiter.undo(addr)
	return nil, false
}

func (s *Server) signedInFrom(r *http.Request, addr string, uid int64) bool {
	if uid == 0 {
		return false
	}
	list, err := s.store.Sessions(r.Context(), uid, "")
	if err != nil {
		return false
	}
	for _, x := range list {
		if x.IP != "" && addressGroup(x.IP) == addr {
			return true
		}
	}
	return false
}

func writeGuesses(w http.ResponseWriter) {
	writeErr(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
}
