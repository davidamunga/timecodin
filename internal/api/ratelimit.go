package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Heartbeat ingest is limited per user with a token bucket. An editor sends
// about one request every two minutes, and a plugin coming back online
// flushes its queue in bulk requests, so the burst is generous; what it stops
// is a runaway script filling the database.
const (
	ingestBurst  = 120             // requests allowed at once
	ingestRefill = 2 * time.Second // one more request per interval
)

type bucket struct {
	tokens float64
	last   time.Time
}

type ingestLimiter struct {
	mu      sync.Mutex
	buckets map[int64]*bucket
	burst   float64
	every   time.Duration
	now     func() time.Time
}

func newIngestLimiter(burst int, every time.Duration) *ingestLimiter {
	return &ingestLimiter{buckets: map[int64]*bucket{}, burst: float64(burst), every: every, now: time.Now}
}

// allow takes a token for the user, or says how long until the next one.
func (l *ingestLimiter) allow(userID int64) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[userID]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[userID] = b
		if len(l.buckets) > 10_000 {
			l.prune(now)
		}
	}
	b.tokens = min(l.burst, b.tokens+float64(now.Sub(b.last))/float64(l.every))
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) * float64(l.every))
}

// prune drops buckets that have refilled, since they hold nothing.
func (l *ingestLimiter) prune(now time.Time) {
	full := time.Duration(l.burst * float64(l.every))
	for id, b := range l.buckets {
		if now.Sub(b.last) > full {
			delete(l.buckets, id)
		}
	}
}

// limitIngest wraps a heartbeat handler. WakaTime plugins keep heartbeats
// they could not send and retry, so a 429 loses nothing.
func (s *Server) limitIngest(h func(http.ResponseWriter, *http.Request, store.User)) func(http.ResponseWriter, *http.Request, store.User) {
	return func(w http.ResponseWriter, r *http.Request, u store.User) {
		if ok, wait := s.ingest.allow(u.ID); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeErr(w, http.StatusTooManyRequests, "too many heartbeat requests; try again shortly")
			return
		}
		if s.hasRoom(w, r, u.ID) {
			s.oneOfFew(w, r, u, h)
		}
	}
}
