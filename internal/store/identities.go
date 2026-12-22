package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Identity is a sign-in through an outside provider (GitHub, Google, OIDC).
type Identity struct {
	Provider string `json:"provider"`
	Subject  string `json:"-"`
	Email    string `json:"email"`
	Login    string `json:"login"`
	Created  int64  `json:"created_at"`
}

// UserByIdentity finds who signs in with this provider account.
func (o *sqlOrgs) UserByIdentity(ctx context.Context, provider, subject string) (User, error) {
	var u User
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username FROM identities i JOIN users u ON u.id = i.user_id
		WHERE i.provider = ? AND i.subject = ?`), provider, subject).Scan(&u.ID, &u.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// LinkIdentity connects a provider account to a user. ErrConflict when that
// provider account already belongs to someone, or the user already has one
// from this provider.
func (o *sqlOrgs) LinkIdentity(ctx context.Context, userID int64, id Identity) error {
	var n int
	if err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM identities WHERE provider = ? AND (subject = ? OR user_id = ?)`),
		id.Provider, id.Subject, userID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrConflict
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO identities (provider, subject, user_id, email, login, created_at) VALUES (?, ?, ?, ?, ?, ?)`),
		id.Provider, id.Subject, userID, id.Email, id.Login, time.Now().Unix())
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func (o *sqlOrgs) Identities(ctx context.Context, userID int64) ([]Identity, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT provider, subject, email, login, created_at FROM identities WHERE user_id = ? ORDER BY provider`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Identity{}
	for rows.Next() {
		var i Identity
		if err := rows.Scan(&i.Provider, &i.Subject, &i.Email, &i.Login, &i.Created); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) UnlinkIdentity(ctx context.Context, userID int64, provider string) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM identities WHERE user_id = ? AND provider = ?`), userID, provider)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	// The picture came with it.
	_, err = o.db.ExecContext(ctx, o.q(`DELETE FROM avatars WHERE user_id = ? AND provider = ?`), userID, provider)
	return err
}
