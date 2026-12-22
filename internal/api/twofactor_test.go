package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/totp"
)

func TestTwoFactor(t *testing.T) {
	srv, app, _ := reviewServer(t, Config{AllowSignup: true})
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)

	a.must(403, "POST", "/api/account/2fa/setup", `{"password":"wrong-password"}`)
	var setup struct {
		Secret string
		URL    string
		QRSVG  string `json:"qr_svg"`
	}
	json.Unmarshal([]byte(a.must(200, "POST", "/api/account/2fa/setup", `{"password":"ana-password"}`)), &setup)
	if !strings.HasPrefix(setup.URL, "otpauth://totp/TimeCodin:ana?") || !strings.HasPrefix(setup.QRSVG, "<svg") {
		t.Fatalf("setup: %+v", setup)
	}
	code := func(offset int64) string {
		c, _ := totp.CodeAt(setup.Secret, totp.StepAt(time.Now())+offset)
		return c
	}
	a.must(400, "POST", "/api/account/2fa/enable", `{"code":"000000"}`)
	var en struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	// The previous step's code, so the current one is still fresh for sign-in.
	json.Unmarshal([]byte(a.must(200, "POST", "/api/account/2fa/enable", fmt.Sprintf(`{"code":%q}`, code(-1)))), &en)
	if len(en.RecoveryCodes) != 10 || len(en.RecoveryCodes[0]) != 12 {
		t.Fatalf("recovery codes: %v", en.RecoveryCodes)
	}
	if !strings.Contains(a.must(200, "GET", "/api/account/2fa", ""), `"enabled":true`) {
		t.Fatal("not enabled")
	}

	// A password alone no longer signs in.
	login := func(body string) (*client, string) {
		c := newClient(t, srv)
		var r struct {
			TwoFactor bool `json:"two_factor"`
			Challenge string
		}
		json.Unmarshal([]byte(c.must(200, "POST", "/api/auth/login", body)), &r)
		if !r.TwoFactor || r.Challenge == "" {
			t.Fatalf("login without a code: %+v", r)
		}
		c.must(401, "GET", "/api/auth/me", "")
		return c, r.Challenge
	}
	b, ch := login(`{"username":"ana","password":"ana-password"}`)
	b.must(401, "POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":"123456"}`, ch))
	used := code(0)
	b.must(200, "POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":%q}`, ch, used))
	b.must(200, "GET", "/api/auth/me", "")

	// The same code can't be used twice, even on a new sign-in. Asking for
	// code(0) again would give a new one when 30 seconds have just passed.
	c, ch2 := login(`{"username":"ana","password":"ana-password"}`)
	c.must(401, "POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":%q}`, ch2, used))
	// A recovery code works once.
	c.must(200, "POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":%q}`, ch2, strings.ToUpper(en.RecoveryCodes[0])))
	d, ch3 := login(`{"api_key":"` + reg.APIKey + `"}`) // the API key sign-in asks too
	d.must(401, "POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":%q}`, ch3, en.RecoveryCodes[0]))
	if !strings.Contains(a.must(200, "GET", "/api/account/2fa", ""), `"recovery_left":9`) {
		t.Fatal("recovery code not used up")
	}
	// A challenge dies after five tries.
	for range 4 {
		d.call("POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":"000000"}`, ch3))
	}
	if code, out := d.call("POST", "/api/auth/2fa", fmt.Sprintf(`{"challenge":%q,"code":%q}`, ch3, en.RecoveryCodes[1])); code != 401 || !strings.Contains(out, "expired") {
		t.Fatalf("challenge outlived its attempts: %d %s", code, out)
	}

	// Editor plugins keep working with the API key alone.
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/current/status_bar/today", reg.APIKey, ""); code != 200 {
		t.Fatalf("api key blocked by 2fa: %d", code)
	}

	// Ten wrong tries from this address by now, which locks it: start over.
	app.limiter = newLimiter()

	// Turning it off needs a code.
	a.must(400, "POST", "/api/account/2fa/disable", `{"code":"000000"}`)
	a.must(204, "POST", "/api/account/2fa/disable", fmt.Sprintf(`{"code":%q}`, en.RecoveryCodes[2]))
	e := newClient(t, srv)
	if out := e.must(200, "POST", "/api/auth/login", `{"username":"ana","password":"ana-password"}`); strings.Contains(out, "two_factor") {
		t.Fatalf("still asks for a code: %s", out)
	}
}
