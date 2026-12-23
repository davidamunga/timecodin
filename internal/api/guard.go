package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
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

// visitor is the address limits are counted by. One IPv6 customer usually
// holds a whole /64 network and can use any address in it, so those count as
// one.
func (s *Server) visitor(r *http.Request) string { return addressGroup(s.clientIP(r)) }

func addressGroup(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap().WithZone(""); a.Is6() {
		if p, err := a.Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}

// signupAllowed counts a sign-up from the visitor's address and says
// whether it is within signupMax an hour.
func (s *Server) signupAllowed(r *http.Request) bool {
	return s.signups.try(s.visitor(r))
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

// passwordCost is how hard a password is to hash, and so to guess. Only the
// tests change it.
var passwordCost = bcrypt.DefaultCost

// hashPassword makes the stored hash for a new password, using a slot.
func (s *Server) hashPassword(ctx context.Context, password string) (string, error) {
	var hash []byte
	var herr error
	if err := s.withHashSlot(ctx, func() {
		hash, herr = bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	}); err != nil {
		return "", err
	}
	return string(hash), herr
}

func writeBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeErr(w, http.StatusServiceUnavailable, "the server is busy, try again shortly")
}

// fromProxy says whether a request came from this machine or a private
// network, where a reverse proxy or tunnel would be. Only such a request's
// forwarding headers are believed.
func fromProxy(r *http.Request) bool {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	a, err := netip.ParseAddr(peer)
	return err == nil && (a.IsLoopback() || a.IsPrivate())
}

// isSecure says whether the visitor reached us over HTTPS, so cookies can be
// marked HTTPS-only. Behind a proxy that ends HTTPS itself, the proxy says so
// in X-Forwarded-Proto; the header is believed only from a proxy.
func isSecure(r *http.Request) bool {
	return r.TLS != nil || (r.Header.Get("X-Forwarded-Proto") == "https" && fromProxy(r))
}

// crossOrigin refuses requests that change something when a browser sends
// them from another website, such as a page that quietly posts to
// /api/account/delete while you are signed in. Editors, agents and scripts
// send no browser origin headers and are not affected.
func (s *Server) crossOrigin(next http.Handler) http.Handler {
	c := http.NewCrossOriginProtection()
	if s.cfg.PublicURL != "" {
		if u, err := url.Parse(s.cfg.PublicURL); err == nil && u.Host != "" {
			c.AddTrustedOrigin(u.Scheme + "://" + u.Host)
		}
	}
	c.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusForbidden, "requests from other websites are not allowed")
	}))
	return c.Handler(next)
}

// securityHeaders asks browsers not to guess content types, not to show
// TimeCodin inside another site's frame (where clicks could be tricked out
// of you), and not to send full addresses to other sites.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		next.ServeHTTP(w, r)
	})
}

var inlineScript = regexp.MustCompile(`(?s)<script([^>]*)>(.*?)</script>`)

// contentPolicy is the Content-Security-Policy for the dashboard page. Only
// TimeCodin's own files may run, plus the few small scripts written into the
// page itself, which are allowed by their exact contents. Anything an
// attacker managed to inject into the page would not run.
func contentPolicy(shell []byte) string {
	scripts := []string{"'self'"}
	for _, m := range inlineScript.FindAllSubmatch(shell, -1) {
		if bytes.Contains(m[1], []byte("src=")) {
			continue
		}
		sum := sha256.Sum256(m[2])
		scripts = append(scripts, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + strings.Join(scripts, " "),
		"style-src 'self' 'unsafe-inline'", // React style attributes
		"img-src 'self' data:",
		"font-src 'self' data:", // small fonts are inlined into the stylesheet
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// fromThisMachine says whether a request came from this machine directly, not
// through a proxy or tunnel. Proxies on this machine connect from loopback
// too, but they add a forwarding header.
func fromThisMachine(r *http.Request) bool {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	a, err := netip.ParseAddr(peer)
	if err != nil || !a.IsLoopback() {
		return false
	}
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}
