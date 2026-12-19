package heartbeat

import (
	"sort"
	"strings"
)

// Node is a directory or file with the time spent in it, for a treemap.
type Node struct {
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Seconds  float64 `json:"seconds"`
	Children []*Node `json:"children,omitempty"`
	Rest     int     `json:"rest,omitempty"` // small entries folded into "other"
}

// FileTree turns path → seconds into a tree. Each directory keeps its
// largest children; the rest are folded into one "other" entry so the map
// stays readable. Single-child directory chains are collapsed ("src/app").
func FileTree(files map[string]float64, maxChildren int) *Node {
	root := &Node{Name: "", Path: ""}
	for p, secs := range files {
		p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
		if p == "" || secs <= 0 {
			continue
		}
		cur := root
		cur.Seconds += secs
		parts := strings.Split(p, "/")
		for i, part := range parts {
			var next *Node
			for _, c := range cur.Children {
				if c.Name == part {
					next = c
					break
				}
			}
			if next == nil {
				next = &Node{Name: part, Path: strings.Join(parts[:i+1], "/")}
				cur.Children = append(cur.Children, next)
			}
			next.Seconds += secs
			cur = next
		}
	}
	prune(root, maxChildren)
	return root
}

func prune(n *Node, maxChildren int) {
	// Collapse a chain like src → app into one node "src/app".
	for len(n.Children) == 1 && len(n.Children[0].Children) > 0 && n.Path != "" {
		c := n.Children[0]
		n.Name, n.Path, n.Children = n.Name+"/"+c.Name, c.Path, c.Children
	}
	sort.Slice(n.Children, func(i, j int) bool {
		if n.Children[i].Seconds != n.Children[j].Seconds {
			return n.Children[i].Seconds > n.Children[j].Seconds
		}
		return n.Children[i].Name < n.Children[j].Name
	})
	if len(n.Children) > maxChildren {
		rest := &Node{Name: "other", Path: n.Path + "/…"}
		for _, c := range n.Children[maxChildren-1:] {
			rest.Seconds += c.Seconds
			rest.Rest++
		}
		n.Children = append(n.Children[:maxChildren-1], rest)
	}
	for _, c := range n.Children {
		prune(c, maxChildren)
	}
}
