package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func TestClientIP(t *testing.T) {
	req := func(peer string, hdr map[string]string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = peer
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		return r
	}
	cf := map[string]string{"CF-Connecting-IP": "203.0.113.9"}
	cases := []struct {
		name, header, peer string
		hdr                map[string]string
		want               string
	}{
		{"no proxy set: the header is ignored", "", "127.0.0.1:5000", cf, "127.0.0.1"},
		{"tunnel on this machine", "CF-Connecting-IP", "127.0.0.1:5000", cf, "203.0.113.9"},
		{"proxy on a private network", "CF-Connecting-IP", "10.0.0.5:5000", cf, "203.0.113.9"},
		{"a stranger writing the header themselves", "CF-Connecting-IP", "198.51.100.7:5000", cf, "198.51.100.7"},
		{"header missing", "CF-Connecting-IP", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"header not an address", "CF-Connecting-IP", "127.0.0.1:5000", map[string]string{"CF-Connecting-IP": "nonsense"}, "127.0.0.1"},
		{"x-forwarded-for: the last entry is our proxy's", "X-Forwarded-For", "[::1]:5000",
			map[string]string{"X-Forwarded-For": "1.1.1.1, 203.0.113.9"}, "203.0.113.9"},
	}
	for _, c := range cases {
		s := &Server{cfg: Config{ProxyHeader: c.header}}
		if got := s.clientIP(req(c.peer, c.hdr)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	if _, err := ProxyHeader("bogus"); err == nil {
		t.Error("an unknown proxy header should be refused")
	}
	if h, _ := ProxyHeader("Cloudflare"); h != "CF-Connecting-IP" {
		t.Errorf("cloudflare = %q", h)
	}
}

// Behind a tunnel every request comes from 127.0.0.1. One visitor guessing
// passwords must not lock out everyone else.
func TestLockoutIsPerVisitorBehindAProxy(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true, ProxyHeader: "CF-Connecting-IP"})
	post := func(visitor, path, body string) int {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("CF-Connecting-IP", visitor)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("198.51.100.1", "/api/auth/register", `{"username":"alice","password":"correct horse"}`); code != 201 {
		t.Fatalf("register: %d", code)
	}
	for range maxFailures {
		post("203.0.113.66", "/api/auth/login", `{"username":"alice","password":"wrong guess"}`)
	}
	if code := post("203.0.113.66", "/api/auth/login", `{"username":"alice","password":"correct horse"}`); code != 429 {
		t.Fatalf("the guesser should be locked out, got %d", code)
	}
	if code := post("198.51.100.1", "/api/auth/login", `{"username":"alice","password":"correct horse"}`); code != 200 {
		t.Fatalf("alice, from her own address, should still sign in, got %d", code)
	}
}

func TestSignupLimitPerAddress(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	for i := range signupMax {
		resp, body := postJSON(t, srv.Client(), srv.URL+"/api/auth/register", fmt.Sprintf(`{"username":"bot%d","password":"password123"}`, i))
		if resp.StatusCode != 201 {
			t.Fatalf("signup %d: %d %s", i, resp.StatusCode, body)
		}
	}
	resp, _ := postJSON(t, srv.Client(), srv.URL+"/api/auth/register", `{"username":"botmore","password":"password123"}`)
	if resp.StatusCode != 429 {
		t.Fatalf("signup past the limit: %d, want 429", resp.StatusCode)
	}
}

func TestInFlightCap(t *testing.T) {
	s := &Server{cfg: Config{MaxInFlight: 2}, metrics: newMetrics()}
	release := make(chan struct{})
	var started sync.WaitGroup
	h := s.limitInFlight(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started.Done()
		<-release
	}))
	var done sync.WaitGroup
	for range 2 {
		started.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/x", nil))
		}()
	}
	started.Wait()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/x", nil))
	if rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("third request: %d, want 503 with Retry-After", rec.Code)
	}
	if s.metrics.busy.Load() != 1 {
		t.Fatalf("busy counter = %d", s.metrics.busy.Load())
	}
	started.Add(1) // the health check runs the handler too
	go func() { h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil)) }()
	started.Wait() // reached the handler despite the cap
	close(release)
	done.Wait()
}

func TestPasswordChecksWaitTheirTurn(t *testing.T) {
	s := &Server{hashSlots: make(chan struct{}, 1)}
	s.hashSlots <- struct{}{} // every slot taken
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.checkPassword(ctx, "$2a$10$abc", "pw"); err != errBusy {
		t.Fatalf("with no free slot: %v, want errBusy", err)
	}
	<-s.hashSlots
	hash, err := s.hashPassword(context.Background(), "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.checkPassword(context.Background(), hash, "correct horse"); !ok || err != nil {
		t.Fatalf("check: %v %v", ok, err)
	}
	if len(s.hashSlots) != 0 {
		t.Fatal("the slot was not given back")
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	srv, _ := newServer(t, Config{AllowSignup: true})
	post := func(hdr map[string]string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/auth/register", strings.NewReader(`{"username":"carol","password":"password123"}`))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}); code != 403 {
		t.Fatalf("a post from another site: %d, want 403", code)
	}
	if code := post(map[string]string{"Origin": "https://evil.example"}); code != 403 {
		t.Fatalf("an older browser's post from another site: %d, want 403", code)
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "same-origin"}); code != 201 {
		t.Fatalf("a post from the dashboard itself: %d, want 201", code)
	}
	// Editors, agents and scripts send no browser headers.
	resp, _ := postJSON(t, srv.Client(), srv.URL+"/api/auth/login", `{"username":"carol","password":"password123"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("a post with no browser headers: %d, want 200", resp.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ui := fstest.MapFS{"_shell.html": {Data: []byte(`<html><script>boot()</script><script type="module" src="/assets/a.js"></script></html>`)}}
	srv, _ := newServer(t, Config{UI: ui})
	get := func(path string) http.Header {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header
	}
	for _, path := range []string{"/", "/api/auth/config"} {
		h := get(path)
		if h.Get("X-Frame-Options") != "DENY" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") == "" {
			t.Errorf("%s is missing security headers: %v", path, h)
		}
	}
	csp := get("/login").Get("Content-Security-Policy")
	sum := sha256.Sum256([]byte("boot()"))
	if want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !strings.Contains(csp, want) {
		t.Errorf("the page's own script should be allowed by its hash: %s", csp)
	}
	if strings.Count(csp, "sha256-") != 1 || !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("unexpected policy: %s", csp)
	}
}

func TestHTTPSHeaderTrustedOnlyFromAProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.RemoteAddr = "198.51.100.7:4000"
	if isSecure(r) {
		t.Error("a stranger's X-Forwarded-Proto should not count")
	}
	r.RemoteAddr = "127.0.0.1:4000"
	if !isSecure(r) {
		t.Error("the proxy's X-Forwarded-Proto should count")
	}
}
