package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// OAuthProvider is an outside sign-in: GitHub, or any OpenID Connect issuer
// (Google, Okta, Keycloak, Authentik, ...). For OIDC, give Issuer and the
// endpoints are discovered from it on first use.
type OAuthProvider struct {
	ID           string // in URLs and the identities table: "github", "google", "oidc"
	Name         string // on buttons: "GitHub"
	ClientID     string
	ClientSecret string
	Issuer       string // OIDC only
	Scopes       []string

	// Endpoints; filled by discovery for OIDC, preset for GitHub.
	AuthURL, TokenURL, UserURL string
	github                     bool

	once sync.Mutex
}

// GitHubProvider signs in with a GitHub OAuth app.
func GitHubProvider(clientID, secret string) *OAuthProvider {
	return &OAuthProvider{
		ID: "github", Name: "GitHub", ClientID: clientID, ClientSecret: secret, github: true,
		AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token",
		UserURL: "https://api.github.com/user", Scopes: []string{"read:user", "user:email"},
	}
}

// OIDCProvider signs in with any OpenID Connect issuer.
func OIDCProvider(id, name, issuer, clientID, secret string) *OAuthProvider {
	return &OAuthProvider{ID: id, Name: name, Issuer: strings.TrimRight(issuer, "/"), ClientID: clientID, ClientSecret: secret,
		Scopes: []string{"openid", "email", "profile"}}
}

// GoogleProvider is OIDC with Google's issuer.
func GoogleProvider(clientID, secret string) *OAuthProvider {
	return OIDCProvider("google", "Google", "https://accounts.google.com", clientID, secret)
}

var oauthHTTP = &http.Client{Timeout: 15 * time.Second}

// endpoints discovers an OIDC issuer's endpoints once.
func (p *OAuthProvider) endpoints(ctx context.Context) error {
	p.once.Lock()
	defer p.once.Unlock()
	if p.AuthURL != "" {
		return nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.Issuer+"/.well-known/openid-configuration", nil)
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var d struct {
		Auth  string `json:"authorization_endpoint"`
		Token string `json:"token_endpoint"`
		User  string `json:"userinfo_endpoint"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d) != nil || d.Auth == "" || d.Token == "" || d.User == "" {
		return fmt.Errorf("discovery at %s failed (%d)", p.Issuer, resp.StatusCode)
	}
	p.AuthURL, p.TokenURL, p.UserURL = d.Auth, d.Token, d.User
	return nil
}

func (s *Server) provider(id string) *OAuthProvider {
	for _, p := range s.cfg.OAuth {
		if p.ID == id {
			return p
		}
	}
	return nil
}

const oauthCookie = "timecodin_oauth"

func (s *Server) oauthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/oauth/{provider}", s.oauthStart)
	mux.HandleFunc("GET /api/auth/oauth/{provider}/callback", s.oauthCallback)
	mux.HandleFunc("GET /api/account/identities", s.signedIn(s.getIdentities))
	mux.HandleFunc("DELETE /api/account/identities/{provider}", s.signedIn(s.deleteIdentity))
}

// callbackURL is where the provider sends people back. With PublicURL unset
// it is built from the request; providers only accept registered addresses,
// so a forged Host header just fails.
func (s *Server) callbackURL(r *http.Request, p *OAuthProvider) string {
	return s.origin(r) + "/api/auth/oauth/" + p.ID + "/callback"
}

func randomToken(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// oauthStart sends the browser to the provider. ?link=1 connects the provider
// to the signed-in account instead of signing in. ?confirm=1&return=/path
// signs in again only to confirm it's you, then goes back to the path.
func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	p := s.provider(r.PathValue("provider"))
	if p == nil {
		writeErr(w, http.StatusNotFound, "unknown sign-in provider")
		return
	}
	if err := p.endpoints(r.Context()); err != nil {
		s.log.Error("oauth discovery", "provider", p.ID, "err", err)
		loginError(w, r, "provider_unavailable")
		return
	}
	mode, ret := "0", ""
	switch {
	case r.URL.Query().Get("link") == "1":
		// Adding a way to sign in is a way back into the account: only
		// after a recent confirmation.
		mode = "1"
		u, err := s.store.UserBySession(r.Context(), sessionToken(r))
		if err != nil {
			loginError(w, r, "expired")
			return
		}
		if ok, err := s.fresh(r); err != nil || !ok {
			http.Redirect(w, r, "/o/"+url.PathEscape(u.Username)+"/account?link_error=confirm", http.StatusFound)
			return
		}
	case r.URL.Query().Get("confirm") == "1":
		mode, ret = "2", safeReturn(r.URL.Query().Get("return"))
	}
	state, verifier := randomToken(24), randomToken(32)
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: strings.Join([]string{p.ID, state, verifier, mode, base64.RawURLEncoding.EncodeToString([]byte(ret))}, "."),
		Path: "/api/auth/oauth", MaxAge: 600, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {p.ClientID},
		"redirect_uri":          {s.callbackURL(r, p)},
		"response_type":         {"code"},
		"scope":                 {strings.Join(p.Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	sep := "?"
	if strings.Contains(p.AuthURL, "?") {
		sep = "&"
	}
	http.Redirect(w, r, p.AuthURL+sep+q.Encode(), http.StatusFound)
}

func loginError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/login?error="+url.QueryEscape(code), http.StatusFound)
}

type outsideUser struct {
	Subject, Login, Email string
	Picture               string // address of their picture, if the provider gives one
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	p := s.provider(r.PathValue("provider"))
	if p == nil {
		writeErr(w, http.StatusNotFound, "unknown sign-in provider")
		return
	}
	c, err := r.Cookie(oauthCookie)
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/api/auth/oauth", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isSecure(r)})
	parts := []string{}
	if err == nil {
		parts = strings.Split(c.Value, ".")
	}
	state := r.URL.Query().Get("state")
	if len(parts) != 5 || parts[0] != p.ID || state == "" || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(state)) != 1 {
		loginError(w, r, "expired")
		return
	}
	if r.URL.Query().Get("error") != "" {
		loginError(w, r, "cancelled")
		return
	}
	who, err := s.exchange(r, p, r.URL.Query().Get("code"), parts[2])
	if err != nil {
		s.log.Warn("oauth exchange", "provider", p.ID, "err", err)
		loginError(w, r, "provider_failed")
		return
	}
	id := store.Identity{Provider: p.ID, Subject: who.Subject, Email: who.Email, Login: who.Login}

	// Confirming it's you: the outside account must be one already
	// connected to the signed-in account.
	if parts[3] == "2" {
		b, _ := base64.RawURLEncoding.DecodeString(parts[4])
		dest := safeReturn(string(b))
		tok := sessionToken(r)
		me, err := s.store.UserBySession(r.Context(), tok)
		if err != nil {
			loginError(w, r, "expired")
			return
		}
		owner, err := s.store.UserByIdentity(r.Context(), p.ID, who.Subject)
		if err != nil || owner.ID != me.ID {
			sep := "?"
			if strings.Contains(dest, "?") {
				sep = "&"
			}
			http.Redirect(w, r, dest+sep+"confirm_error="+url.QueryEscape(p.ID), http.StatusFound)
			return
		}
		if err := s.store.ConfirmSession(r.Context(), tok, clock()); err != nil {
			s.log.Error("confirm session", "err", err)
		}
		http.Redirect(w, r, dest, http.StatusFound)
		return
	}

	// Connecting to the signed-in account.
	if parts[3] == "1" {
		sc, err := r.Cookie(sessionCookie)
		var u store.User
		if err == nil {
			u, err = s.store.UserBySession(r.Context(), sc.Value)
		}
		if err != nil || s.isDemo(u) {
			loginError(w, r, "expired")
			return
		}
		// oauthStart checked for a recent confirmation, but the cookie that says
		// "connect" is kept by the browser, so check again here.
		if ok, err := s.fresh(r); err != nil || !ok {
			http.Redirect(w, r, "/o/"+url.PathEscape(u.Username)+"/account?link_error=confirm", http.StatusFound)
			return
		}
		dest := "/o/" + url.PathEscape(u.Username) + "/account?linked=" + url.QueryEscape(p.ID)
		if err := s.store.LinkIdentity(r.Context(), u.ID, id); err != nil {
			if !errors.Is(err, store.ErrConflict) {
				s.log.Error("link identity", "err", err)
			}
			dest = "/o/" + url.PathEscape(u.Username) + "/account?link_error=" + url.QueryEscape(p.ID)
		} else {
			s.copyAvatar(u.ID, p.ID, who.Picture)
			s.secured(r, u, "method.add", p.Name)
			s.notify(r, u.ID, p.Name+" connected", "Signing in with "+p.Name+" was connected to your account.")
		}
		http.Redirect(w, r, dest, http.StatusFound)
		return
	}

	u, err := s.store.UserByIdentity(r.Context(), p.ID, who.Subject)
	switch {
	case errors.Is(err, store.ErrNotFound) && s.signupOpen(r.Context()):
		if !s.signupAllowed(r) {
			loginError(w, r, "signup_limited")
			return
		}
		u, err = s.createFromIdentity(r.Context(), who)
		if err == nil {
			err = s.store.LinkIdentity(r.Context(), u.ID, id)
		}
		if err != nil {
			s.log.Error("oauth signup", "err", err)
			loginError(w, r, "signup_failed")
			return
		}
		s.secured(r, u, "account.create", p.Name)
	case errors.Is(err, store.ErrNotFound):
		loginError(w, r, "no_account")
		return
	case err != nil:
		s.log.Error("oauth lookup", "err", err)
		loginError(w, r, "provider_failed")
		return
	}
	s.copyAvatar(u.ID, p.ID, who.Picture)
	s.finishLogin(w, r, u, true)
}

// exchange trades the code for a token and reads who signed in.
func (s *Server) exchange(r *http.Request, p *OAuthProvider, code, verifier string) (outsideUser, error) {
	if code == "" {
		return outsideUser{}, errors.New("no code")
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {s.callbackURL(r, p)},
		"client_id": {p.ClientID}, "client_secret": {p.ClientSecret}, "code_verifier": {verifier},
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return outsideUser{}, err
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok); err != nil || tok.AccessToken == "" {
		return outsideUser{}, fmt.Errorf("token: %d %s", resp.StatusCode, tok.Error)
	}

	get := func(u string, dst any) error {
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("Accept", "application/json")
		resp, err := oauthHTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("%s: %d", u, resp.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst)
	}

	if p.github {
		var gh struct {
			ID     int64  `json:"id"`
			Login  string `json:"login"`
			Email  string `json:"email"`
			Avatar string `json:"avatar_url"`
		}
		if err := get(p.UserURL, &gh); err != nil || gh.ID == 0 {
			return outsideUser{}, fmt.Errorf("github user: %v", err)
		}
		return outsideUser{Subject: strconv.FormatInt(gh.ID, 10), Login: gh.Login, Email: gh.Email, Picture: gh.Avatar}, nil
	}
	var info struct {
		Sub      string `json:"sub"`
		Email    string `json:"email"`
		Verified *bool  `json:"email_verified"`
		Username string `json:"preferred_username"`
		Nickname string `json:"nickname"`
		Picture  string `json:"picture"`
	}
	if err := get(p.UserURL, &info); err != nil || info.Sub == "" {
		return outsideUser{}, fmt.Errorf("userinfo: %v", err)
	}
	login := info.Username
	if login == "" {
		login = info.Nickname
	}
	if login == "" && (info.Verified == nil || *info.Verified) {
		login, _, _ = strings.Cut(info.Email, "@")
	}
	return outsideUser{Subject: info.Sub, Login: login, Email: info.Email, Picture: info.Picture}, nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9_-]+`)

// createFromIdentity makes an account named after the provider login,
// adding a number when the name is taken.
func (s *Server) createFromIdentity(ctx context.Context, who outsideUser) (store.User, error) {
	base := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(who.Login), "-"), "-_")
	if len(base) > 28 {
		base = base[:28]
	}
	if len(base) < 3 {
		base = "dev-" + base
		base = strings.TrimRight(base, "-")
		if len(base) < 3 {
			base = "dev"
		}
	}
	for i := 0; i < 50; i++ {
		name := base
		if i > 0 {
			name = base + strconv.Itoa(i+1)
		}
		if !store.ValidSlug(name) || s.adminName(name) {
			continue
		}
		u, _, err := s.store.CreateUser(ctx, name)
		if errors.Is(err, store.ErrConflict) {
			continue
		}
		return u, err
	}
	return store.User{}, errors.New("no free username")
}

// finishLogin starts a session, unless the account is suspended. redirect is for browser flows (OAuth), which
// land on the dashboard; API logins get JSON.
func (s *Server) finishLogin(w http.ResponseWriter, r *http.Request, u store.User, redirect bool) {
	if off, err := s.store.Suspended(r.Context(), u.ID); err != nil {
		s.fail(w, err, "sign-in")
		return
	} else if off {
		if redirect {
			loginError(w, r, "suspended")
		} else {
			writeSuspended(w)
		}
		return
	}
	if on, err := s.needsTwoFactor(r, u); err != nil {
		s.fail(w, err, "2fa")
		return
	} else if on {
		// Half signed in: the code finishes it, through POST /api/auth/2fa.
		tok, err := s.store.CreateLoginChallenge(r.Context(), u.ID, challengeTTL)
		if err != nil {
			s.fail(w, err, "2fa challenge")
			return
		}
		if redirect {
			http.Redirect(w, r, "/login?challenge="+url.QueryEscape(tok), http.StatusFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"two_factor": true, "challenge": tok})
		return
	}
	if !s.startSession(w, r, u) {
		return
	}
	s.signIn(r, u)
	if redirect {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"username": u.Username})
}

func (s *Server) getIdentities(w http.ResponseWriter, r *http.Request, u store.User) {
	ids, err := s.store.Identities(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "identities")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": ids, "providers": s.providerList()})
}

func (s *Server) deleteIdentity(w http.ResponseWriter, r *http.Request, u store.User) {
	if !s.confirmed(w, r, u, "") {
		return
	}
	if err := s.store.UnlinkIdentity(r.Context(), u.ID, r.PathValue("provider")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not connected")
			return
		}
		s.fail(w, err, "unlink identity")
		return
	}
	name := r.PathValue("provider")
	if p := s.provider(name); p != nil {
		name = p.Name
	}
	s.secured(r, u, "method.remove", name)
	s.notify(r, u.ID, "sign-in method removed", "Signing in with "+r.PathValue("provider")+" was removed from your account.")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) providerList() []map[string]string {
	out := []map[string]string{}
	for _, p := range s.cfg.OAuth {
		out = append(out, map[string]string{"id": p.ID, "name": p.Name})
	}
	return out
}
