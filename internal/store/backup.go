package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Backup writes a consistent copy of a SQLite database to out while the
// server may still be running. Postgres has pg_dump for this, so it is refused
// with a pointer to that instead.
func Backup(ctx context.Context, dsn, out string) error {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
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
