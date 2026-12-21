package store

import (
	"context"
	"time"
)

// SessionInfo is one browser signed in to an account.
type SessionInfo struct {
	ID       string `json:"id"` // the start of the token's hash: enough to name it, useless to sign in
	Created  int64  `json:"created,omitempty"`
	LastSeen int64  `json:"last_seen,omitempty"`
	IP       string `json:"ip,omitempty"`
	Agent    string `json:"agent,omitempty"`
	Current  bool   `json:"current"`
}

// sessionIDLen is how much of the hash names a session.
const sessionIDLen = 16

// NoteSession records where a new sign-in came from.
func (o *sqlOrgs) NoteSession(ctx context.Context, token, ip, agent string, at time.Time) error {
	if len(agent) > 300 {
		agent = agent[:300]
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO session_info (token_hash, created_at, last_seen, ip, agent) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (token_hash) DO UPDATE SET last_seen = excluded.last_seen, ip = excluded.ip, agent = excluded.agent`),
		hashKey(token), at.Unix(), at.Unix(), ip, agent)
	return err
}

// TouchSession notes that a sign-in was just used, and from where.
func (o *sqlOrgs) TouchSession(ctx context.Context, token, ip string, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE session_info SET last_seen = ?, ip = ? WHERE token_hash = ?`), at.Unix(), ip, hashKey(token))
	return err
}

// Sessions lists an account's live sign-ins, the most recently used first.
// current marks the one making the request.
func (o *sqlOrgs) Sessions(ctx context.Context, userID int64, current string) ([]SessionInfo, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT s.token_hash, COALESCE(i.created_at, 0), COALESCE(i.last_seen, 0), COALESCE(i.ip, ''), COALESCE(i.agent, '')
		FROM sessions s LEFT JOIN session_info i ON i.token_hash = s.token_hash
		WHERE s.user_id = ? AND s.expires_at > ? ORDER BY COALESCE(i.last_seen, 0) DESC`), userID, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cur := hashKey(current)
	out := []SessionInfo{}
	for rows.Next() {
		var h string
		var si SessionInfo
		if err := rows.Scan(&h, &si.Created, &si.LastSeen, &si.IP, &si.Agent); err != nil {
			return nil, err
		}
		si.ID, si.Current = h[:sessionIDLen], h == cur
		out = append(out, si)
	}
	return out, rows.Err()
}

// DeleteSessionByID signs one browser out.
func (o *sqlOrgs) DeleteSessionByID(ctx context.Context, userID int64, id string) error {
	if len(id) != sessionIDLen {
		return ErrNotFound
	}
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM sessions WHERE user_id = ? AND substr(token_hash, 1, 16) = ?`), userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
