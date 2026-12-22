package api

import (
	_ "embed"
	"net/http"
	"regexp"
	"strings"

	"github.com/davidamunga/timecodin/internal/store"
)

// Connecting a computer: one command that installs the program and signs in,
// and what the setup guide needs to say how far someone has got.

//go:embed installers/install.sh
var installSh string

//go:embed installers/install.ps1
var installPs1 string

// The scripts carry the server's address and the repository inside quotes.
// These allow nothing that could end the quotes, whatever a request says.
var (
	plainOrigin = regexp.MustCompile(`^https?://[A-Za-z0-9.\-]+(:[0-9]+)?$|^https?://\[[0-9A-Fa-f:.]+\](:[0-9]+)?$`)
	plainRepo   = regexp.MustCompile(`^[A-Za-z0-9_.\-]+/[A-Za-z0-9_.\-]+$`)
)

func (s *Server) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /install.sh", s.installer(installSh))
	mux.HandleFunc("GET /install.ps1", s.installer(installPs1))
	mux.HandleFunc("GET /api/account/setup", s.signedIn(s.getSetup))
}

// origin is the address people reach this server at, without a slash at the
// end. With PublicURL unset it is built from the request.
func (s *Server) origin(r *http.Request) string {
	if base := strings.TrimRight(s.cfg.PublicURL, "/"); base != "" {
		return base
	}
	if isSecure(r) {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func (s *Server) installer(script string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := s.origin(r)
		if !plainOrigin.MatchString(origin) || !plainRepo.MatchString(s.cfg.ReleaseRepo) {
			http.Error(w, "This server can't make an install script. Its admin can set -public-url.", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Vary", "Host")
		w.Write([]byte(strings.NewReplacer("@ORIGIN@", origin, "@REPO@", s.cfg.ReleaseRepo).Replace(script)))
	}
}

func (s *Server) getSetup(w http.ResponseWriter, r *http.Request, u store.User) {
	computers, err := s.store.Computers(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "setup")
		return
	}
	_, _, count, err := s.store.HeartbeatStats(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "setup")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"computers": len(computers),
		"activity":  count > 0,
		"releases":  "https://github.com/" + s.cfg.ReleaseRepo + "/releases/latest",
	})
}
