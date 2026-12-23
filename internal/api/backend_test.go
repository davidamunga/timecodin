package api

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/davidamunga/timecodin/internal/store"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var pgSchemas atomic.Int64

// openTestStore returns an in-memory SQLite store, or, when
// TIMECODIN_TEST_PG_DSN points at a throwaway Postgres database, a freshly reset
// Postgres store, so the whole API suite can run against either backend.
func openTestStore(t *testing.T) store.Store {
	t.Helper()
	if dsn := os.Getenv("TIMECODIN_TEST_PG_DSN"); dsn != "" {
		// Each store gets its own schema, so a test can run two servers (say,
		// a local install forwarding to a hosted one) without one wiping the other.
		schema := fmt.Sprintf("t%d", pgSchemas.Add(1))
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE; CREATE SCHEMA ` + schema); err != nil {
			t.Fatal(err)
		}
		db.Close()
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		st, err := store.OpenPostgres(context.Background(), dsn+sep+"search_path="+schema, store.KeySource{Value: "dGVzdHMgb25seSwgbmV2ZXIgYSByZWFsIHNlcnZlciE="})
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st, err := store.OpenSQLite(":memory:", store.KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	return st
}
