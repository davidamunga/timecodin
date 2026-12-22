package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "timecodin.db")
	st, err := OpenSQLite(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateUser(ctx, "backup-user"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "copy.db")
	if err := Backup(ctx, src, out); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("others could read the copy: %v %v", info.Mode(), err)
	}
	if err := Backup(ctx, src, out); err == nil {
		t.Fatal("must refuse to overwrite an existing file")
	}
	cp, err := OpenSQLite(out)
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	if n, err := cp.UserCount(ctx); err != nil || n != 1 {
		t.Fatalf("copy has %d users (%v), want 1", n, err)
	}
	if err := Backup(ctx, "postgres://x", out); err == nil {
		t.Fatal("postgres must point at pg_dump")
	}
}
