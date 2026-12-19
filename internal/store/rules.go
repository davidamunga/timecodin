package store

import (
	"context"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

// ManualEntry is time typed in by hand: pairing, reviews, offline work.
type ManualEntry struct {
	ID       int64   `json:"id"`
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
	Project  string  `json:"project"`
	Note     string  `json:"note"`
	Created  int64   `json:"created_at"`
}

// Span turns the entry into tracked time, tagged as manual.
func (m ManualEntry) Span() heartbeat.Span {
	return heartbeat.Span{Start: m.Start, Duration: m.Duration, Project: m.Project, Language: "Manual", Category: heartbeat.CategoryManual}
}

func (o *sqlOrgs) Rules(ctx context.Context, userID int64) ([]heartbeat.Rule, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, kind, pattern, target FROM project_rules WHERE user_id = ? ORDER BY id`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []heartbeat.Rule{}
	for rows.Next() {
		var r heartbeat.Rule
		if err := rows.Scan(&r.ID, &r.Kind, &r.Match, &r.Target); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) AddRule(ctx context.Context, userID int64, r heartbeat.Rule) (heartbeat.Rule, error) {
	err := o.db.QueryRowContext(ctx, o.q(`INSERT INTO project_rules (user_id, kind, pattern, target, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`),
		userID, r.Kind, r.Match, r.Target, time.Now().Unix()).Scan(&r.ID)
	return r, err
}

func (o *sqlOrgs) DeleteRule(ctx context.Context, userID, id int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM project_rules WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ManualEntries returns entries that overlap [from, to), oldest first.
func (o *sqlOrgs) ManualEntries(ctx context.Context, userID int64, from, to float64) ([]ManualEntry, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, start_time, duration, project, note, created_at FROM manual_entries
		WHERE user_id = ? AND start_time < ? AND start_time + duration > ? ORDER BY start_time`), userID, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ManualEntry{}
	for rows.Next() {
		var m ManualEntry
		if err := rows.Scan(&m.ID, &m.Start, &m.Duration, &m.Project, &m.Note, &m.Created); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) AddManualEntry(ctx context.Context, userID int64, m ManualEntry) (ManualEntry, error) {
	m.Created = time.Now().Unix()
	err := o.db.QueryRowContext(ctx, o.q(`INSERT INTO manual_entries (user_id, start_time, duration, project, note, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`),
		userID, m.Start, m.Duration, m.Project, m.Note, m.Created).Scan(&m.ID)
	return m, err
}

func (o *sqlOrgs) DeleteManualEntry(ctx context.Context, userID, id int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM manual_entries WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
