package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Organizations are the top-level container. Every user gets a personal
// organization on signup; shared organizations have members with roles, teams,
// and folders that group projects. All of it lives here, written once over
// database/sql so SQLite and Postgres share the implementation.

var (
	ErrConflict  = errors.New("already exists")
	ErrForbidden = errors.New("not allowed")
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

func (r Role) Valid() bool { return r == RoleOwner || r == RoleAdmin || r == RoleMember }

// Rank orders roles so permission checks are a comparison.
func (r Role) Rank() int {
	switch r {
	case RoleOwner:
		return 3
	case RoleAdmin:
		return 2
	case RoleMember:
		return 1
	}
	return 0
}

type OrgSettings struct {
	// TimeoutMinutes is how long a gap between heartbeats still counts as work.
	TimeoutMinutes int `json:"timeout_minutes"`
	// HideFileNames hides file paths from other members.
	HideFileNames bool `json:"hide_file_names"`
	// MemberStats says who may see other members' time: "everyone" or "admins".
	MemberStats string `json:"member_stats"`
	// AdminsNeed2FA keeps admins and owners out of the admin pages until
	// they use two-step sign-in or a passkey.
	AdminsNeed2FA bool `json:"admins_need_2fa"`
}

func DefaultOrgSettings() OrgSettings {
	return OrgSettings{TimeoutMinutes: 15, MemberStats: "everyone"}
}

func (s OrgSettings) Validate() error {
	if s.TimeoutMinutes < 1 || s.TimeoutMinutes > 120 {
		return errors.New("timeout_minutes must be between 1 and 120")
	}
	if s.MemberStats != "everyone" && s.MemberStats != "admins" {
		return errors.New(`member_stats must be "everyone" or "admins"`)
	}
	return nil
}

type Org struct {
	ID        int64       `json:"id"`
	Slug      string      `json:"slug"`
	Name      string      `json:"name"`
	Personal  bool        `json:"personal"`
	Settings  OrgSettings `json:"settings"`
	CreatedAt int64       `json:"created_at"`
}

type OrgWithRole struct {
	Org
	Role        Role `json:"role"`
	MemberCount int  `json:"member_count"`
}

type Member struct {
	UserID   int64  `json:"-"`
	Username string `json:"username"`
	Role     Role   `json:"role"`
	Joined   int64  `json:"joined_at"`
	Avatar   int64  `json:"avatar,omitempty"` // version of their picture, 0 without one
}

type Team struct {
	ID          int64  `json:"id"`
	OrgID       int64  `json:"-"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Visibility is "org" (everyone in the org sees it) or "private" (only
	// team members and org admins).
	Visibility  string `json:"visibility"`
	MemberCount int    `json:"member_count"`
	CreatedAt   int64  `json:"created_at"`
}

type TeamMember struct {
	UserID   int64  `json:"-"`
	Username string `json:"username"`
	Role     string `json:"role"` // "lead" or "member"
	Avatar   int64  `json:"avatar,omitempty"`
}

type Folder struct {
	ID       int64    `json:"id"`
	OrgID    int64    `json:"-"`
	ParentID *int64   `json:"parent_id"`
	Name     string   `json:"name"`
	Color    string   `json:"color"`
	Projects []string `json:"projects"`
}

// FolderColors are the palette keys the UI maps to theme-aware colors.
var FolderColors = map[string]bool{"vermilion": true, "ink": true, "ochre": true, "moss": true, "plum": true, "slate": true}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,31}$`)
var reservedSlugs = map[string]bool{"current": true, "me": true, "api": true, "new": true, "admin": true, "settings": true, "login": true}

// ValidSlug reports whether s may be used as a user or organization slug.
func ValidSlug(s string) bool { return slugRE.MatchString(s) && !reservedSlugs[s] }

// sqlOrgs implements the organization queries for any database/sql backend.
type sqlOrgs struct {
	db *sql.DB
	pg bool
	// box encrypts names and secrets; nil on a Postgres server without a key.
	box *box
}

// q rewrites ? placeholders to $1, $2 ... for Postgres.
func (o *sqlOrgs) q(query string) string {
	if !o.pg {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code == "23505"
	}
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// orgSchema uses {{ID}} for the auto-increment primary key syntax.
const orgSchema = `
CREATE TABLE IF NOT EXISTS orgs (
	id {{ID}},
	slug       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	personal   INTEGER NOT NULL DEFAULT 0,
	settings   TEXT NOT NULL DEFAULT '{}',
	created_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS org_members (
	org_id     BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role       TEXT NOT NULL,
	created_at BIGINT NOT NULL,
	PRIMARY KEY (org_id, user_id)
);
CREATE INDEX IF NOT EXISTS org_members_user ON org_members (user_id);
CREATE TABLE IF NOT EXISTS teams (
	id {{ID}},
	org_id      BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	slug        TEXT NOT NULL,
	name        TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	visibility  TEXT NOT NULL DEFAULT 'org',
	created_at  BIGINT NOT NULL,
	UNIQUE (org_id, slug)
);
CREATE TABLE IF NOT EXISTS team_members (
	team_id BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
	user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role    TEXT NOT NULL DEFAULT 'member',
	PRIMARY KEY (team_id, user_id)
);
CREATE TABLE IF NOT EXISTS folders (
	id {{ID}},
	org_id     BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	parent_id  BIGINT REFERENCES folders(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	color      TEXT NOT NULL DEFAULT 'slate',
	created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS folders_org ON folders (org_id);
CREATE TABLE IF NOT EXISTS folder_projects (
	org_id    BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	project   TEXT NOT NULL,
	folder_id BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
	PRIMARY KEY (org_id, project)
);
CREATE TABLE IF NOT EXISTS invites (
	id {{ID}},
	org_id     BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	role       TEXT NOT NULL,
	created_by BIGINT NOT NULL,
	created_at BIGINT NOT NULL,
	expires_at BIGINT NOT NULL,
	max_uses   INTEGER NOT NULL DEFAULT 0,
	uses       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS invites_org ON invites (org_id);
CREATE TABLE IF NOT EXISTS join_requests (
	org_id     BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role       TEXT NOT NULL,
	invited_by BIGINT NOT NULL,
	created_at BIGINT NOT NULL,
	PRIMARY KEY (org_id, user_id)
);
CREATE INDEX IF NOT EXISTS join_requests_user ON join_requests (user_id);
CREATE TABLE IF NOT EXISTS leaderboard_optouts (
	org_id  BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	PRIMARY KEY (org_id, user_id)
);
CREATE TABLE IF NOT EXISTS user_prefs (
	user_id             BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	weekly_goal_minutes INTEGER NOT NULL DEFAULT 0,
	weekends_off        INTEGER NOT NULL DEFAULT 0,
	timezone            TEXT NOT NULL DEFAULT '',
	digest_url          TEXT NOT NULL DEFAULT '',
	digest_enabled      INTEGER NOT NULL DEFAULT 0,
	digest_sent_week    TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS agent_events (
	id         {{ID}},
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	agent      TEXT NOT NULL,
	session    TEXT NOT NULL,
	kind       TEXT NOT NULL,
	time       DOUBLE PRECISION NOT NULL,
	project    TEXT NOT NULL DEFAULT '',
	branch     TEXT NOT NULL DEFAULT '',
	tools      BIGINT NOT NULL DEFAULT 0,
	usage      TEXT NOT NULL DEFAULT '{}',
	cost       DOUBLE PRECISION NOT NULL DEFAULT 0,
	totals     TEXT NOT NULL DEFAULT '{}',
	created_at BIGINT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS agent_events_key ON agent_events(user_id, agent, session, kind, time);
CREATE INDEX IF NOT EXISTS agent_events_time ON agent_events(user_id, time);
CREATE TABLE IF NOT EXISTS goal_alerts (
	user_id   BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	off       INTEGER NOT NULL DEFAULT 0,
	sent_week TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS project_goals (
	user_id        BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	project        TEXT NOT NULL,
	weekly_minutes INTEGER NOT NULL,
	PRIMARY KEY (user_id, project)
);
CREATE TABLE IF NOT EXISTS org_audit (
	id         {{ID}},
	org_id     BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	actor      TEXT NOT NULL,
	action     TEXT NOT NULL,
	target     TEXT NOT NULL DEFAULT '',
	detail     TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS org_audit_org ON org_audit(org_id, id);
CREATE TABLE IF NOT EXISTS server_events (
	id         {{ID}},
	kind       TEXT NOT NULL,
	user_id    BIGINT NOT NULL DEFAULT 0,
	actor      TEXT NOT NULL DEFAULT '',
	action     TEXT NOT NULL,
	target     TEXT NOT NULL DEFAULT '',
	detail     TEXT NOT NULL DEFAULT '',
	ip         TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS server_events_user ON server_events(user_id, id);
CREATE INDEX IF NOT EXISTS server_events_kind ON server_events(kind, id);
CREATE TABLE IF NOT EXISTS instance_settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tokens (
	id         {{ID}},
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	hint       TEXT NOT NULL,
	created_at BIGINT NOT NULL,
	last_used  BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS api_tokens_user ON api_tokens(user_id);
CREATE TABLE IF NOT EXISTS user_emails (
	user_id     BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	email       TEXT NOT NULL DEFAULT '',
	verified_at BIGINT NOT NULL DEFAULT 0,
	pending     TEXT NOT NULL DEFAULT '',
	pending_at  BIGINT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS user_emails_email ON user_emails(email) WHERE email <> '';
CREATE TABLE IF NOT EXISTS email_tokens (
	token_hash TEXT PRIMARY KEY,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	purpose    TEXT NOT NULL,
	email      TEXT NOT NULL,
	expires_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS email_tokens_user ON email_tokens(user_id, purpose);
CREATE TABLE IF NOT EXISTS outbox (
	id         {{ID}},
	to_addr    TEXT NOT NULL,
	subject    TEXT NOT NULL,
	body       TEXT NOT NULL,
	created_at BIGINT NOT NULL,
	next_try   BIGINT NOT NULL,
	attempts   INTEGER NOT NULL DEFAULT 0,
	sent_at    BIGINT NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	kind       TEXT NOT NULL DEFAULT 'account',
	html       TEXT NOT NULL DEFAULT '',
	unsub      TEXT NOT NULL DEFAULT '',
	data       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS outbox_due ON outbox(sent_at, next_try);
CREATE TABLE IF NOT EXISTS mail_bounces (
	email  TEXT PRIMARY KEY,
	reason TEXT NOT NULL,
	at     BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS mail_prefs (
	user_id     BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	weekly      INTEGER NOT NULL DEFAULT 1,
	weekly_sent TEXT NOT NULL DEFAULT '',
	unsub_key   TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS mail_prefs_unsub ON mail_prefs(unsub_key) WHERE unsub_key <> '';
CREATE TABLE IF NOT EXISTS computer_keys (
	id         {{ID}},
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	key_hash   TEXT NOT NULL UNIQUE,
	hint       TEXT NOT NULL,
	created_at BIGINT NOT NULL,
	last_used  BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS computer_keys_user ON computer_keys(user_id);
CREATE TABLE IF NOT EXISTS passkey_users (
	user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	handle  TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS passkeys (
	id            {{ID}},
	user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name          TEXT NOT NULL,
	credential_id TEXT NOT NULL UNIQUE,
	data          TEXT NOT NULL,
	created_at    BIGINT NOT NULL,
	last_used     BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS passkeys_user ON passkeys(user_id);
CREATE TABLE IF NOT EXISTS session_info (
	token_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
	created_at BIGINT NOT NULL,
	last_seen  BIGINT NOT NULL,
	ip         TEXT NOT NULL DEFAULT '',
	agent      TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS device_logins (
	device_hash TEXT PRIMARY KEY,
	user_code   TEXT NOT NULL UNIQUE,
	name        TEXT NOT NULL,
	ip          TEXT NOT NULL,
	created_at  BIGINT NOT NULL,
	expires_at  BIGINT NOT NULL,
	status      TEXT NOT NULL DEFAULT 'pending',
	user_id     BIGINT NOT NULL DEFAULT 0,
	last_poll   BIGINT NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS two_factor (
	user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	secret     TEXT NOT NULL,
	enabled    INTEGER NOT NULL DEFAULT 0,
	last_step  BIGINT NOT NULL DEFAULT 0,
	recovery   TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS login_challenges (
	token_hash TEXT PRIMARY KEY,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	attempts   INTEGER NOT NULL DEFAULT 0,
	expires_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS identities (
	provider   TEXT NOT NULL,
	subject    TEXT NOT NULL,
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	email      TEXT NOT NULL DEFAULT '',
	login      TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL,
	PRIMARY KEY (provider, subject)
);
CREATE INDEX IF NOT EXISTS identities_user ON identities (user_id);
CREATE TABLE IF NOT EXISTS project_rules (
	id {{ID}},
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind       TEXT NOT NULL,
	pattern    TEXT NOT NULL,
	target     TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS project_rules_user ON project_rules (user_id);
CREATE TABLE IF NOT EXISTS manual_entries (
	id {{ID}},
	user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	start_time DOUBLE PRECISION NOT NULL,
	duration   DOUBLE PRECISION NOT NULL,
	project    TEXT NOT NULL,
	note       TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS manual_entries_user_time ON manual_entries (user_id, start_time);
CREATE TABLE IF NOT EXISTS profiles (
	user_id       BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	public        INTEGER NOT NULL DEFAULT 0,
	show_projects INTEGER NOT NULL DEFAULT 0,
	display_name  TEXT NOT NULL DEFAULT '',
	bio           TEXT NOT NULL DEFAULT '',
	country       TEXT NOT NULL DEFAULT '',
	leaderboard   INTEGER NOT NULL DEFAULT 0,
	plain_picture INTEGER NOT NULL DEFAULT 0,
	hireable      INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS suspensions (
	user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	created_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS board_bans (
	user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	created_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS avatars (
	user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	provider   TEXT NOT NULL,
	image      TEXT NOT NULL,
	updated_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS coding_groups (
	id          {{ID}},
	slug        TEXT NOT NULL UNIQUE,
	name        TEXT NOT NULL,
	search      TEXT NOT NULL, -- the name in lower case, which SQLite only does for ASCII
	description TEXT NOT NULL DEFAULT '',
	private     INTEGER NOT NULL DEFAULT 1,
	invite_hash TEXT NOT NULL DEFAULT '',
	created_at  BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS coding_groups_invite ON coding_groups(invite_hash);
CREATE TABLE IF NOT EXISTS coding_group_members (
	group_id  BIGINT NOT NULL REFERENCES coding_groups(id) ON DELETE CASCADE,
	user_id   BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role      TEXT NOT NULL,
	joined_at BIGINT NOT NULL,
	PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS coding_group_members_user ON coding_group_members(user_id);
CREATE TABLE IF NOT EXISTS forwards (
	user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	url        TEXT NOT NULL,
	api_key    TEXT NOT NULL,
	enabled    INTEGER NOT NULL DEFAULT 1,
	last_id    BIGINT NOT NULL DEFAULT 0,
	sent       BIGINT NOT NULL DEFAULT 0,
	last_ok    BIGINT NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	created_at BIGINT NOT NULL
);
`

func orgDDL(pg bool) string {
	id := "INTEGER PRIMARY KEY AUTOINCREMENT"
	if pg {
		id = "BIGSERIAL PRIMARY KEY"
	}
	ddl := strings.ReplaceAll(orgSchema, "{{ID}}", id)
	if pg {
		for _, c := range addedColumns {
			ddl += fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s;\n", c.table, c.column, c.def)
		}
	}
	return ddl
}

// addedColumns were added to tables after databases already held them.
// CREATE TABLE IF NOT EXISTS leaves an old table as it is, so they are
// added on open when missing.
var addedColumns = []struct{ table, column, def string }{
	{"outbox", "kind", "TEXT NOT NULL DEFAULT 'account'"},
	{"outbox", "html", "TEXT NOT NULL DEFAULT ''"},
	{"outbox", "unsub", "TEXT NOT NULL DEFAULT ''"},
	{"outbox", "data", "TEXT NOT NULL DEFAULT ''"},
	{"profiles", "display_name", "TEXT NOT NULL DEFAULT ''"},
	{"profiles", "bio", "TEXT NOT NULL DEFAULT ''"},
	{"profiles", "country", "TEXT NOT NULL DEFAULT ''"},
	{"profiles", "leaderboard", "INTEGER NOT NULL DEFAULT 0"},
	{"profiles", "plain_picture", "INTEGER NOT NULL DEFAULT 0"},
	{"profiles", "hireable", "INTEGER NOT NULL DEFAULT 0"},
}

// addSQLiteColumns adds the missing addedColumns. SQLite has no ADD COLUMN
// IF NOT EXISTS, so it asks the table first. Postgres does it in orgDDL.
func addSQLiteColumns(ctx context.Context, db *sql.DB) error {
	for _, c := range addedColumns {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, c.table, c.column).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.column, c.def)); err != nil {
				return err
			}
		}
	}
	return nil
}

func scanOrg(row interface{ Scan(...any) error }, extra ...any) (Org, error) {
	var o Org
	var personal int
	var settings string
	dest := append([]any{&o.ID, &o.Slug, &o.Name, &personal, &settings, &o.CreatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return Org{}, err
	}
	o.Personal = personal == 1
	o.Settings = DefaultOrgSettings()
	_ = json.Unmarshal([]byte(settings), &o.Settings)
	return o, nil
}

const orgCols = `o.id, o.slug, o.name, o.personal, o.settings, o.created_at`

// ---- organizations ----

// CreateOrg creates a shared organization with creator as its owner.
func (o *sqlOrgs) CreateOrg(ctx context.Context, creator User, slug, name string) (Org, error) {
	return o.createOrg(ctx, creator, slug, name, false)
}

func (o *sqlOrgs) createOrg(ctx context.Context, creator User, slug, name string, personal bool) (Org, error) {
	if !ValidSlug(slug) {
		return Org{}, errors.New("invalid slug")
	}
	settings, _ := json.Marshal(DefaultOrgSettings())
	now := time.Now().Unix()
	p := 0
	if personal {
		p = 1
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return Org{}, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, o.q(
		`INSERT INTO orgs (slug, name, personal, settings, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`),
		slug, name, p, string(settings), now).Scan(&id)
	if err != nil {
		if isUnique(err) {
			return Org{}, ErrConflict
		}
		return Org{}, err
	}
	if _, err := tx.ExecContext(ctx, o.q(
		`INSERT INTO org_members (org_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`),
		id, creator.ID, now); err != nil {
		return Org{}, err
	}
	if err := tx.Commit(); err != nil {
		return Org{}, err
	}
	return o.OrgBySlug(ctx, slug)
}

// EnsurePersonalOrg returns the user's personal organization, creating it
// (named after the user, same slug) if it does not exist yet. Idempotent.
func (o *sqlOrgs) EnsurePersonalOrg(ctx context.Context, u User) (Org, error) {
	row := o.db.QueryRowContext(ctx, o.q(`SELECT `+orgCols+` FROM orgs o
		JOIN org_members m ON m.org_id = o.id WHERE m.user_id = ? AND o.personal = 1`), u.ID)
	org, err := scanOrg(row)
	if err == nil {
		return org, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Org{}, err
	}
	return o.createOrg(ctx, u, u.Username, u.Username, true)
}

func (o *sqlOrgs) backfillPersonalOrgs(ctx context.Context) error {
	rows, err := o.db.QueryContext(ctx, `SELECT id, username FROM users WHERE id NOT IN (
		SELECT m.user_id FROM org_members m JOIN orgs g ON g.id = m.org_id WHERE g.personal = 1)`)
	if err != nil {
		return err
	}
	var missing []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username); err != nil {
			rows.Close()
			return err
		}
		missing = append(missing, u)
	}
	rows.Close()
	for _, u := range missing {
		if _, err := o.EnsurePersonalOrg(ctx, u); err != nil {
			return fmt.Errorf("personal org for %q: %w", u.Username, err)
		}
	}
	return nil
}

func (o *sqlOrgs) OrgByID(ctx context.Context, id int64) (Org, error) {
	org, err := scanOrg(o.db.QueryRowContext(ctx, o.q(`SELECT `+orgCols+` FROM orgs o WHERE o.id = ?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	return org, err
}

func (o *sqlOrgs) OrgBySlug(ctx context.Context, slug string) (Org, error) {
	org, err := scanOrg(o.db.QueryRowContext(ctx, o.q(`SELECT `+orgCols+` FROM orgs o WHERE o.slug = ?`), slug))
	if errors.Is(err, sql.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	return org, err
}

func (o *sqlOrgs) OrgsForUser(ctx context.Context, userID int64) ([]OrgWithRole, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT `+orgCols+`, m.role,
		(SELECT COUNT(*) FROM org_members c WHERE c.org_id = o.id)
		FROM orgs o JOIN org_members m ON m.org_id = o.id WHERE m.user_id = ?
		ORDER BY o.personal DESC, o.name`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrgWithRole{}
	for rows.Next() {
		var r OrgWithRole
		var role string
		org, err := scanOrg(rows, &role, &r.MemberCount)
		if err != nil {
			return nil, err
		}
		r.Org, r.Role = org, Role(role)
		out = append(out, r)
	}
	return out, rows.Err()
}

// MemberRole returns the user's role in the org, or ErrNotFound.
func (o *sqlOrgs) MemberRole(ctx context.Context, orgID, userID int64) (Role, error) {
	var role string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT role FROM org_members WHERE org_id = ? AND user_id = ?`),
		orgID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return Role(role), err
}

func (o *sqlOrgs) UpdateOrg(ctx context.Context, orgID int64, name *string, settings *OrgSettings) error {
	if name != nil {
		if _, err := o.db.ExecContext(ctx, o.q(`UPDATE orgs SET name = ? WHERE id = ?`), *name, orgID); err != nil {
			return err
		}
	}
	if settings != nil {
		b, _ := json.Marshal(settings)
		if _, err := o.db.ExecContext(ctx, o.q(`UPDATE orgs SET settings = ? WHERE id = ?`), string(b), orgID); err != nil {
			return err
		}
	}
	return nil
}

func (o *sqlOrgs) DeleteOrg(ctx context.Context, orgID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Explicit deletes keep this correct even where FK cascades are off.
	stmts := []string{
		`DELETE FROM folder_projects WHERE org_id = ?`,
		`DELETE FROM folders WHERE org_id = ?`,
		`DELETE FROM team_members WHERE team_id IN (SELECT id FROM teams WHERE org_id = ?)`,
		`DELETE FROM teams WHERE org_id = ?`,
		`DELETE FROM org_members WHERE org_id = ?`,
		`DELETE FROM invites WHERE org_id = ?`,
		`DELETE FROM join_requests WHERE org_id = ?`,
		`DELETE FROM leaderboard_optouts WHERE org_id = ?`,
		`DELETE FROM org_audit WHERE org_id = ?`,
		`DELETE FROM orgs WHERE id = ?`,
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, o.q(s), orgID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- members ----

func (o *sqlOrgs) Members(ctx context.Context, orgID int64) ([]Member, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT u.id, u.username, m.role, m.created_at, `+avatarCol+`
		FROM org_members m JOIN users u ON u.id = m.user_id `+avatarJoin+` WHERE m.org_id = ?
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, u.username`), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		var role string
		if err := rows.Scan(&m.UserID, &m.Username, &role, &m.Joined, &m.Avatar); err != nil {
			return nil, err
		}
		m.Role = Role(role)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) UserIDByUsername(ctx context.Context, username string) (int64, error) {
	var id int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT id FROM users WHERE username = ?`), username).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

func (o *sqlOrgs) AddMember(ctx context.Context, orgID, userID int64, role Role) error {
	_, err := o.db.ExecContext(ctx, o.q(
		`INSERT INTO org_members (org_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`),
		orgID, userID, string(role), time.Now().Unix())
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

// SetMemberRole changes a role, refusing to leave the org without an owner.
func (o *sqlOrgs) SetMemberRole(ctx context.Context, orgID, userID int64, role Role) error {
	if err := o.guardLastOwner(ctx, orgID, userID, role); err != nil {
		return err
	}
	res, err := o.db.ExecContext(ctx, o.q(`UPDATE org_members SET role = ? WHERE org_id = ? AND user_id = ?`),
		string(role), orgID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return o.dropGrants(ctx, orgID, userID, role)
}

func (o *sqlOrgs) RemoveMember(ctx context.Context, orgID, userID int64) error {
	if err := o.guardLastOwner(ctx, orgID, userID, ""); err != nil {
		return err
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM team_members WHERE user_id = ?
		AND team_id IN (SELECT id FROM teams WHERE org_id = ?)`), userID, orgID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, o.q(`DELETE FROM org_members WHERE org_id = ? AND user_id = ?`), orgID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Links they made would let them, or anyone they told, back in.
	return o.dropGrants(ctx, orgID, userID, "")
}

// guardLastOwner fails with ErrForbidden if the change would remove the only
// owner. newRole "" means removal.
func (o *sqlOrgs) guardLastOwner(ctx context.Context, orgID, userID int64, newRole Role) error {
	cur, err := o.MemberRole(ctx, orgID, userID)
	if err != nil || cur != RoleOwner || newRole == RoleOwner {
		return err
	}
	var owners int
	if err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM org_members WHERE org_id = ? AND role = 'owner'`),
		orgID).Scan(&owners); err != nil {
		return err
	}
	if owners <= 1 {
		return ErrForbidden
	}
	return nil
}

// ---- teams ----

func (o *sqlOrgs) Teams(ctx context.Context, orgID int64) ([]Team, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT t.id, t.slug, t.name, t.description, t.visibility, t.created_at,
		(SELECT COUNT(*) FROM team_members m WHERE m.team_id = t.id)
		FROM teams t WHERE t.org_id = ? ORDER BY t.name`), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Team{}
	for rows.Next() {
		t := Team{OrgID: orgID}
		if err := rows.Scan(&t.ID, &t.Slug, &t.Name, &t.Description, &t.Visibility, &t.CreatedAt, &t.MemberCount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (o *sqlOrgs) TeamBySlug(ctx context.Context, orgID int64, slug string) (Team, error) {
	t := Team{OrgID: orgID}
	err := o.db.QueryRowContext(ctx, o.q(`SELECT t.id, t.slug, t.name, t.description, t.visibility, t.created_at,
		(SELECT COUNT(*) FROM team_members m WHERE m.team_id = t.id)
		FROM teams t WHERE t.org_id = ? AND t.slug = ?`), orgID, slug).
		Scan(&t.ID, &t.Slug, &t.Name, &t.Description, &t.Visibility, &t.CreatedAt, &t.MemberCount)
	if errors.Is(err, sql.ErrNoRows) {
		return Team{}, ErrNotFound
	}
	return t, err
}

func (o *sqlOrgs) CreateTeam(ctx context.Context, orgID int64, slug, name, description string) (Team, error) {
	_, err := o.db.ExecContext(ctx, o.q(
		`INSERT INTO teams (org_id, slug, name, description, created_at) VALUES (?, ?, ?, ?, ?)`),
		orgID, slug, name, description, time.Now().Unix())
	if isUnique(err) {
		return Team{}, ErrConflict
	}
	if err != nil {
		return Team{}, err
	}
	return o.TeamBySlug(ctx, orgID, slug)
}

func (o *sqlOrgs) UpdateTeam(ctx context.Context, teamID int64, name, description, visibility *string) error {
	set := func(col string, v *string) error {
		if v == nil {
			return nil
		}
		_, err := o.db.ExecContext(ctx, o.q(`UPDATE teams SET `+col+` = ? WHERE id = ?`), *v, teamID)
		return err
	}
	for _, f := range []struct {
		col string
		v   *string
	}{{"name", name}, {"description", description}, {"visibility", visibility}} {
		if err := set(f.col, f.v); err != nil {
			return err
		}
	}
	return nil
}

func (o *sqlOrgs) DeleteTeam(ctx context.Context, teamID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, s := range []string{`DELETE FROM team_members WHERE team_id = ?`, `DELETE FROM teams WHERE id = ?`} {
		if _, err := tx.ExecContext(ctx, o.q(s), teamID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (o *sqlOrgs) TeamMembers(ctx context.Context, teamID int64) ([]TeamMember, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT u.id, u.username, m.role, `+avatarCol+` FROM team_members m
		JOIN users u ON u.id = m.user_id `+avatarJoin+` WHERE m.team_id = ?
		ORDER BY CASE m.role WHEN 'lead' THEN 0 ELSE 1 END, u.username`), teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamMember{}
	for rows.Next() {
		var m TeamMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.Role, &m.Avatar); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// IsTeamMember reports whether the user belongs to the team.
func (o *sqlOrgs) IsTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	var n int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM team_members WHERE team_id = ? AND user_id = ?`),
		teamID, userID).Scan(&n)
	return n > 0, err
}

func (o *sqlOrgs) AddTeamMember(ctx context.Context, teamID, userID int64, role string) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`),
		teamID, userID, role)
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func (o *sqlOrgs) RemoveTeamMember(ctx context.Context, teamID, userID int64) error {
	res, err := o.db.ExecContext(ctx, o.q(`DELETE FROM team_members WHERE team_id = ? AND user_id = ?`), teamID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- folders ----

func (o *sqlOrgs) Folders(ctx context.Context, orgID int64) ([]Folder, error) {
	rows, err := o.db.QueryContext(ctx, o.q(
		`SELECT id, parent_id, name, color FROM folders WHERE org_id = ? ORDER BY id`), orgID)
	if err != nil {
		return nil, err
	}
	out := []Folder{}
	names := o.box.opener()
	for rows.Next() {
		f := Folder{OrgID: orgID, Projects: []string{}}
		var parent sql.NullInt64
		if err := rows.Scan(&f.ID, &parent, &f.Name, &f.Color); err != nil {
			rows.Close()
			return nil, err
		}
		if parent.Valid {
			f.ParentID = &parent.Int64
		}
		names.open(labelFolder, orgID, &f.Name)
		out = append(out, f)
	}
	rows.Close()
	// The database sees only encrypted names, so it can't sort by them.
	slices.SortStableFunc(out, func(a, b Folder) int { return strings.Compare(a.Name, b.Name) })
	idx := map[int64]int{}
	for i, f := range out {
		idx[f.ID] = i
	}

	prows, err := o.db.QueryContext(ctx, o.q(
		`SELECT folder_id, project FROM folder_projects WHERE org_id = ?`), orgID)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var fid int64
		var p string
		if err := prows.Scan(&fid, &p); err != nil {
			return nil, err
		}
		names.open(labelProject, orgID, &p)
		if i, ok := idx[fid]; ok {
			out[i].Projects = append(out[i].Projects, p)
		}
	}
	for _, f := range out {
		slices.Sort(f.Projects)
	}
	return out, errors.Join(prows.Err(), names.err)
}

func (o *sqlOrgs) folderOrg(ctx context.Context, folderID int64) (int64, error) {
	var org int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT org_id FROM folders WHERE id = ?`), folderID).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return org, err
}

// FolderInOrg returns ErrNotFound unless the folder belongs to the org.
func (o *sqlOrgs) FolderInOrg(ctx context.Context, orgID, folderID int64) error {
	got, err := o.folderOrg(ctx, folderID)
	if err != nil {
		return err
	}
	if got != orgID {
		return ErrNotFound
	}
	return nil
}

func (o *sqlOrgs) CreateFolder(ctx context.Context, orgID int64, parentID *int64, name, color string) (Folder, error) {
	if parentID != nil {
		if err := o.FolderInOrg(ctx, orgID, *parentID); err != nil {
			return Folder{}, err
		}
	}
	var id int64
	err := o.db.QueryRowContext(ctx, o.q(
		`INSERT INTO folders (org_id, parent_id, name, color, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`),
		orgID, parentID, o.box.seal(labelFolder, orgID, name), color, time.Now().Unix()).Scan(&id)
	if err != nil {
		return Folder{}, err
	}
	return Folder{ID: id, OrgID: orgID, ParentID: parentID, Name: name, Color: color, Projects: []string{}}, nil
}

func (o *sqlOrgs) UpdateFolder(ctx context.Context, folderID int64, name, color *string) error {
	if name != nil {
		org, err := o.folderOrg(ctx, folderID)
		if err != nil {
			return err
		}
		if _, err := o.db.ExecContext(ctx, o.q(`UPDATE folders SET name = ? WHERE id = ?`), o.box.seal(labelFolder, org, *name), folderID); err != nil {
			return err
		}
	}
	if color != nil {
		if _, err := o.db.ExecContext(ctx, o.q(`UPDATE folders SET color = ? WHERE id = ?`), *color, folderID); err != nil {
			return err
		}
	}
	return nil
}

// DeleteFolder removes the folder, its subfolders and their project
// assignments (the projects themselves are just names and stay untouched).
func (o *sqlOrgs) DeleteFolder(ctx context.Context, folderID int64) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ids := []int64{folderID}
	for i := 0; i < len(ids); i++ {
		rows, err := tx.QueryContext(ctx, o.q(`SELECT id FROM folders WHERE parent_id = ?`), ids[i])
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
	}
	for i := len(ids) - 1; i >= 0; i-- { // children first
		if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM folder_projects WHERE folder_id = ?`), ids[i]); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM folders WHERE id = ?`), ids[i]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetFolderProjects makes the folder's project list exactly projects. A project
// lives in one folder per org, so assigning it here moves it from any other.
func (o *sqlOrgs) SetFolderProjects(ctx context.Context, orgID, folderID int64, projects []string) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM folder_projects WHERE folder_id = ?`), folderID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, p := range projects {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		p = o.box.seal(labelProject, orgID, p)
		if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM folder_projects WHERE org_id = ? AND project = ?`), orgID, p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, o.q(
			`INSERT INTO folder_projects (org_id, project, folder_id) VALUES (?, ?, ?)`), orgID, p, folderID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
