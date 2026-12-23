package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// Forwarding sends a copy of each heartbeat to another WakaTime-compatible
// server. It is what joins a private local install to a team's hosted
// instance: you keep every heartbeat locally, and the team sees your time.

const (
	forwardBatch    = 25 // the most wakatime.com accepts in one bulk request
	forwardPerTick  = 40 // batches per user per pass, so one backlog cannot starve the rest
	forwardInterval = 20 * time.Second
)

func (s *Server) forwardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account/forward", s.signedIn(s.getForward))
	mux.HandleFunc("PUT /api/account/forward", s.signedIn(s.putForward))
	mux.HandleFunc("PATCH /api/account/forward", s.signedIn(s.patchForward))
	mux.HandleFunc("DELETE /api/account/forward", s.signedIn(s.deleteForward))
}

type forwardView struct {
	store.Forward
	KeyHint string `json:"key_hint"`
}

func viewForward(f store.Forward) forwardView {
	hint := f.APIKey
	if len(hint) > 4 {
		hint = hint[len(hint)-4:]
	}
	return forwardView{Forward: f, KeyHint: hint}
}

func (s *Server) getForward(w http.ResponseWriter, r *http.Request, u store.User) {
	f, err := s.store.Forward(r.Context(), u.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"forward": nil})
		return
	}
	if err != nil {
		s.fail(w, err, "forward")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"forward": viewForward(f)})
}

// putForward checks the target accepts the key before saving, so a typo
// shows up at once rather than as silent failures later.
func (s *Server) putForward(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		URL     string `json:"url"`
		APIKey  string `json:"api_key"`
		History bool   `json:"history"`
	}
	// Forwarding sends every heartbeat elsewhere, so it is a risky change.
	if !readJSON(w, r, &body) || !s.confirmed(w, r, u, "") {
		return
	}
	base, err := forwardBase(body.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := strings.TrimPrefix(strings.TrimSpace(body.APIKey), "waka_")
	if key == "" {
		writeErr(w, http.StatusBadRequest, "api key is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.checkForward(ctx, base, key); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.store.SetForward(r.Context(), u.ID, base, key, body.History)
	if err != nil {
		s.fail(w, err, "forward")
		return
	}
	s.kickForwarder()
	s.secured(r, u, "forward.on", "")
	s.notify(r, u.ID, "time copied elsewhere", "Your coding time is now copied to "+base+".")
	writeJSON(w, http.StatusOK, map[string]any{"forward": viewForward(f)})
}

func (s *Server) patchForward(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) || (body.Enabled && !s.confirmed(w, r, u, "")) {
		return
	}
	if err := s.store.SetForwardEnabled(r.Context(), u.ID, body.Enabled); err != nil {
		s.fail(w, err, "forward")
		return
	}
	s.kickForwarder()
	s.getForward(w, r, u)
}

func (s *Server) deleteForward(w http.ResponseWriter, r *http.Request, u store.User) {
	if err := s.store.DeleteForward(r.Context(), u.ID); err != nil {
		s.fail(w, err, "forward")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forwardBase turns what a person types (a site, its /api, or a full
// /api/v1) into the API base the WakaTime routes hang off.
func forwardBase(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("enter the server address, for example https://timecodin.example.com")
	}
	u.RawQuery, u.Fragment, u.User = "", "", nil
	p := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(p, "/api/v1"):
	case strings.HasSuffix(p, "/api"):
		p += "/v1"
	default:
		p += "/api/v1"
	}
	u.Path = p
	return u.String(), nil
}

func basicAuth(key string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(key))
}

func (s *Server) checkForward(ctx context.Context, base, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/users/current/statusbar/today", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", basicAuth(key))
	resp, err := s.forwardClient().Do(req)
	if err != nil {
		var blocked errBlockedAddr
		if errors.As(err, &blocked) {
			return errors.New("that address is on a private network, which this server does not forward to")
		}
		return fmt.Errorf("could not reach %s", strings.TrimSuffix(base, "/api/v1"))
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errors.New("the server rejected that API key")
	case resp.StatusCode == http.StatusNotFound:
		return errors.New("that address does not look like a WakaTime-compatible server")
	case resp.StatusCode >= 300:
		return fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	return nil
}

type errBlockedAddr struct{ ip net.IP }

func (e errBlockedAddr) Error() string { return "blocked address " + e.ip.String() }

// specialNets are ranges no public server lives in, beyond the ones package
// net knows: shared provider and lab networks, and IPv6 ranges that wrap an
// IPv4 address, which could be a private one.
var specialNets = func() (out []netip.Prefix) {
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

func specialAddr(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	a = a.Unmap()
	return !ok || slices.ContainsFunc(specialNets, func(p netip.Prefix) bool { return p.Contains(a) })
}

// forwardClient refuses private and loopback addresses unless the server
// allows them, so a public instance cannot be used to probe its own network.
func (s *Server) forwardClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if !s.cfg.ForwardPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, _ := net.SplitHostPort(address)
			ip := net.ParseIP(host)
			if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
				ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() || specialAddr(ip) {
				return errBlockedAddr{ip}
			}
			return nil
		}
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, Proxy: nil, MaxIdleConnsPerHost: 4},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a redirect would resend the key elsewhere
		},
	}
}

// StartForwarder delivers pending heartbeats until ctx ends.
func (s *Server) StartForwarder(ctx context.Context) {
	go func() {
		t := time.NewTicker(forwardInterval)
		defer t.Stop()
		for {
			s.ForwardOnce(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-s.forwardKick:
			}
		}
	}()
}

func (s *Server) kickForwarder() {
	select {
	case s.forwardKick <- struct{}{}:
	default:
	}
}

// ForwardOnce makes one delivery pass over every enabled forward.
func (s *Server) ForwardOnce(ctx context.Context) {
	fs, err := s.store.EnabledForwards(ctx)
	if err != nil {
		s.log.Error("forward: list", "err", err)
		return
	}
	client := s.forwardClient()
	// A few at a time, so one slow server doesn't hold up everyone else's.
	slots := make(chan struct{}, forwardsAtOnce)
	var wg sync.WaitGroup
	for _, f := range fs {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			s.forwardUser(ctx, client, f)
		})
	}
	wg.Wait()
}

const forwardsAtOnce = 8

func (s *Server) forwardUser(ctx context.Context, client *http.Client, f store.Forward) {
	for range forwardPerTick {
		hbs, err := s.store.HeartbeatsAfterID(ctx, f.UserID, f.LastID, forwardBatch)
		if err != nil || len(hbs) == 0 {
			break
		}
		if err := sendBatch(ctx, client, f, hbs); err != nil {
			_ = s.store.ForwardProgress(ctx, f.UserID, 0, 0, err.Error())
			break
		}
		f.LastID = hbs[len(hbs)-1].ID
		_ = s.store.ForwardProgress(ctx, f.UserID, f.LastID, len(hbs), "")
	}
}

func sendBatch(ctx context.Context, client *http.Client, f store.Forward, hbs []heartbeat.Heartbeat) error {
	out := make([]heartbeat.Heartbeat, len(hbs))
	for i, h := range hbs {
		h.ID = 0
		out[i] = h
	}
	body, _ := json.Marshal(out)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.URL+"/users/current/heartbeats.bulk", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", basicAuth(f.APIKey))
	if ua := hbs[len(hbs)-1].UserAgent; ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the server")
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("the server rejected the API key")
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	return nil
}
