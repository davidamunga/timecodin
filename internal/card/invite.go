package card

import "strings"

// Invite asks someone to join a group.
type Invite struct {
	Name    string
	About   string // what the group is for, in its owner's words
	Size    string
	Address string
}

// PNG draws the invite.
func (c Invite) PNG() ([]byte, error) { return render(c.paint) }

func (c Invite) paint(p *painter) {
	const (
		inner = Width - 2*margin
		foot  = 498
	)
	p.wordmark(margin, 58, 40)

	// The name stands between braces, as it does on the page.
	const brace, gap = 34, 30
	name, size := p.fit(c.Name, bold, 120, 56, inner-2*(brace+gap))
	about := p.wrap(c.About, medium, 32, inner, 2)
	mid := 290.0
	if len(about) == 0 {
		mid = 320
	}
	p.text("You’re invited to", medium, 32, margin, mid-size*0.72-24, muted)
	base, high := mid+size*0.36, size*1.12
	p.stroke(bracePoints(margin+5, base-size*0.36-high/2, brace, high, false), 9, accent)
	p.text(name, bold, size, margin+brace+gap, base, ink)
	p.stroke(bracePoints(margin+brace+2*gap+p.width(name, bold, size), base-size*0.36-high/2, brace, high, true), 9, accent)
	y := base + size*0.3 + 48
	for _, line := range about {
		p.text(line, medium, 32, margin, y, muted)
		y += 42
	}

	const call = "Join the group"
	x, w := float64(margin), p.width(call, bold, 30)+64
	p.box(x, foot, w, 70, 14, button)
	p.text(call, bold, 30, x+32, foot+45, white)
	x += w + 28
	p.text(c.Size, bold, 28, x, foot+30, ink)
	p.text(p.cut(c.Address, medium, 26, Width-margin-x), medium, 26, x, foot+64, muted)
}

// wrap breaks text into at most so many lines, and cuts the last one.
func (p *painter) wrap(s string, t typeface, size, wide float64, most int) []string {
	var lines []string
	words := strings.Fields(s)
	for len(words) > 0 {
		if len(lines) == most-1 {
			return append(lines, p.cut(strings.Join(words, " "), t, size, wide))
		}
		n := 1
		for n < len(words) && p.width(strings.Join(words[:n+1], " "), t, size) <= wide {
			n++
		}
		lines = append(lines, p.cut(strings.Join(words[:n], " "), t, size, wide))
		words = words[n:]
	}
	return lines
}
