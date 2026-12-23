package store

import (
	"context"
	"errors"
	"time"
)

// ErrSuspended is what a right key, token or session answers when a server
// admin suspended its account. Every lookup that lets someone in returns it,
// so a caller that only checks for an error keeps them out.
var ErrSuspended = errors.New("account suspended")

// Both need a users row "u".
const (
	suspendedCol = `EXISTS (SELECT 1 FROM suspensions su WHERE su.user_id = u.id)`
	notSuspended = `NOT ` + suspendedCol
)

// letIn is the account a key, token or session belongs to, unless it is
// suspended.
func letIn(u User, suspended bool) (User, error) {
	if suspended {
		return User{}, ErrSuspended
	}
	return u, nil
}

func (o *sqlOrgs) Suspended(ctx context.Context, userID int64) (bool, error) {
	var n int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM suspensions WHERE user_id = ?`), userID).Scan(&n)
	return n > 0, err
}

// SetSuspended keeps an account out, and signs it out everywhere, or lets it
// back in. Nothing it stored is touched, and its keys work again afterwards.
func (o *sqlOrgs) SetSuspended(ctx context.Context, userID int64, suspended bool) error {
	if !suspended {
		_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM suspensions WHERE user_id = ?`), userID)
		return err
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO suspensions (user_id, created_at) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING`), userID, time.Now().Unix()); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM sessions WHERE user_id = ?`, `DELETE FROM login_challenges WHERE user_id = ?`} {
		if _, err := tx.ExecContext(ctx, o.q(q), userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
