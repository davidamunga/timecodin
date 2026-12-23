package heartbeat

import (
	"sort"
	"time"
)

// Item is one row of a breakdown (a project, a language, ...).
type Item struct {
	Name         string  `json:"name"`
	TotalSeconds float64 `json:"total_seconds"`
	Percent      float64 `json:"percent"`
	System       string  `json:"system,omitempty"` // machines: the operating system used most on it
}

// DaySummary is one local calendar day of tracked time.
type DaySummary struct {
	Date             string  `json:"date"` // YYYY-MM-DD in the requested timezone
	TotalSeconds     float64 `json:"total_seconds"`
	Projects         []Item  `json:"projects"`
	Languages        []Item  `json:"languages"`
	Editors          []Item  `json:"editors"`
	OperatingSystems []Item  `json:"operating_systems"`
	Categories       []Item  `json:"categories"`
	Machines         []Item  `json:"machines"`
}

// SplitByDay cuts spans at local midnight so a session that crosses midnight
// is counted on both days. The result is keyed by YYYY-MM-DD.
func SplitByDay(spans []Span, loc *time.Location) map[string][]Span {
	out := map[string][]Span{}
	for _, sp := range spans {
		start := unixFloat(sp.Start, loc)
		end := unixFloat(sp.Start+sp.Duration, loc)
		for start.Before(end) {
			next := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, loc)
			cut := end
			if next.Before(end) {
				cut = next
			}
			piece := sp
			piece.Start = float64(start.UnixNano()) / 1e9
			piece.Duration = cut.Sub(start).Seconds()
			day := start.Format("2006-01-02")
			out[day] = append(out[day], piece)
			start = cut
		}
	}
	return out
}

func unixFloat(f float64, loc *time.Location) time.Time {
	sec := int64(f)
	return time.Unix(sec, int64((f-float64(sec))*1e9)).In(loc)
}

// Summarize totals one day of spans along each dimension.
func Summarize(date string, spans []Span) DaySummary {
	s := DaySummary{Date: date}
	proj, lang, ed, osm, cat, mach := map[string]float64{}, map[string]float64{}, map[string]float64{},
		map[string]float64{}, map[string]float64{}, map[string]float64{}
	systems := map[string]map[string]float64{} // machine -> system -> time
	for _, sp := range spans {
		s.TotalSeconds += sp.Duration
		proj[sp.Project] += sp.Duration
		lang[sp.Language] += sp.Duration
		ed[sp.Editor] += sp.Duration
		osm[sp.OS] += sp.Duration
		cat[sp.Category] += sp.Duration
		mach[sp.Machine] += sp.Duration
		if sp.Machine != "" && sp.OS != "" {
			if systems[sp.Machine] == nil {
				systems[sp.Machine] = map[string]float64{}
			}
			systems[sp.Machine][sp.OS] += sp.Duration
		}
	}
	s.Projects, s.Languages, s.Editors = items(proj, s.TotalSeconds), items(lang, s.TotalSeconds), items(ed, s.TotalSeconds)
	s.OperatingSystems, s.Categories, s.Machines = items(osm, s.TotalSeconds), items(cat, s.TotalSeconds), items(mach, s.TotalSeconds)
	for i := range s.Machines {
		if on := systems[s.Machines[i].Name]; len(on) > 0 {
			s.Machines[i].System = items(on, 0)[0].Name
		}
	}
	return s
}

// items turns a name->seconds map into a list sorted by time descending.
// Empty names (unknown project, language, ...) are grouped under "Other".
func items(m map[string]float64, total float64) []Item {
	merged := map[string]float64{}
	for k, v := range m {
		if k == "" {
			k = "Other"
		}
		merged[k] += v
	}
	out := make([]Item, 0, len(merged))
	for k, v := range merged {
		it := Item{Name: k, TotalSeconds: v}
		if total > 0 {
			it.Percent = v / total * 100
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalSeconds != out[j].TotalSeconds {
			return out[i].TotalSeconds > out[j].TotalSeconds
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Summaries returns one DaySummary per local day from startDay to endDay
// inclusive (days with no activity included, so charts have no gaps).
func Summaries(spans []Span, startDay, endDay time.Time, loc *time.Location) []DaySummary {
	byDay := SplitByDay(spans, loc)
	var out []DaySummary
	for d := startDay; !d.After(endDay); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		out = append(out, Summarize(key, byDay[key]))
	}
	return out
}

// Breakdown ranks totals by name, largest first, with each one's share of total.
func Breakdown(m map[string]float64, total float64) []Item { return items(m, total) }

// Lines totals the line changes editors report, split by who made them: an
// AI assistant or the person. Plugins that do not report them add nothing.
type Lines struct {
	AI       int           `json:"ai"`
	Human    int           `json:"human"`
	Days     []LineDay     `json:"days"`
	Projects []LineProject `json:"projects"`
}

type LineDay struct {
	Date  string `json:"date"`
	AI    int    `json:"ai"`
	Human int    `json:"human"`
}

type LineProject struct {
	Name  string `json:"name"`
	AI    int    `json:"ai"`
	Human int    `json:"human"`
}

// CountLines adds up line changes per local day from startDay to endDay.
func CountLines(hbs []Heartbeat, startDay, endDay time.Time, loc *time.Location) Lines {
	idx := map[string]int{}
	var out Lines
	for d := startDay; !d.After(endDay); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		idx[key] = len(out.Days)
		out.Days = append(out.Days, LineDay{Date: key})
	}
	projects := map[string]*LineProject{}
	for _, h := range hbs {
		if h.AILineChange == nil && h.HumanLineChg == nil {
			continue
		}
		i, ok := idx[unixFloat(h.Time, loc).Format("2006-01-02")]
		if !ok {
			continue
		}
		ai, human := 0, 0
		if h.AILineChange != nil && *h.AILineChange > 0 {
			ai = *h.AILineChange
		}
		if h.HumanLineChg != nil && *h.HumanLineChg > 0 {
			human = *h.HumanLineChg
		}
		out.AI += ai
		out.Human += human
		out.Days[i].AI += ai
		out.Days[i].Human += human
		name := h.Project
		if name == "" {
			name = "Other"
		}
		p := projects[name]
		if p == nil {
			p = &LineProject{Name: name}
			projects[name] = p
		}
		p.AI += ai
		p.Human += human
	}
	for _, p := range projects {
		out.Projects = append(out.Projects, *p)
	}
	sort.Slice(out.Projects, func(i, j int) bool {
		a, b := out.Projects[i], out.Projects[j]
		if a.AI+a.Human != b.AI+b.Human {
			return a.AI+a.Human > b.AI+b.Human
		}
		return a.Name < b.Name
	})
	return out
}
