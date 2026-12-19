package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

func TestForwarding(t *testing.T) {
	ctx := context.Background()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	// The team's hosted server, where the user has an account and key.
	hostedStore := openTestStore(t)
	t.Cleanup(func() { hostedStore.Close() })
	_, hostedKey, err := hostedStore.CreateUser(ctx, "remote-kim")
	if err != nil {
		t.Fatal(err)
	}
	hosted := httptest.NewServer(New(hostedStore, quiet, Config{}).Handler())
	t.Cleanup(hosted.Close)

	// The local install.
	localStore := openTestStore(t)
	t.Cleanup(func() { localStore.Close() })
	_, localKey, _ := localStore.CreateUser(ctx, "kim")
	local := New(localStore, quiet, Config{ForwardPrivate: true})
	localSrv := httptest.NewServer(local.Handler())
	t.Cleanup(localSrv.Close)

	beat := func(t0 float64, n int) string {
		var b strings.Builder
		b.WriteString("[")
		for i := range n {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"entity":"/src/a%d.go","type":"file","time":%f,"project":"app","language":"Go"}`, i, t0+float64(i*60))
		}
		b.WriteString("]")
		return b.String()
	}
	now := float64(time.Now().Unix()) - 3600
	if code, out := do(t, "POST", localSrv.URL+"/api/v1/users/current/heartbeats.bulk", localKey, beat(now, 10)); code != 201 {
		t.Fatalf("local ingest: %d %s", code, out)
	}

	put := func(srvURL, body string) (int, string) {
		return doJSON(t, "PUT", srvURL+"/api/account/forward", localKey, body)
	}
	if code, out := put(localSrv.URL, `{"url":"`+hosted.URL+`","api_key":"not-a-key"}`); code != 400 || !strings.Contains(out, "rejected") {
		t.Fatalf("bad key should be refused: %d %s", code, out)
	}
	// Without history, only heartbeats recorded from now on are sent.
	if code, out := put(localSrv.URL, `{"url":"`+hosted.URL+`/api","api_key":"`+hostedKey+`"}`); code != 200 {
		t.Fatalf("set forward: %d %s", code, out)
	}
	local.ForwardOnce(ctx)
	if n := count(t, hostedStore); n != 0 {
		t.Fatalf("history was sent without asking: %d", n)
	}
	do(t, "POST", localSrv.URL+"/api/v1/users/current/heartbeats.bulk", localKey, beat(now+1200, 30))
	local.ForwardOnce(ctx)
	if n := count(t, hostedStore); n != 30 {
		t.Fatalf("expected 30 forwarded, got %d", n)
	}
	// With history, everything goes, and nothing is sent twice.
	put(localSrv.URL, `{"url":"`+hosted.URL+`","api_key":"`+hostedKey+`","history":true}`)
	local.ForwardOnce(ctx)
	local.ForwardOnce(ctx)
	if n := count(t, hostedStore); n != 40 {
		t.Fatalf("expected all 40 after history, got %d", n)
	}
	if code, out := doJSON(t, "GET", localSrv.URL+"/api/account/forward", localKey, ""); code != 200 || !strings.Contains(out, `"sent":40`) {
		t.Fatalf("status: %d %s", code, out)
	}

	// A public instance will not forward to a private address.
	public := httptest.NewServer(New(localStore, quiet, Config{}).Handler())
	t.Cleanup(public.Close)
	if code, out := put(public.URL, `{"url":"`+hosted.URL+`","api_key":"`+hostedKey+`"}`); code != 400 || !strings.Contains(out, "private network") {
		t.Fatalf("private target should be refused: %d %s", code, out)
	}
}

func TestForwardBase(t *testing.T) {
	for in, want := range map[string]string{
		"timecodin.example.com":            "https://timecodin.example.com/api/v1",
		"https://timecodin.example.com/":   "https://timecodin.example.com/api/v1",
		"https://x.dev/api":                "https://x.dev/api/v1",
		"https://api.wakatime.com/api/v1/": "https://api.wakatime.com/api/v1",
		"http://10.0.0.5:8080/sub/api?x=1": "http://10.0.0.5:8080/sub/api/v1",
	} {
		if got, err := forwardBase(in); err != nil || got != want {
			t.Errorf("forwardBase(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := forwardBase("ftp://x"); err == nil {
		t.Error("ftp should be refused")
	}
}

func count(t *testing.T, st store.Store) int {
	t.Helper()
	id, err := st.UserIDByUsername(context.Background(), "remote-kim")
	if err != nil {
		t.Fatal(err)
	}
	hbs, err := st.Heartbeats(context.Background(), id, 0, 1e12)
	if err != nil {
		t.Fatal(err)
	}
	return len(hbs)
}

func doJSON(t *testing.T, method, url, key, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", basicAuth(key))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}
