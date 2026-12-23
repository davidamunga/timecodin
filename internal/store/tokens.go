package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// TokenPrefix marks read-only tokens, so they are never mistaken for the
// account's API key.
const TokenPrefix = "tcr_"

// Token is a named, read-only API token for scripts and dashboards. Only a
// hash is stored; the token itself is shown once.
type Token struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Hint     string `json:"hint"` // the last four characters
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used,omitempty"`
}

func (o *sqlOrgs) Tokens(ctx context.Context, userID int64) ([]Token, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, name, hint, created_at, last_used FROM api_tokens WHERE user_id = ? ORDER BY created_at DESC, id DESC`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		var t Token
		if err := rows.Scan(&t.ID, &t.Name, &t.Hint, &t.Created, &t.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateToken returns the new token in full; it cannot be read back later.
func (o *sqlOrgs) CreateToken(ctx context.Context, userID int64, name string) (string, Token, error) {
	raw, err := newSessionToken()
	if err != nil {
		return "", Token{}, err
	}
	tok := TokenPrefix + raw
	t := Token{Name: name, Hint: tok[len(tok)-4:], Created: time.Now().Unix()}
	err = o.db.QueryRowContext(ctx, o.q(`INSERT INTO api_tokens (user_id, name, token_hash, hint, created_at, last_used) VALUES (?, ?, ?, ?, ?, 0) RETURNING id`),
		userID, name, hashToken(tok), t.Hint, t.Created).Scan(&t.ID)
	return tok, t, err
}

// UserByToken finds a token's owner and notes when it was used (at most
// once a minute, to keep reads cheap).
func (o *sqlOrgs) UserByToken(ctx context.Context, tok string) (User, error) {
	var u User
	var off bool
	var id, last int64
	h := hashToken(tok)
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username, `+suspendedCol+`, t.id, t.last_used FROM api_tokens t JOIN users u ON u.id = t.user_id WHERE t.token_hash = ?`), h).
		Scan(&u.ID, &u.Username, &off, &id, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if off {
		return User{}, ErrSuspended
	}
	if now := time.Now().Unix(); now-last >= 60 {
		o.db.ExecContext(ctx, o.q(`UPDATE api_tokens SET last_used = ? WHERE id = ?`), now, id)
	}
	return u, nil
}

func (o *sqlOrgs) DeleteToken(ctx context.Context, userID, id int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM api_tokens WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
