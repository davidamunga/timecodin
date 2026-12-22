package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestOrgAuditLog(t *testing.T) {
	srv, st := newServer(t, Config{})
	ctx := context.Background()
	_, alice, _ := st.CreateUser(ctx, "alice")
	_, bob, _ := st.CreateUser(ctx, "bob")
	u := srv.URL + "/api/orgs/acme"
	must := func(want int, method, url, key, body string) string {
		t.Helper()
		code, out := call(t, method, url, key, body)
		if code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, url, code, want, out)
		}
		return out
	}
	must(201, "POST", srv.URL+"/api/orgs", alice, `{"name":"Acme","slug":"acme"}`)
	must(201, "POST", u+"/members", alice, `{"username":"bob","role":"member"}`)
	must(200, "POST", srv.URL+"/api/account/requests/acme/accept", bob, `{}`)
	must(204, "PATCH", u+"/members/bob", alice, `{"role":"admin"}`)
	must(204, "PATCH", u+"/members/bob", alice, `{"role":"admin"}`) // no change, no entry
	must(200, "PATCH", u, alice, `{"name":"Acme Inc","settings":{"timeout_minutes":20,"hide_file_names":true,"member_stats":"everyone"}}`)
	must(201, "POST", u+"/teams", alice, `{"name":"Core","slug":"core"}`)
	must(204, "DELETE", u+"/members/bob", alice, "")

	var log struct {
		Data []struct{ Actor, Action, Target, Detail string }
		More bool
	}
	json.Unmarshal([]byte(must(200, "GET", u+"/audit", alice, "")), &log)
	var got []string
	for _, e := range log.Data {
		got = append(got, e.Actor+" "+e.Action+" "+e.Target+" "+e.Detail)
	}
	want := []string{
		"alice member.remove bob admin",
		"alice team.create Core ",
		"alice org.settings  idle timeout 15 → 20 min; file names hidden",
		"alice org.rename  Acme → Acme Inc",
		"alice member.role bob member → admin",
		"bob member.join  member",
		"alice member.ask bob member",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") || log.More {
		t.Fatalf("audit log:\n%s", strings.Join(got, "\n"))
	}
	// Members can't read it.
	must(201, "POST", u+"/members", alice, `{"username":"bob","role":"member"}`)
	must(200, "POST", srv.URL+"/api/account/requests/acme/accept", bob, `{}`)
	must(403, "GET", u+"/audit", bob, "")
}

func TestMetrics(t *testing.T) {
	off, _ := newServer(t, Config{})
	if code, _ := call(t, "GET", off.URL+"/metrics", "", ""); code == 200 {
		t.Fatal("metrics should be off unless asked for")
	}
	srv, st := newServer(t, Config{Metrics: true, MetricsToken: "scrape-me"})
	_, key, _ := st.CreateUser(context.Background(), "ana")
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", key, `[{"entity":"/a.go","type":"file","time":1700000000},{"entity":"/b.go","type":"file","time":1700000060}]`)
	if code, _ := doHeader(t, "GET", srv.URL+"/metrics", "Bearer wrong"); code != 401 {
		t.Fatalf("wrong token: %d", code)
	}
	code, out := doHeader(t, "GET", srv.URL+"/metrics", "Bearer scrape-me")
	for _, line := range []string{
		"timecodin_users 1",
		"timecodin_heartbeats_received_total 2",
		`timecodin_http_requests_total{method="POST",route="/api/v1/users/{user}/heartbeats.bulk",code="2xx"} 1`,
		`timecodin_http_request_duration_seconds_count{route="/api/v1/users/{user}/heartbeats.bulk"} 1`,
		"# TYPE timecodin_http_request_duration_seconds histogram",
	} {
		if code != 200 || !strings.Contains(out, line+"\n") {
			t.Fatalf("missing %q in:\n%s", line, out)
		}
	}
}
