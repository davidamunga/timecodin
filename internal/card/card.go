// Package card draws the pictures that chat apps and social networks show for
// a link to TimeCodin: 1200 by 630 pixels, in the colours of the dark theme.
package card

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"unicode"
)

const (
	Width  = 1200
	Height = 630
	margin = 72
)

var (
	paper  = color.RGBA{0x10, 0x12, 0x18, 0xff}
	ink    = color.RGBA{0xf5, 0xf6, 0xf9, 0xff}
	muted  = color.RGBA{0xa3, 0xaa, 0xb8, 0xff}
	line   = color.RGBA{0x26, 0x2a, 0x35, 0xff}
	accent = color.RGBA{0x6f, 0x9c, 0xf2, 0xff}
	button = color.RGBA{0x2f, 0x62, 0xee, 0xff}
)

// Card is what one picture says. Rows make it a ranking, Name a person's
// page; otherwise the title stands alone between the braces of the logo.
type Card struct {
	Over    string // small, above the title
	Title   string
	Under   string // small, below the title
	Call    string // on the button
	Address string // where the link leads

	Rows []Row

	Name     string
	Portrait image.Image // drawn from Username when nil
	Username string
	Total    string
	Days     []float64 // a bar for each
}

// Row is one person in a ranking, or a free place when Time is empty.
type Row struct {
	Name  string
	Time  string
	Share float64 // of the first one's time
}

// Clean makes text fit for a picture. What the font can't draw is left out,
// such as emoji; a name that would lose letters is replaced as a whole.
func Clean(s, instead string) string {
	var b strings.Builder
	some := false
	for _, r := range s {
		if !has(r) {
			if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
				return instead
			}
			continue
		}
		some = some || unicode.IsLetter(r) || unicode.IsNumber(r)
		b.WriteRune(r)
	}
	if !some {
		return instead
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// PNG draws the card.
func (c Card) PNG() ([]byte, error) {
	p := &painter{img: image.NewRGBA(image.Rect(0, 0, Width, Height))}
	draw.Draw(p.img, p.img.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	switch {
	case len(c.Rows) > 0:
		c.ranking(p)
	case c.Name != "":
		c.person(p)
	default:
		c.statement(p)
	}
	if p.err != nil {
		return nil, p.err
	}
	var buf bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, p.img)
	return buf.Bytes(), err
}

// foot is the button and the address along the bottom.
func (c Card) foot(p *painter, y float64) {
	x := float64(margin)
	if c.Call != "" {
		w := p.width(c.Call, bold, 28) + 56
		p.box(x, y, w, 64, 14, button)
		p.text(c.Call, bold, 28, x+28, y+41.5, color.RGBA{0xff, 0xff, 0xff, 0xff})
		x += w + 28
	}
	p.text(p.cut(c.Address, medium, 26, Width-margin-x), medium, 26, x, y+41, muted)
}

func (c Card) ranking(p *painter) {
	p.wordmark(margin, 58, 40)
	size, lines := p.fit(c.Title, bold, 82, 48, Width-2*margin, 1)
	p.text(lines[0], bold, size, margin-3, 200, ink)
	p.text(p.cut(c.Under, medium, 28, Width-2*margin), medium, 28, margin, 246, muted)
	y := 286.0
	for i, r := range c.Rows[:min(len(c.Rows), 3)] {
		p.box(margin, y, Width-2*margin, 68, 14, line)
		name := ink
		if r.Time == "" {
			name = muted // a place nobody has taken
		} else {
			p.box(margin, y, max(68, (Width-2*margin)*min(1, r.Share)), 68, 14, color.RGBA{0x22, 0x37, 0x6c, 0xff})
		}
		p.text(string(rune('1'+i)), bold, 32, margin+26, y+45, accent)
		w := p.width(r.Time, bold, 32)
		p.text(p.cut(r.Name, bold, 32, Width-2*margin-128-w-40), bold, 32, margin+80, y+45, name)
		p.text(r.Time, bold, 32, Width-margin-26-w, y+45, ink)
		y += 78
	}
	c.foot(p, 536)
}

func (c Card) person(p *painter) {
	p.wordmark(margin, 58, 40)
	if c.Portrait != nil {
		p.portrait(c.Portrait, margin, 140, 132)
	} else {
		p.portrait(pattern(c.Username), margin, 140, 132)
	}
	size, lines := p.fit(c.Name, bold, 68, 40, Width-2*margin-164, 1)
	p.text(lines[0], bold, size, margin+162, 206, ink)
	p.text(p.cut(c.Under, medium, 30, Width-2*margin-164), medium, 30, margin+164, 252, muted)

	// The time between the braces, as at the top of their page.
	w := p.width(c.Total, bold, 104)
	p.brace(margin, 318, 34, 112, 8, false)
	p.text(c.Total, bold, 104, margin+56, 411, ink)
	p.brace(margin+56+w+22, 318, 34, 112, 8, true)
	x := margin + 56 + w + 22 + 34 + 34
	p.text(p.cut(c.Over, medium, 30, Width-margin-x), medium, 30, x, 384, muted)

	most := 1.0
	for _, d := range c.Days {
		most = max(most, d)
	}
	if n := float64(len(c.Days)); n > 0 {
		const gap = 8
		w := (Width - 2*margin - gap*(n-1)) / n
		for i, d := range c.Days {
			h, col := 8.0, line
			if d > 0 {
				h, col = max(14, 104*d/most), accent
			}
			p.box(margin+float64(i)*(w+gap), 580-h, w, h, 4, col)
		}
	}
}

func (c Card) statement(p *painter) {
	p.wordmark(margin, 58, 40)
	const side = 150
	size, lines := p.fit(c.Title, bold, 104, 52, Width-2*side-80, 2)
	if size < 76 { // smaller letters on three lines read better
		size, lines = p.fit(c.Title, bold, 80, 52, Width-2*side-80, 3)
	}
	step := size * 1.06
	tall := step * float64(len(lines))
	top := 306 - tall/2
	if c.Over != "" {
		top += 14
		p.middle(p.cut(c.Over, medium, 32, Width-2*margin), medium, 32, top-22, muted)
	}
	widest := 0.0
	for i, l := range lines {
		p.middle(l, bold, size, top+step*(float64(i)+0.8), ink)
		widest = max(widest, p.width(l, bold, size))
	}
	thick := size * 0.075
	wide := min(60, tall*0.3)
	p.brace(Width/2-widest/2-wide-34, top-6, wide, tall+6, thick, false)
	p.brace(Width/2+widest/2+34, top-6, wide, tall+6, thick, true)
	p.middle(p.cut(c.Under, medium, 32, Width-2*margin), medium, 32, top+tall+56, muted)
	c.foot(p, 536)
}
