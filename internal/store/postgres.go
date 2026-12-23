package store

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

const postgresSchema = `
CREATE TABLE IF NOT EXISTS users (
	id           BIGSERIAL PRIMARY KEY,
	username     TEXT NOT NULL UNIQUE,
	api_key_hash TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL DEFAULT '',
	created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS session_confirms (
	token_hash   TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
	confirmed_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS heartbeats (
	id           BIGSERIAL PRIMARY KEY,
	user_id      BIGINT NOT NULL REFERENCES users(id),
	time         DOUBLE PRECISION NOT NULL,
	entity       TEXT NOT NULL,
	type         TEXT NOT NULL,
	category     TEXT NOT NULL DEFAULT 'coding',
	project      TEXT NOT NULL DEFAULT '',
	branch       TEXT NOT NULL DEFAULT '',
	language     TEXT NOT NULL DEFAULT '',
	dependencies TEXT[] NOT NULL DEFAULT '{}',
	lines        INTEGER,
	lineno       INTEGER,
	cursorpos    INTEGER,
	is_write     BOOLEAN NOT NULL DEFAULT false,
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

type pgStore struct {
	pool *pgxpool.Pool
	*sqlOrgs
}

// OpenPostgres connects to Postgres using a connection URL such as
// postgres://user:pass@host:5432/TimeCodin and applies the schema.
func OpenPostgres(ctx context.Context, dsn string, key KeySource) (Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	// Serialise concurrent migrations (several instances starting together).
	if err := withAdvisoryLock(ctx, pool, func(c *pgxpool.Conn) error {
		_, err := c.Exec(ctx, postgresSchema+orgDDL(true))
		return err
	}); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	st := &pgStore{pool: pool, sqlOrgs: &sqlOrgs{db: stdlib.OpenDBFromPool(pool), pg: true}}
	if err := st.startEncryption(ctx, key, ""); err != nil {
		pool.Close()
		return nil, err
	}
	if err := st.backfillPersonalOrgs(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return st, nil
}

func withAdvisoryLock(ctx context.Context, pool *pgxpool.Pool, fn func(*pgxpool.Conn) error) error {
	c, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer c.Release()
	const lockID = 7266021 // arbitrary, stable per application
	if _, err := c.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return err
	}
	defer c.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID)
	return fn(c)
}

// Open picks the backend from the DSN: postgres:// or postgresql:// URLs use
// Postgres, anything else is a SQLite file path.
func Open(ctx context.Context, dsn string, key KeySource) (Store, error) {
	if IsPostgres(dsn) {
		return OpenPostgres(ctx, dsn, key)
	}
	return OpenSQLite(dsn, key)
}

func (s *pgStore) Close() error { s.sqlOrgs.db.Close(); s.pool.Close(); return nil }

func (s *pgStore) CreateUser(ctx context.Context, username string) (User, string, error) {
	key, err := newAPIKey()
	if err != nil {
		return User{}, "", err
	}
	var id int64
	err = s.pool.QueryRow(ctx,
		`INSERT INTO users (username, api_key_hash) VALUES ($1, $2) RETURNING id`,
		username, hashKey(key)).Scan(&id)
	if err != nil {
		if isUnique(err) {
			return User{}, "", ErrConflict
		}
		return User{}, "", err
	}
	u := User{ID: id, Username: username}
	if err := finishUser(ctx, s.sqlOrgs, u, s.DeleteUser); err != nil {
		return User{}, "", err
	}
	return u, key, nil
}

func (s *pgStore) UserByAPIKey(ctx context.Context, key string) (User, error) {
	var u User
	var off bool
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, `+suspendedCol+` FROM users u WHERE u.api_key_hash = $1`, hashKey(key)).Scan(&u.ID, &u.Username, &off)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.userByComputerKey(ctx, key)
	}
	if err != nil {
		return User{}, err
	}
	return letIn(u, off)
}

func (s *pgStore) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *pgStore) InsertHeartbeats(ctx context.Context, userID int64, hbs []heartbeat.Heartbeat) ([]int64, int, error) {
	// One round trip for the whole batch. The no-op DO UPDATE lets RETURNING
	// yield the existing row's id for duplicates, so ids line up with the input.
	// xmax is 0 only on a row this statement inserted, which tells new from duplicate.
	const q = `
		INSERT INTO heartbeats (user_id, time, entity, type, category, project, branch, language,
			dependencies, lines, lineno, cursorpos, is_write, machine, user_agent, editor, os,
			ai_line_changes, human_line_changes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (user_id, time, entity, type) DO UPDATE SET time = EXCLUDED.time
		RETURNING id, (xmax = 0)`
	batch := &pgx.Batch{}
	for _, h := range hbs {
		h, deps := s.box.heartbeat(userID, h)
		batch.Queue(q, userID, h.Time, h.Entity, h.Type, h.Category, h.Project, h.Branch, h.Language,
			deps, h.Lines, h.LineNo, h.CursorPos, h.IsWrite, h.Machine, h.UserAgent, h.Editor, h.OS,
			h.AILineChange, h.HumanLineChg)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	br := tx.SendBatch(ctx, batch)
	ids := make([]int64, 0, len(hbs))
	added := 0
	for range hbs {
		var id int64
		var inserted bool
		if err := br.QueryRow().Scan(&id, &inserted); err != nil {
			br.Close()
			return nil, 0, err
		}
		if inserted {
			added++
		}
		ids = append(ids, id)
	}
	if err := br.Close(); err != nil {
		return nil, 0, err
	}
	return ids, added, tx.Commit(ctx)
}

func (s *pgStore) Heartbeats(ctx context.Context, userID int64, from, to float64) ([]heartbeat.Heartbeat, error) {
	return s.HeartbeatsPage(ctx, userID, from, -1, to, math.MaxInt32)
}

func (s *pgStore) HeartbeatsPage(ctx context.Context, userID int64, from float64, afterID int64, to float64, limit int) ([]heartbeat.Heartbeat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, time, entity, type, category, project, branch, language, dependencies,
		       lines, lineno, cursorpos, is_write, machine, user_agent, editor, os,
		       ai_line_changes, human_line_changes
		FROM heartbeats WHERE user_id = $1 AND (time, id) > ($2, $3) AND time < $4 ORDER BY time, id LIMIT $5`,
		userID, from, afterID, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []heartbeat.Heartbeat
	names := s.box.opener()
	for rows.Next() {
		var h heartbeat.Heartbeat
		var deps []string
		if err := rows.Scan(&h.ID, &h.Time, &h.Entity, &h.Type, &h.Category, &h.Project, &h.Branch,
			&h.Language, &deps, &h.Lines, &h.LineNo, &h.CursorPos, &h.IsWrite, &h.Machine, &h.UserAgent,
			&h.Editor, &h.OS, &h.AILineChange, &h.HumanLineChg); err != nil {
			return nil, err
		}
		h.Dependencies = deps
		names.heartbeat(userID, &h)
		out = append(out, h)
	}
	return out, errors.Join(rows.Err(), names.err)
}
