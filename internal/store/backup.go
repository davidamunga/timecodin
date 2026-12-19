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
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s already exists; choose a new file name", out)
	}
	db, err := sql.Open("sqlite", "file:"+dsn+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	// VACUUM INTO reads one snapshot, so writes during the copy don't tear it.
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, out); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}
