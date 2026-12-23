package store

import (
	"context"
	"time"
)

// Health is what the database knows about how the server is doing.
type Health struct {
	MailWaiting int   // messages not sent yet
	MailOldest  int64 // when the oldest of those was written, or 0
	MailFailed  int   // messages given up on since the given time
	Guessed     int   // times the log mentioned guessing at an account since then
	LastBackup  int64 // the last backup the log knows of, or 0
}

func (o *sqlOrgs) Health(ctx context.Context, since time.Time) (Health, error) {
	var h Health
	err := o.db.QueryRowContext(ctx, o.q(`SELECT
		(SELECT COUNT(*) FROM outbox WHERE sent_at = 0),
		(SELECT COALESCE(MIN(created_at), 0) FROM outbox WHERE sent_at = 0),
		(SELECT COUNT(*) FROM outbox WHERE sent_at = -1 AND created_at >= ?),
		(SELECT COUNT(*) FROM server_events WHERE action IN ('signin.password_wrong', 'signin.code_wrong') AND created_at >= ?),
		(SELECT COALESCE(MAX(created_at), 0) FROM server_events WHERE action = 'server.backup')`), since.Unix(), since.Unix()).
		Scan(&h.MailWaiting, &h.MailOldest, &h.MailFailed, &h.Guessed, &h.LastBackup)
	return h, err
}
