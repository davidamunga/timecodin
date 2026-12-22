package api

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/update"
)

const (
	updateEvery = 24 * time.Hour
	maxNotes    = 20_000 // characters of release notes shown
)

// newRelease is what admins are told about a version newer than this one.
type newRelease struct {
	Tag   string `json:"tag"`
	Page  string `json:"page"`
	Notes string `json:"notes"`
}

// StartUpdateCheck asks about once a day whether a newer version is out, so
// the admin can be told. It installs nothing.
func (s *Server) StartUpdateCheck(ctx context.Context) {
	if s.cfg.LatestRelease == nil {
		return
	}
	go func() {
		// Servers started together, after a power cut say, don't ask together.
		wait := 10*time.Second + rand.N(time.Minute)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			s.CheckUpdateOnce(ctx)
			wait = updateEvery + rand.N(time.Hour)
		}
	}()
}

// CheckUpdateOnce looks for a newer version now.
func (s *Server) CheckUpdateOnce(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := s.cfg.LatestRelease(ctx)
	if err != nil {
		// What was found before still holds. No network is no emergency.
		s.log.Info("could not look for a new version; trying again tomorrow", "err", err)
		return
	}
	if !update.Newer(r.Tag, s.cfg.Version) {
		s.newer.Store(nil)
		return
	}
	n := &newRelease{Tag: r.Tag, Notes: r.Notes}
	if strings.HasPrefix(r.Page, "https://github.com/") { // it becomes a link
		n.Page = r.Page
	}
	if cut := []rune(n.Notes); len(cut) > maxNotes {
		n.Notes = string(cut[:maxNotes]) + "…"
	}
	if old := s.newer.Swap(n); old == nil || old.Tag != n.Tag {
		s.log.Info("a new version is out", "version", r.Tag, "this", s.cfg.Version, "page", n.Page)
	}
}
