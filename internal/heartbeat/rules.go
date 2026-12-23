package heartbeat

import (
	"errors"
	"regexp"
	"sort"
	"strings"
)

// Rule kinds. Rules are applied when time is read, never to stored
// heartbeats, so removing a rule brings the original data back.
const (
	RuleRename        = "rename"         // project matching Match is shown as Target
	RuleIgnoreProject = "ignore_project" // time on a project matching Match is hidden
	RuleIgnorePath    = "ignore_path"    // time on files matching Match is hidden
)

// CategoryManual marks spans that came from a manual time entry.
const CategoryManual = "manual"

type Rule struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Match  string `json:"match"`
	Target string `json:"target,omitempty"`
}

// CheckRule reports what is wrong with a rule, in words for the person.
func CheckRule(r Rule) error {
	r.Match, r.Target = strings.TrimSpace(r.Match), strings.TrimSpace(r.Target)
	if r.Match == "" || len(r.Match) > 300 {
		return errors.New("enter a project name or pattern")
	}
	switch r.Kind {
	case RuleRename:
		if r.Target == "" || len(r.Target) > 200 {
			return errors.New("enter the name to show instead")
		}
		if strings.EqualFold(r.Match, r.Target) {
			return errors.New("the new name is the same as the old one")
		}
	case RuleIgnoreProject, RuleIgnorePath:
	default:
		return errors.New("unknown rule kind")
	}
	if strings.Trim(r.Match, "*/ ") == "" {
		return errors.New("that pattern would match everything")
	}
	return nil
}

type compiled struct {
	Rule
	re *regexp.Regexp
}

// Rules is a compiled rule set; the zero value and nil apply no rules.
type Rules struct {
	rename, ignoreProject, ignorePath []compiled
}

// CompileRules builds a rule set, skipping rules that no longer validate.
func CompileRules(rules []Rule) *Rules {
	rs := &Rules{}
	for _, r := range rules {
		if CheckRule(r) != nil {
			continue
		}
		r.Match, r.Target = strings.TrimSpace(r.Match), strings.TrimSpace(r.Target)
		switch r.Kind {
		case RuleRename:
			rs.rename = append(rs.rename, compiled{r, projectGlob(r.Match)})
		case RuleIgnoreProject:
			rs.ignoreProject = append(rs.ignoreProject, compiled{r, projectGlob(r.Match)})
		case RuleIgnorePath:
			rs.ignorePath = append(rs.ignorePath, compiled{r, pathGlob(r.Match)})
		}
	}
	return rs
}

func (rs *Rules) empty() bool {
	return rs == nil || len(rs.rename)+len(rs.ignoreProject)+len(rs.ignorePath) == 0
}

// Project returns the name a project is shown as, and false when its time
// is hidden. A hide rule matches either the original or the new name.
func (rs *Rules) Project(name string) (string, bool) {
	if rs.empty() || name == "" {
		return name, true
	}
	shown := name
	for _, r := range rs.rename {
		if r.re.MatchString(name) {
			shown = r.Target
			break
		}
	}
	for _, r := range rs.ignoreProject {
		if r.re.MatchString(name) || r.re.MatchString(shown) {
			return shown, false
		}
	}
	return shown, true
}

// Path reports whether time on this file is kept.
func (rs *Rules) Path(entity string) bool {
	if rs.empty() || entity == "" {
		return true
	}
	e := strings.ReplaceAll(entity, "\\", "/")
	for _, r := range rs.ignorePath {
		if r.re.MatchString(e) {
			return false
		}
	}
	return true
}

// FullPath reports whether a file is named from the top of the disk, as
// WakaTime's plugins do, and not from its project's folder.
func FullPath(entity string) bool {
	return strings.HasPrefix(entity, "/") || strings.HasPrefix(entity, "\\") || len(entity) > 2 && entity[1] == ':'
}

// Apply returns the heartbeats with projects renamed and hidden ones removed.
// The input is not modified.
func (rs *Rules) Apply(hbs []Heartbeat) []Heartbeat {
	if rs.empty() {
		return hbs
	}
	out := make([]Heartbeat, 0, len(hbs))
	for _, h := range hbs {
		p, ok := rs.Project(h.Project)
		if !ok || !rs.Path(h.Entity) || !FullPath(h.Entity) && !rs.Path(h.Project+"/"+h.Entity) {
			continue
		}
		h.Project = p
		out = append(out, h)
	}
	return out
}

// Matches counts how many of the given project names a rule touches, for
// showing its effect before and after it is saved.
func (r Rule) Matches(projects []string) []string {
	if r.Kind == RuleIgnorePath || CheckRule(r) != nil {
		return nil
	}
	re := projectGlob(strings.TrimSpace(r.Match))
	var out []string
	for _, p := range projects {
		if re.MatchString(p) {
			out = append(out, p)
		}
	}
	return out
}

// projectGlob matches a whole project name, case-insensitively, where * is
// any run of characters and ? is one character.
func projectGlob(pattern string) *regexp.Regexp {
	return regexp.MustCompile("(?i)^" + globBody(pattern, ".*", ".") + "$")
}

// pathGlob matches file paths: * stays within a folder, ** crosses folders.
// A pattern that does not start with / matches at any depth, so
// "node_modules/**" catches every node_modules folder.
func pathGlob(pattern string) *regexp.Regexp {
	p := strings.ReplaceAll(pattern, "\\", "/")
	prefix := "^"
	if !strings.HasPrefix(p, "/") {
		prefix = "(^|/)"
	}
	if strings.HasSuffix(p, "/") {
		p += "**" // "vendor/" means everything inside it
	}
	return regexp.MustCompile(prefix + globBody(p, "[^/]*", "[^/]") + "$")
}

func globBody(pattern, star, one string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					b.WriteString("(.*/)?") // "**/" may also match nothing
				} else {
					b.WriteString(".*")
				}
				continue
			}
			b.WriteString(star)
		case '?':
			b.WriteString(one)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// Overlay adds manual spans to tracked spans. Where they overlap, the manual
// entry wins and the tracked time under it is cut away, so nothing counts
// twice. tracked must be sorted by start, and the result is too.
func Overlay(tracked, manual []Span) []Span {
	if len(manual) == 0 {
		return tracked
	}
	ms := append([]Span(nil), manual...)
	sort.Slice(ms, func(i, j int) bool { return ms[i].Start < ms[j].Start })
	out := make([]Span, 0, len(tracked)+len(ms))
	past := 0 // entries that ended before this span, and so before every later one
	for _, sp := range tracked {
		for past < len(ms) && ms[past].Start+ms[past].Duration <= sp.Start {
			past++
		}
		if past == len(ms) || ms[past].Start >= sp.Start+sp.Duration {
			out = append(out, sp)
			continue
		}
		pieces := []Span{sp}
		for _, m := range ms[past:] {
			if m.Start >= sp.Start+sp.Duration {
				break
			}
			mEnd := m.Start + m.Duration
			var next []Span
			for _, p := range pieces {
				pEnd := p.Start + p.Duration
				if mEnd <= p.Start || m.Start >= pEnd {
					next = append(next, p)
					continue
				}
				if m.Start > p.Start {
					left := p
					left.Duration = m.Start - p.Start
					next = append(next, left)
				}
				if mEnd < pEnd {
					right := p
					right.Start, right.Duration = mEnd, pEnd-mEnd
					next = append(next, right)
				}
			}
			pieces = next
		}
		out = append(out, pieces...)
	}
	out = append(out, ms...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}
