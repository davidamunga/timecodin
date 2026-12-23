package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

// Computer is an API key made for one computer when it signed in through
// the browser, so each can be told apart and revoked alone.
type Computer struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Hint     string `json:"hint"` // the last four characters of the key
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used,omitempty"`
}

// What a browser sign-in is waiting for.
const (
	DevicePending  = "pending"
	DeviceApproved = "approved"
	DeviceDenied   = "denied"
)

// DeviceLogin is a computer waiting for someone to approve it in the
// browser. The computer holds a secret device code and polls with it; the
// person types or follows the short user code.
type DeviceLogin struct {
	UserCode  string `json:"user_code"`
	Name      string `json:"name"`
	IP        string `json:"ip"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	Status    string `json:"-"`
	UserID    int64  `json:"-"`
	LastPoll  int64  `json:"-"`
}

func (o *sqlOrgs) Computers(ctx context.Context, userID int64) ([]Computer, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, name, hint, created_at, last_used FROM computer_keys WHERE user_id = ? ORDER BY created_at DESC, id DESC`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Computer{}
	names := o.box.opener()
	for rows.Next() {
		var c Computer
		if err := rows.Scan(&c.ID, &c.Name, &c.Hint, &c.Created, &c.LastUsed); err != nil {
			return nil, err
		}
		names.open(labelComputer, userID, &c.Name)
		out = append(out, c)
	}
	return out, errors.Join(rows.Err(), names.err)
}

// AddComputer makes a key for a computer. It looks like the account key (a
// UUID), since WakaTime plugins refuse anything else.
func (o *sqlOrgs) AddComputer(ctx context.Context, userID int64, name string) (string, Computer, error) {
	key, err := newAPIKey()
	if err != nil {
		return "", Computer{}, err
	}
	c := Computer{Name: name, Hint: key[len(key)-4:], Created: time.Now().Unix()}
	err = o.db.QueryRowContext(ctx, o.q(`INSERT INTO computer_keys (user_id, name, key_hash, hint, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`),
		userID, o.box.seal(labelComputer, userID, name), hashKey(key), c.Hint, c.Created).Scan(&c.ID)
	return key, c, err
}

func (o *sqlOrgs) DeleteComputer(ctx context.Context, userID, id int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM computer_keys WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// userByComputerKey finds a computer key's owner and notes when it was used,
// at most once a minute.
func (o *sqlOrgs) userByComputerKey(ctx context.Context, key string) (User, error) {
	var u User
	var off bool
	var id, last int64
	h := hashKey(key)
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username, `+suspendedCol+`, c.id, c.last_used FROM computer_keys c JOIN users u ON u.id = c.user_id WHERE c.key_hash = ?`), h).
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
		_, _ = o.db.ExecContext(ctx, o.q(`UPDATE computer_keys SET last_used = ? WHERE id = ?`), now, id)
	}
	return u, nil
}

// Letters only, without vowels or look-alikes, so a code is easy to read
// aloud and spells no words: 20^8 codes.
const UserCodeLetters = "BCDFGHJKLMNPQRSTVWXZ"

func newUserCode() (string, error) {
	out := make([]byte, 0, 9)
	var b [1]byte
	for len(out) < 9 {
		if len(out) == 4 {
			out = append(out, '-')
			continue
		}
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		// 240 is the largest multiple of 20 under 256, so every letter is
		// equally likely.
		if b[0] < 240 {
			out = append(out, UserCodeLetters[int(b[0])%len(UserCodeLetters)])
		}
	}
	return string(out), nil
}

// StartDeviceLogin records a computer waiting to be approved and returns
// its secret device code and the user code to show.
func (o *sqlOrgs) StartDeviceLogin(ctx context.Context, name, ip string, ttl time.Duration) (string, string, error) {
	now := time.Now()
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM device_logins WHERE expires_at < ?`), now.Unix()); err != nil {
		return "", "", err
	}
	device, err := newSessionToken()
	if err != nil {
		return "", "", err
	}
	for range 5 {
		code, err := newUserCode()
		if err != nil {
			return "", "", err
		}
		_, err = o.db.ExecContext(ctx, o.q(`INSERT INTO device_logins (device_hash, user_code, name, ip, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`),
			hashToken(device), code, name, ip, now.Unix(), now.Add(ttl).Unix())
		if isUnique(err) {
			continue // that code is taken; draw another
		}
		return device, code, err
	}
	return "", "", errors.New("could not find a free code")
}

// PendingDeviceLogin finds a sign-in still waiting for a decision.
func (o *sqlOrgs) PendingDeviceLogin(ctx context.Context, userCode string) (DeviceLogin, error) {
	var d DeviceLogin
	err := o.db.QueryRowContext(ctx, o.q(`SELECT user_code, name, ip, created_at, expires_at FROM device_logins WHERE user_code = ? AND status = ? AND expires_at >= ?`),
		userCode, DevicePending, time.Now().Unix()).Scan(&d.UserCode, &d.Name, &d.IP, &d.CreatedAt, &d.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return DeviceLogin{}, ErrNotFound
	}
	return d, err
}

// DecideDeviceLogin approves a waiting sign-in for userID, or denies it.
func (o *sqlOrgs) DecideDeviceLogin(ctx context.Context, userCode string, userID int64, approve bool) error {
	status := DeviceDenied
	if approve {
		status = DeviceApproved
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE device_logins SET status = ?, user_id = ? WHERE user_code = ? AND status = ? AND expires_at >= ?`),
		status, userID, userCode, DevicePending, time.Now().Unix())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PollDeviceLogin is the computer asking how its sign-in stands. It returns
// the state as it was before this poll, and notes the poll's time. An
// approved or denied sign-in is removed, so its answer is given once.
func (o *sqlOrgs) PollDeviceLogin(ctx context.Context, device string, now time.Time) (DeviceLogin, error) {
	h := hashToken(device)
	var d DeviceLogin
	err := o.db.QueryRowContext(ctx, o.q(`SELECT user_code, name, ip, created_at, expires_at, status, user_id, last_poll FROM device_logins WHERE device_hash = ?`), h).
		Scan(&d.UserCode, &d.Name, &d.IP, &d.CreatedAt, &d.ExpiresAt, &d.Status, &d.UserID, &d.LastPoll)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && now.Unix() > d.ExpiresAt) {
		return DeviceLogin{}, ErrNotFound
	}
	if err != nil {
		return DeviceLogin{}, err
	}
	if d.Status == DevicePending {
		_, err = o.db.ExecContext(ctx, o.q(`UPDATE device_logins SET last_poll = ? WHERE device_hash = ?`), now.Unix(), h)
		return d, err
	}
	// Only one poll may collect the answer, even if two arrive together.
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM device_logins WHERE device_hash = ? AND status = ?`), h, d.Status)
	if err != nil {
		return DeviceLogin{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return DeviceLogin{}, ErrNotFound
	}
	return d, nil
}
