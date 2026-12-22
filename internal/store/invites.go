package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Invite is a link that adds whoever opens it to an organization. Only the
// token's hash is stored; the link is shown once, when it is made.
type Invite struct {
	ID        int64  `json:"id"`
	OrgID     int64  `json:"-"`
	Role      Role   `json:"role"`
	CreatedBy string `json:"created_by"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	MaxUses   int    `json:"max_uses"` // 0: unlimited
	Uses      int    `json:"uses"`
}

var (
	ErrInviteExpired = errors.New("this invite has expired")
	ErrInviteUsedUp  = errors.New("this invite has been used the maximum number of times")
)

func (o *sqlOrgs) CreateInvite(ctx context.Context, orgID, createdBy int64, role Role, ttl time.Duration, maxUses int) (Invite, string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return Invite{}, "", err
	}
	now := time.Now()
	inv := Invite{OrgID: orgID, Role: role, CreatedAt: now.Unix(), ExpiresAt: now.Add(ttl).Unix(), MaxUses: maxUses}
	q := `INSERT INTO invites (org_id, token_hash, role, created_by, created_at, expires_at, max_uses) VALUES (?, ?, ?, ?, ?, ?, ?)`
	args := []any{orgID, hashKey(tok), string(role), createdBy, inv.CreatedAt, inv.ExpiresAt, maxUses}
	if o.pg {
		err = o.db.QueryRowContext(ctx, o.q(q+` RETURNING id`), args...).Scan(&inv.ID)
	} else {
		var res sql.Result
		res, err = o.db.ExecContext(ctx, q, args...)
		if err == nil {
			inv.ID, _ = res.LastInsertId()
		}
	}
	return inv, tok, err
}

const inviteSelect = `SELECT i.id, i.org_id, i.role, COALESCE(u.username, ''), i.created_at, i.expires_at, i.max_uses, i.uses
	FROM invites i LEFT JOIN users u ON u.id = i.created_by`

func scanInvite(row interface{ Scan(...any) error }) (Invite, error) {
	var inv Invite
	var role string
	err := row.Scan(&inv.ID, &inv.OrgID, &role, &inv.CreatedBy, &inv.CreatedAt, &inv.ExpiresAt, &inv.MaxUses, &inv.Uses)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrNotFound
	}
	inv.Role = Role(role)
	return inv, err
}

// Invites lists an organization's invites that can still be used.
func (o *sqlOrgs) Invites(ctx context.Context, orgID int64) ([]Invite, error) {
	rows, err := o.db.QueryContext(ctx, o.q(inviteSelect+` WHERE i.org_id = ? AND i.expires_at > ?
		AND (i.max_uses = 0 OR i.uses < i.max_uses) ORDER BY i.created_at DESC`), orgID, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		inv, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) DeleteInvite(ctx context.Context, orgID, id int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM invites WHERE org_id = ? AND id = ?`), orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// InviteByToken finds an invite and says whether it can still be used.
func (o *sqlOrgs) InviteByToken(ctx context.Context, token string) (Invite, error) {
	return o.InviteByHash(ctx, HashToken(token))
}

// InviteByHash is InviteByToken for someone who may know of an invite but
// not use it.
func (o *sqlOrgs) InviteByHash(ctx context.Context, hash string) (Invite, error) {
	inv, err := scanInvite(o.db.QueryRowContext(ctx, o.q(inviteSelect+` WHERE i.token_hash = ?`), hash))
	if err != nil {
		return Invite{}, err
	}
	if inv.ExpiresAt <= time.Now().Unix() {
		return inv, ErrInviteExpired
	}
	if inv.MaxUses > 0 && inv.Uses >= inv.MaxUses {
		return inv, ErrInviteUsedUp
	}
	return inv, nil
}

// AcceptInvite adds the user with the invite's role and counts the use.
// Someone who is already a member keeps their role and uses nothing up.
func (o *sqlOrgs) AcceptInvite(ctx context.Context, token string, userID int64) (Invite, bool, error) {
	inv, err := o.InviteByToken(ctx, token)
	if errors.Is(err, ErrNotFound) {
		return inv, false, err
	}
	// Opening a link again once you belong is harmless, even after it ran out.
	if _, merr := o.MemberRole(ctx, inv.OrgID, userID); merr == nil {
		return inv, false, nil
	}
	if err != nil {
		return inv, false, err
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return inv, false, err
	}
	defer tx.Rollback()
	// The condition re-checks the limit inside the transaction, so two people
	// racing for the last use cannot both get in.
	res, err := tx.ExecContext(ctx, o.q(`UPDATE invites SET uses = uses + 1 WHERE id = ? AND (max_uses = 0 OR uses < max_uses)`), inv.ID)
	if err != nil {
		return inv, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return inv, false, ErrInviteUsedUp
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO org_members (org_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`),
		inv.OrgID, userID, string(inv.Role), time.Now().Unix()); err != nil {
		return inv, false, err
	}
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM join_requests WHERE org_id = ? AND user_id = ?`), inv.OrgID, userID); err != nil {
		return inv, false, err
	}
	return inv, true, tx.Commit()
}

// ---- leaderboard opt-out ----

func (o *sqlOrgs) LeaderboardOptOuts(ctx context.Context, orgID int64) (map[int64]bool, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT user_id FROM leaderboard_optouts WHERE org_id = ?`), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (o *sqlOrgs) SetLeaderboardOptOut(ctx context.Context, orgID, userID int64, out bool) error {
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM leaderboard_optouts WHERE org_id = ? AND user_id = ?`), orgID, userID); err != nil {
		return err
	}
	if !out {
		return nil
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO leaderboard_optouts (org_id, user_id) VALUES (?, ?)`), orgID, userID)
	return err
}
