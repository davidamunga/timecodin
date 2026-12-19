package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestReadOnlyTokens(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ana","password":"ana-password"}`)), &reg)
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats", reg.APIKey, `{"entity":"/x.go","type":"file","time":1700000000,"project":"p"}`)

	a.must(400, "POST", "/api/account/tokens", `{"name":"  "}`)
	var made struct {
		Token string
		Data  struct {
			ID   int64
			Hint string
		}
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/account/tokens", `{"name":"Grafana"}`)), &made)
	if !strings.HasPrefix(made.Token, "dlr_") || !strings.HasSuffix(made.Token, made.Data.Hint) {
		t.Fatalf("token: %+v", made)
	}
	list := a.must(200, "GET", "/api/account/tokens", "")
	if !strings.Contains(list, `"name":"Grafana"`) || strings.Contains(list, made.Token) {
		t.Fatalf("list: %s", list)
	}

	tok := made.Token
	for path, want := range map[string]int{
		"/api/v1/users/current/heartbeats?date=2023-11-14": 200,
		"/api/v1/users/current/stats/last_7_days":          200,
		"/api/insights":       200,
		"/api/account/export": 200,
		"/api/account":        403,
		"/api/account/tokens": 403,
		"/api/auth/me":        403,
	} {
		if code, out := do(t, "GET", srv.URL+path, tok, ""); code != want {
			t.Errorf("GET %s: %d, want %d: %s", path, code, want, out)
		}
	}
	// Bearer works too, as scripts send it.
	if code, _ := doHeader(t, "GET", srv.URL+"/api/insights", "Bearer "+tok); code != 200 {
		t.Fatalf("bearer: %d", code)
	}
	// Nothing that writes.
	if code, _ := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats", tok, `{"entity":"/y.go","type":"file","time":1700000100}`); code != 403 {
		t.Fatalf("token wrote a heartbeat: %d", code)
	}
	// It can't start a session.
	b := newClient(t, srv)
	b.must(401, "POST", "/api/auth/login", `{"api_key":"`+tok+`"}`)

	a.must(204, "DELETE", "/api/account/tokens/"+itoa(made.Data.ID), "")
	if code, _ := do(t, "GET", srv.URL+"/api/insights", tok, ""); code != 401 {
		t.Fatalf("revoked token still works: %d", code)
	}
	a.must(404, "DELETE", "/api/account/tokens/"+itoa(made.Data.ID), "")
}

func doHeader(t *testing.T, method, url, auth string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	req.Header.Set("Authorization", auth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}
