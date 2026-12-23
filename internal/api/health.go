package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

const (
	backupLate  = 48 * time.Hour // a nightly backup may be missed once
	mailLate    = time.Hour      // before a waiting email is a problem
	healthSince = 24 * time.Hour // how far back failures count
	diskLow     = 1 << 30        // bytes; so is less than a tenth of the disk
)

// Things on the Server page's list of what needs a look.
const (
	problemDisk        = "disk_low"
	problemDatabase    = "database_big"
	problemNoBackup    = "backup_none"
	problemOldBackup   = "backup_old"
	problemMailFailed  = "mail_failed"
	problemMailWaiting = "mail_waiting"
	problemGuessing    = "guessing"
	problemOneStep     = "one_step"
)

type diskHealth struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

type mailHealth struct {
	Waiting int `json:"waiting"`
	Failed  int `json:"failed"` // given up on in the last day
	Sent    int `json:"sent"`   // in the last day
	Limit   int `json:"limit"`  // a day; 0 is none
}

type health struct {
	Problems      []string    `json:"problems"`
	StartedAt     int64       `json:"started_at"`
	Database      int64       `json:"database"`
	DatabaseLimit int64       `json:"database_limit"` // 0 is none
	Disk          *diskHealth `json:"disk"`           // null when not known
	// Backups says whether this server can tell when it was last backed up:
	// not on Postgres, which has its own ways.
	Backups    bool        `json:"backups"`
	LastBackup int64       `json:"last_backup"`
	Mail       *mailHealth `json:"mail"` // null when email is off
	Guessed    int         `json:"guessed"`
}

// newestBackup is when the newest copy of the database in some folders was
// made, or 0. Folders that are missing or closed to the server are skipped.
func newestBackup(dirs []string) int64 {
	var newest int64
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.db"))
		for _, f := range files {
			if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
				newest = max(newest, info.ModTime().Unix())
			}
		}
	}
	return newest
}

func (s *Server) health(ctx context.Context, now time.Time) (health, error) {
	h := health{Problems: []string{}, StartedAt: s.started.Unix(), DatabaseLimit: s.cfg.MaxDatabaseBytes}
	problem := func(p string, is bool) {
		if is {
			h.Problems = append(h.Problems, p)
		}
	}
	since := now.Add(-healthSince)
	known, err := s.store.Health(ctx, since)
	if err != nil {
		return h, err
	}
	if h.Database, err = s.store.DiskUsage(ctx); err != nil {
		return h, err
	}
	if s.cfg.DataDir != "" {
		if free, total, err := diskSpace(s.cfg.DataDir); err == nil {
			h.Disk = &diskHealth{free, total}
			problem(problemDisk, free < diskLow || free < total/10)
		}
		h.Backups = true
		h.LastBackup = max(known.LastBackup, newestBackup(s.cfg.BackupDirs))
	}
	problem(problemDatabase, h.DatabaseLimit > 0 && h.Database >= h.DatabaseLimit/10*8)
	problem(problemNoBackup, h.Backups && h.LastBackup == 0)
	problem(problemOldBackup, h.LastBackup > 0 && now.Sub(time.Unix(h.LastBackup, 0)) > backupLate)
	if s.cfg.Mail != nil {
		sent, err := s.store.SentSince(ctx, since)
		if err != nil {
			return h, err
		}
		h.Mail = &mailHealth{Waiting: known.MailWaiting, Failed: known.MailFailed, Sent: sent, Limit: s.cfg.MailDailyLimit}
		problem(problemMailFailed, known.MailFailed > 0)
		problem(problemMailWaiting, known.MailOldest > 0 && now.Sub(time.Unix(known.MailOldest, 0)) > mailLate)
	}
	h.Guessed = known.Guessed
	problem(problemGuessing, h.Guessed > 0)
	return h, nil
}

func (s *Server) getHealth(w http.ResponseWriter, r *http.Request, me store.User) {
	h, err := s.health(r.Context(), time.Now())
	if err != nil {
		s.fail(w, err, "health")
		return
	}
	// Only someone who signs in over a network needs a second step.
	if s.cfg.PublicURL != "" || s.cfg.ProxyHeader != "" {
		two, err := s.hasSecondStep(r, me.ID)
		if err != nil {
			s.fail(w, err, "health")
			return
		}
		if !two {
			h.Problems = append(h.Problems, problemOneStep)
		}
	}
	writeJSON(w, http.StatusOK, h)
}
