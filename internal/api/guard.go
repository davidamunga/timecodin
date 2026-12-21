package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Protections for a server that faces the internet: knowing who a visitor
// really is behind a proxy, a cap on sign-ups, a cap on requests in flight,
// and a cap on password checks, which are slow on purpose.

const (
	signupMax    = 5 // accounts one address may create...
	signupWindow = time.Hour
)

// ProxyHeader turns a -proxy-header value into the header to read, so
// "cloudflare" can be written for CF-Connecting-IP.
func ProxyHeader(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return "", nil
	case "cloudflare", "cf-connecting-ip":
		return "CF-Connecting-IP", nil
	case "x-forwarded-for":
		return "X-Forwarded-For", nil
	case "x-real-ip":
		return "X-Real-IP", nil
	}
	return "", errors.New(`proxy header must be "cloudflare", "x-forwarded-for" or "x-real-ip"`)
}

// clientIP is the visitor's address, used to limit sign-in attempts and
// sign-ups. Behind a reverse proxy or tunnel every request arrives from the
// proxy, so with Config.ProxyHeader set the proxy's header names the
// visitor instead. The header is believed only when the request comes from
// this machine or a private network, where a proxy would be: anyone else
// could write the header themselves.
func (s *Server) clientIP(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	if s.cfg.ProxyHeader == "" {
		return peer
	}
	if a, err := netip.ParseAddr(peer); err != nil || !(a.IsLoopback() || a.IsPrivate()) {
		return peer
	}
	v := r.Header.Get(s.cfg.ProxyHeader)
	if strings.EqualFold(s.cfg.ProxyHeader, "X-Forwarded-For") {
		// Each proxy adds the address it saw to the end: the last one is
		// the one our own proxy wrote, the rest could be made up.
		parts := strings.Split(v, ",")
		v = parts[len(parts)-1]
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(v)); err == nil {
		return a.Unmap().String()
	}
	return peer
}

// signupAllowed counts a sign-up from the visitor's address and says
// whether it is within signupMax an hour.
func (s *Server) signupAllowed(r *http.Request) bool {
	ip := s.clientIP(r)
	if s.signups.blocked(ip) {
		return false
	}
	s.signups.fail(ip)
	return true
}

// limitInFlight answers 503 at once when MaxInFlight requests are already
// being handled, so a flood gets a quick "busy" instead of piling up work
// until the server runs out of memory. Health checks always get through.
func (s *Server) limitInFlight(next http.Handler) http.Handler {
	if s.cfg.MaxInFlight <= 0 {
		return next
	}
	slots := make(chan struct{}, s.cfg.MaxInFlight)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			s.metrics.busy.Add(1)
			w.Header().Set("Retry-After", "2")
			writeErr(w, http.StatusServiceUnavailable, "the server is busy, try again shortly")
		}
	})
}

// errBusy means too many password checks are waiting already.
var errBusy = errors.New("busy")

// withHashSlot runs f, a password hash or check, when one of the server's
// few slots for them is free. A flood of sign-in attempts then waits its
// turn instead of using every CPU, and heartbeats keep flowing.
func (s *Server) withHashSlot(ctx context.Context, f func()) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case s.hashSlots <- struct{}{}:
		defer func() { <-s.hashSlots }()
		f()
		return nil
	case <-ctx.Done():
		return errBusy
	}
}

// checkPassword compares a password with its stored hash, using a slot.
func (s *Server) checkPassword(ctx context.Context, hash, password string) (bool, error) {
	var ok bool
	err := s.withHashSlot(ctx, func() {
		ok = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	})
	return ok, err
}

// hashPassword makes the stored hash for a new password, using a slot.
func (s *Server) hashPassword(ctx context.Context, password string) (string, error) {
	var hash []byte
	var herr error
	if err := s.withHashSlot(ctx, func() {
		hash, herr = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	}); err != nil {
		return "", err
	}
	return string(hash), herr
}

func writeBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeErr(w, http.StatusServiceUnavailable, "the server is busy, try again shortly")
}
