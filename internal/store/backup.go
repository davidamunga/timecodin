package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// IsPostgres says whether a database address is a Postgres one, and not the
// path of a SQLite file.
func IsPostgres(dsn string) bool {
	return strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

// Backup writes a consistent copy of a SQLite database to out while the
// server may still be running. Postgres has pg_dump for this, so it is refused
// with a pointer to that instead.
func Backup(ctx context.Context, dsn, out string) error {
	if IsPostgres(dsn) {
		return errors.New("for Postgres, use pg_dump: pg_dump --format=custom --file=timecodin.dump \"$TIMECODIN_DB\"")
	}
	if _, err := os.Stat(dsn); err != nil {
		return fmt.Errorf("database %s: %w", dsn, err)
	}
	db, err := sql.Open("sqlite", "file:"+dsn+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	// The copy holds everything the database does, so only its owner may read it.
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists; choose a new file name", out)
	}
	if err != nil {
		return err
	}
	f.Close()
	// VACUUM INTO reads one snapshot, so writes during the copy don't tear it.
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, out); err != nil {
		os.Remove(out) // only a part of a copy
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// Restore puts the backup at from in the place of the SQLite database at dsn,
// and returns where it kept what was there. The server must be stopped.
func Restore(ctx context.Context, from, dsn string) (kept string, err error) {
	if IsPostgres(dsn) {
		return "", errors.New("for Postgres, use pg_restore")
	}
	db, err := sql.Open("sqlite", "file:"+from+"?mode=ro")
	if err != nil {
		return "", err
	}
	defer db.Close()
	var users int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		return "", fmt.Errorf("%s isn't a TimeCodin backup: %w", from, err)
	}
	next := dsn + ".restoring"
	os.Remove(next) // from a restore that was cut short
	if err := Backup(ctx, from, next); err != nil {
		return "", err
	}
	defer os.Remove(next)
	if _, err := os.Stat(dsn); err == nil {
		// A server that is running holds the database open; taking it whole
		// for a moment fails then, or moves its last writes into the file.
		if err := settle(ctx, dsn); err != nil {
			return "", fmt.Errorf("stop the server first: %w", err)
		}
		kept = dsn + ".before-restore-" + time.Now().Format("2006-01-02-150405")
		if err := os.Rename(dsn, kept); err != nil {
			return "", err
		}
	}
	return kept, os.Rename(next, dsn)
}

// settle moves everything into the database file itself and leaves no files
// beside it, which only works when nothing else has it open.
func settle(ctx context.Context, dsn string) error {
	db, err := sql.Open("sqlite", "file:"+dsn+"?_pragma=busy_timeout(1000)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode=DELETE`).Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return errors.New("the database is in use")
	}
	return nil
}
