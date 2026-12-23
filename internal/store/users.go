package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// finishUser creates the personal organization for a freshly inserted user.
// If that fails (its slug is taken by an organization), the user row is
// removed again so a name collision cannot leave a half-created account.
func finishUser(ctx context.Context, o *sqlOrgs, u User, del func(context.Context, int64) error) error {
	if _, err := o.EnsurePersonalOrg(ctx, u); err != nil {
		_ = del(ctx, u.ID)
		if errors.Is(err, ErrConflict) {
			return ErrConflict
		}
		return err
	}
	return nil
}

func (o *sqlOrgs) UserProjects(ctx context.Context, userID int64) ([]string, error) {
	rows, err := o.db.QueryContext(ctx, o.q(
		`SELECT DISTINCT project FROM heartbeats WHERE user_id = ? AND project <> '' LIMIT 5000`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	names := o.box.opener()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		names.open(labelProject, userID, &p)
		out = append(out, p)
	}
	slices.Sort(out) // the database sees only encrypted names
	return slices.Compact(out), errors.Join(rows.Err(), names.err)
}

// DeleteUser removes a user and everything that belongs only to them.
func (o *sqlOrgs) DeleteUser(ctx context.Context, userID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, keepFirstUser); err != nil {
		return err
	}
	if err := o.leaveAllGroups(ctx, tx, userID); err != nil {
		return err
	}
	for _, s := range []string{
		`DELETE FROM avatars WHERE user_id = ?`,
		`DELETE FROM board_bans WHERE user_id = ?`,
		`DELETE FROM suspensions WHERE user_id = ?`,
		`DELETE FROM sessions WHERE user_id = ?`,
		`DELETE FROM forwards WHERE user_id = ?`,
		`DELETE FROM profiles WHERE user_id = ?`,
		`DELETE FROM user_prefs WHERE user_id = ?`,
		`DELETE FROM project_goals WHERE user_id = ?`,
		`DELETE FROM project_rules WHERE user_id = ?`,
		`DELETE FROM identities WHERE user_id = ?`,
		`DELETE FROM two_factor WHERE user_id = ?`,
		`DELETE FROM api_tokens WHERE user_id = ?`,
		`DELETE FROM goal_alerts WHERE user_id = ?`,
		`DELETE FROM agent_events WHERE user_id = ?`,
		`DELETE FROM login_challenges WHERE user_id = ?`,
		`DELETE FROM manual_entries WHERE user_id = ?`,
		`DELETE FROM leaderboard_optouts WHERE user_id = ?`,
		`DELETE FROM team_members WHERE user_id = ?`,
		`DELETE FROM org_members WHERE user_id = ?`,
		`DELETE FROM join_requests WHERE user_id = ?`,
		`DELETE FROM join_requests WHERE invited_by = ?`,
		`DELETE FROM invites WHERE created_by = ?`,
		`DELETE FROM heartbeats WHERE user_id = ?`,
		// What admins did stays, but no longer belongs to an account: the
		// next one made could get this one's id.
		`DELETE FROM server_events WHERE user_id = ? AND kind IN ('security', 'own')`,
		`UPDATE server_events SET user_id = 0 WHERE user_id = ?`,
		`DELETE FROM users WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, o.q(s), userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RotateAPIKey replaces the user's API key and returns the new one. The old
// key stops working at once; only the new key's hash is stored.
func (o *sqlOrgs) RotateAPIKey(ctx context.Context, userID int64) (string, error) {
	key, err := newAPIKey()
	if err != nil {
		return "", err
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE users SET api_key_hash = ? WHERE id = ?`), hashKey(key), userID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return key, nil
}

// DeleteOtherSessions signs the user out everywhere except the session whose
// token is keep ("" signs out everywhere).
func (o *sqlOrgs) DeleteOtherSessions(ctx context.Context, userID int64, keep string) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`), userID, hashKey(keep))
	return err
}

// ConfirmSession records that the person behind a session has just proved
// who they are, by signing in or by entering their password or a code again.
func (o *sqlOrgs) ConfirmSession(ctx context.Context, token string, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO session_confirms (token_hash, confirmed_at) VALUES (?, ?)
		ON CONFLICT (token_hash) DO UPDATE SET confirmed_at = excluded.confirmed_at`), hashKey(token), at.Unix())
	return err
}

// SessionConfirmedAt says when the person behind a session last proved who
// they are. A session with no record returns the zero time.
func (o *sqlOrgs) SessionConfirmedAt(ctx context.Context, token string) (time.Time, error) {
	var at int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT confirmed_at FROM session_confirms WHERE token_hash = ?`), hashKey(token)).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(at, 0), nil
}

// HeartbeatStats summarizes a user's stored heartbeats: the earliest and
// latest time (zero when there are none) and how many there are.
func (o *sqlOrgs) HeartbeatStats(ctx context.Context, userID int64) (first, last float64, count int64, err error) {
	var f, l sql.NullFloat64
	err = o.db.QueryRowContext(ctx, o.q(`SELECT MIN(time), MAX(time), COUNT(*) FROM heartbeats WHERE user_id = ?`), userID).Scan(&f, &l, &count)
	return f.Float64, l.Float64, count, err
}

// ProjectSpan is when a project was first and last worked on.
type ProjectSpan struct {
	Name        string
	First, Last float64
}

// ProjectSpans lists each project with its first and last heartbeat.
func (o *sqlOrgs) ProjectSpans(ctx context.Context, userID int64) ([]ProjectSpan, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT project, MIN(time), MAX(time) FROM heartbeats
		WHERE user_id = ? AND project <> '' GROUP BY project LIMIT 5000`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectSpan
	names := o.box.opener()
	for rows.Next() {
		var p ProjectSpan
		if err := rows.Scan(&p.Name, &p.First, &p.Last); err != nil {
			return nil, err
		}
		names.open(labelProject, userID, &p.Name)
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b ProjectSpan) int { return strings.Compare(a.Name, b.Name) })
	return out, errors.Join(rows.Err(), names.err)
}
