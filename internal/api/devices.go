package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/davidamunga/timecodin/internal/store"
)

// Signing a computer in through the browser: the computer starts a sign-in
// and shows a short code, its owner approves that code in a signed-in
// browser, and the computer collects a key of its own.
const (
	deviceTTL      = 10 * time.Minute
	deviceInterval = 5 * time.Second
	deviceStarts   = 20 // per address an hour
	deviceGuesses  = 10 // wrong codes per account in 15 minutes
)

func (s *Server) deviceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/device/start", s.startDevice)
	mux.HandleFunc("POST /api/device/poll", s.pollDevice)
	mux.HandleFunc("GET /api/device", s.signedIn(s.getDevice))
	mux.HandleFunc("POST /api/device/approve", s.signedIn(s.decideDevice))
	mux.HandleFunc("GET /api/account/computers", s.signedIn(s.listComputers))
	mux.HandleFunc("DELETE /api/account/computers/{id}", s.signedIn(s.deleteComputer))
}

// normalCode accepts a code typed loosely: "bcdf ghjk", "BCDFGHJK".
func normalCode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		if strings.ContainsRune(store.UserCodeLetters, r) {
			b.WriteRune(r)
		}
	}
	c := b.String()
	if len(c) != 8 {
		return ""
	}
	return c[:4] + "-" + c[4:]
}

func (s *Server) startDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ip := s.visitor(r)
	if s.deviceStarts.blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many sign-ins started from your network. Try again in an hour.")
		return
	}
	s.deviceStarts.fail(ip)
	name := oneLine(in.Name)
	if name == "" {
		name = "A computer"
	}
	for utf8.RuneCountInString(name) > 60 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	device, code, err := s.store.StartDeviceLogin(r.Context(), name, s.clientIP(r), deviceTTL)
	if err != nil {
		s.fail(w, err, "device")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code": device,
		"user_code":   code,
		"verify_path": "/device?code=" + code,
		"interval":    int(deviceInterval / time.Second),
		"expires_in":  int(deviceTTL / time.Second),
	})
}

// pollDevice answers the waiting computer. Its status codes follow OAuth's
// device flow in spirit: pending, slow_down, denied, expired, or the key.
func (s *Server) pollDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceCode string `json:"device_code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	now := time.Now()
	d, err := s.store.PollDeviceLogin(r.Context(), in.DeviceCode, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusGone, map[string]any{"status": "expired", "error": "This sign-in has expired. Run timecodin login again."})
		return
	case err != nil:
		s.fail(w, err, "device")
		return
	}
	switch d.Status {
	case store.DeviceDenied:
		writeJSON(w, http.StatusForbidden, map[string]any{"status": "denied", "error": "The sign-in was denied in the browser."})
	case store.DeviceApproved:
		u, err := s.store.UserByID(r.Context(), d.UserID)
		if err != nil {
			s.fail(w, err, "device")
			return
		}
		key, c, err := s.store.AddComputer(r.Context(), u.ID, d.Name)
		if err != nil {
			s.fail(w, err, "device")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "approved", "api_key": key, "username": u.Username, "computer": c})
	default:
		if now.Unix()-d.LastPoll < int64(deviceInterval/time.Second)-1 {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"status": "slow_down"})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending"})
	}
}

// pendingFor finds the sign-in a person typed the code of. Wrong codes are
// counted per account, so nobody can try codes until one belongs to
// someone else's computer.
func (s *Server) pendingFor(w http.ResponseWriter, r *http.Request, u store.User, raw string) (store.DeviceLogin, bool) {
	key := fmt.Sprint("device:", u.ID)
	if s.deviceGuess.blocked(key) {
		writeErr(w, http.StatusTooManyRequests, "Too many wrong codes. Try again in 15 minutes.")
		return store.DeviceLogin{}, false
	}
	code := normalCode(raw)
	d, err := s.store.PendingDeviceLogin(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) || code == "" {
		s.deviceGuess.fail(key)
		writeErr(w, http.StatusNotFound, "No computer is waiting with that code. Check it, or run timecodin login again: codes last 10 minutes.")
		return store.DeviceLogin{}, false
	}
	if err != nil {
		s.fail(w, err, "device")
		return store.DeviceLogin{}, false
	}
	return d, true
}

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request, u store.User) {
	if sessionToken(r) == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return
	}
	if d, ok := s.pendingFor(w, r, u, r.URL.Query().Get("code")); ok {
		writeJSON(w, http.StatusOK, d)
	}
}

func (s *Server) decideDevice(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Code  string `json:"code"`
		Allow bool   `json:"allow"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if sessionToken(r) == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return
	}
	d, ok := s.pendingFor(w, r, u, in.Code)
	if !ok {
		return
	}
	// Allowing hands out a key, so it asks again like other risky changes.
	if in.Allow && !s.confirmed(w, r, u, "") {
		return
	}
	if err := s.store.DecideDeviceLogin(r.Context(), d.UserCode, u.ID, in.Allow); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "This sign-in has expired or was already answered.")
		return
	} else if err != nil {
		s.fail(w, err, "device")
		return
	}
	if in.Allow {
		s.secured(r, u, "computer.add", "")
		s.notify(r, u.ID, "computer allowed", fmt.Sprintf("A computer named %q was allowed to send coding time to your account. Its sign-in started from %s.", d.Name, d.IP))
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed": in.Allow, "name": d.Name})
}

func (s *Server) listComputers(w http.ResponseWriter, r *http.Request, u store.User) {
	cs, err := s.store.Computers(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "computers")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": cs})
}

func (s *Server) deleteComputer(w http.ResponseWriter, r *http.Request, u store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "computer not found")
		return
	}
	switch err := s.store.DeleteComputer(r.Context(), u.ID, id); {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "computer not found")
		return
	case err != nil:
		s.fail(w, err, "computers")
		return
	}
	s.secured(r, u, "computer.remove", "")
	w.WriteHeader(http.StatusNoContent)
}
