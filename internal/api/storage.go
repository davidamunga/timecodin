package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Limits on what one account can fill the server with, so an account made by
// anyone on a public server can't use up the disk or the memory.

const (
	storedFor = 5 * time.Minute // how long a count is trusted before counting again
	// ingestAtOnce is how many heartbeat requests one account may have open.
	// Each may hold its whole body in memory.
	ingestAtOnce = 6
)

var errFull = errors.New("full")

type storedCount struct {
	n  int64
	at time.Time
}

// usage remembers how much each account stores and how many uploads it has
// open.
type usage struct {
	mu       sync.Mutex
	stored   map[int64]storedCount
	open     map[int64]int
	dbBytes  int64
	dbAt     time.Time
	imports  map[int64]bool
	fullSaid time.Time
}

func newUsage() *usage {
	return &usage{stored: map[int64]storedCount{}, open: map[int64]int{}, imports: map[int64]bool{}}
}

// hasSpace returns errFull when the account, or the whole server, is at its limit.
func (s *Server) hasSpace(ctx context.Context, userID int64) error {
	now := time.Now()
	if limit := s.cfg.MaxDatabaseBytes; limit > 0 {
		s.usage.mu.Lock()
		size, stale := s.usage.dbBytes, now.Sub(s.usage.dbAt) > time.Minute
		s.usage.mu.Unlock()
		if stale {
			n, err := s.store.DiskUsage(ctx)
			if err != nil {
				return err
			}
			size = n
			s.usage.mu.Lock()
			s.usage.dbBytes, s.usage.dbAt = n, now
			s.usage.mu.Unlock()
		}
		if size >= limit {
			s.usage.mu.Lock()
			say := now.Sub(s.usage.fullSaid) > time.Hour
			if say {
				s.usage.fullSaid = now
			}
			s.usage.mu.Unlock()
			if say {
				s.log.Error("the database reached its size limit, so new heartbeats are refused", "bytes", size, "limit", limit)
			}
			return errFull
		}
	}
	if s.cfg.MaxStored <= 0 {
		return nil
	}
	s.usage.mu.Lock()
	c, ok := s.usage.stored[userID]
	s.usage.mu.Unlock()
	if !ok || now.Sub(c.at) > storedFor {
		n, err := s.store.StoredItems(ctx, userID)
		if err != nil {
			return err
		}
		c = storedCount{n, now}
		s.usage.mu.Lock()
		if len(s.usage.stored) > 10_000 {
			clear(s.usage.stored)
		}
		s.usage.stored[userID] = c
		s.usage.mu.Unlock()
	}
	if c.n >= int64(s.cfg.MaxStored) {
		return errFull
	}
	return nil
}

// addStored keeps the count right between two countings.
func (s *Server) addStored(userID int64, n int) {
	s.usage.mu.Lock()
	defer s.usage.mu.Unlock()
	if c, ok := s.usage.stored[userID]; ok {
		c.n += int64(n)
		s.usage.stored[userID] = c
	}
}

// hasRoom is hasSpace for a handler: it writes the error itself. Editors keep
// what a 507 refuses and send it again later.
func (s *Server) hasRoom(w http.ResponseWriter, r *http.Request, userID int64) bool {
	err := s.hasSpace(r.Context(), userID)
	if err == nil {
		return true
	}
	if errors.Is(err, errFull) {
		writeErr(w, http.StatusInsufficientStorage, fullMessage)
	} else {
		s.fail(w, err, "storage")
	}
	return false
}

const fullMessage = "This account has reached the most it can store on this server."

// oneOfFew runs h unless the account already has ingestAtOnce uploads open.
func (s *Server) oneOfFew(w http.ResponseWriter, r *http.Request, u store.User, h func(http.ResponseWriter, *http.Request, store.User)) {
	s.usage.mu.Lock()
	if s.usage.open[u.ID] >= ingestAtOnce {
		s.usage.mu.Unlock()
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "too many heartbeat requests at once; try again shortly")
		return
	}
	s.usage.open[u.ID]++
	s.usage.mu.Unlock()
	defer func() {
		s.usage.mu.Lock()
		defer s.usage.mu.Unlock()
		if s.usage.open[u.ID]--; s.usage.open[u.ID] <= 0 {
			delete(s.usage.open, u.ID)
		}
	}()
	h(w, r, u)
}

const importsAtOnce = 8 // on the whole server; one per account

func (s *Server) startImport(userID int64) (done func(), ok bool) {
	s.usage.mu.Lock()
	defer s.usage.mu.Unlock()
	if s.usage.imports[userID] || len(s.usage.imports) >= importsAtOnce {
		return nil, false
	}
	s.usage.imports[userID] = true
	return func() {
		s.usage.mu.Lock()
		defer s.usage.mu.Unlock()
		delete(s.usage.imports, userID)
	}, true
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }
