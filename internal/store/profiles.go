package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"
)

// Profile controls what anyone on the internet may see of a user: nothing,
// unless Public is on; project names only with ShowProjects as well, and a
// place on the leaderboard only with Leaderboard as well.
type Profile struct {
	Public       bool   `json:"public"`
	ShowProjects bool   `json:"show_projects"`
	DisplayName  string `json:"display_name"`
	Bio          string `json:"bio"`
	Country      string `json:"country"` // two-letter code the person picked, or ""
	Leaderboard  bool   `json:"leaderboard"`
	PlainPicture bool   `json:"plain_picture"` // the drawn picture, not the one they have
	Hireable     bool   `json:"hireable"`      // open to work
}

func (o *sqlOrgs) Profile(ctx context.Context, userID int64) (Profile, error) {
	var p Profile
	var pub, proj, board, plain, hire int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT public, show_projects, display_name, bio, country, leaderboard, plain_picture, hireable
		FROM profiles WHERE user_id = ?`), userID).Scan(&pub, &proj, &p.DisplayName, &p.Bio, &p.Country, &board, &plain, &hire)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, nil
	}
	p.Public, p.ShowProjects, p.Leaderboard, p.PlainPicture, p.Hireable = pub == 1, proj == 1, board == 1, plain == 1, hire == 1
	return p, err
}

func (o *sqlOrgs) SetProfile(ctx context.Context, userID int64, p Profile) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO profiles
		(user_id, public, show_projects, display_name, bio, country, leaderboard, plain_picture, hireable) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET public = excluded.public, show_projects = excluded.show_projects,
		display_name = excluded.display_name, bio = excluded.bio, country = excluded.country,
		leaderboard = excluded.leaderboard, plain_picture = excluded.plain_picture, hireable = excluded.hireable`),
		userID, boolInt(p.Public), boolInt(p.ShowProjects), p.DisplayName, p.Bio, p.Country, boolInt(p.Leaderboard), boolInt(p.PlainPicture), boolInt(p.Hireable))
	return err
}

// Person is someone as others see them on a leaderboard or in a group.
type Person struct {
	ID          int64
	Username    string
	DisplayName string
	Country     string
	Public      bool   // has a page to link to
	Hireable    bool   // open to work, as their page says
	Avatar      int64  // version of their picture, 0 without one
	Role        string // in a group
}

// A picture's version is when it was saved, so its address changes with it.
// Someone who picked the drawn picture has none. Both need a users row "u".
const (
	avatarCol  = `COALESCE(CASE WHEN ap.plain_picture = 1 THEN 0 ELSE av.updated_at END, 0)`
	avatarJoin = `LEFT JOIN avatars av ON av.user_id = u.id LEFT JOIN profiles ap ON ap.user_id = u.id`
	personCols = `u.id, u.username, COALESCE(ap.display_name, ''), COALESCE(ap.country, ''), COALESCE(ap.public, 0), COALESCE(ap.public * ap.hireable, 0), ` + avatarCol
)

func (o *sqlOrgs) people(ctx context.Context, query string, args ...any) ([]Person, error) {
	rows, err := o.db.QueryContext(ctx, o.q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Person
	for rows.Next() {
		var p Person
		var pub, hire int
		if err := rows.Scan(&p.ID, &p.Username, &p.DisplayName, &p.Country, &pub, &hire, &p.Avatar, &p.Role); err != nil {
			return nil, err
		}
		p.Public, p.Hireable = pub == 1, hire == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// BoardPeople lists everyone who chose to be on the leaderboard, except
// those a server admin took off it or suspended.
func (o *sqlOrgs) BoardPeople(ctx context.Context) ([]Person, error) {
	return o.people(ctx, `SELECT `+personCols+`, '' FROM users u `+avatarJoin+`
		WHERE ap.public = 1 AND ap.leaderboard = 1 AND NOT EXISTS (SELECT 1 FROM board_bans b WHERE b.user_id = u.id)
			AND `+notSuspended+`
		ORDER BY u.username`)
}

func (o *sqlOrgs) BoardBans(ctx context.Context) (map[int64]bool, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT user_id FROM board_bans`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SetBoardBan keeps someone off the leaderboard whatever they choose, or
// lets them back on.
func (o *sqlOrgs) SetBoardBan(ctx context.Context, userID int64, banned bool) error {
	if !banned {
		_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM board_bans WHERE user_id = ?`), userID)
		return err
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO board_bans (user_id, created_at) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING`), userID, time.Now().Unix())
	return err
}

// OwnPicture is the Provider of a picture someone uploaded.
const OwnPicture = "upload"

// Avatar is a small picture, uploaded or copied from the account someone
// signs in with.
type Avatar struct {
	Provider string
	Image    []byte
	Updated  int64
}

func (o *sqlOrgs) Avatar(ctx context.Context, userID int64) (Avatar, error) {
	var a Avatar
	var img string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT provider, image, updated_at FROM avatars WHERE user_id = ?`), userID).Scan(&a.Provider, &img, &a.Updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Avatar{}, ErrNotFound
	}
	if err != nil {
		return Avatar{}, err
	}
	a.Image, err = base64.StdEncoding.DecodeString(img)
	return a, err
}

func (o *sqlOrgs) SetAvatar(ctx context.Context, userID int64, a Avatar) error {
	// Only while that sign-in is still connected: it may have been
	// disconnected while its picture was being copied. An uploaded picture
	// stays.
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO avatars (user_id, provider, image, updated_at)
		SELECT user_id, provider, CAST(? AS TEXT), CAST(? AS BIGINT) FROM identities WHERE user_id = ? AND provider = ?
		ON CONFLICT (user_id) DO UPDATE SET provider = excluded.provider, image = excluded.image, updated_at = excluded.updated_at
		WHERE avatars.provider <> ?`),
		base64.StdEncoding.EncodeToString(a.Image), a.Updated, userID, a.Provider, OwnPicture)
	return err
}

// SetOwnPicture stores a picture someone uploaded, and shows it.
func (o *sqlOrgs) SetOwnPicture(ctx context.Context, userID int64, image []byte) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Its version goes in its address, so two within a second must differ.
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO avatars (user_id, provider, image, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET provider = excluded.provider, image = excluded.image,
		updated_at = CASE WHEN avatars.updated_at >= excluded.updated_at THEN avatars.updated_at + 1 ELSE excluded.updated_at END`),
		userID, OwnPicture, base64.StdEncoding.EncodeToString(image), time.Now().Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, o.q(`UPDATE profiles SET plain_picture = 0 WHERE user_id = ?`), userID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteOwnPicture removes an uploaded picture, if there is one.
func (o *sqlOrgs) DeleteOwnPicture(ctx context.Context, userID int64) error {
	_, err := o.db.ExecContext(ctx, o.q(`DELETE FROM avatars WHERE user_id = ? AND provider = ?`), userID, OwnPicture)
	return err
}

// HasOwnPicture reports whether someone uploaded a picture.
func (o *sqlOrgs) HasOwnPicture(ctx context.Context, userID int64) (bool, error) {
	var n int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT COUNT(*) FROM avatars WHERE user_id = ? AND provider = ?`), userID, OwnPicture).Scan(&n)
	return n > 0, err
}

// AvatarVersion is the version of the picture to show for a user, 0 when
// they have none or picked the drawn one.
func (o *sqlOrgs) AvatarVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := o.db.QueryRowContext(ctx, o.q(`SELECT `+avatarCol+` FROM users u `+avatarJoin+` WHERE u.id = ?`), userID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return v, err
}

// CanSeeAvatar reports whether viewer (0 when signed out) may see owner's
// picture: their page is public, or the two share an organization or a
// group, or the owner is in a public group and the viewer is signed in.
func (o *sqlOrgs) CanSeeAvatar(ctx context.Context, viewer, owner int64) (bool, error) {
	if viewer != 0 && viewer == owner {
		return true, nil
	}
	var n int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT
		(SELECT COUNT(*) FROM profiles u WHERE u.user_id = ? AND u.public = 1 AND NOT EXISTS (SELECT 1 FROM suspensions su WHERE su.user_id = u.user_id))
		+ (SELECT COUNT(*) FROM org_members a JOIN org_members b ON b.org_id = a.org_id WHERE a.user_id = ? AND b.user_id = ?)
		+ (SELECT COUNT(*) FROM coding_group_members a JOIN coding_group_members b ON b.group_id = a.group_id
			WHERE a.user_id = ? AND b.user_id = ? AND a.role <> 'removed' AND b.role <> 'removed')
		+ (SELECT COUNT(*) FROM coding_group_members m JOIN coding_groups g ON g.id = m.group_id
			WHERE m.user_id = ? AND m.role <> 'removed' AND g.private = 0 AND ? <> 0)`),
		owner, viewer, owner, viewer, owner, owner, viewer).Scan(&n)
	return n > 0, err
}
