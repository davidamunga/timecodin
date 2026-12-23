package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// UserStat is one row of the instance admin's user list.
type UserStat struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Heartbeats int64  `json:"heartbeats"`
	FirstSeen  int64  `json:"first_seen,omitempty"`
	LastSeen   int64  `json:"last_seen,omitempty"`
	TwoFactor  bool   `json:"two_factor"`
	Password   bool   `json:"has_password"`
	Suspended  bool   `json:"suspended"`
}

func (o *sqlOrgs) UserStats(ctx context.Context) ([]UserStat, error) {
	rows, err := o.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.password_hash <> '',
			COALESCE(h.n, 0), COALESCE(h.first, 0), COALESCE(h.last, 0),
			COALESCE(t.enabled, 0), `+suspendedCol+`
		FROM users u
		LEFT JOIN (SELECT user_id, COUNT(*) AS n, MIN(time) AS first, MAX(time) AS last FROM heartbeats GROUP BY user_id) h ON h.user_id = u.id
		LEFT JOIN two_factor t ON t.user_id = u.id
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserStat{}
	for rows.Next() {
		var u UserStat
		var first, last float64
		var tf int
		if err := rows.Scan(&u.ID, &u.Username, &u.Password, &u.Heartbeats, &first, &last, &tf, &u.Suspended); err != nil {
			return nil, err
		}
		u.FirstSeen, u.LastSeen, u.TwoFactor = int64(first), int64(last), tf == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// FirstUserID is the first account made, the instance admin when none is
// named. Once that account is deleted there is no such admin: the second
// account must not become one (see keepFirstUser).
func (o *sqlOrgs) FirstUserID(ctx context.Context) (int64, error) {
	if v, ok, err := o.Setting(ctx, firstUserSetting); err != nil {
		return 0, err
	} else if ok {
		return strconv.ParseInt(v, 10, 64)
	}
	var id sql.NullInt64
	err := o.db.QueryRowContext(ctx, `SELECT MIN(id) FROM users`).Scan(&id)
	return id.Int64, err
}

const firstUserSetting = "first_user"

// keepFirstUser writes down who the first account is before one is deleted.
// DeleteUser runs it. The last account on a server leaves no note: the server
// then starts over.
const keepFirstUser = `INSERT INTO instance_settings (key, value)
	SELECT '` + firstUserSetting + `', CAST(MIN(id) AS TEXT) FROM users HAVING COUNT(*) > 1
	ON CONFLICT (key) DO NOTHING`

// Setting reads an instance-wide setting; ok is false when it was never set.
func (o *sqlOrgs) Setting(ctx context.Context, key string) (value string, ok bool, err error) {
	err = o.db.QueryRowContext(ctx, o.q(`SELECT value FROM instance_settings WHERE key = ?`), key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

func (o *sqlOrgs) SetSetting(ctx context.Context, key, value string) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO instance_settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`), key, value)
	return err
}

func (s *sqliteStore) DiskUsage(ctx context.Context) (int64, error) {
	var pages, size int64
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pages); err != nil {
		return 0, err
	}
	err := s.db.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&size)
	return pages * size, err
}

func (s *pgStore) DiskUsage(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&n)
	return n, err
}
