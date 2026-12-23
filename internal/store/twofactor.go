package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// TwoFactor is a user's authenticator setup. Until Enabled, the secret is
// pending: shown once, waiting for the first code to confirm it.
type TwoFactor struct {
	Secret   string
	Enabled  bool
	LastStep int64    // the last time step used, so a code works once
	Recovery []string // hashes of unused recovery codes
}

func (o *sqlOrgs) TwoFactor(ctx context.Context, userID int64) (TwoFactor, error) {
	var t TwoFactor
	var enabled int
	var rec string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT secret, enabled, last_step, recovery FROM two_factor WHERE user_id = ?`), userID).
		Scan(&t.Secret, &enabled, &t.LastStep, &rec)
	if errors.Is(err, sql.ErrNoRows) {
		return TwoFactor{}, ErrNotFound
	}
	if err == nil {
		t.Secret, err = o.box.unseal(labelTOTP, userID, t.Secret)
	}
	t.Enabled = enabled == 1
	if rec != "" {
		t.Recovery = strings.Split(rec, ",")
	}
	return t, err
}

func (o *sqlOrgs) SetTwoFactor(ctx context.Context, userID int64, t TwoFactor) error {
	enabled := 0
	if t.Enabled {
		enabled = 1
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM two_factor WHERE user_id = ?`), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO two_factor (user_id, secret, enabled, last_step, recovery, created_at) VALUES (?, ?, ?, ?, ?, ?)`),
		userID, o.box.seal(labelTOTP, userID, t.Secret), enabled, t.LastStep, strings.Join(t.Recovery, ","), time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// UseTwoFactorStep records a used time step, only if it is newer than the
// last one: two logins racing with the same code cannot both win.
func (o *sqlOrgs) UseTwoFactorStep(ctx context.Context, userID, step int64) (bool, error) {
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE two_factor SET last_step = ? WHERE user_id = ? AND last_step < ?`), step, userID, step)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// UseRecoveryCode removes a recovery code if it is unused.
func (o *sqlOrgs) UseRecoveryCode(ctx context.Context, userID int64, code string) (bool, error) {
	t, err := o.TwoFactor(ctx, userID)
	if err != nil {
		return false, err
	}
	h := HashRecovery(code)
	left := make([]string, 0, len(t.Recovery))
	found := false
	for _, r := range t.Recovery {
		if r == h && !found {
			found = true
			continue
		}
		left = append(left, r)
	}
	if !found {
		return false, nil
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE two_factor SET recovery = ? WHERE user_id = ? AND recovery = ?`),
		strings.Join(left, ","), userID, strings.Join(t.Recovery, ","))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (o *sqlOrgs) DeleteTwoFactor(ctx context.Context, userID int64) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM two_factor WHERE user_id = ?`), userID)
	return err
}

// HashRecovery normalizes and hashes a recovery code. The codes are random
// enough that a fast hash is safe.
func HashRecovery(code string) string {
	c := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

// A login challenge is the half-finished sign-in between a correct password
// (or provider) and the authenticator code. It is kept in the database so
// any server replica can finish it.

func (o *sqlOrgs) CreateLoginChallenge(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = o.db.ExecContext(ctx, o.q(`INSERT INTO login_challenges (token_hash, user_id, attempts, expires_at) VALUES (?, ?, 0, ?)`),
		hashToken(tok), userID, time.Now().Add(ttl).Unix())
	return tok, err
}

// LoginChallenge counts an attempt and returns whose challenge it is.
// Expired challenges and ones with too many attempts are ErrNotFound.
func (o *sqlOrgs) LoginChallenge(ctx context.Context, token string, maxAttempts int) (int64, error) {
	h := hashToken(token)
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE login_challenges SET attempts = attempts + 1
		WHERE token_hash = ? AND expires_at > ? AND attempts < ?`), h, time.Now().Unix(), maxAttempts)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound
	}
	var id int64
	err = o.db.QueryRowContext(ctx, o.q(`SELECT user_id FROM login_challenges WHERE token_hash = ?`), h).Scan(&id)
	return id, err
}

func (o *sqlOrgs) DeleteLoginChallenge(ctx context.Context, token string) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM login_challenges WHERE token_hash = ? OR expires_at < ?`), hashToken(token), time.Now().Unix())
	return err
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func (o *sqlOrgs) UserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := o.db.QueryRowContext(ctx, o.q(`SELECT id, username FROM users WHERE id = ?`), id).Scan(&u.ID, &u.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}
