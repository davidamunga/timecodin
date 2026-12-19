package api

import (
	"io"
	"net/http"
	"testing"
	"testing/fstest"
)

func TestSPAFallback(t *testing.T) {
	ui := fstest.MapFS{
		"_shell.html":        {Data: []byte("<!doctype html><title>TimeCodin</title>")},
		"assets/app-1a2b.js": {Data: []byte("console.log(1)")},
	}
	srv, _ := newServer(t, Config{UI: ui})

	cases := []struct {
		path, wantType string
		wantCode       int
		wantImmutable  bool
	}{
		{"/o/acme/teams", "text/html", 200, false},            // client route: the shell
		{"/assets/app-1a2b.js", "text/javascript", 200, true}, // real asset, cached forever
		{"/assets/gone-9z9z.js", "text/plain", 404, false},    // stale asset: never HTML
		{"/api/nope", "application/json", 404, false},         // API stays JSON
	}
	for _, c := range cases {
		resp, err := http.Get(srv.URL + c.path)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.wantCode {
			t.Errorf("%s: status %d, want %d", c.path, resp.StatusCode, c.wantCode)
		}
		if ct := resp.Header.Get("Content-Type"); len(ct) < len(c.wantType) || ct[:len(c.wantType)] != c.wantType {
			t.Errorf("%s: content type %q, want %s", c.path, ct, c.wantType)
		}
		immutable := resp.Header.Get("Cache-Control") == "public, max-age=31536000, immutable"
		if immutable != c.wantImmutable {
			t.Errorf("%s: Cache-Control %q", c.path, resp.Header.Get("Cache-Control"))
		}
	}
}
