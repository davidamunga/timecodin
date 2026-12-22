package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/davidamunga/timecodin/internal/update"
)

func TestUpdateNotice(t *testing.T) {
	st := openTestStore(t)
	defer st.Close()
	rel := update.Release{Tag: "v0.4.0", Page: "https://github.com/o/r/releases/tag/v0.4.0", Notes: "- **New:** things"}
	var fail error
	s := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true, Version: "0.3.0", UpdateCommand: "sudo timecodin update",
		LatestRelease: func(context.Context) (update.Release, error) { return rel, fail }})
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	root, bob := newClient(t, srv), newClient(t, srv)
	root.must(201, "POST", "/api/auth/register", `{"username":"root","password":"root-password"}`)
	bob.must(201, "POST", "/api/auth/register", `{"username":"bob","password":"bob-password"}`)
	sees := func(c *client, want bool) {
		t.Helper()
		if out := c.must(200, "GET", "/api/auth/me", ""); strings.Contains(out, "v0.4.0") != want {
			t.Errorf("want a notice: %v, got %s", want, out)
		}
	}
	sees(root, false) // not looked yet

	s.CheckUpdateOnce(t.Context())
	sees(root, true)
	sees(bob, false)
	if out := root.must(200, "GET", "/api/admin", ""); !strings.Contains(out, "things") || !strings.Contains(out, rel.Page) || !strings.Contains(out, "sudo timecodin update") {
		t.Errorf("admin page: %s", out)
	}

	// GitHub out of reach: what was found still holds.
	fail = errors.New("offline")
	s.CheckUpdateOnce(t.Context())
	sees(root, true)

	// An address that isn't GitHub's never becomes a link.
	fail, rel.Page = nil, "javascript:alert(1)"
	s.CheckUpdateOnce(t.Context())
	if out := root.must(200, "GET", "/api/admin", ""); strings.Contains(out, "javascript:") {
		t.Errorf("admin page: %s", out)
	}

	// The release was taken back.
	rel.Tag = "v0.3.0"
	s.CheckUpdateOnce(t.Context())
	sees(root, false)
}
