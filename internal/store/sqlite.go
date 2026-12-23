package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	_ "modernc.org/sqlite"
)

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS users (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	username     TEXT NOT NULL UNIQUE,
	api_key_hash TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS session_confirms (
	token_hash   TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
	confirmed_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS heartbeats (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id      INTEGER NOT NULL REFERENCES users(id),
	time         REAL NOT NULL,
	entity       TEXT NOT NULL,
	type         TEXT NOT NULL,
	category     TEXT NOT NULL DEFAULT 'coding',
	project      TEXT NOT NULL DEFAULT '',
	branch       TEXT NOT NULL DEFAULT '',
	language     TEXT NOT NULL DEFAULT '',
	dependencies TEXT NOT NULL DEFAULT '[]',
	lines        INTEGER,
	lineno       INTEGER,
	cursorpos    INTEGER,
	is_write     INTEGER NOT NULL DEFAULT 0,
	machine      TEXT NOT NULL DEFAULT '',
	user_agent   TEXT NOT NULL DEFAULT '',
	editor       TEXT NOT NULL DEFAULT '',
	os           TEXT NOT NULL DEFAULT '',
	ai_line_changes    INTEGER,
	human_line_changes INTEGER,
	UNIQUE (user_id, time, entity, type)
);
CREATE INDEX IF NOT EXISTS heartbeats_user_time ON heartbeats (user_id, time);
`

type sqliteStore struct {
	db *sql.DB
	*sqlOrgs
	path string // of its file; empty for one in memory
}

// OpenSQLite opens (creating if needed) a SQLite database at path. Use
// ":memory:" for tests; without a key, one of those gets a throwaway one.
func OpenSQLite(path string, key KeySource) (Store, error) {
	dsn := path
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := keepPrivate(path); err != nil {
			return nil, err
		}
		dsn = "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows a single writer; one connection avoids lock contention and
	// keeps ":memory:" databases consistent.
	db.SetMaxOpenConns(1)
	// Foreign keys are per-connection in SQLite; with one connection this
	// covers everything (and also applies to ":memory:").
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(sqliteSchema + orgDDL(false)); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := addSQLiteColumns(context.Background(), db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := &sqliteStore{db: db, sqlOrgs: &sqlOrgs{db: db}}
	if path != ":memory:" {
		st.path = path
	} else if key == (KeySource{}) {
		key.Value = base64.StdEncoding.EncodeToString(randomKey())
	}
	if err := st.startEncryption(context.Background(), key, st.path); err != nil {
		db.Close()
		return nil, err
	}
	if err := st.backfillPersonalOrgs(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// keepPrivate makes sure other accounts on the machine can't read the
// database: it holds forwarding keys and authenticator secrets. SQLite gives
// its side files the same permissions. A group given access keeps it.
func keepPrivate(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if m := info.Mode().Perm(); m&0o007 != 0 {
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			if err := os.Chmod(p, m&^0o007); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func (s *sqliteStore) Close() error { return s.db.Close() }

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// newAPIKey returns a random UUIDv4. wakatime-cli rejects keys that are not
// UUID formatted, so the key must look like one.
func newAPIKey() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func (s *sqliteStore) CreateUser(ctx context.Context, username string) (User, string, error) {
	key, err := newAPIKey()
	if err != nil {
		return User{}, "", err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (username, api_key_hash) VALUES (?, ?)`, username, hashKey(key))
	if err != nil {
		if isUnique(err) {
			return User{}, "", ErrConflict
		}
		return User{}, "", err
	}
	id, _ := res.LastInsertId()
	u := User{ID: id, Username: username}
	// Every user starts with a personal organization of their own.
	if err := finishUser(ctx, s.sqlOrgs, u, s.DeleteUser); err != nil {
		return User{}, "", err
	}
	return u, key, nil
}

func (s *sqliteStore) UserByAPIKey(ctx context.Context, key string) (User, error) {
	var u User
	var off bool
	err := s.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, `+suspendedCol+` FROM users u WHERE u.api_key_hash = ?`, hashKey(key)).Scan(&u.ID, &u.Username, &off)
	if err == sql.ErrNoRows {
		return s.userByComputerKey(ctx, key)
	}
	if err != nil {
		return User{}, err
	}
	return letIn(u, off)
}

func (s *sqliteStore) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *sqliteStore) InsertHeartbeats(ctx context.Context, userID int64, hbs []heartbeat.Heartbeat) ([]int64, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	ins, err := tx.PrepareContext(ctx, `
		INSERT INTO heartbeats (user_id, time, entity, type, category, project, branch, language,
			dependencies, lines, lineno, cursorpos, is_write, machine, user_agent, editor, os,
			ai_line_changes, human_line_changes)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (user_id, time, entity, type) DO NOTHING`)
	if err != nil {
		return nil, 0, err
	}
	defer ins.Close()
	sel, err := tx.PrepareContext(ctx,
		`SELECT id FROM heartbeats WHERE user_id=? AND time=? AND entity=? AND type=?`)
	if err != nil {
		return nil, 0, err
	}
	defer sel.Close()

	ids := make([]int64, 0, len(hbs))
	added := 0
	for _, h := range hbs {
		h, deps := s.box.heartbeat(userID, h)
		res, err := ins.ExecContext(ctx, userID, h.Time, h.Entity, h.Type, h.Category, h.Project,
			h.Branch, h.Language, packDeps(deps), h.Lines, h.LineNo, h.CursorPos, h.IsWrite,
			h.Machine, h.UserAgent, h.Editor, h.OS, h.AILineChange, h.HumanLineChg)
		if err != nil {
			return nil, 0, err
		}
		// DO NOTHING affects no row for a duplicate.
		if n, _ := res.RowsAffected(); n > 0 {
			added++
		}
		var id int64
		if err := sel.QueryRowContext(ctx, userID, h.Time, h.Entity, h.Type).Scan(&id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	return ids, added, tx.Commit()
}

func (s *sqliteStore) Heartbeats(ctx context.Context, userID int64, from, to float64) ([]heartbeat.Heartbeat, error) {
	return s.HeartbeatsPage(ctx, userID, from, -1, to, math.MaxInt32)
}

func (s *sqliteStore) HeartbeatsPage(ctx context.Context, userID int64, from float64, afterID int64, to float64, limit int) ([]heartbeat.Heartbeat, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, time, entity, type, category, project, branch, language, dependencies,
		       lines, lineno, cursorpos, is_write, machine, user_agent, editor, os,
		       ai_line_changes, human_line_changes
		FROM heartbeats WHERE user_id = ? AND (time, id) > (?, ?) AND time < ? ORDER BY time, id LIMIT ?`,
		userID, from, afterID, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []heartbeat.Heartbeat
	names := s.box.opener()
	for rows.Next() {
		var h heartbeat.Heartbeat
		var deps string
		var lines, lineno, cursor, aiLines, humanLines sql.NullInt64
		if err := rows.Scan(&h.ID, &h.Time, &h.Entity, &h.Type, &h.Category, &h.Project, &h.Branch,
			&h.Language, &deps, &lines, &lineno, &cursor, &h.IsWrite, &h.Machine, &h.UserAgent,
			&h.Editor, &h.OS, &aiLines, &humanLines); err != nil {
			return nil, err
		}
		h.Dependencies = unpackDeps(deps)
		names.heartbeat(userID, &h)
		h.Lines, h.LineNo, h.CursorPos = intPtr(lines), intPtr(lineno), intPtr(cursor)
		h.AILineChange, h.HumanLineChg = intPtr(aiLines), intPtr(humanLines)
		out = append(out, h)
	}
	return out, errors.Join(rows.Err(), names.err)
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}
