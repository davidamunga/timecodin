package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/davidamunga/timecodin/internal/store"
)

// A passkey signs you in with your device's lock (a fingerprint, face or PIN)
// in place of a password. The device keeps the private key; the server keeps
// only the public key, so a stolen database signs nobody in, and a passkey
// can't be typed into a lookalike site.
const (
	maxPasskeys  = 20
	ceremonyTTL  = 5 * time.Minute
	maxCeremonys = 10_000

	// passkeyStartMax is how many passkey sign-ins one address may start in
	// failureWindow. An office behind one address stays well under it.
	passkeyStartMax = 60
)

// ceremony is one passkey request in progress: the challenge the browser must
// sign, kept here until the answer comes back.
type ceremony struct {
	kind    string // "add", "login" or "confirm"
	userID  int64  // who is adding or confirming; 0 for signing in
	data    webauthn.SessionData
	expires time.Time
}

type ceremonies struct {
	mu   sync.Mutex
	byID map[string]ceremony
}

func (c *ceremonies) start(kind string, uid int64, data *webauthn.SessionData) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(b)
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]ceremony{}
	}
	if len(c.byID) >= maxCeremonys {
		for k, v := range c.byID {
			if now.After(v.expires) {
				delete(c.byID, k)
			}
		}
		// Still full, so someone is starting them in bulk. Dropping one keeps
		// passkeys working for everyone else.
		for k := range c.byID {
			if len(c.byID) < maxCeremonys {
				break
			}
			delete(c.byID, k)
		}
	}
	c.byID[id] = ceremony{kind: kind, userID: uid, data: *data, expires: now.Add(ceremonyTTL)}
	return id, nil
}

// take returns a ceremony once: a challenge can't be answered twice.
func (c *ceremonies) take(id, kind string) (ceremony, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cr, ok := c.byID[id]
	delete(c.byID, id)
	if !ok || cr.kind != kind || time.Now().After(cr.expires) {
		return ceremony{}, false
	}
	return cr, true
}

// passkeyUser is an account as the WebAuthn library sees it.
type passkeyUser struct {
	handle []byte
	name   string
	creds  []webauthn.Credential
}

func (p passkeyUser) WebAuthnID() []byte                         { return p.handle }
func (p passkeyUser) WebAuthnName() string                       { return p.name }
func (p passkeyUser) WebAuthnDisplayName() string                { return p.name }
func (p passkeyUser) WebAuthnCredentials() []webauthn.Credential { return p.creds }

func (s *Server) passkeyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/passkey/begin", s.beginPasskeyLogin)
	mux.HandleFunc("POST /api/auth/passkey", s.finishPasskeyLogin)
	mux.HandleFunc("POST /api/auth/confirm/passkey/begin", s.signedIn(s.beginPasskeyConfirm))
	mux.HandleFunc("POST /api/auth/confirm/passkey", s.signedIn(s.finishPasskeyConfirm))
	mux.HandleFunc("GET /api/account/passkeys", s.signedIn(s.listPasskeys))
	mux.HandleFunc("POST /api/account/passkeys/begin", s.signedIn(s.beginAddPasskey))
	mux.HandleFunc("POST /api/account/passkeys", s.signedIn(s.addPasskey))
	mux.HandleFunc("DELETE /api/account/passkeys/{id}", s.signedIn(s.deletePasskey))
}

// relyingParty is the site passkeys belong to: the public address if one is
// set, else this machine as "localhost". Browsers allow passkeys only on
// https or on localhost, and never on a bare IP address.
func (s *Server) relyingParty(r *http.Request) (*webauthn.WebAuthn, bool) {
	var origin, host string
	pub, err := url.Parse(s.cfg.PublicURL)
	if s.cfg.PublicURL != "" && (err != nil || pub.Host == "") {
		return nil, false
	}
	// A public address on this machine (http://127.0.0.1:8080, set when
	// email is on) can't hold passkeys; localhost in the browser can.
	local := s.cfg.PublicURL == "" || (pub.Scheme == "http" && isLoopbackHost(pub.Hostname()))
	if !local {
		origin, host = pub.Scheme+"://"+pub.Host, pub.Hostname()
		if pub.Scheme != "https" {
			return nil, false
		}
	} else {
		host = r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			host = h
		}
		if host != "localhost" {
			return nil, false
		}
		origin = "http://" + r.Host
		if isSecure(r) {
			origin = "https://" + r.Host
		}
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "TimeCodin",
		RPID:          host,
		RPOrigins:     []string{origin},
	})
	return wa, err == nil
}

func (s *Server) noPasskeys(w http.ResponseWriter) {
	writeErr(w, http.StatusNotFound, "Passkeys need this server on https with -public-url set, or opened at localhost.")
}

// passkeyAccount loads an account's passkeys for the WebAuthn library.
func (s *Server) passkeyAccount(r *http.Request, u store.User) (passkeyUser, []store.Passkey, error) {
	handle, err := s.store.PasskeyHandle(r.Context(), u.ID)
	if err != nil {
		return passkeyUser{}, nil, err
	}
	list, err := s.store.Passkeys(r.Context(), u.ID)
	if err != nil {
		return passkeyUser{}, nil, err
	}
	pu := passkeyUser{handle: handle, name: u.Username}
	for _, p := range list {
		var c webauthn.Credential
		if json.Unmarshal([]byte(p.Data), &c) == nil {
			pu.creds = append(pu.creds, c)
		}
	}
	return pu, list, nil
}

func (s *Server) listPasskeys(w http.ResponseWriter, r *http.Request, u store.User) {
	list, err := s.store.Passkeys(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "passkeys")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) beginAddPasskey(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.isDemo(u) {
		writeErr(w, http.StatusForbidden, "The demo account is read-only. Sign up to try changes.")
		return
	}
	if !s.confirmed(w, r, u, "") {
		return
	}
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	pu, list, err := s.passkeyAccount(r, u)
	if err != nil {
		s.fail(w, err, "passkeys")
		return
	}
	if len(list) >= maxPasskeys {
		writeErr(w, http.StatusConflict, "You have 20 passkeys. Remove one first.")
		return
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range pu.creds {
		exclude = append(exclude, c.Descriptor())
	}
	opts, data, err := wa.BeginRegistration(pu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(exclude))
	if err != nil {
		s.fail(w, err, "passkey begin")
		return
	}
	s.answerCeremony(w, "add", u.ID, opts, data)
}

func (s *Server) answerCeremony(w http.ResponseWriter, kind string, uid int64, opts any, data *webauthn.SessionData) {
	id, err := s.passkeyCeremonies.start(kind, uid, data)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "Too many passkey requests right now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": id, "options": opts})
}

type passkeyAnswer struct {
	Ceremony   string          `json:"ceremony"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

func (s *Server) addPasskey(w http.ResponseWriter, r *http.Request, u store.User) {
	var in passkeyAnswer
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = oneLine(strings.TrimSpace(in.Name))
	if in.Name == "" {
		in.Name = "Passkey"
	}
	if utf8.RuneCountInString(in.Name) > 60 {
		writeErr(w, http.StatusBadRequest, "Give the passkey a name of up to 60 characters")
		return
	}
	cr, ok := s.passkeyCeremonies.take(in.Ceremony, "add")
	if !ok || cr.userID != u.ID {
		writeErr(w, http.StatusBadRequest, "This passkey request expired. Start again.")
		return
	}
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(in.Credential)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Your browser sent a passkey we couldn’t read.")
		return
	}
	pu, _, err := s.passkeyAccount(r, u)
	if err != nil {
		s.fail(w, err, "passkeys")
		return
	}
	cred, err := wa.CreateCredential(pu, cr.data, parsed)
	if err != nil {
		s.log.Info("passkey refused", "user", u.ID, "err", err)
		writeErr(w, http.StatusBadRequest, "That passkey didn’t check out. Try again.")
		return
	}
	data, err := json.Marshal(cred)
	if err != nil {
		s.fail(w, err, "passkey")
		return
	}
	p, err := s.store.AddPasskey(r.Context(), u.ID, in.Name, base64.RawURLEncoding.EncodeToString(cred.ID), string(data))
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "That passkey is already on your account.")
		return
	}
	if err != nil {
		s.fail(w, err, "passkey")
		return
	}
	s.secured(r, u, "passkey.add", "")
	s.notify(r, u.ID, "passkey added", "A passkey named \""+p.Name+"\" was added. It can sign in to your account without a password.")
	writeJSON(w, http.StatusCreated, map[string]any{"data": p})
}

func (s *Server) deletePasskey(w http.ResponseWriter, r *http.Request, u store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "passkey not found")
		return
	}
	if !s.confirmed(w, r, u, "") {
		return
	}
	p, err := s.store.DeletePasskey(r.Context(), u.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "passkey not found")
		return
	}
	if err != nil {
		s.fail(w, err, "passkey")
		return
	}
	s.secured(r, u, "passkey.remove", "")
	s.notify(r, u.ID, "passkey removed", "The passkey named \""+p.Name+"\" was removed from your account.")
	w.WriteHeader(http.StatusNoContent)
}

// beginPasskeyLogin asks the browser for any passkey of this site, so nobody
// types a username. The passkey says whose it is.
func (s *Server) beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	if addr := s.visitor(r); s.limiter.blocked(addr) || !s.passkeyStarts.try(addr) {
		writeErr(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	opts, data, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		s.fail(w, err, "passkey begin")
		return
	}
	s.answerCeremony(w, "login", 0, opts, data)
}

// checkAssertion checks a passkey's answer and saves its new sign count.
// want is the account it must belong to, or 0 for any.
func (s *Server) checkAssertion(r *http.Request, wa *webauthn.WebAuthn, cr ceremony, raw json.RawMessage, want store.User) (store.User, bool) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		return store.User{}, false
	}
	var owner store.User
	var cred *webauthn.Credential
	if want.ID == 0 {
		_, cred, err = wa.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
			u, err := s.store.UserByPasskeyHandle(r.Context(), handle)
			if err != nil {
				return nil, err
			}
			owner = u
			pu, _, err := s.passkeyAccount(r, u)
			return pu, err
		}, cr.data, parsed)
	} else {
		var pu passkeyUser
		if pu, _, err = s.passkeyAccount(r, want); err == nil {
			owner = want
			cred, err = wa.ValidateLogin(pu, cr.data, parsed)
		}
	}
	if err != nil || cred == nil {
		s.log.Info("passkey sign-in refused", "err", err)
		return store.User{}, false
	}
	if cred.Authenticator.CloneWarning {
		// The sign count went backwards: the key may have been copied.
		s.log.Warn("passkey sign count went backwards", "user", owner.ID)
		return store.User{}, false
	}
	if data, err := json.Marshal(cred); err == nil {
		_ = s.store.UsePasskey(r.Context(), owner.ID, base64.RawURLEncoding.EncodeToString(cred.ID), string(data), time.Now())
	}
	return owner, true
}

// finishPasskeyLogin signs in. The passkey asked for the device's lock, so it
// is both steps at once: no 2FA code follows.
func (s *Server) finishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	var in passkeyAnswer
	if !readJSON(w, r, &in) {
		return
	}
	right, allowed := s.guess(r, nil, "", 0)
	if !allowed {
		writeGuesses(w)
		return
	}
	cr, ok := s.passkeyCeremonies.take(in.Ceremony, "login")
	if !ok {
		writeErr(w, http.StatusUnauthorized, "This sign-in expired. Start again.")
		return
	}
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	u, ok := s.checkAssertion(r, wa, cr, in.Credential, store.User{})
	if !ok {
		writeErr(w, http.StatusUnauthorized, "That passkey didn’t sign you in. It may have been removed from your account.")
		return
	}
	right()
	if s.startSession(w, r, u) {
		s.signIn(r, u)
		writeJSON(w, http.StatusOK, map[string]any{"username": u.Username})
	}
}

func (s *Server) beginPasskeyConfirm(w http.ResponseWriter, r *http.Request, u store.User) {
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	pu, _, err := s.passkeyAccount(r, u)
	if err != nil {
		s.fail(w, err, "passkeys")
		return
	}
	if len(pu.creds) == 0 {
		writeErr(w, http.StatusBadRequest, "This account has no passkeys.")
		return
	}
	opts, data, err := wa.BeginLogin(pu, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		s.fail(w, err, "passkey begin")
		return
	}
	s.answerCeremony(w, "confirm", u.ID, opts, data)
}

func (s *Server) finishPasskeyConfirm(w http.ResponseWriter, r *http.Request, u store.User) {
	var in passkeyAnswer
	if !readJSON(w, r, &in) {
		return
	}
	tok := sessionToken(r)
	if tok == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return
	}
	cr, ok := s.passkeyCeremonies.take(in.Ceremony, "confirm")
	if !ok || cr.userID != u.ID {
		writeErr(w, http.StatusBadRequest, "This request expired. Start again.")
		return
	}
	wa, ok := s.relyingParty(r)
	if !ok {
		s.noPasskeys(w)
		return
	}
	if _, ok := s.checkAssertion(r, wa, cr, in.Credential, u); !ok {
		writeErr(w, http.StatusUnauthorized, "That passkey didn’t confirm it’s you.")
		return
	}
	if err := s.store.ConfirmSession(r.Context(), tok, clock()); err != nil {
		s.fail(w, err, "confirm")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hasSecondStep says whether signing in to this account takes more than a
// password: two-step codes, or a passkey.
func (s *Server) hasSecondStep(r *http.Request, uid int64) (bool, error) {
	if on, err := s.needsTwoFactor(r, store.User{ID: uid}); err != nil || on {
		return on, err
	}
	list, err := s.store.Passkeys(r.Context(), uid)
	return len(list) > 0, err
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
