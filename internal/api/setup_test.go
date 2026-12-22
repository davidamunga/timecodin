package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstallScripts(t *testing.T) {
	st := openTestStore(t)
	defer st.Close()
	get := func(cfg Config, path, host string) (int, string) {
		t.Helper()
		cfg.ReleaseRepo = "o/r"
		r := httptest.NewRequest("GET", path, nil)
		r.Host = host
		w := httptest.NewRecorder()
		New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg).Handler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, path := range []string{"/install.sh", "/install.ps1"} {
		for host, cfg := range map[string]Config{"localhost:8080": {}, "[::1]:8080": {}, "inside:1": {PublicURL: "https://time.example.com/"}} {
			want := "http://" + host
			if cfg.PublicURL != "" {
				want = "https://time.example.com"
			}
			code, body := get(cfg, path, host)
			if code != 200 || !strings.Contains(body, "'"+want+"'") || !strings.Contains(body, "o/r") || strings.Contains(body, "@ORIGIN@") || strings.Contains(body, "@REPO@") {
				t.Errorf("%s for %s: %d\n%s", path, host, code, body)
			}
		}
		// Nothing a request says may become part of the program.
		for _, host := range []string{"a';id;'", "a$(id)", "a`id`", "a\"b", "a b", "a\nid", "a/b", ""} {
			if code, body := get(Config{}, path, host); code == 200 {
				t.Errorf("%s made a script for host %q:\n%s", path, host, body)
			}
		}
	}
}

func TestSetupProgress(t *testing.T) {
	srv, _, _, _ := mailServer(t)
	b := register(t, srv, "ada", "ada password")
	check := func(computers float64, activity bool) {
		t.Helper()
		code, body := sendJSON(t, b, "GET", srv.URL+"/api/account/setup", "")
		if code != 200 || body["computers"] != computers || body["activity"] != activity {
			t.Fatalf("want %v computers, activity %v: %d %v", computers, activity, code, body)
		}
	}
	check(0, false)
	device, code := startLogin(t, srv.URL)
	if status, body := sendJSON(t, b, "POST", srv.URL+"/api/device/approve", `{"code":"`+code+`","allow":true}`); status != 200 {
		t.Fatalf("approve: %d %v", status, body)
	}
	_, got := poll(t, srv.URL, device)
	check(1, false)
	req, _ := http.NewRequest("POST", srv.URL+"/api/v1/users/current/heartbeats", strings.NewReader(`{"entity":"/a.go","type":"file","time":1700000000}`))
	req.Header.Set("Authorization", "Bearer "+got["api_key"].(string))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode/100 != 2 {
		t.Fatalf("heartbeat: %v %v", resp, err)
	}
	resp.Body.Close()
	check(1, true)
}
