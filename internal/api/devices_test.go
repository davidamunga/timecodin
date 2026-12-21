package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// startLogin is the computer's side: it starts a browser sign-in.
func startLogin(t *testing.T, srvURL string) (device, code string) {
	t.Helper()
	b := &http.Client{}
	status, body := sendJSON(t, b, "POST", srvURL+"/api/device/start", `{"name":"ada-laptop\r\nX-Evil: 1"}`)
	if status != 200 || body["device_code"] == nil || body["verify_path"] != "/device?code="+body["user_code"].(string) {
		t.Fatalf("start: %d %v", status, body)
	}
	return body["device_code"].(string), body["user_code"].(string)
}

func poll(t *testing.T, srvURL, device string) (int, map[string]any) {
	t.Helper()
	return sendJSON(t, &http.Client{}, "POST", srvURL+"/api/device/poll", `{"device_code":"`+device+`"}`)
}

// heartbeatWith says whether a key can send time.
func heartbeatWith(t *testing.T, srvURL, key string) int {
	t.Helper()
	req, _ := http.NewRequest("GET", srvURL+"/api/v1/users/current/status_bar/today", nil)
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(key)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestSignInAComputerThroughTheBrowser(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	device, code := startLogin(t, srv.URL)

	if status, body := poll(t, srv.URL, device); status != 202 || body["status"] != "pending" {
		t.Fatalf("first poll: %d %v", status, body)
	}
	if status, body := poll(t, srv.URL, device); status != 429 || body["status"] != "slow_down" {
		t.Fatalf("polling too fast: %d %v", status, body)
	}

	// The code may be typed loosely; the computer's name stays on one line.
	status, d := sendJSON(t, b, "GET", srv.URL+"/api/device?code="+code[:4]+"%20"+code[5:], "")
	if status != 200 || d["name"] != "ada-laptop X-Evil: 1" || d["ip"] == "" {
		t.Fatalf("look up the code: %d %v", status, d)
	}
	if status, body := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":true}`); status != 200 {
		t.Fatalf("allow: %d %v", status, body)
	}
	if status, _ := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":true}`); status != 404 {
		t.Fatalf("allowing twice: %d", status)
	}

	status, got := poll(t, srv.URL, device)
	key, _ := got["api_key"].(string)
	if status != 200 || got["username"] != "ada" || len(key) != 36 {
		t.Fatalf("collect the key: %d %v", status, got)
	}
	if status, _ := poll(t, srv.URL, device); status != 410 {
		t.Fatalf("collecting the key twice: %d", status)
	}
	if heartbeatWith(t, srv.URL, key) != 200 {
		t.Fatal("the computer's key can't send time")
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/account", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("the computer's key opened the dashboard: %d", resp.StatusCode)
	}

	_, list := sendJSON(t, b, "GET", srv.URL+"/api/account/computers", "")
	cs, _ := list["data"].([]any)
	if len(cs) != 1 {
		t.Fatalf("computers: %v", list)
	}
	c := cs[0].(map[string]any)
	if c["hint"] != key[32:] || c["name"] != "ada-laptop X-Evil: 1" {
		t.Fatalf("computer: %v", c)
	}
	id := strconv.Itoa(int(c["id"].(float64)))

	// Someone else can't revoke it; ada can.
	bob := register(t, srv, "bob", "bob password")
	if status, _ := sendJSON(t, bob, "DELETE", srv.URL+"/api/account/computers/"+id, ""); status != 404 {
		t.Fatalf("bob revokes ada's computer: %d", status)
	}
	if status, _ := sendJSON(t, b, "DELETE", srv.URL+"/api/account/computers/"+id, ""); status != 204 {
		t.Fatalf("revoke: %d", status)
	}
	if heartbeatWith(t, srv.URL, key) != 401 {
		t.Fatal("a revoked key still sends time")
	}
}

func TestDeniedAndExpiredSignIns(t *testing.T) {
	srv, _, st, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	device, code := startLogin(t, srv.URL)
	if status, _ := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":false}`); status != 200 {
		t.Fatalf("deny: %d", status)
	}
	if status, body := poll(t, srv.URL, device); status != 403 || body["status"] != "denied" {
		t.Fatalf("after denying: %d %v", status, body)
	}

	dev, code2, err := st.StartDeviceLogin(context.Background(), "old", "127.0.0.1", -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := sendJSON(t, b, "GET", srv.URL+"/api/device?code="+code2, ""); status != 404 {
		t.Fatalf("an expired code: %d", status)
	}
	if status, body := poll(t, srv.URL, dev); status != 410 || body["status"] != "expired" {
		t.Fatalf("polling an expired sign-in: %d %v", status, body)
	}
}

func TestAllowingAComputerAsksAgainAndNeedsABrowser(t *testing.T) {
	srv, _, st, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	_, code := startLogin(t, srv.URL)

	// The account key can't approve a computer.
	ada, _, _ := st.UserForLogin(context.Background(), "ada")
	key, _ := st.RotateAPIKey(context.Background(), ada.ID)
	req, _ := http.NewRequest("POST", srv.URL+"/api/device/approve", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("approving with the account key: %d", resp.StatusCode)
	}

	later(t, 11*time.Minute)
	if status, body := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":true}`); status != 403 || body["confirm"] != true {
		t.Fatalf("allowing on a stale sign-in: %d %v", status, body)
	}
	// Denying is always safe, so it doesn't ask.
	if status, _ := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":false}`); status != 200 {
		t.Fatalf("denying on a stale sign-in: %d", status)
	}
}

func TestWrongCodesAreLimited(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	_, code := startLogin(t, srv.URL)
	for i := range deviceGuesses {
		if status, _ := sendJSON(t, b, "GET", srv.URL+"/api/device?code=BBBB-BBBB", ""); status != 404 {
			t.Fatalf("wrong code %d: %d", i, status)
		}
	}
	if status, _ := sendJSON(t, b, "GET", srv.URL+"/api/device?code="+code, ""); status != 429 {
		t.Fatalf("after %d wrong codes: %d", deviceGuesses, status)
	}
}
