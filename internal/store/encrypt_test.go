package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

const testKey = "dGVzdHMgb25seSwgbmV2ZXIgYSByZWFsIHNlcnZlciE="

// secretWord is in every value that must not be readable in the database.
const secretWord = "acme-merger"

func TestSeal(t *testing.T) {
	b, _ := newBox(randomKey())
	one := b.seal(labelProject, 1, "atlas")
	if one != b.seal(labelProject, 1, "atlas") {
		t.Error("the same name of the same person should give the same result")
	}
	for name, other := range map[string]string{
		"another person": b.seal(labelProject, 2, "atlas"), "another column": b.seal(labelBranch, 1, "atlas"), "another name": b.seal(labelProject, 1, "atlat"),
	} {
		if one == other {
			t.Errorf("%s gives the same result", name)
		}
	}
	if s, err := b.unseal(labelProject, 1, one); err != nil || s != "atlas" {
		t.Errorf("got %q %v", s, err)
	}
	other, _ := newBox(randomKey())
	flipped := one[:len(one)-3] + "AAA"
	for name, try := range map[string]func() (string, error){
		"another key":    func() (string, error) { return other.unseal(labelProject, 1, one) },
		"another person": func() (string, error) { return b.unseal(labelProject, 2, one) },
		"another column": func() (string, error) { return b.unseal(labelBranch, 1, one) },
		"changed":        func() (string, error) { return b.unseal(labelProject, 1, flipped) },
		"cut short":      func() (string, error) { return b.unseal(labelProject, 1, sealPrefix+"AAAA") },
	} {
		if s, err := try(); err == nil {
			t.Errorf("%s: opened as %q", name, s)
		}
	}
	// Someone may name a project like an encrypted value.
	odd := sealPrefix + "hello"
	if s, err := b.unseal(labelProject, 1, b.seal(labelProject, 1, odd)); err != nil || s != odd {
		t.Errorf("odd name: %q %v", s, err)
	}
	if b.seal(labelProject, 1, "") != "" {
		t.Error("an empty value should stay empty")
	}
}

// fill stores something in every place that is encrypted.
func fill(t *testing.T, st Store) User {
	t.Helper()
	ctx := context.Background()
	u, _, err := st.CreateUser(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	orgs, err := st.OrgsForUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := st.CreateFolder(ctx, orgs[0].ID, nil, "old", "slate")
	if err != nil {
		t.Fatal(err)
	}
	name := secretWord + " folder"
	must := func(errs ...error) {
		t.Helper()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	_, _, err = st.InsertHeartbeats(ctx, u.ID, someHeartbeats())
	must(err)
	_, err = st.InsertAgentEvent(ctx, u.ID, AgentEvent{Agent: "claude", Session: "s", Kind: "prompt", Time: 100, Project: secretWord, Branch: secretWord})
	must(err)
	_, err = st.AddManualEntry(ctx, u.ID, ManualEntry{Start: 100, Duration: 60, Project: secretWord, Note: "call about " + secretWord})
	must(err)
	_, err = st.AddRule(ctx, u.ID, heartbeat.Rule{Kind: "folder", Match: "/work/" + secretWord, Target: secretWord})
	must(err)
	_, _, err = st.AddComputer(ctx, u.ID, secretWord+"-laptop")
	must(err)
	_, err = st.SetForward(ctx, u.ID, "https://example.com", secretWord+"-key", true)
	must(err,
		st.SetProjectGoal(ctx, u.ID, secretWord, 60),
		st.UpdateFolder(ctx, folder.ID, &name, nil),
		st.SetFolderProjects(ctx, orgs[0].ID, folder.ID, []string{secretWord}),
		st.SetTwoFactor(ctx, u.ID, TwoFactor{Secret: secretWord, Enabled: true}),
		st.SetPrefs(ctx, u.ID, Prefs{DigestURL: "https://hooks.example.com/" + secretWord, DigestEnabled: true}),
		st.QueueMail(ctx, Mail{To: "a@example.com", Subject: secretWord, Body: secretWord, HTML: secretWord, Unsub: secretWord, Data: secretWord}))
	return u
}

func someHeartbeats() []heartbeat.Heartbeat {
	return []heartbeat.Heartbeat{
		{Time: 100, Entity: "/work/" + secretWord + "/a.go", Type: "file", Category: "coding", Project: secretWord, Branch: secretWord + "-branch",
			Machine: secretWord + "-laptop", Language: "Go", Dependencies: heartbeat.Deps{secretWord + "/lib", "os"}},
		{Time: 200, Entity: "/b.go", Type: "file", Category: "coding", Project: "beta"},
	}
}

// check reads everything fill stored back.
func check(t *testing.T, st Store, u User) {
	t.Helper()
	ctx := context.Background()
	want := someHeartbeats()
	for name, read := range map[string]func() ([]heartbeat.Heartbeat, error){
		"heartbeats": func() ([]heartbeat.Heartbeat, error) { return st.Heartbeats(ctx, u.ID, 0, 1000) },
		"to forward": func() ([]heartbeat.Heartbeat, error) { return st.HeartbeatsAfterID(ctx, u.ID, 0, 10) },
	} {
		got, err := read()
		if err != nil || len(got) != len(want) {
			t.Fatalf("%s: %d rows, %v", name, len(got), err)
		}
		for i := range got {
			got[i].ID = 0
			if len(got[i].Dependencies) == 0 {
				got[i].Dependencies = nil
			}
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("%s: got %+v, want %+v", name, got[i], want[i])
			}
		}
	}
	eq := func(what string, err error, got, want any) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v (%v), want %v", what, got, err, want)
		}
	}
	projects, err := st.UserProjects(ctx, u.ID)
	eq("projects", err, projects, []string{secretWord, "beta"})
	spans, err := st.ProjectSpans(ctx, u.ID)
	eq("spans", err, spans, []ProjectSpan{{secretWord, 100, 100}, {"beta", 200, 200}})
	events, err := st.AgentEvents(ctx, u.ID, 0, 1000)
	eq("agent event", err, []string{events[0].Project, events[0].Branch}, []string{secretWord, secretWord})
	manual, err := st.ManualEntries(ctx, u.ID, 0, 1000)
	eq("manual", err, []string{manual[0].Project, manual[0].Note}, []string{secretWord, "call about " + secretWord})
	rules, err := st.Rules(ctx, u.ID)
	eq("rules", err, []string{rules[0].Match, rules[0].Target}, []string{"/work/" + secretWord, secretWord})
	goals, err := st.ProjectGoals(ctx, u.ID)
	eq("goals", err, goals, map[string]int{secretWord: 60})
	orgs, _ := st.OrgsForUser(ctx, u.ID)
	folders, err := st.Folders(ctx, orgs[0].ID)
	eq("folder", err, []any{folders[0].Name, folders[0].Projects}, []any{secretWord + " folder", []string{secretWord}})
	computers, err := st.Computers(ctx, u.ID)
	eq("computer", err, computers[0].Name, secretWord+"-laptop")
	two, err := st.TwoFactor(ctx, u.ID)
	eq("two factor", err, two.Secret, secretWord)
	fwd, err := st.Forward(ctx, u.ID)
	eq("forward", err, fwd.APIKey, secretWord+"-key")
	prefs, err := st.Prefs(ctx, u.ID)
	eq("digest", err, prefs.DigestURL, "https://hooks.example.com/"+secretWord)
	due, err := st.DigestDue(ctx)
	eq("digest due", err, due[0].Prefs.DigestURL, "https://hooks.example.com/"+secretWord)
	mail, err := st.DueMail(ctx, time.Now(), 10)
	eq("mail", err, []string{mail[0].Subject, mail[0].Body, mail[0].HTML, mail[0].Unsub, mail[0].Data}, []string{secretWord, secretWord, secretWord, secretWord, secretWord})
}

// readable makes the database what a version before encryption left behind.
func readable(t *testing.T, st Store) {
	t.Helper()
	ctx := context.Background()
	var o *sqlOrgs
	switch s := st.(type) {
	case *sqliteStore:
		o = s.sqlOrgs
	case *pgStore:
		o = s.sqlOrgs
	}
	if _, err := o.db.ExecContext(ctx, `DELETE FROM instance_settings`); err != nil {
		t.Fatal(err)
	}
	o.box = nil
}

func holds(t *testing.T, path, word string) bool {
	t.Helper()
	for _, p := range []string{path, path + "-wal"} {
		b, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if strings.Contains(string(b), word) {
			return true
		}
	}
	return false
}

func TestNothingSecretIsReadableInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.db")
	st, err := OpenSQLite(path, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	u := fill(t, st)
	check(t, st, u)
	st.Close()
	if holds(t, path, secretWord) {
		t.Error("a name or secret is readable in the database file")
	}
	if info, err := os.Stat(path + ".key"); err != nil || info.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("the key file: %v %v", info, err)
	}
	if _, err := os.Stat(path + copySuffix); err == nil {
		t.Error("a new database needs no copy")
	}
}

func TestAnOldDatabaseIsEncrypted(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	st, err := OpenSQLite(path, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	readable(t, st)
	u := fill(t, st)
	st.Close()
	os.Remove(path + ".key")
	if !holds(t, path, secretWord) {
		t.Fatal("this test needs a readable database to start from")
	}

	for range 2 { // the second start changes nothing
		if st, err = OpenSQLite(path, KeySource{}); err != nil {
			t.Fatal(err)
		}
		check(t, st, u)
		st.Close()
	}
	if !holds(t, path+copySuffix, secretWord) {
		t.Error("the copy from before should hold what was there")
	}

	if st, err = OpenSQLite(path, KeySource{}); err != nil {
		t.Fatal(err)
	}
	if err := st.CleanUp(ctx); err != nil {
		t.Fatal(err)
	}
	if holds(t, path, secretWord) {
		t.Error("the file still holds readable leftovers after the clean-up")
	}
	check(t, st, u)
	long := time.Now().Add(-copyKept - time.Hour)
	if err := os.Chtimes(path+copySuffix, long, long); err != nil {
		t.Fatal(err)
	}
	if err := st.CleanUp(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + copySuffix); !os.IsNotExist(err) {
		t.Error("the readable copy should go after two weeks")
	}
	st.Close()
}

func TestTheRightKeyIsNeeded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.db")
	st, err := OpenSQLite(path, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	u := fill(t, st)
	st.Close()

	kept := filepath.Join(dir, "elsewhere")
	if err := os.Rename(path+".key", kept); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSQLite(path, KeySource{}); err == nil || !strings.Contains(err.Error(), "TIMECODIN_KEY_FILE") {
		t.Errorf("without its key: %v", err)
	}
	if _, err := os.Stat(path + ".key"); err == nil {
		t.Error("a missing key must not be replaced by a new one")
	}
	if _, err := OpenSQLite(path, KeySource{Value: testKey}); err == nil || !strings.Contains(err.Error(), "another key") {
		t.Errorf("with another key: %v", err)
	}
	if _, err := OpenSQLite(path, KeySource{Value: "short"}); err == nil {
		t.Error("a malformed key was accepted")
	}
	key, _ := os.ReadFile(kept)
	for _, src := range []KeySource{{File: kept}, {Value: string(key)}} {
		st, err := OpenSQLite(path, src)
		if err != nil {
			t.Fatal(err)
		}
		check(t, st, u)
		st.Close()
	}
}

// An encryption that can't finish leaves everything as it was.
func TestAFailedEncryptionChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	st, err := OpenSQLite(path, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	readable(t, st)
	fill(t, st)
	if _, err := st.(*sqliteStore).db.Exec(`CREATE TRIGGER stop BEFORE UPDATE ON outbox BEGIN SELECT RAISE(ABORT, 'full'); END`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := OpenSQLite(path, KeySource{}); err == nil {
		t.Fatal("it should have failed")
	}
	db, _ := sql.Open("sqlite", path)
	defer db.Close()
	var project string
	if err := db.QueryRow(`SELECT project FROM heartbeats ORDER BY id`).Scan(&project); err != nil || project != secretWord {
		t.Errorf("heartbeat's project is %q, %v", project, err)
	}
}

// Two servers that start together with different keys: the second one must
// not encrypt what the first one already did.
func TestOnlyOneKeyWins(t *testing.T) {
	st, err := OpenSQLite(":memory:", KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u := fill(t, st)
	o := st.(*sqliteStore).sqlOrgs
	first := o.box
	o.box, _ = newBox(randomKey())
	if err := o.encryptAll(context.Background(), true); err != errOtherKey {
		t.Errorf("got %v", err)
	}
	o.box = first
	check(t, st, u)
}

// A server that goes back to an older version for a while writes readable
// rows, some of them again. The next start sorts that out.
func TestAfterGoingBackToAnOlderVersion(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "a.db")
	st, err := OpenSQLite(path, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	u := fill(t, st)
	st.(*sqliteStore).box = nil // what the older version does
	if _, added, err := st.InsertHeartbeats(ctx, u.ID, someHeartbeats()[:1]); err != nil || added != 1 {
		t.Fatalf("added %d, %v", added, err)
	}
	if err := st.SetProjectGoal(ctx, u.ID, secretWord, 90); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = OpenSQLite(path, KeySource{}); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if g, err := st.ProjectGoals(ctx, u.ID); err != nil || g[secretWord] != 90 {
		t.Errorf("goals: %v %v", g, err)
	}
	if err := st.SetProjectGoal(ctx, u.ID, secretWord, 60); err != nil {
		t.Fatal(err)
	}
	check(t, st, u)
}

func TestPostgresIsEncryptedOnceItHasAKey(t *testing.T) {
	dsn := os.Getenv("TIMECODIN_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("needs TIMECODIN_TEST_PG_DSN")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(`DROP SCHEMA IF EXISTS enc CASCADE; CREATE SCHEMA enc`); err != nil {
		t.Fatal(err)
	}
	dsn += "&search_path=enc"
	st, err := OpenPostgres(ctx, dsn, KeySource{})
	if err != nil {
		t.Fatal(err)
	}
	u := fill(t, st)
	check(t, st, u)
	st.Close()
	for range 2 {
		if st, err = OpenPostgres(ctx, dsn, KeySource{Value: testKey}); err != nil {
			t.Fatal(err)
		}
		check(t, st, u)
		db := st.(*pgStore).sqlOrgs.db
		for _, table := range sealedTables {
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM `+table.name+` x WHERE x::text LIKE $1`, "%"+secretWord+"%").Scan(&n); err != nil || n != 0 {
				t.Errorf("%s: %d readable rows, %v", table.name, n, err)
			}
		}
		st.Close()
	}
	if _, err := OpenPostgres(ctx, dsn, KeySource{}); err == nil {
		t.Error("an encrypted database opened without its key")
	}
	other := base64.StdEncoding.EncodeToString(randomKey())
	if _, err := OpenPostgres(ctx, dsn, KeySource{Value: other}); err == nil {
		t.Error("an encrypted database opened with another key")
	}
}
