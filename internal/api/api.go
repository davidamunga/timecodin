// Package api exposes the WakaTime-compatible HTTP API.
package api

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
	"github.com/davidamunga/timecodin/internal/update"
)

const (
	maxBodyBytes = 1 << 20
	maxBulk      = 500    // wakatime.com documents 25; be lenient for offline queues
	maxDayBeats  = 50_000 // most heartbeats one day's list returns
)

// Config holds server behaviour switches.
type Config struct {
	// AllowSignup enables POST /api/auth/register. Off by default: a
	// self-hosted instance should not let strangers create accounts.
	AllowSignup bool
	// Admins are the usernames that may open the server admin page. Empty
	// means the first account made.
	Admins []string
	// Metrics serves Prometheus metrics at /metrics, behind MetricsToken
	// (a bearer token) when one is set.
	Metrics      bool
	MetricsToken string
	// Demo, when set, is a shared account whose credentials the login page
	// shows. The API refuses every change made by that account, so visitors
	// cannot lock each other out or wipe the sample data.
	Demo *DemoAccount
	// ForwardPrivate lets users forward heartbeats to loopback and private
	// network addresses. Leave it off on a public instance.
	ForwardPrivate bool
	// UI is the built dashboard (index at "_shell.html"). Nil serves the API only.
	UI fs.FS
	// OAuth are the outside sign-in providers offered on the login page.
	OAuth []*OAuthProvider
	// PublicURL is the address people reach the server at, such as
	// https://timecodin.example.com, used for sign-in callbacks.
	PublicURL string
	// SourceURL is where people get this server's source code, linked at the
	// foot of every page. The AGPL asks a changed copy that others use over
	// a network to offer its own source, so point it at yours.
	SourceURL string
	// Mail sends verification, password reset and invite emails and security
	// notices. Without it those features, and the email reports, are off.
	Mail Mailer
	// ReportMail, when set, sends the weekly reports instead of Mail: often
	// a cheaper service, or another from address on a subdomain.
	ReportMail Mailer
	// MailDailyLimit is the most emails sent in any 24 hours, to stay within
	// a mail service's free plan. Account mail always goes first. Zero means
	// no limit.
	MailDailyLimit int
	// ProxyHeader is the header a reverse proxy or tunnel in front of the
	// server puts the visitor's address in, such as CF-Connecting-IP.
	// Empty means requests come straight from visitors.
	ProxyHeader string
	// MaxInFlight is how many requests may be handled at once; more get a
	// quick 503. Zero means no limit.
	MaxInFlight int
	// NoKeySignIn stops people signing in to the dashboard with their API key.
	// The key is handy on your own computer; on a public server it is one more
	// way in for whoever copies it. Editors keep sending with it either way.
	NoKeySignIn bool
	// MaxStored is how many heartbeats, agent events and manual entries one
	// account may keep. Zero means no limit.
	MaxStored int
	// MaxDatabaseBytes stops new heartbeats once the database is this big, so
	// it can't fill the disk. Zero means no limit.
	MaxDatabaseBytes int64
	// DataDir is the folder a SQLite database is in, so the Server page can
	// tell how full its disk is. Empty on Postgres.
	DataDir string
	// BackupDirs are where the Server page looks for copies of the database,
	// to say when the last one was made.
	BackupDirs []string
	// Version is this program's version, like 0.3.0.
	Version string
	// LatestRelease finds the newest release, to tell admins about it. Nil
	// means this server doesn't look.
	LatestRelease func(context.Context) (update.Release, error)
	// ReleaseRepo is the GitHub repository (owner/name) that releases come
	// from: the install scripts download the program there.
	ReleaseRepo string
	// UpdateCommand is what an admin runs to get a new version.
	UpdateCommand string
	// FirstVisit, when set, is a link that signs in to a new server once.
	FirstVisit *FirstVisit
}

type Server struct {
	store   store.Store
	log     *slog.Logger
	cfg     Config
	timeout float64
	started time.Time
	// limiter counts wrong passwords, codes and passkeys per address;
	// passwordGuesses and codeGuesses count them per account (see guess).
	limiter *failureLimiter
	// These keep the activity log short: see events.go.
	ownNotes, guessNotes, addressNotes *failureLimiter
	passwordGuesses                    *failureLimiter
	codeGuesses                        *failureLimiter
	passkeyStarts                      *failureLimiter
	signups                            *failureLimiter
	// keyFails counts wrong API keys and tokens, apart from wrong passwords.
	keyFails *failureLimiter
	ingest   *ingestLimiter
	// hashSlots limits how many password hashes run at once.
	hashSlots chan struct{}

	insightCache insightsCache
	publicCache  insightsCache // for public pages, kept longer
	board        boardCache
	usage        *usage
	// historySlots limits how many long histories are worked out at once.
	historySlots chan struct{}
	asks         *failureLimiter // people one account asks to join
	hookTests    *failureLimiter // test messages one account sends
	profileViews *failureLimiter // public profiles opened from one address
	boardViews   *failureLimiter // rankings opened from one address or by one person
	avatarTries  *failureLimiter // pictures copied for one person
	uploads      *failureLimiter // pictures uploaded by one person
	avatarSlot   chan struct{}
	pageViews    *failureLimiter // pages and leaderboard pictures that need looking up, for one address
	cards        cardCache
	newGroups    *failureLimiter // groups one account makes

	forwardKick chan struct{}
	mailKick    chan struct{}
	mailPruned  time.Time
	mailHeldLog time.Time
	// emailSends limits how many emails one address or account can cause.
	emailSends *failureLimiter
	// deviceStarts limits browser sign-ins started from one address.
	deviceStarts *failureLimiter
	// deviceGuess counts wrong sign-in codes per account.
	deviceGuess *failureLimiter
	touchMu     sync.Mutex
	touched     map[string]time.Time

	passkeyCeremonies ceremonies
	newer             atomic.Pointer[newRelease] // nil when up to date
	firstVisit        atomic.Pointer[FirstVisit] // nil once used
	digestFails       failCounter
	metrics           *metrics
}

func New(s store.Store, log *slog.Logger, cfg Config) *Server {
	srv := &Server{store: s, log: log, cfg: cfg, started: time.Now(), timeout: heartbeat.DefaultTimeout, limiter: newLimiter(), passwordGuesses: newWindowLimiter(accountPasswords, failureWindow), codeGuesses: newWindowLimiter(accountCodes, codeWindow), passkeyStarts: newWindowLimiter(passkeyStartMax, failureWindow), signups: newWindowLimiter(signupMax, signupWindow), keyFails: newWindowLimiter(keyFailures, keyWindow), hashSlots: make(chan struct{}, max(2, runtime.NumCPU())), ingest: newIngestLimiter(ingestBurst, ingestRefill), forwardKick: make(chan struct{}, 1), mailKick: make(chan struct{}, 1), deviceStarts: newWindowLimiter(deviceStarts, time.Hour), deviceGuess: newWindowLimiter(deviceGuesses, 15*time.Minute), touched: map[string]time.Time{}, emailSends: newWindowLimiter(emailSendMax, emailSendWindow), metrics: newMetrics(), usage: newUsage(), historySlots: make(chan struct{}, 2), asks: newWindowLimiter(asksMax, asksWindow), hookTests: newWindowLimiter(10, time.Hour), profileViews: newWindowLimiter(60, time.Minute), publicCache: insightsCache{ttl: publicInsightsTTL}, boardViews: newWindowLimiter(120, time.Minute), avatarTries: newWindowLimiter(avatarTries, avatarAge), uploads: newWindowLimiter(uploadTries, time.Hour), avatarSlot: make(chan struct{}, 1), pageViews: newWindowLimiter(120, time.Minute), cards: cardCache{slot: make(chan struct{}, 1)}, newGroups: newWindowLimiter(groupsOwned, newGroupsWindow), ownNotes: newWindowLimiter(notedOwnAnAction, time.Hour), guessNotes: newWindowLimiter(1, noteAgain), addressNotes: newWindowLimiter(notedAddresses, noteAgain)}
	srv.firstVisit.Store(cfg.FirstVisit)
	return srv
}

type ctxKey struct{}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	// wakatime-cli appends "/users/current/..." directly to the configured
	// api_url, so the same routes are served with and without "/v1": users can
	// set api_url to http://host/api or http://host/api/v1 (WakaTime's own form).
	for _, p := range []string{"/api", "/api/v1", "/api/compat/wakatime/v1"} {
		mux.HandleFunc("POST "+p+"/users/{user}/heartbeats", s.auth(s.limitIngest(s.postHeartbeats)))
		mux.HandleFunc("POST "+p+"/users/{user}/heartbeats.bulk", s.auth(s.limitIngest(s.postHeartbeats)))
		mux.HandleFunc("GET "+p+"/users/{user}/heartbeats", s.auth(s.getHeartbeats))
		mux.HandleFunc("GET "+p+"/users/{user}/durations", s.auth(s.getDurations))
		mux.HandleFunc("GET "+p+"/users/{user}/summaries", s.auth(s.getSummaries))
		mux.HandleFunc("GET "+p+"/users/{user}/stats", s.auth(s.getStats))
		mux.HandleFunc("GET "+p+"/users/{user}/stats/{range}", s.auth(s.getStats))
		mux.HandleFunc("GET "+p+"/users/{user}/all_time_since_today", s.auth(s.getAllTime))
		mux.HandleFunc("GET "+p+"/users/{user}/projects", s.auth(s.getWakaProjects))
		mux.HandleFunc("GET "+p+"/leaders", s.getLeaders)
		// The CLI polls "statusbar", the public docs say "status_bar".
		mux.HandleFunc("GET "+p+"/users/{user}/statusbar/today", s.auth(s.getStatusBar))
		mux.HandleFunc("GET "+p+"/users/{user}/status_bar/today", s.auth(s.getStatusBar))
	}
	s.authRoutes(mux)
	s.confirmRoutes(mux)
	s.accountRoutes(mux)
	s.portabilityRoutes(mux)
	s.forwardRoutes(mux)
	s.inviteRoutes(mux)
	s.publicRoutes(mux)
	s.avatarRoutes(mux)
	s.boardRoutes(mux)
	s.groupRoutes(mux)
	s.shareRoutes(mux)
	s.insightsRoutes(mux)
	s.mailReportRoutes(mux)
	s.rulesRoutes(mux)
	s.oauthRoutes(mux)
	s.twoFactorRoutes(mux)
	s.tokenRoutes(mux)
	s.emailRoutes(mux)
	s.deviceRoutes(mux)
	s.setupRoutes(mux)
	s.passkeyRoutes(mux)
	s.adminRoutes(mux)
	s.eventRoutes(mux)
	s.metricsRoutes(mux)
	s.auditRoutes(mux)
	s.agentRoutes(mux)
	if s.cfg.UI != nil {
		mux.Handle("/", s.spa())
	}
	return s.logging(s.limitInFlight(securityHeaders(s.crossOrigin(mux))))
}

// auth guards the WakaTime routes. They take an API key ("Authorization:
// Basic base64(key)", a Bearer token, or ?api_key=) as well as the web UI's
// session cookie. It checks that the {user} path segment is "current" or the
// caller's own username.
func (s *Server) auth(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.authenticateEditor(w, r)
		if !ok {
			return
		}
		if name := r.PathValue("user"); name != "current" && name != u.Username {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r, u)
	}
}

type hbResult struct {
	Data  any `json:"data,omitempty"`
	Error any `json:"error,omitempty"`
}

// postHeartbeats handles both the single (object) and bulk (array) forms.
// The bulk response is {"responses": [[{"data": {...}}, 201], ...]}.
func (s *Server) postHeartbeats(w http.ResponseWriter, r *http.Request, u store.User) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "body too large")
		return
	}
	body = trimSpace(body)
	if len(body) == 0 {
		writeErr(w, http.StatusBadRequest, "empty body")
		return
	}
	single := body[0] == '{'

	var in []heartbeat.Heartbeat
	if single {
		var h heartbeat.Heartbeat
		if err := json.Unmarshal(body, &h); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
			return
		}
		in = []heartbeat.Heartbeat{h}
	} else if err := json.Unmarshal(body, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if len(in) > maxBulk {
		writeErr(w, http.StatusBadRequest, "too many heartbeats in one request")
		return
	}

	ua := r.Header.Get("User-Agent")
	machine := r.Header.Get("X-Machine-Name")
	statuses := make([]int, len(in))
	errs := make([]string, len(in))
	var valid []heartbeat.Heartbeat
	var validIdx []int
	for i := range in {
		h := &in[i]
		if err := h.Validate(); err != nil {
			statuses[i], errs[i] = http.StatusBadRequest, err.Error()
			continue
		}
		if h.UserAgent == "" {
			h.UserAgent = heartbeat.Cut(ua, heartbeat.MaxUserAgent)
		}
		if h.Machine == "" {
			h.Machine = heartbeat.Cut(machine, heartbeat.MaxMachine)
		}
		h.Editor, h.OS = heartbeat.ParseUserAgent(h.UserAgent)
		valid = append(valid, *h)
		validIdx = append(validIdx, i)
	}

	ids := []int64(nil)
	if len(valid) > 0 {
		var added int
		ids, added, err = s.store.InsertHeartbeats(r.Context(), u.ID, valid)
		s.metrics.heartbeats.Add(int64(added))
		s.addStored(u.ID, added)
		if err != nil {
			s.log.Error("insert heartbeats", "err", err)
			writeErr(w, http.StatusInternalServerError, "could not store heartbeats")
			return
		}
	}
	ok := 0
	results := make([][2]any, len(in))
	for i := range in {
		if statuses[i] != 0 {
			results[i] = [2]any{hbResult{Error: errs[i]}, statuses[i]}
		}
	}
	for k, i := range validIdx {
		ok++
		results[i] = [2]any{hbResult{Data: map[string]any{
			"id": strconv.FormatInt(ids[k], 10), "entity": in[i].Entity, "type": in[i].Type, "time": in[i].Time,
		}}, http.StatusCreated}
	}
	if ok == 0 {
		writeErr(w, http.StatusBadRequest, "no valid heartbeat given")
		return
	}
	if single {
		writeJSON(w, http.StatusAccepted, results[0][0])
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"responses": results})
}

func (s *Server) getHeartbeats(w http.ResponseWriter, r *http.Request, u store.User) {
	from, to, ok := dayRange(w, r)
	if !ok {
		return
	}
	hbs, err := s.store.HeartbeatsPage(r.Context(), u.ID, from, -1, to, maxDayBeats)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": hbs})
}

func (s *Server) getDurations(w http.ResponseWriter, r *http.Request, u store.User) {
	from, to, ok := dayRange(w, r)
	if !ok {
		return
	}
	rules, err := s.userRules(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	hbs, err := s.store.HeartbeatsPage(r.Context(), u.ID, from, -1, to, maxDayBeats)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	ds := heartbeat.ComputeDurations(rules.Apply(hbs), s.timeout)
	if ds == nil {
		ds = []heartbeat.Duration{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": ds, "start": time.Unix(int64(from), 0).UTC(), "end": time.Unix(int64(to), 0).UTC(),
	})
}

// getStatusBar returns today's total, shaped like WakaTime's status bar
// endpoint, which the editor plugins poll to render the "Xh Ym" label.
func (s *Server) getStatusBar(w http.ResponseWriter, r *http.Request, u store.User) {
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	spans, _, err := s.activity(r.Context(), u.ID, float64(start.Unix()), float64(start.AddDate(0, 0, 1).Unix()), s.timeout, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "query failed")
		return
	}
	var secs float64
	lo, hi := float64(start.Unix()), float64(start.AddDate(0, 0, 1).Unix())
	for _, sp := range spans {
		secs += max(0, min(sp.Start+sp.Duration, hi)-max(sp.Start, lo))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"grand_total": map[string]any{
			"decimal":       strconv.FormatFloat(secs/3600, 'f', 2, 64),
			"digital":       digital(secs),
			"hours":         int(secs) / 3600,
			"minutes":       int(secs) % 3600 / 60,
			"text":          humanText(secs),
			"total_seconds": secs,
		},
		"range": map[string]any{"start": start.UTC(), "end": start.AddDate(0, 0, 1).UTC(), "timezone": now.Location().String()},
	}})
}

// dayRange parses ?date=YYYY-MM-DD (default today, server local time) and
// ?timezone=... into a [from, to) epoch range.
func dayRange(w http.ResponseWriter, r *http.Request) (from, to float64, ok bool) {
	loc := time.Local
	if tz := r.URL.Query().Get("timezone"); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid timezone")
			return 0, 0, false
		}
		loc = l
	}
	day := time.Now().In(loc)
	if d := r.URL.Query().Get("date"); d != "" {
		t, err := time.ParseInLocation("2006-01-02", d, loc)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return 0, 0, false
		}
		day = t
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	return float64(start.Unix()), float64(start.AddDate(0, 0, 1).Unix()), true
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		req := r.WithContext(context.WithValue(r.Context(), ctxKey{}, start))
		next.ServeHTTP(sw, req)
		s.metrics.observe(r.Method, req.Pattern, sw.status, time.Since(start))
		if r.URL.Path == "/healthz" && sw.status == http.StatusOK {
			return // Docker and monitors ask all day
		}
		s.log.Info("request", "method", r.Method, "path", logPath(r.URL.Path), "status", sw.status, "dur", time.Since(start).Round(time.Microsecond))
	})
}

// logPath leaves the secret part of an invite link out of the log: whoever
// holds it can join.
func logPath(p string) string {
	for _, pre := range []string{"/api/invites/", "/api/group-invites/", "/join/", "/groups/join/"} {
		if rest, ok := strings.CutPrefix(p, pre); ok && rest != "" {
			_, after, more := strings.Cut(rest, "/")
			if more {
				after = "/" + after
			}
			return pre + "…" + after
		}
	}
	return p
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(c int) { w.status = c; w.ResponseWriter.WriteHeader(c) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\t' || b[0] == '\r') {
		b = b[1:]
	}
	return b
}
