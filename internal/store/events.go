package store

import (
	"context"
	"database/sql"
	"time"
)

// Kinds of server events.
const (
	EventAdmin    = "admin"    // someone running the server changed something
	EventSecurity = "security" // an account's sign-in or safety changed, or was attacked
	EventServer   = "server"   // the server itself: updates, backups
	EventOwn      = "own"      // everyday sign-ins and exports: only for the person themself
)

const (
	keepEvents    = 365 * 24 * time.Hour // admin and server events
	keepOwnEvents = 90 * 24 * time.Hour  // events about people's accounts
	maxOwnEvents  = 1000                 // of those, for one account
)

// Event is one line of the server's activity log. It never holds a secret, or
// a name someone gave a project, computer or key: those are encrypted
// everywhere else, and this is not.
type Event struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	// UserID is the account it is about, or 0.
	UserID int64 `json:"-"`
	// Actor is who did it. Empty means a command on the server itself, or
	// nobody known.
	Actor   string `json:"actor,omitempty"`
	Action  string `json:"action"`
	Target  string `json:"target,omitempty"`
	Detail  string `json:"detail,omitempty"`
	IP      string `json:"ip,omitempty"`
	Created int64  `json:"created_at"`
}

const insertEvent = `INSERT INTO server_events (kind, user_id, actor, action, target, detail, ip, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

func (e Event) values() []any {
	if e.Created == 0 {
		e.Created = time.Now().Unix()
	}
	return []any{e.Kind, e.UserID, e.Actor, e.Action, e.Target, e.Detail, e.IP, e.Created}
}

func (o *sqlOrgs) AddEvent(ctx context.Context, e Event) error {
	_, err := o.db.ExecContext(ctx, o.q(insertEvent), e.values()...)
	return err
}

// ServerEvents lists what the server's admins may see, newest first, before
// the given id (0 for the latest). An empty kind means every kind but EventOwn.
func (o *sqlOrgs) ServerEvents(ctx context.Context, kind string, before int64, limit int) ([]Event, error) {
	if kind == "" {
		return o.events(ctx, `kind <> ?`, EventOwn, before, limit)
	}
	return o.events(ctx, `kind = ?`, kind, before, limit)
}

// UserEvents lists what happened to one account, newest first.
func (o *sqlOrgs) UserEvents(ctx context.Context, userID, before int64, limit int) ([]Event, error) {
	return o.events(ctx, `user_id = ?`, userID, before, limit)
}

func (o *sqlOrgs) events(ctx context.Context, where string, arg any, before int64, limit int) ([]Event, error) {
	q, args := `SELECT id, kind, user_id, actor, action, target, detail, ip, created_at FROM server_events WHERE `+where, []any{arg}
	if before > 0 {
		q += ` AND id < ?`
		args = append(args, before)
	}
	rows, err := o.db.QueryContext(ctx, o.q(q+` ORDER BY id DESC LIMIT ?`), append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.UserID, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.IP, &e.Created); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneEvents deletes events past their time, and the oldest of an account
// that has very many.
func (o *sqlOrgs) PruneEvents(ctx context.Context, now time.Time) error {
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM server_events WHERE created_at < ? OR (kind IN ('security', 'own') AND created_at < ?)`),
		now.Add(-keepEvents).Unix(), now.Add(-keepOwnEvents).Unix()); err != nil {
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM server_events WHERE id IN (
		SELECT id FROM (
			SELECT id, ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY id DESC) AS n
			FROM server_events WHERE user_id <> 0 AND kind IN ('security', 'own')
		) AS numbered WHERE n > ?)`), maxOwnEvents)
	return err
}

// NoteEvent adds an event to a SQLite database without opening it as the
// server does: for backups and restores, which have no key.
func NoteEvent(ctx context.Context, dsn string, e Event) error {
	db, err := sql.Open("sqlite", "file:"+dsn+"?mode=rw&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, insertEvent, e.values()...)
	return err
}
