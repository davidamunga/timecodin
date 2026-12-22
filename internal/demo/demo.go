// Package demo seeds a ready-to-explore account so a visitor can try TimeCodin
// without installing an editor plugin: a demo user with a password, three
// teammates, a shared organization with teams and folders, and about a year
// of coding activity for each of them.
//
// Seeding is idempotent and can run on every start. Activity is generated
// deterministically per user and day, so a restart only adds the heartbeats
// that fell between the last one stored and now: the demo never goes stale.
package demo

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	// Username and Password are the shared demo credentials. They are public
	// by design; the API keeps the demo account read-only.
	Username = "demo"
	Password = "demo1234"
	// OrgSlug is the shared organization the demo user owns.
	OrgSlug = "acme"
	orgName = "Acme Labs"

	historyDays = 365
	step        = 150.0 // seconds between heartbeats while "typing"
)

// profile shapes one person's habits.
type profile struct {
	username string
	name     string
	country  string
	bio      string
	projects []string
	weights  []int // relative time per project
	langs    map[string][]string
	editor   string
	machine  string
	os       string
	weekday  float64 // chance of coding on a weekday
	weekend  float64
	hours    float64 // typical hours on a coding day
	start    int     // usual start hour (local time)
}

var people = []profile{
	{
		username: Username, name: "Demo", country: "KE", bio: "Building a time tracker, and tracking the time it takes.",
		projects: []string{"timecodin", "website", "api-gateway", "dotfiles"},
		weights:  []int{5, 3, 2, 1},
		langs: map[string][]string{
			"timecodin": {"Go", "Go", "TypeScript", "SQL"}, "website": {"TypeScript", "TypeScript", "CSS", "Markdown"},
			"api-gateway": {"Go", "YAML"}, "dotfiles": {"Lua", "Bash"},
		},
		editor: "neovim", machine: "mbp-14", os: "Mac", weekday: 0.9, weekend: 0.35, hours: 4.5, start: 9,
	},
	{
		username: "ada", name: "Ada", country: "GB", bio: "Notes in the margins, programs in the notes.",
		projects: []string{"api-gateway", "timecodin", "billing"},
		weights:  []int{4, 3, 3},
		langs: map[string][]string{
			"api-gateway": {"Go", "Go", "YAML"}, "timecodin": {"Go", "SQL"}, "billing": {"Python", "Python", "SQL"},
		},
		editor: "vscode", machine: "thinkpad", os: "Linux", weekday: 0.92, weekend: 0.2, hours: 5.5, start: 8,
	},
	{
		username: "grace", name: "Grace", country: "US", bio: "Compilers before breakfast.",
		projects: []string{"website", "design-system", "billing"},
		weights:  []int{4, 4, 1},
		langs: map[string][]string{
			"website": {"TypeScript", "TypeScript", "CSS"}, "design-system": {"TypeScript", "CSS", "MDX"}, "billing": {"Python"},
		},
		editor: "vscode", machine: "imac", os: "Mac", weekday: 0.85, weekend: 0.25, hours: 5, start: 10,
	},
	{
		username: "linus", name: "Linus", country: "FI",
		projects: []string{"infra", "api-gateway", "dotfiles"},
		weights:  []int{5, 2, 1},
		langs: map[string][]string{
			"infra": {"HCL", "YAML", "Bash"}, "api-gateway": {"Go"}, "dotfiles": {"Lua", "Bash"},
		},
		editor: "goland", machine: "workstation", os: "Linux", weekday: 0.8, weekend: 0.45, hours: 3.5, start: 13,
	},
}

// Seed creates or tops up the demo. It is safe to call on every start.
func Seed(ctx context.Context, st store.Store, now time.Time) error {
	users := make(map[string]store.User, len(people))
	for _, p := range people {
		u, err := ensureUser(ctx, st, p.username)
		if err != nil {
			return fmt.Errorf("demo user %s: %w", p.username, err)
		}
		users[p.username] = u
	}

	// Only the demo user can sign in with a password; teammates exist to fill
	// the leaderboard. Re-set it each start so the documented password works.
	hash, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := st.SetPassword(ctx, users[Username].ID, string(hash)); err != nil {
		return err
	}

	// The demo shows off the public profile and badge too.
	for _, p := range people {
		if err := st.SetProfile(ctx, users[p.username].ID, store.Profile{Public: true, ShowProjects: p.username == Username,
			DisplayName: p.name, Bio: p.bio, Country: p.country, Leaderboard: true}); err != nil {
			return err
		}
	}
	if err := ensureGroup(ctx, st, users); err != nil {
		return fmt.Errorf("demo group: %w", err)
	}
	// A weekly goal and weekends off, so the goal ring and streak have something to show.
	if err := st.SetPrefs(ctx, users[Username].ID, store.Prefs{WeeklyGoalMinutes: 20 * 60, WeekendsOff: true}); err != nil {
		return err
	}
	if err := st.SetProjectGoal(ctx, users[Username].ID, "timecodin", 6*60); err != nil {
		return err
	}

	if err := ensureOrg(ctx, st, users); err != nil {
		return fmt.Errorf("demo org: %w", err)
	}

	for _, p := range people {
		if err := topUp(ctx, st, users[p.username], p, now); err != nil {
			return fmt.Errorf("demo activity for %s: %w", p.username, err)
		}
	}
	// Everyone but linus uses a coding agent, so the team view has a mix.
	for _, p := range people[:3] {
		if err := seedAgents(ctx, st, users[p.username], p, now); err != nil {
			return fmt.Errorf("demo agents for %s: %w", p.username, err)
		}
	}
	return nil
}

const agentDays = 60

// seedAgents gives the demo user a coding agent: prompts during their own
// working blocks, some running on after they stop. Stored events are
// skipped, so this is safe on every start; a turn still running at now is
// left open, so the Agents page has something working.
func seedAgents(ctx context.Context, st store.Store, u store.User, p profile, now time.Time) error {
	for day := midnight(now).AddDate(0, 0, -agentDays); !day.After(now); day = day.AddDate(0, 0, 1) {
		hbs := generateDay(p, day)
		if len(hbs) == 0 {
			continue
		}
		seed := fnv.New64a()
		fmt.Fprintf(seed, "agents/%s/%s", p.username, day.Format(time.DateOnly))
		r := rand.New(rand.NewPCG(seed.Sum64(), 0xa6e7))
		var totals = map[string]store.AgentTotals{}
		n := 3 + r.IntN(8)
		for i := 0; i < n; i++ {
			h := hbs[r.IntN(len(hbs))]
			agent, model := "claude-code", "claude-opus-5-5"
			switch k := r.IntN(10); {
			case k == 0:
				model = "claude-haiku-5-5"
			case k < 3:
				model = "claude-sonnet-5-5"
			case k == 9:
				agent, model = "cursor", "claude-sonnet-5-5"
			}
			session := fmt.Sprintf("demo-%s-%s-%d", day.Format(time.DateOnly), agent, i)
			start := h.Time + float64(r.IntN(120))
			// Mostly short turns, now and then a long unattended run.
			length := float64(90 + r.IntN(900))
			if r.IntN(8) == 0 {
				length = float64(1800 + r.IntN(3600))
			}
			if start > float64(now.Unix()) {
				continue
			}
			ev := store.AgentEvent{Agent: agent, Session: session, Kind: "prompt", Time: start, Project: h.Project, Branch: h.Branch}
			tot := totals[session]
			ev.Totals = tot
			if _, err := st.InsertAgentEvent(ctx, u.ID, ev); err != nil {
				return err
			}
			end := start + length
			if end > float64(now.Unix()) {
				continue // still working
			}
			scale := length / 600
			use := store.AgentUsage{
				Input:      int64(float64(2000+r.IntN(15000)) * scale),
				Output:     int64(float64(3000+r.IntN(30000)) * scale),
				CacheWrite: int64(float64(20000+r.IntN(120000)) * scale),
				CacheRead:  int64(float64(200000+r.IntN(2500000)) * scale),
			}
			tools := int64(float64(4+r.IntN(30)) * scale)
			if tot.Usage == nil {
				tot.Usage = map[string]store.AgentUsage{}
			}
			pu := tot.Usage[model]
			tot.Usage[model] = store.AgentUsage{Input: pu.Input + use.Input, Output: pu.Output + use.Output, CacheWrite: pu.CacheWrite + use.CacheWrite, CacheRead: pu.CacheRead + use.CacheRead}
			tot.Tools += tools
			totals[session] = tot
			stop := store.AgentEvent{Agent: agent, Session: session, Kind: "stop", Time: end, Project: h.Project, Branch: h.Branch,
				Tools: tools, Usage: map[string]store.AgentUsage{model: use}, Totals: tot}
			if _, err := st.InsertAgentEvent(ctx, u.ID, stop); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureUser(ctx context.Context, st store.Store, name string) (store.User, error) {
	if u, _, err := st.UserForLogin(ctx, name); err == nil {
		return u, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.User{}, err
	}
	u, _, err := st.CreateUser(ctx, name)
	if err != nil {
		return store.User{}, err
	}
	_, err = st.EnsurePersonalOrg(ctx, u)
	return u, err
}

// ensureOrg builds the shared organization once. If it already exists it is
// left as it is.
func ensureOrg(ctx context.Context, st store.Store, users map[string]store.User) error {
	if _, err := st.OrgBySlug(ctx, OrgSlug); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	org, err := st.CreateOrg(ctx, users[Username], OrgSlug, orgName)
	if err != nil {
		return err
	}
	roles := map[string]store.Role{"ada": store.RoleAdmin, "grace": store.RoleMember, "linus": store.RoleMember}
	for name, role := range roles {
		if err := st.AddMember(ctx, org.ID, users[name].ID, role); err != nil {
			return err
		}
	}

	teams := []struct {
		slug, name, desc string
		members          map[string]string
	}{
		{"platform", "Platform", "APIs, billing and the infrastructure under them.",
			map[string]string{Username: "lead", "ada": "member", "linus": "member"}},
		{"web", "Web", "The marketing site and the design system.",
			map[string]string{"grace": "lead", Username: "member"}},
	}
	for _, t := range teams {
		team, err := st.CreateTeam(ctx, org.ID, t.slug, t.name, t.desc)
		if err != nil {
			return err
		}
		for name, role := range t.members {
			if err := st.AddTeamMember(ctx, team.ID, users[name].ID, role); err != nil {
				return err
			}
		}
	}

	folders := []struct {
		name, color string
		projects    []string
	}{
		{"Product", "ink", []string{"timecodin", "website", "design-system"}},
		{"Backend", "slate", []string{"api-gateway", "billing"}},
		{"Ops", "moss", []string{"infra", "dotfiles"}},
	}
	for _, f := range folders {
		folder, err := st.CreateFolder(ctx, org.ID, nil, f.name, f.color)
		if err != nil {
			return err
		}
		if err := st.SetFolderProjects(ctx, org.ID, folder.ID, f.projects); err != nil {
			return err
		}
	}
	return nil
}

// topUp inserts the generated heartbeats newer than the user's latest stored
// one, from at most a year ago up to now.
func topUp(ctx context.Context, st store.Store, u store.User, p profile, now time.Time) error {
	first := midnight(now).AddDate(0, 0, -historyDays)
	from := float64(first.Unix())
	existing, err := st.Heartbeats(ctx, u.ID, from, float64(now.Unix())+1)
	if err != nil {
		return err
	}
	if n := len(existing); n > 0 {
		from = existing[n-1].Time
	}

	var batch []heartbeat.Heartbeat
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, _, err := st.InsertHeartbeats(ctx, u.ID, batch)
		batch = batch[:0]
		return err
	}
	for day := midnight(time.Unix(int64(from), 0).In(now.Location())); !day.After(now); day = day.AddDate(0, 0, 1) {
		for _, h := range generateDay(p, day) {
			if h.Time <= from || h.Time > float64(now.Unix()) {
				continue
			}
			batch = append(batch, h)
			if len(batch) == 500 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	return flush()
}

// generateDay returns the same heartbeats for a person and day every time.
func generateDay(p profile, day time.Time) []heartbeat.Heartbeat {
	seed := fnv.New64a()
	fmt.Fprintf(seed, "%s/%s", p.username, day.Format(time.DateOnly))
	r := rand.New(rand.NewPCG(seed.Sum64(), 0x5eed))

	chance := p.weekday
	if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
		chance = p.weekend
	}
	// A slow seasonal swing so the year view has shape, plus a quiet break in
	// late December.
	season := 0.8 + 0.25*float64((day.YearDay()*7/365)%3)
	if day.Month() == time.December && day.Day() >= 23 {
		chance *= 0.25
	}
	if r.Float64() > chance {
		return nil
	}

	total := p.hours * season * (0.45 + r.Float64()*0.9) * 3600 // seconds to cover today
	var out []heartbeat.Heartbeat
	cursor := day.Add(time.Duration(p.start)*time.Hour + time.Duration(r.IntN(90))*time.Minute)
	for total > 600 {
		length := min(total, float64(40+r.IntN(110))*60)
		project := pick(r, p.projects, p.weights)
		branch := branchFor(project, day, r)
		end := cursor.Add(time.Duration(length) * time.Second)
		// Some blocks change project partway, as real days do.
		switchAt, next := end, project
		if r.IntN(3) == 0 {
			switchAt = cursor.Add(time.Duration(length*(0.35+r.Float64()*0.3)) * time.Second)
			next = pick(r, p.projects, p.weights)
		}
		for t := cursor; t.Before(end); t = t.Add(time.Duration(step*(0.6+r.Float64()*0.8)) * time.Second) {
			proj, br := project, branch
			if !t.Before(switchAt) {
				proj = next
				if next != project {
					br = branchFor(next, day, r)
				}
			}
			// Now and then a glance at another project, back within a minute.
			if r.IntN(160) == 0 {
				proj, br = pick(r, p.projects, p.weights), "main"
			}
			langs := p.langs[proj]
			lang := langs[r.IntN(len(langs))]
			hb := heartbeat.Heartbeat{
				Entity:   fmt.Sprintf("/home/%s/src/%s/%s", p.username, proj, fileFor(lang, r)),
				Type:     "file",
				Category: "coding",
				Time:     float64(t.UnixMilli()) / 1000,
				Project:  proj,
				Branch:   br,
				Language: lang,
				IsWrite:  r.IntN(4) == 0,
				Machine:  p.machine,
				Editor:   p.editor,
				OS:       p.os,
			}
			// Saves report line changes, as newer plugins do, some from an assistant.
			if hb.IsWrite {
				human, ai := r.IntN(12), 0
				if r.IntN(3) == 0 {
					ai = 4 + r.IntN(30)
				}
				hb.HumanLineChg, hb.AILineChange = &human, &ai
			}
			out = append(out, hb)
		}
		total -= length
		cursor = end.Add(time.Duration(20+r.IntN(70)) * time.Minute) // a break longer than the idle timeout
		if cursor.Day() != day.Day() {
			break
		}
	}
	return out
}

func pick(r *rand.Rand, items []string, weights []int) string {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	n := r.IntN(sum)
	for i, w := range weights {
		if n < w {
			return items[i]
		}
		n -= w
	}
	return items[len(items)-1]
}

var extensions = map[string]string{
	"Go": "go", "TypeScript": "ts", "SQL": "sql", "CSS": "css", "Markdown": "md", "YAML": "yaml",
	"Lua": "lua", "Bash": "sh", "Python": "py", "MDX": "mdx", "HCL": "tf",
}

// demoDirs gives each language a few plausible folders, weighted toward the
// first, so a project's file map has real structure.
var demoDirs = map[string][]string{
	"Go":         {"internal/api", "internal/api", "internal/store", "internal/heartbeat", "cmd/server"},
	"TypeScript": {"web/src/routes", "web/src/routes", "web/src/components", "web/src/lib"},
	"CSS":        {"web/src/styles", "web/src/components"},
	"SQL":        {"migrations", "internal/store/queries"},
	"YAML":       {"deploy", ".github/workflows"},
	"Markdown":   {"docs", ""},
	"Lua":        {"nvim/lua", "nvim/lua/plugins"},
	"Bash":       {"scripts", "bin"},
}

func fileFor(lang string, r *rand.Rand) string {
	names := []string{"main", "server", "handler", "store", "index", "config", "util", "routes"}
	name := fmt.Sprintf("%s.%s", names[r.IntN(len(names))], extensions[lang])
	if dirs := demoDirs[lang]; len(dirs) > 0 {
		if d := dirs[r.IntN(len(dirs))]; d != "" {
			return d + "/" + name
		}
	}
	return name
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

var featureNames = []string{"auth-refresh", "rate-limits", "search-index", "billing-v2", "dark-mode", "onboarding", "perf-pass", "api-cleanup", "fix-timezones", "export-csv", "cache-layer", "flaky-tests"}

// branchFor picks a branch for a block of work: main about half the time,
// otherwise one of two feature branches open around this day. Each feature
// branch lives about ten days, so the lifelines overlap like real work.
func branchFor(project string, day time.Time, r *rand.Rand) string {
	if r.IntN(2) == 0 {
		return "main"
	}
	h := fnv.New32a()
	h.Write([]byte(project))
	base := int(h.Sum32() % uint32(len(featureNames)))
	n := int(day.Unix()/86400) + base*3
	slot := n / 10
	if r.IntN(3) == 0 {
		slot = (n + 5) / 10 // the other branch, offset by half a life
		return featureNames[(base+slot*5+1)%len(featureNames)]
	}
	return featureNames[(base+slot*5)%len(featureNames)]
}

// ensureGroup makes a public group with everyone in it, once.
func ensureGroup(ctx context.Context, st store.Store, users map[string]store.User) error {
	g, err := st.GroupBySlug(ctx, "early-commits")
	if errors.Is(err, store.ErrNotFound) {
		g, err = st.CreateGroup(ctx, users["ada"].ID, store.Group{Slug: "early-commits", Name: "Early commits", Description: "People who like to start the day in the editor."})
	}
	if err != nil {
		return err
	}
	for _, p := range people {
		if err := st.JoinGroup(ctx, g.ID, users[p.username].ID); err != nil {
			return err
		}
	}
	return nil
}
