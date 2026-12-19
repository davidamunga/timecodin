package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	_, key, err := st.CreateUser(context.Background(), "tester")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true}).Handler())
	t.Cleanup(srv.Close)
	return srv, key
}

func do(t *testing.T, method, url, key, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(key)))
	}
	req.Header.Set("User-Agent", "wakatime/v1.102.1 (darwin-23.4.0-arm64) go1.22.2 vscode/1.89.0 vscode-wakatime/24.4.1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestAuthRequired(t *testing.T) {
	srv, key := setup(t)
	if code, _ := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", "", `[]`); code != 401 {
		t.Fatalf("no key: %d", code)
	}
	if code, _ := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", "nope", `[]`); code != 401 {
		t.Fatalf("bad key: %d", code)
	}
	if code, _ := do(t, "GET", srv.URL+"/api/v1/users/someoneelse/durations", key, ""); code != 403 {
		t.Fatalf("other user: %d", code)
	}
}

func TestBulkIngestDedupAndDurations(t *testing.T) {
	srv, key := setup(t)
	now := time.Now()
	base := float64(time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location()).Unix())
	body := func() string {
		hbs := []map[string]any{
			{"entity": "/p/a.go", "type": "file", "time": base, "project": "p", "language": "Go", "is_write": false, "dependencies": []string{"fmt"}},
			{"entity": "/p/a.go", "type": "file", "time": base + 60, "project": "p", "language": "Go"},
			{"entity": "/p/a.go", "type": "file", "time": base + 120, "project": "p", "language": "Go", "is_write": true},
			{"type": "file", "time": base + 130}, // invalid: no entity
		}
		b, _ := json.Marshal(hbs)
		return string(b)
	}

	code, resp := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, body())
	if code != 201 {
		t.Fatalf("bulk: %d %s", code, resp)
	}
	var out struct {
		Responses [][2]json.RawMessage `json:"responses"`
	}
	if err := json.Unmarshal([]byte(resp), &out); err != nil || len(out.Responses) != 4 {
		t.Fatalf("responses: %v %s", err, resp)
	}
	if string(out.Responses[0][1]) != "201" || string(out.Responses[3][1]) != "400" {
		t.Fatalf("statuses: %s", resp)
	}

	// Resending the same batch must not create duplicates.
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, body())
	_, hb := do(t, "GET", srv.URL+"/api/v1/users/current/heartbeats", key, "")
	if n := strings.Count(hb, `"entity"`); n != 3 {
		t.Fatalf("want 3 stored heartbeats, got %d: %s", n, hb)
	}
	if !strings.Contains(hb, `"editor":"vscode"`) {
		t.Fatalf("editor not parsed from user agent: %s", hb)
	}

	_, dur := do(t, "GET", srv.URL+"/api/v1/users/current/durations", key, "")
	var d struct {
		Data []struct {
			Project  string  `json:"project"`
			Duration float64 `json:"duration"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(dur), &d); err != nil || len(d.Data) != 1 || d.Data[0].Duration != 120 {
		t.Fatalf("durations: %v %s", err, dur)
	}
}

func TestSingleHeartbeat(t *testing.T) {
	srv, key := setup(t)
	code, resp := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats", key,
		`{"entity":"/x.go","type":"file","time":1700000000.5}`)
	if code != 202 || !strings.Contains(resp, `"data"`) {
		t.Fatalf("single: %d %s", code, resp)
	}
	if code, _ := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats", key, `{"type":"file"}`); code != 400 {
		t.Fatalf("invalid single: %d", code)
	}
}

// wakatime-cli appends "/users/current/..." to api_url, so with
// api_url = http://host/api the paths carry no "/v1". Verified against the
// real CLI; keep this route set working.
func TestCLIRoutesWithoutV1(t *testing.T) {
	srv, key := setup(t)
	code, _ := do(t, "POST", srv.URL+"/api/users/current/heartbeats.bulk", key,
		`[{"entity":"/x.go","type":"file","time":1700000000}]`)
	if code != 201 {
		t.Fatalf("bulk without v1: %d", code)
	}
	if code, _ := do(t, "GET", srv.URL+"/api/users/current/statusbar/today", key, ""); code != 200 {
		t.Fatalf("statusbar: %d", code)
	}
}
