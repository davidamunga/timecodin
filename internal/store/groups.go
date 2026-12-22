package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Group is people who compare coding time with each other. It is apart from
// organizations: members share only their name, picture and time, never
// projects or files. Everyone signed in can see and join a public group. A
// private one is seen only by its members and joined through its link.
type Group struct {
	ID          int64  `json:"-"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	CreatedAt   int64  `json:"created_at"`
	Members     int    `json:"member_count"`
}

// What someone is in a group. A removed person stays on record, so they
// can't walk back in through the same door.
const (
	GroupOwner   = "owner"
	GroupMember  = "member"
	GroupRemoved = "removed"
)

const MaxGroupMembers = 200

var (
	ErrGroupFull    = errors.New("this group is full")
	ErrGroupRemoved = errors.New("the owner removed you from this group")
)

const groupSelect = `SELECT g.id, g.slug, g.name, g.description, g.private, g.created_at,
	(SELECT COUNT(*) FROM coding_group_members c WHERE c.group_id = g.id AND c.role <> 'removed') AS members FROM coding_groups g`

func scanGroup(row interface{ Scan(...any) error }) (Group, error) {
	var g Group
	var private int
	err := row.Scan(&g.ID, &g.Slug, &g.Name, &g.Description, &private, &g.CreatedAt, &g.Members)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	g.Private = private == 1
	return g, err
}

func (o *sqlOrgs) groups(ctx context.Context, query string, args ...any) ([]Group, error) {
	rows, err := o.db.QueryContext(ctx, o.q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CreateGroup makes a group owned by owner. ErrConflict when the slug is taken.
func (o *sqlOrgs) CreateGroup(ctx context.Context, owner int64, g Group) (Group, error) {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback()
	g.CreatedAt, g.Members = time.Now().Unix(), 1
	err = tx.QueryRowContext(ctx, o.q(`INSERT INTO coding_groups (slug, name, search, description, private, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`),
		g.Slug, g.Name, strings.ToLower(g.Name), g.Description, boolInt(g.Private), g.CreatedAt).Scan(&g.ID)
	if isUnique(err) {
		return Group{}, ErrConflict
	}
	if err != nil {
		return Group{}, err
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO coding_group_members (group_id, user_id, role, joined_at) VALUES (?, ?, 'owner', ?)`), g.ID, owner, g.CreatedAt); err != nil {
		return Group{}, err
	}
	return g, tx.Commit()
}

func (o *sqlOrgs) GroupBySlug(ctx context.Context, slug string) (Group, error) {
	return scanGroup(o.db.QueryRowContext(ctx, o.q(groupSelect+` WHERE g.slug = ?`), slug))
}

// GroupByInvite finds the private group a link leads to.
func (o *sqlOrgs) GroupByInvite(ctx context.Context, token string) (Group, error) {
	return o.GroupByInviteHash(ctx, HashToken(token))
}

// GroupByInviteHash is GroupByInvite for someone who may know of the link but
// not use it.
func (o *sqlOrgs) GroupByInviteHash(ctx context.Context, hash string) (Group, error) {
	if hash == "" { // what a group without a link has
		return Group{}, ErrNotFound
	}
	return scanGroup(o.db.QueryRowContext(ctx, o.q(groupSelect+` WHERE g.private = 1 AND g.invite_hash = ?`), hash))
}

// NewGroupInvite makes the group's link, ending the one before it. Only its
// hash is stored, so the link can be shown just once.
func (o *sqlOrgs) NewGroupInvite(ctx context.Context, groupID int64) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = o.db.ExecContext(ctx, o.q(`UPDATE coding_groups SET invite_hash = ? WHERE id = ?`), hashKey(tok), groupID)
	return tok, err
}

// UpdateGroup saves the name, description and visibility. A private group
// never becomes public: its members agreed to be seen by each other only.
func (o *sqlOrgs) UpdateGroup(ctx context.Context, g Group) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE coding_groups SET name = ?, search = ?, description = ?,
		private = CASE WHEN private = 1 THEN 1 ELSE ? END WHERE id = ?`), g.Name, strings.ToLower(g.Name), g.Description, boolInt(g.Private), g.ID)
	return err
}

func (o *sqlOrgs) DeleteGroup(ctx context.Context, groupID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := o.deleteGroup(ctx, tx, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

func (o *sqlOrgs) deleteGroup(ctx context.Context, tx *sql.Tx, groupID int64) error {
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM coding_group_members WHERE group_id = ?`), groupID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, o.q(`DELETE FROM coding_groups WHERE id = ?`), groupID)
	return err
}

func (o *sqlOrgs) UserGroups(ctx context.Context, userID int64) ([]Group, error) {
	return o.groups(ctx, groupSelect+` JOIN coding_group_members m ON m.group_id = g.id
		WHERE m.user_id = ? AND m.role <> 'removed' ORDER BY g.name, g.id`, userID)
}

// PublicGroups lists public groups, biggest first, whose name has search in it.
func (o *sqlOrgs) PublicGroups(ctx context.Context, search string, limit int) ([]Group, error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
	return o.groups(ctx, groupSelect+` WHERE g.private = 0 AND g.search LIKE ? ESCAPE '\' ORDER BY members DESC, g.name, g.id LIMIT ?`, like, limit)
}

func (o *sqlOrgs) OwnedGroups(ctx context.Context, userID int64) (n int, err error) {
	err = o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM coding_group_members WHERE user_id = ? AND role = 'owner'`), userID).Scan(&n)
	return n, err
}

// GroupRole is what a user is in a group: "" for a stranger.
func (o *sqlOrgs) GroupRole(ctx context.Context, groupID, userID int64) (string, error) {
	var role string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT role FROM coding_group_members WHERE group_id = ? AND user_id = ?`), groupID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// GroupPeople lists a group's people, the removed ones too.
func (o *sqlOrgs) GroupPeople(ctx context.Context, groupID int64) ([]Person, error) {
	return o.people(ctx, `SELECT `+personCols+`, m.role FROM coding_group_members m JOIN users u ON u.id = m.user_id `+avatarJoin+`
		WHERE m.group_id = ? ORDER BY u.username`, groupID)
}

// lockGroup makes changes to who is in a group wait for each other, by
// writing to the group first. So the count holds and there is always an owner.
func (o *sqlOrgs) lockGroup(ctx context.Context, tx *sql.Tx, groupID int64) error {
	res, err := tx.ExecContext(ctx, o.q(`UPDATE coding_groups SET name = name WHERE id = ?`), groupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// JoinGroup adds someone as a member. Joining twice changes nothing.
func (o *sqlOrgs) JoinGroup(ctx context.Context, groupID, userID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := o.lockGroup(ctx, tx, groupID); err != nil {
		return err
	}
	var role string
	err = tx.QueryRowContext(ctx, o.q(`SELECT role FROM coding_group_members WHERE group_id = ? AND user_id = ?`), groupID, userID).Scan(&role)
	switch {
	case err == nil && role == GroupRemoved:
		return ErrGroupRemoved
	case err == nil:
		return nil
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM coding_group_members WHERE group_id = ? AND role <> 'removed'`), groupID).Scan(&n); err != nil {
		return err
	}
	if n >= MaxGroupMembers {
		return ErrGroupFull
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO coding_group_members (group_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`), groupID, userID, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// LeaveGroup takes someone out. When its owner leaves, the member who has
// been there longest takes over; a group with nobody left is deleted.
func (o *sqlOrgs) LeaveGroup(ctx context.Context, groupID, userID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := o.leaveGroup(ctx, tx, groupID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (o *sqlOrgs) leaveGroup(ctx context.Context, tx *sql.Tx, groupID, userID int64) error {
	if err := o.lockGroup(ctx, tx, groupID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, o.q(`DELETE FROM coding_group_members WHERE group_id = ? AND user_id = ? AND role <> 'removed'`), groupID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	var owners int
	if err := tx.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM coding_group_members WHERE group_id = ? AND role = 'owner'`), groupID).Scan(&owners); err != nil {
		return err
	}
	if owners > 0 {
		return nil
	}
	var heir int64
	err = tx.QueryRowContext(ctx, o.q(`SELECT user_id FROM coding_group_members WHERE group_id = ? AND role = 'member' ORDER BY joined_at, user_id LIMIT 1`), groupID).Scan(&heir)
	if errors.Is(err, sql.ErrNoRows) {
		return o.deleteGroup(ctx, tx, groupID)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, o.q(`UPDATE coding_group_members SET role = 'owner' WHERE group_id = ? AND user_id = ?`), groupID, heir)
	return err
}

// leaveAllGroups is for an account being deleted: its groups go on without it.
func (o *sqlOrgs) leaveAllGroups(ctx context.Context, tx *sql.Tx, userID int64) error {
	rows, err := tx.QueryContext(ctx, o.q(`SELECT group_id FROM coding_group_members WHERE user_id = ? AND role <> 'removed' ORDER BY group_id`), userID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		// Not found: the group went, or the owner removed them, just now.
		if err := o.leaveGroup(ctx, tx, id, userID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, o.q(`DELETE FROM coding_group_members WHERE user_id = ?`), userID)
	return err
}

// SetGroupRemoved removes a member and keeps them out, or lets a removed
// person join again. The owner can't be removed. Removing someone also ends
// the group's link, or they could come back with it under another name.
func (o *sqlOrgs) SetGroupRemoved(ctx context.Context, groupID, userID int64, removed bool) error {
	q := `DELETE FROM coding_group_members WHERE group_id = ? AND user_id = ? AND role = 'removed'`
	if removed {
		q = `UPDATE coding_group_members SET role = 'removed' WHERE group_id = ? AND user_id = ? AND role = 'member'`
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := o.lockGroup(ctx, tx, groupID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, o.q(q), groupID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if removed {
		if _, err := tx.ExecContext(ctx, o.q(`UPDATE coding_groups SET invite_hash = '' WHERE id = ?`), groupID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
