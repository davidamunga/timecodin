package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	checkSetting   = "encryption_check"   // a known value, to tell the right key from a wrong one
	cleanedSetting = "encryption_cleaned" // set once the readable leftovers are gone from the file
	checkValue     = "timecodin"

	// copySuffix names the copy made before a database is first encrypted.
	// Everything in it is readable, so it doesn't stay for long.
	copySuffix = ".before-encryption"
	copyKept   = 14 * 24 * time.Hour
)

// sealedCol is a column whose values are encrypted.
type sealedCol struct{ name, label string }

// sealedTables lists everything that is encrypted. owner is the column that
// says whose it is. A table with byID can be large and only grows, so later
// starts look only at rows added since; the others are gone through each time.
var sealedTables = []struct {
	name, owner string
	key         []string
	byID        bool
	cols        []sealedCol
}{
	{"heartbeats", "user_id", []string{"id"}, true, []sealedCol{{"entity", labelEntity}, {"project", labelProject}, {"branch", labelBranch}, {"machine", labelMachine}, {"dependencies", labelDeps}}},
	{"agent_events", "user_id", []string{"id"}, true, []sealedCol{{"project", labelProject}, {"branch", labelBranch}}},
	{"manual_entries", "user_id", []string{"id"}, false, []sealedCol{{"project", labelProject}, {"note", labelNote}}},
	{"project_rules", "user_id", []string{"id"}, false, []sealedCol{{"pattern", labelRule}, {"target", labelRule}}},
	{"project_goals", "user_id", []string{"user_id", "project"}, false, []sealedCol{{"project", labelProject}}},
	{"folder_projects", "org_id", []string{"org_id", "project"}, false, []sealedCol{{"project", labelProject}}},
	{"folders", "org_id", []string{"id"}, false, []sealedCol{{"name", labelFolder}}},
	{"computer_keys", "user_id", []string{"id"}, false, []sealedCol{{"name", labelComputer}}},
	{"two_factor", "user_id", []string{"user_id"}, false, []sealedCol{{"secret", labelTOTP}}},
	{"forwards", "user_id", []string{"user_id"}, false, []sealedCol{{"api_key", labelForward}}},
	{"user_prefs", "user_id", []string{"user_id"}, false, []sealedCol{{"digest_url", labelDigest}}},
	{"outbox", "0", []string{"id"}, false, []sealedCol{{"subject", labelMail}, {"body", labelMail}, {"html", labelMail}, {"unsub", labelMail}, {"data", labelMail}}},
}

func through(table string) string { return "encryption_through_" + table }

// startEncryption finds the key, makes one if this database has never had
// one, and encrypts what isn't yet. path is the SQLite file, or empty.
func (o *sqlOrgs) startEncryption(ctx context.Context, src KeySource, path string) error {
	check, encrypted, err := o.Setting(ctx, checkSetting)
	if err != nil {
		return err
	}
	key, err := findKey(src, path, encrypted)
	if err != nil {
		return err
	}
	if key == nil { // Postgres without a key
		return nil
	}
	if o.box, err = newBox(key); err != nil {
		return err
	}
	if encrypted {
		if !o.box.made(check) {
			return errOtherKey
		}
	} else if path != "" {
		if err := copyBefore(ctx, o.db, path); err != nil {
			return err
		}
	}
	if err := o.encryptAll(ctx, !encrypted); err != nil {
		return fmt.Errorf("encrypt the database (nothing was changed): %w", err)
	}
	if !encrypted {
		var used int
		if err := o.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM users LIMIT 1) AS u`).Scan(&used); err != nil || used == 0 {
			return err // a new database has nothing worth a line
		}
		return o.AddEvent(ctx, Event{Kind: EventServer, Action: "server.encrypt"})
	}
	return nil
}

var errOtherKey = errors.New("this database was encrypted with another key: give the server the key it had before (TIMECODIN_KEY_FILE or TIMECODIN_KEY)")

// made says whether a check value was written with this box's key.
func (b *box) made(check string) bool { return b.seal(labelCheck, 0, checkValue) == check }

func findKey(src KeySource, path string, encrypted bool) ([]byte, error) {
	if src.Value != "" {
		return parseKey(src.Value)
	}
	file := src.File
	if file == "" {
		switch {
		case path != "":
			file = path + ".key"
		case encrypted:
			return nil, errors.New("this database is encrypted: set TIMECODIN_KEY_FILE or TIMECODIN_KEY to its key")
		default:
			return nil, nil
		}
	}
	key, err := readKey(file)
	if !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	if encrypted {
		return nil, fmt.Errorf("this database is encrypted, and its key isn't at %s: put the key back there, or say where it is with TIMECODIN_KEY_FILE", file)
	}
	if path == "" {
		return nil, fmt.Errorf("there is no encryption key at %s; make one with: openssl rand -base64 32", file)
	}
	return makeKey(file)
}

// copyBefore keeps the database as it was, in case something goes wrong with
// the first encryption. A new database has nothing to keep.
func copyBefore(ctx context.Context, db *sql.DB, path string) error {
	var used int
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&used); err != nil || used == 0 {
		return err
	}
	out := path + copySuffix
	if _, err := os.Stat(out); err == nil {
		return nil // from a start that was cut short
	}
	tmp := out + ".part"
	os.Remove(tmp)
	if err := Backup(ctx, path, tmp); err != nil {
		return fmt.Errorf("copy the database before encrypting it: %w", err)
	}
	return os.Rename(tmp, out)
}

// encryptAll encrypts every value that isn't yet, in one transaction: either
// all of it happens or none does.
func (o *sqlOrgs) encryptAll(ctx context.Context, first bool) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	set := func(key, value string) error {
		_, err := tx.ExecContext(ctx, o.q(`INSERT INTO instance_settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`), key, value)
		return err
	}
	if o.pg { // servers starting together take turns
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7266022)`); err != nil {
			return err
		}
	}
	// Another server may have been first, and with a key of its own.
	var check string
	err = tx.QueryRowContext(ctx, o.q(`SELECT value FROM instance_settings WHERE key = ?`), checkSetting).Scan(&check)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && !o.box.made(check) {
		return errOtherKey
	}
	for _, t := range sealedTables {
		names := make([]string, len(t.cols))
		labels := make([]string, len(t.cols))
		for i, c := range t.cols {
			names[i], labels[i] = c.name, c.label
		}
		tc := tableConversion{o: o, tx: tx, table: t.name, owner: t.owner, key: t.key, cols: names, labels: labels, first: first}
		if !t.byID {
			if _, err := tc.run(ctx, ``, ` ORDER BY `+strings.Join(t.key, ", ")); err != nil {
				return fmt.Errorf("%s: %w", t.name, err)
			}
			continue
		}
		var last int64
		var at string
		err := tx.QueryRowContext(ctx, o.q(`SELECT value FROM instance_settings WHERE key = ?`), through(t.name)).Scan(&at)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		last, _ = strconv.ParseInt(at, 10, 64)
		for {
			next, err := tc.run(ctx, ` WHERE id > ?`, ` ORDER BY id LIMIT 5000`, last)
			if err != nil {
				return fmt.Errorf("%s: %w", t.name, err)
			}
			if next == 0 {
				break
			}
			last = next
		}
		if err := set(through(t.name), strconv.FormatInt(last, 10)); err != nil {
			return err
		}
	}
	if err := set(checkSetting, o.box.seal(labelCheck, 0, checkValue)); err != nil {
		return err
	}
	return tx.Commit()
}

type tableConversion struct {
	o            *sqlOrgs
	tx           *sql.Tx
	table, owner string
	key          []string
	cols, labels []string
	first        bool
}

// run encrypts the rows a query finds, and returns the last one's first key
// value, or 0 when there were none.
func (c *tableConversion) run(ctx context.Context, where, order string, args ...any) (int64, error) {
	o := c.o
	sel := make([]string, len(c.cols))
	for i, col := range c.cols {
		sel[i] = col
		if o.pg && col == "dependencies" { // a list there, and JSON in SQLite
			sel[i] = "array_to_json(dependencies)::text"
		}
	}
	rows, err := c.tx.QueryContext(ctx, o.q(`SELECT `+c.key[0]+`, `+c.owner+`, `+strings.Join(sel, ", ")+` FROM `+c.table+where+order), args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type row struct {
		id, owner int64
		old, new  []string
	}
	var todo []row
	var last int64
	seen := map[[2]string]string{} // sealing a name again for every row would be slow
	for rows.Next() {
		r := row{old: make([]string, len(c.cols)), new: make([]string, len(c.cols))}
		dest := []any{&r.id, &r.owner}
		for i := range r.old {
			dest = append(dest, &r.old[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return 0, err
		}
		last = r.id
		changed := false
		for i, v := range r.old {
			k := [2]string{c.labels[i] + strconv.FormatInt(r.owner, 10), v}
			sealed, ok := seen[k]
			if !ok {
				sealed = c.convert(c.labels[i], r.owner, v)
				seen[k] = sealed
			}
			r.new[i] = sealed
			changed = changed || sealed != v
		}
		if changed {
			todo = append(todo, r)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	if len(todo) == 0 {
		return last, nil
	}

	set := make([]string, len(c.cols))
	for i, col := range c.cols {
		set[i] = col + " = ?"
		if o.pg && col == "dependencies" {
			set[i] = "dependencies = ARRAY(SELECT json_array_elements_text(CAST(CAST(? AS TEXT) AS json)))"
		}
	}
	match := c.key[0] + " = ?"
	if len(c.key) > 1 { // the project is part of the key
		match += " AND " + c.key[1] + " = ?"
	}
	upd, err := c.tx.PrepareContext(ctx, o.q(`UPDATE `+c.table+` SET `+strings.Join(set, ", ")+` WHERE `+match))
	if err != nil {
		return 0, err
	}
	defer upd.Close()
	for _, r := range todo {
		by := []any{r.id}
		if len(c.key) > 1 {
			by = append(by, r.old[0])
		}
		if !c.first {
			if dup, err := c.dropRepeat(ctx, r.id, r.old[0], r.new[0]); err != nil {
				return 0, err
			} else if dup {
				continue
			}
		}
		var vals []any
		for _, v := range r.new {
			vals = append(vals, v)
		}
		if _, err := upd.ExecContext(ctx, append(vals, by...)...); err != nil {
			return 0, err
		}
	}
	return last, nil
}

// convert seals a value unless it is already.
func (c *tableConversion) convert(label string, owner int64, v string) string {
	if label == labelDeps {
		list := unpackDeps(v)
		if len(list) == 0 || len(list) == 1 && c.o.box.sealed(label, owner, list[0]) {
			return v
		}
		return packDeps(c.o.box.sealDeps(owner, list))
	}
	if c.o.box.sealed(label, owner, v) {
		return v
	}
	return c.o.box.seal(label, owner, v)
}

// dropRepeat handles a server that went back to an older version for a while.
// That version couldn't see that an encrypted row was already there, so it
// may have stored the same thing again. The readable one goes.
func (c *tableConversion) dropRepeat(ctx context.Context, id int64, old, sealed string) (bool, error) {
	var q string
	var args []any
	switch c.table {
	case "heartbeats":
		q = `DELETE FROM heartbeats WHERE id = ? AND EXISTS (SELECT 1 FROM heartbeats h
			WHERE h.user_id = heartbeats.user_id AND h.time = heartbeats.time AND h.type = heartbeats.type AND h.entity = ? AND h.id <> heartbeats.id)`
		args = []any{id, sealed}
	case "project_goals", "folder_projects":
		if old == sealed {
			return false, nil
		}
		owner := c.key[0]
		// The one set last is what its owner wants now.
		q = `DELETE FROM ` + c.table + ` WHERE ` + owner + ` = ? AND project = ?`
		_, err := c.tx.ExecContext(ctx, c.o.q(q), id, sealed)
		return false, err
	default:
		return false, nil
	}
	res, err := c.tx.ExecContext(ctx, c.o.q(q), args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CleanUp finishes a first encryption while the server runs. SQLite leaves
// old values in the unused parts of its file until it is written anew. It
// also removes the readable copy from before, once it is two weeks old.
func (s *sqliteStore) CleanUp(ctx context.Context) error {
	if s.path == "" {
		return nil
	}
	if info, err := os.Stat(s.path + copySuffix); err == nil && time.Since(info.ModTime()) > copyKept {
		if err := os.Remove(s.path + copySuffix); err != nil {
			return err
		}
	}
	if _, done, err := s.Setting(ctx, cleanedSetting); err != nil || done {
		return err
	}
	for _, q := range []string{`VACUUM`, `PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("clean up after encrypting: %w", err)
		}
	}
	return s.SetSetting(ctx, cleanedSetting, "1")
}

// CleanUp has nothing to do on Postgres, which reuses the space by itself.
func (s *pgStore) CleanUp(context.Context) error { return nil }
