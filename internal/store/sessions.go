package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func newSessionToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// ---- SQLite ----

func (s *sqliteStore) SetPassword(ctx context.Context, userID int64, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID)
	return err
}

func (s *sqliteStore) UserForLogin(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash FROM users WHERE username = ?`, username).Scan(&u.ID, &u.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	return u, hash, err
}

func (s *sqliteStore) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hashKey(tok), userID, time.Now().Add(ttl).Unix())
	if err != nil {
		return "", err
	}
	if err := s.ConfirmSession(ctx, tok, time.Now()); err != nil { // signing in proves who you are
		return "", err
	}
	// Opportunistic cleanup keeps the table small without a background job.
	_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, time.Now().Unix())
	return tok, nil
}

func (s *sqliteStore) UserBySession(ctx context.Context, token string) (User, error) {
	var u User
	var off bool
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, `+suspendedCol+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashKey(token), time.Now().Unix()).Scan(&u.ID, &u.Username, &off)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return letIn(u, off)
}

func (s *sqliteStore) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashKey(token))
	return err
}

// ---- Postgres ----

func (s *pgStore) SetPassword(ctx context.Context, userID int64, hash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, userID)
	return err
}

func (s *pgStore) UserForLogin(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, password_hash FROM users WHERE username = $1`, username).Scan(&u.ID, &u.Username, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	return u, hash, err
}

func (s *pgStore) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashKey(tok), userID, time.Now().Add(ttl).Unix())
	if err != nil {
		return "", err
	}
	if err := s.ConfirmSession(ctx, tok, time.Now()); err != nil { // signing in proves who you are
		return "", err
	}
	_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < $1`, time.Now().Unix())
	return tok, nil
}

func (s *pgStore) UserBySession(ctx context.Context, token string) (User, error) {
	var u User
	var off bool
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.username, `+suspendedCol+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`, hashKey(token), time.Now().Unix()).Scan(&u.ID, &u.Username, &off)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return letIn(u, off)
}

func (s *pgStore) DeleteSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashKey(token))
	return err
}
