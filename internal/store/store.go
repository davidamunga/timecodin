// Package store defines persistence for TimeCodin. SQLite backs local mode;
// a Postgres implementation will back the hosted mode behind this interface.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID       int64
	Username string
}

type Store interface {
	// CreateUser creates a user and returns it with a newly generated API key.
	// The key is returned only once; only its hash is stored.
	CreateUser(ctx context.Context, username string) (User, string, error)
	// UserByAPIKey resolves an API key to its user. Returns ErrNotFound.
	UserByAPIKey(ctx context.Context, key string) (User, error)
	UserCount(ctx context.Context) (int, error)

	// Web login. Passwords are stored as bcrypt hashes supplied by the caller.
	SetPassword(ctx context.Context, userID int64, hash string) error
	// UserForLogin returns the user and stored password hash ("" if none set).
	UserForLogin(ctx context.Context, username string) (User, string, error)
	// CreateSession returns an opaque token valid for ttl; only its hash is stored.
	CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error)
	// UserBySession resolves an unexpired session token. Returns ErrNotFound.
	UserBySession(ctx context.Context, token string) (User, error)
	DeleteSession(ctx context.Context, token string) error
	// ConfirmSession records that the session's owner just proved who they
	// are; SessionConfirmedAt reads it back (zero when never).
	ConfirmSession(ctx context.Context, token string, at time.Time) error
	SessionConfirmedAt(ctx context.Context, token string) (time.Time, error)

	// InsertHeartbeats stores heartbeats, ignoring exact duplicates. It returns
	// per-heartbeat IDs (existing ID for duplicates) in input order, and how
	// many of them were new.
	InsertHeartbeats(ctx context.Context, userID int64, hbs []heartbeat.Heartbeat) (ids []int64, added int, err error)
	// Heartbeats returns heartbeats with from <= time < to, ordered by time.
	Heartbeats(ctx context.Context, userID int64, from, to float64) ([]heartbeat.Heartbeat, error)

	// HeartbeatsPage returns up to limit heartbeats before to, in order of time
	// and then id, starting after the one at (from, afterID). Pass -1 for
	// afterID to start at from itself.
	HeartbeatsPage(ctx context.Context, userID int64, from float64, afterID int64, to float64, limit int) ([]heartbeat.Heartbeat, error)

	// UserProjects lists the distinct project names in the user's heartbeats.
	UserProjects(ctx context.Context, userID int64) ([]string, error)
	DeleteUser(ctx context.Context, userID int64) error
	// RotateAPIKey issues a new API key; the old one stops working.
	RotateAPIKey(ctx context.Context, userID int64) (string, error)
	// DeleteOtherSessions ends every session of the user except keep's.
	DeleteOtherSessions(ctx context.Context, userID int64, keep string) error
	// HeartbeatStats returns the first and last heartbeat time and the count.
	HeartbeatStats(ctx context.Context, userID int64) (first, last float64, count int64, err error)

	// Forwarding to another server (see Forward).
	Forward(ctx context.Context, userID int64) (Forward, error)
	SetForward(ctx context.Context, userID int64, url, apiKey string, history bool) (Forward, error)
	SetForwardEnabled(ctx context.Context, userID int64, enabled bool) error
	DeleteForward(ctx context.Context, userID int64) error
	EnabledForwards(ctx context.Context) ([]Forward, error)
	ForwardProgress(ctx context.Context, userID, lastID int64, sent int, errMsg string) error
	HeartbeatsAfterID(ctx context.Context, userID, afterID int64, limit int) ([]heartbeat.Heartbeat, error)

	// Invite links (see Invite).
	CreateInvite(ctx context.Context, orgID, createdBy int64, role Role, ttl time.Duration, maxUses int) (Invite, string, error)
	Invites(ctx context.Context, orgID int64) ([]Invite, error)
	DeleteInvite(ctx context.Context, orgID, id int64) error
	InviteByToken(ctx context.Context, token string) (Invite, error)
	AcceptInvite(ctx context.Context, token string, userID int64) (Invite, bool, error)

	// Asking people to join by username (see JoinRequest).
	AskToJoin(ctx context.Context, orgID, userID, by int64, role Role) error
	OrgJoinRequests(ctx context.Context, orgID int64) ([]JoinRequest, error)
	UserJoinRequests(ctx context.Context, userID int64) ([]JoinRequest, error)
	DropJoinRequest(ctx context.Context, orgID, userID int64) error
	AcceptJoinRequest(ctx context.Context, orgID, userID int64) (Role, error)

	// StoredItems counts an account's heartbeats, agent events and entries.
	StoredItems(ctx context.Context, userID int64) (int64, error)

	// Members who keep their name off the organization's leaderboard.
	LeaderboardOptOuts(ctx context.Context, orgID int64) (map[int64]bool, error)
	SetLeaderboardOptOut(ctx context.Context, orgID, userID int64, out bool) error

	// Public profile, badge and leaderboard settings.
	Profile(ctx context.Context, userID int64) (Profile, error)
	SetProfile(ctx context.Context, userID int64, p Profile) error
	BoardPeople(ctx context.Context) ([]Person, error)
	BoardBans(ctx context.Context) (map[int64]bool, error)
	SetBoardBan(ctx context.Context, userID int64, banned bool) error

	// Accounts a server admin keeps out.
	Suspended(ctx context.Context, userID int64) (bool, error)
	SetSuspended(ctx context.Context, userID int64, suspended bool) error

	Health(ctx context.Context, since time.Time) (Health, error)

	// Pictures copied from the account someone signs in with.
	Avatar(ctx context.Context, userID int64) (Avatar, error)
	SetAvatar(ctx context.Context, userID int64, a Avatar) error
	SetOwnPicture(ctx context.Context, userID int64, image []byte) error
	DeleteOwnPicture(ctx context.Context, userID int64) error
	HasOwnPicture(ctx context.Context, userID int64) (bool, error)
	AvatarVersion(ctx context.Context, userID int64) (int64, error)
	CanSeeAvatar(ctx context.Context, viewer, owner int64) (bool, error)

	// Groups: people who compare coding time, outside any organization.
	CreateGroup(ctx context.Context, owner int64, g Group) (Group, error)
	GroupBySlug(ctx context.Context, slug string) (Group, error)
	GroupByInvite(ctx context.Context, token string) (Group, error)
	NewGroupInvite(ctx context.Context, groupID int64) (string, error)
	UpdateGroup(ctx context.Context, g Group) error
	DeleteGroup(ctx context.Context, groupID int64) error
	UserGroups(ctx context.Context, userID int64) ([]Group, error)
	PublicGroups(ctx context.Context, search string, limit int) ([]Group, error)
	OwnedGroups(ctx context.Context, userID int64) (int, error)
	GroupRole(ctx context.Context, groupID, userID int64) (string, error)
	GroupPeople(ctx context.Context, groupID int64) ([]Person, error)
	JoinGroup(ctx context.Context, groupID, userID int64) error
	LeaveGroup(ctx context.Context, groupID, userID int64) error
	SetGroupRemoved(ctx context.Context, groupID, userID int64, removed bool) error

	// Goals, streak rules and the weekly digest.
	Prefs(ctx context.Context, userID int64) (Prefs, error)
	SetPrefs(ctx context.Context, userID int64, p Prefs) error
	SetTimezone(ctx context.Context, userID int64, name string) error
	DigestDue(ctx context.Context) ([]DigestTarget, error)
	MarkDigestSent(ctx context.Context, userID int64, week string) error
	ProjectGoals(ctx context.Context, userID int64) (map[string]int, error)
	SetProjectGoal(ctx context.Context, userID int64, project string, weeklyMinutes int) error

	ProjectSpans(ctx context.Context, userID int64) ([]ProjectSpan, error)

	UserByID(ctx context.Context, id int64) (User, error)
	GoalAlerts(ctx context.Context, userID int64) (off bool, sentWeek string, err error)
	SetGoalAlerts(ctx context.Context, userID int64, off bool, sentWeek string) error

	// Organization audit log.
	AddAudit(ctx context.Context, orgID int64, e AuditEntry) error
	Audit(ctx context.Context, orgID, before int64, limit int) ([]AuditEntry, error)

	// The server's activity log.
	AddEvent(ctx context.Context, e Event) error
	ServerEvents(ctx context.Context, kind string, before int64, limit int) ([]Event, error)
	UserEvents(ctx context.Context, userID, before int64, limit int) ([]Event, error)
	PruneEvents(ctx context.Context, now time.Time) error

	// Instance administration.
	UserStats(ctx context.Context) ([]UserStat, error)
	FirstUserID(ctx context.Context) (int64, error)
	Setting(ctx context.Context, key string) (string, bool, error)
	SetSetting(ctx context.Context, key, value string) error
	DiskUsage(ctx context.Context) (int64, error)

	// Read-only API tokens.
	Tokens(ctx context.Context, userID int64) ([]Token, error)
	CreateToken(ctx context.Context, userID int64, name string) (string, Token, error)
	UserByToken(ctx context.Context, token string) (User, error)
	DeleteToken(ctx context.Context, userID, id int64) error

	// Two-factor sign-in with an authenticator app.
	TwoFactor(ctx context.Context, userID int64) (TwoFactor, error)
	SetTwoFactor(ctx context.Context, userID int64, t TwoFactor) error
	UseTwoFactorStep(ctx context.Context, userID, step int64) (bool, error)
	UseRecoveryCode(ctx context.Context, userID int64, code string) (bool, error)
	DeleteTwoFactor(ctx context.Context, userID int64) error

	// Email addresses, one-use email links, and the outbox.
	UserEmail(ctx context.Context, userID int64) (Email, error)
	SetPendingEmail(ctx context.Context, userID int64, addr string, at time.Time) error
	ConfirmEmail(ctx context.Context, userID int64, addr string, at time.Time) error
	DeleteEmail(ctx context.Context, userID int64) error
	UserByEmail(ctx context.Context, addr string) (User, error)
	CreateEmailToken(ctx context.Context, userID int64, purpose, addr string, ttl time.Duration) (string, error)
	UseEmailToken(ctx context.Context, tok, purpose string) (int64, string, error)
	EmailTokenUser(ctx context.Context, tok, purpose string) (User, error)
	QueueMail(ctx context.Context, m Mail) error
	DueMail(ctx context.Context, now time.Time, limit int) ([]Mail, error)
	MailSent(ctx context.Context, id int64, at time.Time) error
	MailFailed(ctx context.Context, id int64, next time.Time, errMsg string) error
	PruneMail(ctx context.Context, before time.Time) error
	SentSince(ctx context.Context, since time.Time) (int, error)

	// Addresses mail servers refused, and the reports people get by email.
	MarkBounced(ctx context.Context, addr, reason string, at time.Time) error
	Bounce(ctx context.Context, addr string) (reason string, at int64, err error)
	ClearBounce(ctx context.Context, addr string) error
	MailPrefs(ctx context.Context, userID int64) (MailPrefs, error)
	SetWeeklyReport(ctx context.Context, userID int64, on bool) error
	MarkWeeklySent(ctx context.Context, userID int64, week string) error
	UnsubscribeKey(ctx context.Context, userID int64) (string, error)
	Unsubscribe(ctx context.Context, key string) (bool, error)
	ReportTargets(ctx context.Context) ([]ReportTarget, error)

	// Computers signed in through the browser, each with its own key.
	Computers(ctx context.Context, userID int64) ([]Computer, error)
	AddComputer(ctx context.Context, userID int64, name string) (string, Computer, error)
	DeleteComputer(ctx context.Context, userID, id int64) error
	StartDeviceLogin(ctx context.Context, name, ip string, ttl time.Duration) (device, userCode string, err error)
	PendingDeviceLogin(ctx context.Context, userCode string) (DeviceLogin, error)
	DecideDeviceLogin(ctx context.Context, userCode string, userID int64, approve bool) error
	PollDeviceLogin(ctx context.Context, device string, now time.Time) (DeviceLogin, error)

	// Where each browser sign-in came from, and signing out one of them.
	NoteSession(ctx context.Context, token, ip, agent string, at time.Time) error
	TouchSession(ctx context.Context, token, ip string, at time.Time) error
	Sessions(ctx context.Context, userID int64, current string) ([]SessionInfo, error)
	DeleteSessionByID(ctx context.Context, userID int64, id string) error

	// Passkeys.
	PasskeyHandle(ctx context.Context, userID int64) ([]byte, error)
	UserByPasskeyHandle(ctx context.Context, handle []byte) (User, error)
	Passkeys(ctx context.Context, userID int64) ([]Passkey, error)
	AddPasskey(ctx context.Context, userID int64, name, credentialID, data string) (Passkey, error)
	UsePasskey(ctx context.Context, userID int64, credentialID, data string, at time.Time) error
	DeletePasskey(ctx context.Context, userID, id int64) (Passkey, error)
	CreateLoginChallenge(ctx context.Context, userID int64, ttl time.Duration) (string, error)
	LoginChallenge(ctx context.Context, token string, maxAttempts int) (int64, error)
	DeleteLoginChallenge(ctx context.Context, token string) error

	// Identities are sign-ins through GitHub, Google or an OIDC provider.
	UserByIdentity(ctx context.Context, provider, subject string) (User, error)
	LinkIdentity(ctx context.Context, userID int64, id Identity) error
	Identities(ctx context.Context, userID int64) ([]Identity, error)
	UnlinkIdentity(ctx context.Context, userID int64, provider string) error

	// Rules rename and hide projects and files when time is read.
	Rules(ctx context.Context, userID int64) ([]heartbeat.Rule, error)
	AddRule(ctx context.Context, userID int64, r heartbeat.Rule) (heartbeat.Rule, error)
	DeleteRule(ctx context.Context, userID, id int64) error
	// ManualEntries returns typed-in time overlapping [from, to).
	ManualEntries(ctx context.Context, userID int64, from, to float64) ([]ManualEntry, error)
	AddManualEntry(ctx context.Context, userID int64, m ManualEntry) (ManualEntry, error)

	// Coding agents.
	RecordAgentEvent(ctx context.Context, userID int64, e AgentEvent, tools *int64, cost *float64) (bool, error)
	InsertAgentEvent(ctx context.Context, userID int64, e AgentEvent) (bool, error)
	AgentEvents(ctx context.Context, userID int64, from, to float64) ([]AgentEvent, error)
	DeleteManualEntry(ctx context.Context, userID, id int64) error

	Orgs

	// CleanUp finishes what encrypting the database left to do. It can hold
	// up other queries for a moment, so run it when the server is up.
	CleanUp(ctx context.Context) error
	Close() error
}

// Orgs is the organization, membership, team and folder surface.
type Orgs interface {
	CreateOrg(ctx context.Context, creator User, slug, name string) (Org, error)
	EnsurePersonalOrg(ctx context.Context, u User) (Org, error)
	OrgBySlug(ctx context.Context, slug string) (Org, error)
	OrgByID(ctx context.Context, id int64) (Org, error)
	OrgsForUser(ctx context.Context, userID int64) ([]OrgWithRole, error)
	MemberRole(ctx context.Context, orgID, userID int64) (Role, error)
	UpdateOrg(ctx context.Context, orgID int64, name *string, settings *OrgSettings) error
	DeleteOrg(ctx context.Context, orgID int64) error

	Members(ctx context.Context, orgID int64) ([]Member, error)
	UserIDByUsername(ctx context.Context, username string) (int64, error)
	AddMember(ctx context.Context, orgID, userID int64, role Role) error
	SetMemberRole(ctx context.Context, orgID, userID int64, role Role) error
	RemoveMember(ctx context.Context, orgID, userID int64) error

	Teams(ctx context.Context, orgID int64) ([]Team, error)
	TeamBySlug(ctx context.Context, orgID int64, slug string) (Team, error)
	CreateTeam(ctx context.Context, orgID int64, slug, name, description string) (Team, error)
	UpdateTeam(ctx context.Context, teamID int64, name, description, visibility *string) error
	DeleteTeam(ctx context.Context, teamID int64) error
	TeamMembers(ctx context.Context, teamID int64) ([]TeamMember, error)
	IsTeamMember(ctx context.Context, teamID, userID int64) (bool, error)
	AddTeamMember(ctx context.Context, teamID, userID int64, role string) error
	RemoveTeamMember(ctx context.Context, teamID, userID int64) error

	Folders(ctx context.Context, orgID int64) ([]Folder, error)
	FolderInOrg(ctx context.Context, orgID, folderID int64) error
	CreateFolder(ctx context.Context, orgID int64, parentID *int64, name, color string) (Folder, error)
	UpdateFolder(ctx context.Context, folderID int64, name, color *string) error
	DeleteFolder(ctx context.Context, folderID int64) error
	SetFolderProjects(ctx context.Context, orgID, folderID int64, projects []string) error
}
