package store

import (
	"context"
	"time"
)

// AuditEntry records one change to an organization: who did what to whom.
// The actor's name is kept as it was, so the log survives deleted accounts.
type AuditEntry struct {
	ID      int64  `json:"id"`
	Actor   string `json:"actor"`
	Action  string `json:"action"`
	Target  string `json:"target,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Created int64  `json:"created_at"`
}

func (o *sqlOrgs) AddAudit(ctx context.Context, orgID int64, e AuditEntry) error {
	if e.Created == 0 {
		e.Created = time.Now().Unix()
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO org_audit (org_id, actor, action, target, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`),
		orgID, e.Actor, e.Action, e.Target, e.Detail, e.Created)
	return err
}

// Audit lists entries newest first, before the given id (0 for the latest).
func (o *sqlOrgs) Audit(ctx context.Context, orgID, before int64, limit int) ([]AuditEntry, error) {
	q := `SELECT id, actor, action, target, detail, created_at FROM org_audit WHERE org_id = ?`
	args := []any{orgID}
	if before > 0 {
		q += ` AND id < ?`
		args = append(args, before)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := o.db.QueryContext(ctx, o.q(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.Created); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
