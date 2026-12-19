package heartbeat

import "sort"

// DefaultTimeout is the longest gap between two heartbeats that still counts
// as continuous work.
const DefaultTimeout = 15 * 60.0 // seconds

// Span is a slice of tracked time attributed to the dimensions of the
// heartbeat that started it.
type Span struct {
	Start    float64
	Duration float64
	Project  string
	Branch   string
	Language string
	Editor   string
	OS       string
	Category string
	Machine  string
	Entity   string
}

// Duration is a contiguous span of tracked time on one project.
type Duration struct {
	Project  string  `json:"project"`
	Start    float64 `json:"time"`
	Duration float64 `json:"duration"`
}

// ComputeSpans is the core time-accounting rule:
//   - heartbeats are ordered by time;
//   - each heartbeat contributes min(gap to the next heartbeat, timeout) and
//     that time is attributed to the heartbeat's own project, language, etc.;
//   - because a span ends at the next heartbeat, a project change cuts the
//     previous project's time automatically and nothing is double counted;
//   - the final heartbeat contributes nothing (nothing follows it to bound it).
//
// timeout <= 0 selects DefaultTimeout.
func ComputeSpans(hbs []Heartbeat, timeout float64) []Span {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	sorted := append([]Heartbeat(nil), hbs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Time < sorted[j].Time })

	var out []Span
	for i := 0; i+1 < len(sorted); i++ {
		cur := sorted[i]
		d := sorted[i+1].Time - cur.Time
		if d > timeout {
			d = timeout
		}
		if d <= 0 {
			continue
		}
		out = append(out, Span{
			Start: cur.Time, Duration: d, Project: cur.Project, Branch: cur.Branch,
			Language: cur.Language, Editor: cur.Editor, OS: cur.OS, Category: cur.Category,
			Machine: cur.Machine, Entity: cur.Entity,
		})
	}
	return out
}

// ComputeDurations merges consecutive spans on the same project into
// durations, the shape served by the durations endpoint.
func ComputeDurations(hbs []Heartbeat, timeout float64) []Duration {
	var out []Duration
	for _, sp := range ComputeSpans(hbs, timeout) {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.Project == sp.Project && last.Start+last.Duration >= sp.Start-1e-6 {
				last.Duration = sp.Start + sp.Duration - last.Start
				continue
			}
		}
		out = append(out, Duration{Project: sp.Project, Start: sp.Start, Duration: sp.Duration})
	}
	return out
}

// Total sums duration seconds.
func Total(ds []Duration) float64 {
	var t float64
	for _, d := range ds {
		t += d.Duration
	}
	return t
}
