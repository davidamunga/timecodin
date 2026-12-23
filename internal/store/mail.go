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

// What a message is. Account mail (confirmations, resets, invites, security
// notices) goes before reports, and reports wait when the day's limit is near.
const (
	MailAccount = "account"
	MailReport  = "report"
)

// Mail is a message waiting in the outbox.
type Mail struct {
	ID       int64
	Kind     string // MailAccount or MailReport; empty means MailAccount
	To       string
	Subject  string
	Body     string // plain text
	HTML     string // optional HTML version of Body
	Unsub    string // for reports: the one-click unsubscribe address
	Data     string // the parts as JSON, for a service with its own templates
	Attempts int
	Created  int64
}

// MailPrefs are the reports someone gets by email.
type MailPrefs struct {
	Weekly     bool   // the Monday report; on unless turned off
	WeeklySent string // Monday of the last week reported
}

// ReportTarget is someone who may get a report: a confirmed address that
// hasn't bounced, with the weekly report on.
type ReportTarget struct {
	UserID      int64
	Username    string
	Email       string
	Timezone    string
	WeekendsOff bool
	WeeklySent  string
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
func (o *sqlOrgs) QueueMail(ctx context.Context, m Mail) error {
	if m.Kind == "" {
		m.Kind = MailAccount
	}
	// A waiting message may hold a link that signs in.
	seal := func(s string) string { return o.box.seal(labelMail, 0, s) }
	now := time.Now().Unix()
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO outbox (to_addr, subject, body, html, unsub, data, kind, created_at, next_try) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		m.To, seal(m.Subject), seal(m.Body), seal(m.HTML), seal(m.Unsub), seal(m.Data), m.Kind, now, now)
	return err
}

// DueMail lists unsent messages whose next try has come, account mail first.
func (o *sqlOrgs) DueMail(ctx context.Context, now time.Time, limit int) ([]Mail, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, kind, to_addr, subject, body, html, unsub, data, attempts, created_at FROM outbox
		WHERE sent_at = 0 AND next_try <= ? ORDER BY CASE WHEN kind = 'report' THEN 1 ELSE 0 END, id LIMIT ?`), now.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mail
	names := o.box.opener()
	for rows.Next() {
		var m Mail
		if err := rows.Scan(&m.ID, &m.Kind, &m.To, &m.Subject, &m.Body, &m.HTML, &m.Unsub, &m.Data, &m.Attempts, &m.Created); err != nil {
			return nil, err
		}
		names.open(labelMail, 0, &m.Subject, &m.Body, &m.HTML, &m.Unsub, &m.Data)
		out = append(out, m)
	}
	return out, errors.Join(rows.Err(), names.err)
}

// MailSent marks a message delivered and forgets its body, which may hold a
// link that signs in.
func (o *sqlOrgs) MailSent(ctx context.Context, id int64, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET sent_at = ?, body = '', html = '', data = '', last_error = '' WHERE id = ?`), at.Unix(), id)
	return err
}

// MailFailed records a failed try. With next zero the message is given up:
// it is marked as sent and its body dropped.
func (o *sqlOrgs) MailFailed(ctx context.Context, id int64, next time.Time, errMsg string) error {
	if len(errMsg) > 300 {
		errMsg = errMsg[:300]
	}
	if next.IsZero() {
		_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET attempts = attempts + 1, sent_at = -1, body = '', html = '', data = '', last_error = ? WHERE id = ?`), errMsg, id)
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE outbox SET attempts = attempts + 1, next_try = ?, last_error = ? WHERE id = ?`), next.Unix(), errMsg, id)
	return err
}

// SentSince counts the messages delivered since a moment, for the daily limit.
func (o *sqlOrgs) SentSince(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM outbox WHERE sent_at >= ?`), since.Unix()).Scan(&n)
	return n, err
}

// MarkBounced records that a mail server refused an address for good, so
// nothing more is sent to it until someone asks to try again.
func (o *sqlOrgs) MarkBounced(ctx context.Context, addr, reason string, at time.Time) error {
	if len(reason) > 300 {
		reason = reason[:300]
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO mail_bounces (email, reason, at) VALUES (?, ?, ?)
		ON CONFLICT (email) DO UPDATE SET reason = excluded.reason, at = excluded.at`), NormalEmail(addr), reason, at.Unix())
	return err
}

// Bounce says why mail to an address was refused; an empty reason means it wasn't.
func (o *sqlOrgs) Bounce(ctx context.Context, addr string) (string, int64, error) {
	var reason string
	var at int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT reason, at FROM mail_bounces WHERE email = ?`), NormalEmail(addr)).Scan(&reason, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return reason, at, err
}

func (o *sqlOrgs) ClearBounce(ctx context.Context, addr string) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM mail_bounces WHERE email = ?`), NormalEmail(addr))
	return err
}

func (o *sqlOrgs) MailPrefs(ctx context.Context, userID int64) (MailPrefs, error) {
	p := MailPrefs{Weekly: true}
	var weekly int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT weekly, weekly_sent FROM mail_prefs WHERE user_id = ?`), userID).Scan(&weekly, &p.WeeklySent)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	p.Weekly = weekly == 1
	return p, err
}

func (o *sqlOrgs) SetWeeklyReport(ctx context.Context, userID int64, on bool) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO mail_prefs (user_id, weekly) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET weekly = excluded.weekly`), userID, boolInt(on))
	return err
}

func (o *sqlOrgs) MarkWeeklySent(ctx context.Context, userID int64, week string) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO mail_prefs (user_id, weekly_sent) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET weekly_sent = excluded.weekly_sent`), userID, week)
	return err
}

// UnsubscribeKey is the secret in a report's unsubscribe link, made the
// first time it is needed. It can only turn reports off.
func (o *sqlOrgs) UnsubscribeKey(ctx context.Context, userID int64) (string, error) {
	var key string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT unsub_key FROM mail_prefs WHERE user_id = ?`), userID).Scan(&key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if key != "" {
		return key, nil
	}
	if key, err = newSessionToken(); err != nil {
		return "", err
	}
	_, err = o.db.ExecContext(ctx, o.q(`INSERT INTO mail_prefs (user_id, unsub_key) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET unsub_key = excluded.unsub_key`), userID, key)
	return key, err
}

// Unsubscribe turns off the reports of whoever the key belongs to. It
// reports false for a key that belongs to no one.
func (o *sqlOrgs) Unsubscribe(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, nil
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE mail_prefs SET weekly = 0 WHERE unsub_key = ?`), key)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ReportTargets lists everyone who may get a report.
func (o *sqlOrgs) ReportTargets(ctx context.Context) ([]ReportTarget, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT e.user_id, u.username, e.email, COALESCE(p.timezone, ''), COALESCE(p.weekends_off, 0), COALESCE(m.weekly_sent, '')
		FROM user_emails e
		JOIN users u ON u.id = e.user_id
		LEFT JOIN user_prefs p ON p.user_id = e.user_id
		LEFT JOIN mail_prefs m ON m.user_id = e.user_id
		LEFT JOIN mail_bounces b ON b.email = e.email
		WHERE e.email <> '' AND e.verified_at > 0 AND b.email IS NULL AND COALESCE(m.weekly, 1) = 1 AND `+notSuspended)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportTarget
	for rows.Next() {
		var t ReportTarget
		var weekends int
		if err := rows.Scan(&t.UserID, &t.Username, &t.Email, &t.Timezone, &weekends, &t.WeeklySent); err != nil {
			return nil, err
		}
		t.WeekendsOff = weekends == 1
		out = append(out, t)
	}
	return out, rows.Err()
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
