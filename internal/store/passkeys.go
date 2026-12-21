package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"
)

// Passkey is a WebAuthn credential that signs its owner in. Data is the
// credential as the WebAuthn library stores it (JSON): its public key and
// sign count. Nothing secret is kept here; the private key never leaves the
// person's device.
type Passkey struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Created      int64  `json:"created"`
	LastUsed     int64  `json:"last_used,omitempty"`
	CredentialID string `json:"-"`
	Data         string `json:"-"`
}

// PasskeyHandle is the account's WebAuthn user handle: random, so it says
// nothing about the account, and the same for all its passkeys.
func (o *sqlOrgs) PasskeyHandle(ctx context.Context, userID int64) ([]byte, error) {
	var h string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT handle FROM passkey_users WHERE user_id = ?`), userID).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		h = base64.RawURLEncoding.EncodeToString(b)
		if _, err := o.db.ExecContext(ctx, o.q(`INSERT INTO passkey_users (user_id, handle) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING`), userID, h); err != nil {
			return nil, err
		}
		err = o.db.QueryRowContext(ctx, o.q(`SELECT handle FROM passkey_users WHERE user_id = ?`), userID).Scan(&h)
	}
	if err != nil {
		return nil, err
	}
	return base64.RawURLEncoding.DecodeString(h)
}

// UserByPasskeyHandle finds whose passkey answered a sign-in.
func (o *sqlOrgs) UserByPasskeyHandle(ctx context.Context, handle []byte) (User, error) {
	var u User
	err := o.db.QueryRowContext(ctx, o.q(`SELECT u.id, u.username FROM passkey_users p JOIN users u ON u.id = p.user_id WHERE p.handle = ?`),
		base64.RawURLEncoding.EncodeToString(handle)).Scan(&u.ID, &u.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (o *sqlOrgs) Passkeys(ctx context.Context, userID int64) ([]Passkey, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT id, name, created_at, last_used, credential_id, data FROM passkeys WHERE user_id = ? ORDER BY created_at, id`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		var p Passkey
		if err := rows.Scan(&p.ID, &p.Name, &p.Created, &p.LastUsed, &p.CredentialID, &p.Data); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) AddPasskey(ctx context.Context, userID int64, name, credentialID, data string) (Passkey, error) {
	p := Passkey{Name: name, Created: time.Now().Unix(), CredentialID: credentialID, Data: data}
	err := o.db.QueryRowContext(ctx, o.q(`INSERT INTO passkeys (user_id, name, credential_id, data, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`),
		userID, name, credentialID, data, p.Created).Scan(&p.ID)
	if isUnique(err) {
		return Passkey{}, ErrConflict
	}
	return p, err
}

// UsePasskey saves a passkey after a sign-in: its new sign count, and when.
func (o *sqlOrgs) UsePasskey(ctx context.Context, userID int64, credentialID, data string, at time.Time) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE passkeys SET data = ?, last_used = ? WHERE user_id = ? AND credential_id = ?`), data, at.Unix(), userID, credentialID)
	return err
}

func (o *sqlOrgs) DeletePasskey(ctx context.Context, userID, id int64) (Passkey, error) {
	var p Passkey
	err := o.db.QueryRowContext(ctx, o.q(`DELETE FROM passkeys WHERE id = ? AND user_id = ? RETURNING id, name`), id, userID).Scan(&p.ID, &p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Passkey{}, ErrNotFound
	}
	return p, err
}
