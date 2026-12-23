package store

import (
	"context"
	"database/sql"
	"errors"
)

// Prefs are a user's choices for the gamified metrics and the weekly digest.
type Prefs struct {
	WeeklyGoalMinutes int    `json:"weekly_goal_minutes"` // 0 = no goal
	WeekendsOff       bool   `json:"weekends_off"`        // weekends don't break a streak
	Timezone          string `json:"timezone"`            // IANA name: where their days begin
	DigestURL         string `json:"digest_url"`          // Slack or Discord incoming webhook
	DigestEnabled     bool   `json:"digest_enabled"`
	DigestSentWeek    string `json:"digest_sent_week"` // Monday of the last week sent
}

// DigestTarget is a user whose weekly digest is switched on.
type DigestTarget struct {
	UserID   int64
	Username string
	Prefs    Prefs
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (o *sqlOrgs) Prefs(ctx context.Context, userID int64) (Prefs, error) {
	var p Prefs
	var weekends, digest int
	err := o.db.QueryRowContext(ctx, o.q(`SELECT weekly_goal_minutes, weekends_off, timezone, digest_url, digest_enabled, digest_sent_week
		FROM user_prefs WHERE user_id = ?`), userID).
		Scan(&p.WeeklyGoalMinutes, &weekends, &p.Timezone, &p.DigestURL, &digest, &p.DigestSentWeek)
	if errors.Is(err, sql.ErrNoRows) {
		return Prefs{}, nil
	}
	if err == nil {
		p.DigestURL, err = o.box.unseal(labelDigest, userID, p.DigestURL)
	}
	p.WeekendsOff, p.DigestEnabled = weekends == 1, digest == 1
	return p, err
}

func (o *sqlOrgs) SetPrefs(ctx context.Context, userID int64, p Prefs) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, o.q(`DELETE FROM user_prefs WHERE user_id = ?`), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, o.q(`INSERT INTO user_prefs
		(user_id, weekly_goal_minutes, weekends_off, timezone, digest_url, digest_enabled, digest_sent_week)
		VALUES (?, ?, ?, ?, ?, ?, ?)`),
		userID, p.WeeklyGoalMinutes, boolInt(p.WeekendsOff), p.Timezone, o.box.seal(labelDigest, userID, p.DigestURL), boolInt(p.DigestEnabled), p.DigestSentWeek); err != nil {
		return err
	}
	return tx.Commit()
}

func (o *sqlOrgs) DigestDue(ctx context.Context) ([]DigestTarget, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT p.user_id, u.username, p.weekly_goal_minutes, p.weekends_off, p.timezone,
		p.digest_url, p.digest_sent_week
		FROM user_prefs p JOIN users u ON u.id = p.user_id
		WHERE p.digest_enabled = 1 AND p.digest_url <> '' AND `+notSuspended))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DigestTarget
	names := o.box.opener()
	for rows.Next() {
		var t DigestTarget
		var weekends int
		if err := rows.Scan(&t.UserID, &t.Username, &t.Prefs.WeeklyGoalMinutes, &weekends, &t.Prefs.Timezone,
			&t.Prefs.DigestURL, &t.Prefs.DigestSentWeek); err != nil {
			return nil, err
		}
		t.Prefs.WeekendsOff, t.Prefs.DigestEnabled = weekends == 1, true
		names.open(labelDigest, t.UserID, &t.Prefs.DigestURL)
		out = append(out, t)
	}
	return out, errors.Join(rows.Err(), names.err)
}

func (o *sqlOrgs) MarkDigestSent(ctx context.Context, userID int64, week string) error {
	_, err := o.db.ExecContext(ctx, o.q(`UPDATE user_prefs SET digest_sent_week = ? WHERE user_id = ?`), week, userID)
	return err
}

func (o *sqlOrgs) ProjectGoals(ctx context.Context, userID int64) (map[string]int, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT project, weekly_minutes FROM project_goals WHERE user_id = ?`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	names := o.box.opener()
	for rows.Next() {
		var p string
		var m int
		if err := rows.Scan(&p, &m); err != nil {
			return nil, err
		}
		names.open(labelProject, userID, &p)
		out[p] = m
	}
	return out, errors.Join(rows.Err(), names.err)
}

// SetProjectGoal sets a weekly goal for one project; 0 removes it.
func (o *sqlOrgs) SetProjectGoal(ctx context.Context, userID int64, project string, weeklyMinutes int) error {
	project = o.box.seal(labelProject, userID, project)
	if _, err := o.db.ExecContext(ctx, o.q(`DELETE FROM project_goals WHERE user_id = ? AND project = ?`), userID, project); err != nil {
		return err
	}
	if weeklyMinutes <= 0 {
		return nil
	}
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO project_goals (user_id, project, weekly_minutes) VALUES (?, ?, ?)`), userID, project, weeklyMinutes)
	return err
}

// GoalAlerts is the Thursday "behind pace" message's state: whether the user
// turned it off, and the week it last went out.
func (o *sqlOrgs) GoalAlerts(ctx context.Context, userID int64) (off bool, sentWeek string, err error) {
	var n int
	err = o.db.QueryRowContext(ctx, o.q(`SELECT off, sent_week FROM goal_alerts WHERE user_id = ?`), userID).Scan(&n, &sentWeek)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	return n == 1, sentWeek, err
}

func (o *sqlOrgs) SetGoalAlerts(ctx context.Context, userID int64, off bool, sentWeek string) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO goal_alerts (user_id, off, sent_week) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET off = excluded.off, sent_week = excluded.sent_week`), userID, boolInt(off), sentWeek)
	return err
}

// SetTimezone changes only the zone, so it can't undo another change made at
// the same moment.
func (o *sqlOrgs) SetTimezone(ctx context.Context, userID int64, name string) error {
	_, err := o.db.ExecContext(ctx, o.q(`INSERT INTO user_prefs (user_id, timezone) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET timezone = excluded.timezone`), userID, name)
	return err
}
