package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// AgentUsage is token use for one model.
type AgentUsage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheWrite int64 `json:"cache_write"`
	CacheRead  int64 `json:"cache_read"`
}

func (u AgentUsage) Total() int64 { return u.Input + u.Output + u.CacheWrite + u.CacheRead }

// AgentTotals is what an agent reports about a whole session so far: tool
// calls, tokens by model and, when the agent knows it, cost in US dollars.
type AgentTotals struct {
	Tools int64                 `json:"tools"`
	Usage map[string]AgentUsage `json:"usage,omitempty"`
	Cost  float64               `json:"cost,omitempty"`
}

// AgentEvent is one moment in a coding agent's session: a prompt sent to
// it, the agent stopping, or the session ending. Tools, Usage and Cost are
// what changed since the session's previous event; Totals is the running
// total the agent reported, kept so the next event can be compared to it.
type AgentEvent struct {
	Agent   string                `json:"agent"`
	Session string                `json:"session"`
	Kind    string                `json:"event"`
	Time    float64               `json:"time"`
	Project string                `json:"project,omitempty"`
	Branch  string                `json:"branch,omitempty"`
	Tools   int64                 `json:"tools,omitempty"`
	Usage   map[string]AgentUsage `json:"usage,omitempty"`
	Cost    float64               `json:"cost,omitempty"`
	Totals  AgentTotals           `json:"totals"`
}

// RecordAgentEvent stores an event whose totals are the session's running
// totals, working out what changed since the session's previous event. A
// nil reported Usage, Tools or Cost means "not reported": the previous
// value carries over. It returns false when the event was already stored.
func (o *sqlOrgs) RecordAgentEvent(ctx context.Context, userID int64, e AgentEvent, tools *int64, cost *float64) (bool, error) {
	var prevJSON string
	err := o.db.QueryRowContext(ctx, o.q(`SELECT totals FROM agent_events WHERE user_id = ? AND agent = ? AND session = ? AND time <= ?
		ORDER BY time DESC, id DESC LIMIT 1`), userID, e.Agent, e.Session, e.Time).Scan(&prevJSON)
	var prev AgentTotals
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	default:
		_ = json.Unmarshal([]byte(prevJSON), &prev)
	}

	cur := prev
	if tools != nil {
		cur.Tools = *tools
	}
	if cost != nil {
		cur.Cost = *cost
	}
	if e.Usage != nil {
		cur.Usage = e.Usage
	}
	e.Totals = cur
	e.Tools = max(0, cur.Tools-prev.Tools)
	e.Cost = max(0, cur.Cost-prev.Cost)
	e.Usage = nil
	for model, u := range cur.Usage {
		p := prev.Usage[model]
		d := AgentUsage{max(0, u.Input-p.Input), max(0, u.Output-p.Output), max(0, u.CacheWrite-p.CacheWrite), max(0, u.CacheRead-p.CacheRead)}
		if d.Total() > 0 {
			if e.Usage == nil {
				e.Usage = map[string]AgentUsage{}
			}
			e.Usage[model] = d
		}
	}
	return o.InsertAgentEvent(ctx, userID, e)
}

// InsertAgentEvent stores an event as given, for imports. It returns false
// when the same agent, session, kind and time is already stored.
func (o *sqlOrgs) InsertAgentEvent(ctx context.Context, userID int64, e AgentEvent) (bool, error) {
	usage, _ := json.Marshal(e.Usage)
	if e.Usage == nil {
		usage = []byte("{}")
	}
	totals, _ := json.Marshal(e.Totals)
	res, err := o.db.ExecContext(ctx, o.q(`INSERT INTO agent_events (user_id, agent, session, kind, time, project, branch, tools, usage, cost, totals, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`),
		userID, e.Agent, e.Session, e.Kind, e.Time, o.box.seal(labelProject, userID, e.Project), o.box.seal(labelBranch, userID, e.Branch), e.Tools, string(usage), e.Cost, string(totals), time.Now().Unix())
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AgentEvents returns events in [from, to), ordered by session then time.
func (o *sqlOrgs) AgentEvents(ctx context.Context, userID int64, from, to float64) ([]AgentEvent, error) {
	rows, err := o.db.QueryContext(ctx, o.q(`SELECT agent, session, kind, time, project, branch, tools, usage, cost, totals FROM agent_events
		WHERE user_id = ? AND time >= ? AND time < ? ORDER BY agent, session, time, id`), userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentEvent{}
	names := o.box.opener()
	for rows.Next() {
		var e AgentEvent
		var usage, totals string
		if err := rows.Scan(&e.Agent, &e.Session, &e.Kind, &e.Time, &e.Project, &e.Branch, &e.Tools, &usage, &e.Cost, &totals); err != nil {
			return nil, err
		}
		names.open(labelProject, userID, &e.Project)
		names.open(labelBranch, userID, &e.Branch)
		_ = json.Unmarshal([]byte(usage), &e.Usage)
		if len(e.Usage) == 0 {
			e.Usage = nil
		}
		_ = json.Unmarshal([]byte(totals), &e.Totals)
		out = append(out, e)
	}
	return out, errors.Join(rows.Err(), names.err)
}
