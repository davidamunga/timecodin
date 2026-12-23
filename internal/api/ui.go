package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// spa serves the embedded dashboard. Real files (hashed assets) are served
// directly; every other path gets the app shell so client-side routes such as
// /login work on a hard refresh. Unknown /api paths stay JSON 404s.
func (s *Server) spa() http.Handler {
	var csp, page string
	if shell, err := fs.ReadFile(s.cfg.UI, "_shell.html"); err == nil {
		csp, page = contentPolicy(shell), string(shell)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "_shell.html"
		}
		if fi, err := fs.Stat(s.cfg.UI, name); err != nil || fi.IsDir() {
			// A missing hashed asset (usually a stale tab after a deploy) must
			// not get HTML back: the browser would try to run it as a script.
			// Nor must a picture for links that is gone.
			if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "share/") {
				http.NotFound(w, r)
				return
			}
			name = "_shell.html"
		}
		if strings.HasPrefix(name, "assets/") {
			// Filenames carry a content hash, so they can be cached forever.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if strings.HasPrefix(name, "share/") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if name == "_shell.html" && csp != "" {
			w.Header().Set("Content-Security-Policy", csp)
		}
		if name == "_shell.html" && page != "" {
			writePage(w, s.withHead(page, s.head(r)))
			return
		}
		http.ServeFileFS(w, r, s.cfg.UI, name)
	})
}
