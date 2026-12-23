package api

import "sort"

// branchWork is what one branch took: the time people coded on it, the time
// their agents worked on it, and what those agents' tokens cost.
type branchWork struct {
	Name  string  `json:"name"`
	You   float64 `json:"you_seconds"`
	Agent float64 `json:"agent_seconds"`
	Turns int     `json:"turns"`
	Cost  float64 `json:"cost"`
	// Tokens from models without a known price, which Cost leaves out.
	Unpriced int64 `json:"unpriced_tokens"`
}

type branchWorks map[string]*branchWork

func (b branchWorks) of(name string) *branchWork {
	if name == "" {
		name = "Other" // as in every other breakdown
	}
	w := b[name]
	if w == nil {
		w = &branchWork{Name: name}
		b[name] = w
	}
	return w
}

// addTurns adds one person's agents on a project, within [lo, hi). Agents
// running side by side on a branch count once.
func (b branchWorks) addTurns(turns []agentTurn, project string, lo, hi float64) {
	busy := map[*branchWork][]iv{}
	for _, t := range turns {
		if t.Project != project {
			continue
		}
		w := b.of(t.Branch)
		cost, unpriced := t.cost()
		w.Cost += cost
		w.Unpriced += unpriced
		if t.Prompted {
			w.Turns++
		}
		busy[w] = append(busy[w], iv{t.Start, t.End})
	}
	for w, xs := range busy {
		w.Agent += clipLen(mergeIv(xs), lo, hi)
	}
}

// list is every branch, the most expensive first, or nothing when no agent
// worked on the project: the time by branch then says it all.
func (b branchWorks) list() []branchWork {
	out := make([]branchWork, 0, len(b))
	agents := false
	for _, w := range b {
		agents = agents || w.Turns > 0 || w.Cost > 0 || w.Unpriced > 0
		out = append(out, *w)
	}
	if !agents {
		return []branchWork{}
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.Cost != y.Cost {
			return x.Cost > y.Cost
		}
		if x.You+x.Agent != y.You+y.Agent {
			return x.You+x.Agent > y.You+y.Agent
		}
		return x.Name < y.Name
	})
	return out
}
