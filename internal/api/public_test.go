package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPublicProfileAndBadge(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"pia","password":"pia-password"}`)), &reg)
	start := float64(time.Now().Add(-90 * time.Minute).Unix())
	var hb []string
	for i := 0; i <= 60; i++ {
		hb = append(hb, fmt.Sprintf(`{"entity":"/s/secret-app/x.go","type":"file","time":%f,"project":"secret-app","language":"Go"}`, start+float64(i*60)))
	}
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, "["+strings.Join(hb, ",")+"]")

	anon := newClient(t, srv)
	// Private by default, and indistinguishable from a missing user.
	anon.must(404, "GET", "/api/public/users/pia", "")
	anon.must(404, "GET", "/api/public/users/nobody-here", "")
	if out := anon.must(404, "GET", "/api/public/users/pia/badge.svg", ""); !strings.Contains(out, "private") {
		t.Fatalf("private badge: %s", out)
	}

	a.must(200, "PUT", "/api/account/profile", `{"public":true}`)
	out := anon.must(200, "GET", "/api/public/users/pia?days=7", "")
	if strings.Contains(out, "secret-app") || !strings.Contains(out, `"name":"Go"`) {
		t.Fatalf("project names must stay hidden: %s", out)
	}
	if svg := anon.must(200, "GET", "/api/public/users/pia/badge.svg?days=7", ""); !strings.Contains(svg, "1.0 hrs / week") || !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("badge: %s", svg)
	}
	anon.must(404, "GET", "/api/public/users/pia/badge.svg?project=secret-app", "")

	a.must(200, "PUT", "/api/account/profile", `{"public":true,"show_projects":true}`)
	if svg := anon.must(200, "GET", "/api/public/users/pia/badge.svg?project=secret-app", ""); !strings.Contains(svg, "secret-app") {
		t.Fatalf("project badge: %s", svg)
	}
	// Turning the profile off also turns project names off.
	if out := a.must(200, "PUT", "/api/account/profile", `{"public":false,"show_projects":true}`); !strings.Contains(out, `"show_projects":false`) {
		t.Fatalf("profile: %s", out)
	}
	anon.must(404, "GET", "/api/public/users/pia", "")
}

func TestBadgeEscapes(t *testing.T) {
	if svg := string(badgeSVG(`<script>`, "1 hr")); strings.Contains(svg, "<script>") {
		t.Fatalf("label not escaped: %s", svg)
	}
}
