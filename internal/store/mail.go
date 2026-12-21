package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrEmailTaken means another account has already confirmed the address.
var ErrEmailTaken = errors.New("another account uses this email")

// What an email link is for.
const (
	PurposeVerify = "verify" // confirms a new address
	PurposeReset  = "reset"  // sets a new password
)

// Email is an account's address. Only a confirmed address receives password
// resets; a new one waits in Pending until its link is opened.
type Email struct {
	Email      string `json:"email"`
	VerifiedAt int64  `json:"verified_at,omitempty"`
	Pending    string `json:"pending,omitempty"`
	PendingAt  int64  `json:"pending_at,omitempty"`
}

// Mail is a message waiting in the outbox.
type Mail struct {
	ID       int64
	To       string
	Subject  string
	Body     string
	Attempts int
}

// NormalEmail lowercases an address, so one inbox is one account.
func NormalEmail(addr string) string { return strings.ToLower(strings.TrimSpace(addr)) }

func (o *sqlOrgs) UserEmail(ctx context.Context, userID int64) (Email, error) {
	var e Email
	err := o.db.QueryRowContext(ctx, o.q(`SELECT email, verified_at, pending, pending_at FROM user_emails WHERE user_id = ?`), userID).
		Scan(&e.Email, &e.VerifiedAt, &e.Pending, &e.PendingAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Email{}, nil
	}
	return e, err
}

// SetPendingEmail records an address waiting to be confirmed. The confirmed
// address, if any, keeps working until then.
func (o *sqlOrgs) SetPendingEmail(ctx context.Context, userID int64, addr string, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO user_emails (user_id, pending, pending_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET pending = excluded.pending, pending_at = excluded.pending_at`), userID, NormalEmail(addr), at.Unix())
	return err
}

// ConfirmEmail makes addr the account's address, if it is still the one
// waiting to be confirmed.
func (o *sqlOrgs) ConfirmEmail(ctx context.Context, userID int64, addr string, at time.Time) error {
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE user_emails SET email = pending, verified_at = ?, pending = '', pending_at = 0 WHERE user_id = ? AND pending = ?`),
		at.Unix(), userID, NormalEmail(addr))
	if isUnique(err) {
		return ErrEmailTaken
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (o *sqlOrgs) DeleteEmail(ctx context.Context, userID int64) error {
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM email_tokens WHERE user_id = ?`), userID); err != nil {
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM user_emails WHERE user_id = ?`), userID)
	return err
}

// UserByEmail finds the account that confirmed addr.
func (o *sqlOrgs) UserByEmail(ctx context.Context, addr string) (User, error) {
	var u User
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username FROM user_emails e JOIN users u ON u.id = e.user_id WHERE e.email = ? AND e.email <> ''`), NormalEmail(addr)).
		Scan(&u.ID, &u.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// CreateEmailToken makes a one-use link token. Older links for the same
// account and purpose stop working, so only the latest email counts.
func (o *sqlOrgs) CreateEmailToken(ctx context.Context, userID int64, purpose, addr string, ttl time.Duration) (string, error) {
	tok, err := newSessionToken()
	if err != nil {
		return "", err
	}
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM email_tokens WHERE user_id = ? AND purpose = ?`), userID, purpose); err != nil {
		return "", err
	}
	_, err = o.db.ExecContext(ctx, o.q(`INSERT INTO email_tokens (token_hash, user_id, purpose, email, expires_at) VALUES (?, ?, ?, ?, ?)`),
		hashToken(tok), userID, purpose, NormalEmail(addr), time.Now().Add(ttl).Unix())
	return tok, err
}

// UseEmailToken spends a link token. Unknown, expired and spent tokens all
// give ErrNotFound.
func (o *sqlOrgs) UseEmailToken(ctx context.Context, tok, purpose string) (int64, string, error) {
	var userID, expires int64
	var addr string
	h := hashToken(tok)
	err := o.db.QueryRowContext(ctx, o.q(`DELETE FROM email_tokens WHERE token_hash = ? AND purpose = ? RETURNING user_id, email, expires_at`), h, purpose).
		Scan(&userID, &addr, &expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && time.Now().Unix() > expires) {
		return 0, "", ErrNotFound
	}
	return userID, addr, err
}

// EmailTokenUser says whose link a token is, without spending it.
func (o *sqlOrgs) EmailTokenUser(ctx context.Context, tok, purpose string) (User, error) {
	var u User
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username FROM email_tokens t JOIN users u ON u.id = t.user_id WHERE t.token_hash = ? AND t.purpose = ? AND t.expires_at >= ?`),
		hashToken(tok), purpose, time.Now().Unix()).Scan(&u.ID, &u.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// QueueMail puts a message in the outbox for the sender to deliver.
func (o *sqlOrgs) QueueMail(ctx context.Context, to, subject, body string) error {
	now := time.Now().Unix()
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO outbox (to_addr, subject, body, created_at, next_try) VALUES (?, ?, ?, ?, ?)`), to, subject, body, now, now)
	return err
}

// DueMail lists unsent messages whose next try has come.
func (o *sqlOrgs) DueMail(ctx context.Context, now time.Time, limit int) ([]Mail, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, to_addr, subject, body, attempts FROM outbox WHERE sent_at = 0 AND next_try <= ? ORDER BY id LIMIT ?`), now.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mail
	for rows.Next() {
		var m Mail
		if err := rows.Scan(&m.ID, &m.To, &m.Subject, &m.Body, &m.Attempts); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MailSent marks a message delivered and forgets its body, which may hold a
// link that signs in.
func (o *sqlOrgs) MailSent(ctx context.Context, id int64, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET sent_at = ?, body = '', last_error = '' WHERE id = ?`), at.Unix(), id)
	return err
}

// MailFailed records a failed try. With next zero the message is given up:
// it is marked as sent and its body dropped.
func (o *sqlOrgs) MailFailed(ctx context.Context, id int64, next time.Time, errMsg string) error {
	if len(errMsg) > 300 {
		errMsg = errMsg[:300]
	}
	if next.IsZero() {
		_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET attempts = attempts + 1, sent_at = -1, body = '', last_error = ? WHERE id = ?`), errMsg, id)
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET attempts = attempts + 1, next_try = ?, last_error = ? WHERE id = ?`), next.Unix(), errMsg, id)
	return err
}

// PruneMail removes messages finished more than a week ago.
func (o *sqlOrgs) PruneMail(ctx context.Context, before time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM outbox WHERE sent_at <> 0 AND created_at < ?`), before.Unix())
	if err != nil {
		return err
	}
	_, err = o.db.ExecContext(ctx, o.q(`DELETE FROM email_tokens WHERE expires_at < ?`), before.Unix())
	return err
}
