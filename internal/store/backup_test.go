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
	st, err := OpenSQLite(src, KeySource{})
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
	cp, err := OpenSQLite(out, KeySource{File: src + ".key"})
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

func TestRestore(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	db, copied := filepath.Join(dir, "live.db"), filepath.Join(dir, "copy.db")
	st, err := OpenSQLite(db, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	st.CreateUser(ctx, "first")
	if err := Backup(ctx, db, copied); err != nil {
		t.Fatal(err)
	}
	st.CreateUser(ctx, "second")
	if _, err := Restore(ctx, copied, db); err == nil {
		t.Fatal("restored under a running server")
	}
	if n, err := st.UserCount(ctx); n != 2 || err != nil {
		t.Fatalf("a refused restore changed something: %d %v", n, err)
	}
	st.Close()
	junk := filepath.Join(dir, "junk")
	os.WriteFile(junk, []byte("not a database"), 0o600)
	if _, err := Restore(ctx, junk, db); err == nil {
		t.Fatal("restored a file that isn't a backup")
	}
	kept, err := Restore(ctx, copied, db)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{db: 1, kept: 2} {
		st, err := OpenSQLite(path, KeySource{File: db + ".key"})
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := st.UserCount(ctx); n != want {
			t.Errorf("%s has %d users, want %d", filepath.Base(path), n, want)
		}
		st.Close()
	}
}
