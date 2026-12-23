package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

// Forward copies a user's heartbeats to another WakaTime-compatible server,
// such as a team's hosted TimeCodin. LastID is the newest heartbeat already
// sent: forwarding follows insertion order, so heartbeats that arrive late
// from an offline editor are still sent.
type Forward struct {
	UserID    int64  `json:"-"`
	URL       string `json:"url"`
	APIKey    string `json:"-"`
	Enabled   bool   `json:"enabled"`
	LastID    int64  `json:"-"`
	Sent      int64  `json:"sent"`
	LastOK    int64  `json:"last_ok"`
	LastError string `json:"last_error"`
	CreatedAt int64  `json:"created_at"`
}

const forwardCols = `user_id, url, api_key, enabled, last_id, sent, last_ok, last_error, created_at`

func (o *sqlOrgs) scanForward(row interface{ Scan(...any) error }) (Forward, error) {
	var f Forward
	var enabled int
	err := row.Scan(&f.UserID, &f.URL, &f.APIKey, &enabled, &f.LastID, &f.Sent, &f.LastOK, &f.LastError, &f.CreatedAt)
	f.Enabled = enabled == 1
	if errors.Is(err, sql.ErrNoRows) {
		return Forward{}, ErrNotFound
	}
	if err == nil {
		f.APIKey, err = o.box.unseal(labelForward, f.UserID, f.APIKey)
	}
	return f, err
}

func (o *sqlOrgs) Forward(ctx context.Context, userID int64) (Forward, error) {
	return o.scanForward(o.db.QueryRowContext(ctx, o.q(`SELECT `+forwardCols+` FROM forwards WHERE user_id = ?`), userID))
}

// SetForward creates or replaces the user's forward. With history false it
// starts after the newest stored heartbeat, so only new activity is sent.
func (o *sqlOrgs) SetForward(ctx context.Context, userID int64, url, apiKey string, history bool) (Forward, error) {
	var start int64
	if !history {
		if err := o.db.QueryRowContext(ctx, o.q(`SELECT COALESCE(MAX(id), 0) FROM heartbeats WHERE user_id = ?`), userID).Scan(&start); err != nil {
			return Forward{}, err
		}
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return Forward{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM forwards WHERE user_id = ?`), userID); err != nil {
		return Forward{}, err
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO forwards (user_id, url, api_key, enabled, last_id, created_at) VALUES (?, ?, ?, 1, ?, ?)`),
		userID, url, o.box.seal(labelForward, userID, apiKey), start, time.Now().Unix()); err != nil {
		return Forward{}, err
	}
	if err := tx.Commit(); err != nil {
		return Forward{}, err
	}
	return o.Forward(ctx, userID)
}

func (o *sqlOrgs) SetForwardEnabled(ctx context.Context, userID int64, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE forwards SET enabled = ?, last_error = '' WHERE user_id = ?`), v, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (o *sqlOrgs) DeleteForward(ctx context.Context, userID int64) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM forwards WHERE user_id = ?`), userID)
	return err
}

func (o *sqlOrgs) EnabledForwards(ctx context.Context) ([]Forward, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT `+forwardCols+` FROM forwards
		WHERE enabled = 1 AND NOT EXISTS (SELECT 1 FROM suspensions su WHERE su.user_id = forwards.user_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Forward
	for rows.Next() {
		f, err := o.scanForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ForwardProgress records a delivery attempt: on success lastID and the sent
// count move on and the error clears; on failure only the error is kept.
func (o *sqlOrgs) ForwardProgress(ctx context.Context, userID, lastID int64, sent int, errMsg string) error {
	if errMsg != "" {
		_, err := o.db.ExecContext(ctx, o.q(`UPDATE forwards SET last_error = ? WHERE user_id = ?`), errMsg, userID)
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE forwards SET last_id = ?, sent = sent + ?, last_ok = ?, last_error = '' WHERE user_id = ?`),
		lastID, sent, time.Now().Unix(), userID)
	return err
}

// HeartbeatsAfterID returns up to limit heartbeats with id > afterID, by id.
func (o *sqlOrgs) HeartbeatsAfterID(ctx context.Context, userID, afterID int64, limit int) ([]heartbeat.Heartbeat, error) {
	deps := "dependencies"
	if o.pg { // a list there, and JSON in SQLite
		deps = "array_to_json(dependencies)::text"
	}
	rows, err := o.db.QueryContext(ctx, o.q(`
		SELECT id, time, entity, type, category, project, branch, language, `+deps+`,
		       lines, lineno, cursorpos, is_write, machine, user_agent, editor, os,
		       ai_line_changes, human_line_changes
		FROM heartbeats WHERE user_id = ? AND id > ? ORDER BY id LIMIT ?`), userID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []heartbeat.Heartbeat
	names := o.box.opener()
	for rows.Next() {
		var h heartbeat.Heartbeat
		var deps string
		var lines, lineno, cursor, aiLines, humanLines sql.NullInt64
		if err := rows.Scan(&h.ID, &h.Time, &h.Entity, &h.Type, &h.Category, &h.Project, &h.Branch,
			&h.Language, &deps, &lines, &lineno, &cursor, &h.IsWrite, &h.Machine, &h.UserAgent,
			&h.Editor, &h.OS, &aiLines, &humanLines); err != nil {
			return nil, err
		}
		h.Dependencies = unpackDeps(deps)
		names.heartbeat(userID, &h)
		h.Lines, h.LineNo, h.CursorPos = intPtr(lines), intPtr(lineno), intPtr(cursor)
		h.AILineChange, h.HumanLineChg = intPtr(aiLines), intPtr(humanLines)
		out = append(out, h)
	}
	return out, errors.Join(rows.Err(), names.err)
}
