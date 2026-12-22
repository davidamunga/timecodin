package store

import (
	"context"
	"time"
)

// A JoinRequest is an organization asking someone, by username, to join.
// Members see each other's coding time, so nobody is added until they say yes.
type JoinRequest struct {
	Org       string `json:"org"` // slug
	OrgName   string `json:"org_name"`
	Username  string `json:"username"`
	Role      Role   `json:"role"`
	InvitedBy string `json:"invited_by"`
	CreatedAt int64  `json:"created_at"`
}

// AskToJoin records the request, or returns ErrConflict when one is waiting.
func (o *sqlOrgs) AskToJoin(ctx context.Context, orgID, userID, by int64, role Role) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO join_requests (org_id, user_id, role, invited_by, created_at) VALUES (?, ?, ?, ?, ?)`),
		orgID, userID, string(role), by, time.Now().Unix())
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func (o *sqlOrgs) joinRequests(ctx context.Context, where string, id int64) ([]JoinRequest, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT g.slug, g.name, u.username, j.role, COALESCE(b.username, ''), j.created_at
		FROM join_requests j JOIN orgs g ON g.id = j.org_id JOIN users u ON u.id = j.user_id
		LEFT JOIN users b ON b.id = j.invited_by WHERE `+where+` = ? ORDER BY j.created_at DESC, g.slug, u.username`), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JoinRequest{}
	for rows.Next() {
		var j JoinRequest
		var role string
		if err := rows.Scan(&j.Org, &j.OrgName, &j.Username, &role, &j.InvitedBy, &j.CreatedAt); err != nil {
			return nil, err
		}
		j.Role = Role(role)
		out = append(out, j)
	}
	return out, rows.Err()
}

// OrgJoinRequests lists who an organization is waiting for.
func (o *sqlOrgs) OrgJoinRequests(ctx context.Context, orgID int64) ([]JoinRequest, error) {
	return o.joinRequests(ctx, "j.org_id", orgID)
}

// UserJoinRequests lists the organizations waiting for a person's answer.
func (o *sqlOrgs) UserJoinRequests(ctx context.Context, userID int64) ([]JoinRequest, error) {
	return o.joinRequests(ctx, "j.user_id", userID)
}

// DropJoinRequest declines or withdraws a request.
func (o *sqlOrgs) DropJoinRequest(ctx context.Context, orgID, userID int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM join_requests WHERE org_id = ? AND user_id = ?`), orgID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AcceptJoinRequest makes the person a member with the role they were asked
// to take. Taking the request away and adding the member is one step, so a
// request withdrawn at the same moment can't still be accepted.
func (o *sqlOrgs) AcceptJoinRequest(ctx context.Context, orgID, userID int64) (Role, error) {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, o.q(`DELETE FROM join_requests WHERE org_id = ? AND user_id = ? RETURNING role`), orgID, userID)
	if err != nil {
		return "", err
	}
	var role string
	for rows.Next() {
		if err := rows.Scan(&role); err != nil {
			rows.Close()
			return "", err
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if role == "" {
		return "", ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO org_members (org_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`),
		orgID, userID, role, time.Now().Unix()); err != nil {
		if isUnique(err) {
			return "", ErrConflict
		}
		return "", err
	}
	return Role(role), tx.Commit()
}

// dropGrants takes back the invite links and requests a person made for an
// organization that hand out more than their role there still allows.
func (o *sqlOrgs) dropGrants(ctx context.Context, orgID, userID int64, now Role) error {
	for _, r := range []Role{RoleMember, RoleAdmin, RoleOwner} {
		if now == RoleOwner || (now == RoleAdmin && r == RoleMember) {
			continue
		}
		for _, s := range []string{
			`DELETE FROM invites WHERE org_id = ? AND created_by = ? AND role = ?`,
			`DELETE FROM join_requests WHERE org_id = ? AND invited_by = ? AND role = ?`,
		} {
			if _, err := o.db.ExecContext(ctx, o.q(s), orgID, userID, string(r)); err != nil {
				return err
			}
		}
	}
	return nil
}

// StoredItems counts what an account has filled the database with.
func (o *sqlOrgs) StoredItems(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT (SELECT COUNT(*) FROM heartbeats WHERE user_id = ?)
		+ (SELECT COUNT(*) FROM agent_events WHERE user_id = ?) + (SELECT COUNT(*) FROM manual_entries WHERE user_id = ?)`),
		userID, userID, userID).Scan(&n)
	return n, err
}
