// Package card draws the picture that chat apps and social networks show for
// a link to a leaderboard or a group: 1200 by 630 pixels, in the colours of
// the dark theme. All other links have fixed pictures, from scripts/share-pictures.mjs.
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
	white  = color.RGBA{0xff, 0xff, 0xff, 0xff}
)

// Card is a ranking.
type Card struct {
	Title   string
	Under   string // small, below the title
	Rows    []Row  // the first three are shown
	Call    string // on the button
	Address string // where the link leads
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
func (c Card) PNG() ([]byte, error) { return render(c.paint) }

func render(paint func(*painter)) ([]byte, error) {
	p := &painter{img: image.NewRGBA(image.Rect(0, 0, Width, Height))}
	draw.Draw(p.img, p.img.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	paint(p)
	if p.err != nil {
		return nil, p.err
	}
	var buf bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, p.img)
	return buf.Bytes(), err
}

func (c Card) paint(p *painter) {
	p.wordmark(margin, 58, 40)
	title, size := p.fit(c.Title, bold, 82, 48, Width-2*margin)
	p.text(title, bold, size, margin-3, 200, ink)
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

	// The button and the address.
	const foot = 536
	x, w := float64(margin), p.width(c.Call, bold, 28)+56
	p.box(x, foot, w, 64, 14, button)
	p.text(c.Call, bold, 28, x+28, foot+41.5, white)
	x += w + 28
	p.text(p.cut(c.Address, medium, 26, Width-margin-x), medium, 26, x, foot+41, muted)
}
