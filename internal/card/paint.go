package card

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var (
	//go:embed fonts/hanken-grotesk-medium.ttf
	mediumTTF []byte
	//go:embed fonts/hanken-grotesk-bold.ttf
	boldTTF []byte
	//go:embed fonts/wordmark.ttf
	wordmarkTTF []byte

	medium = typeface{parse(mediumTTF), -0.01}
	bold   = typeface{parse(boldTTF), -0.03}
	mono   = typeface{parse(wordmarkTTF), -0.04}
)

type typeface struct {
	font     *opentype.Font
	tracking float64 // between letters, in parts of the size
}

func parse(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err) // built in, so a test sees it first
	}
	return f
}

func has(r rune) bool {
	var buf sfnt.Buffer
	i, err := bold.font.GlyphIndex(&buf, r)
	return err == nil && i != 0
}

type faceKey struct {
	font *opentype.Font
	size float64
}

type painter struct {
	img   *image.RGBA
	faces map[faceKey]font.Face
	err   error
}

func (p *painter) face(t typeface, size float64) font.Face {
	k := faceKey{t.font, size}
	if f := p.faces[k]; f != nil {
		return f
	}
	f, err := opentype.NewFace(t.font, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		p.err = err
		return nil
	}
	if p.faces == nil {
		p.faces = map[faceKey]font.Face{}
	}
	p.faces[k] = f
	return f
}

// letters calls at with each letter and where it starts, and returns where
// the text ends.
func (p *painter) letters(s string, t typeface, size float64, at func(r rune, x float64)) float64 {
	f := p.face(t, size)
	if f == nil {
		return 0
	}
	x, last := 0.0, rune(-1)
	for _, r := range s {
		if last >= 0 {
			x += float64(f.Kern(last, r))/64 + t.tracking*size
		}
		if at != nil {
			at(r, x)
		}
		adv, _ := f.GlyphAdvance(r)
		x += float64(adv) / 64
		last = r
	}
	return x
}

func (p *painter) width(s string, t typeface, size float64) float64 {
	return p.letters(s, t, size, nil)
}

// text writes s with its baseline at y.
func (p *painter) text(s string, t typeface, size, x, y float64, c color.Color) {
	src := image.NewUniform(c)
	p.letters(s, t, size, func(r rune, dx float64) {
		dot := fixed.Point26_6{X: fixed.Int26_6((x + dx) * 64), Y: fixed.Int26_6(y * 64)}
		if dr, mask, mp, _, ok := p.face(t, size).Glyph(dot, r); ok {
			draw.DrawMask(p.img, dr, src, image.Point{}, mask, mp, draw.Over)
		}
	})
}

func (p *painter) middle(s string, t typeface, size, y float64, c color.Color) {
	p.text(s, t, size, (Width-p.width(s, t, size))/2, y, c)
}

// cut shortens text to a width.
func (p *painter) cut(s string, t typeface, size, wide float64) string {
	if p.width(s, t, size) <= wide {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && p.width(string(r)+"…", t, size) > wide {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "…"
}

// fit finds the largest size at which text takes no more than so many lines,
// and cuts it when even the smallest is too large.
func (p *painter) fit(s string, t typeface, from, to, wide float64, most int) (float64, []string) {
	for size := from; size > to; size -= 4 {
		if lines, ok := p.wrap(s, t, size, wide); ok && len(lines) <= most {
			return size, lines
		}
	}
	lines, _ := p.wrap(s, t, to, wide)
	if len(lines) > most {
		lines = append(lines[:most-1], strings.Join(lines[most-1:], " "))
	}
	for i := range lines {
		lines[i] = p.cut(lines[i], t, to, wide)
	}
	return to, lines
}

// wrap breaks text into the fewest lines and evens out their lengths. It
// says whether every word fits.
func (p *painter) wrap(s string, t typeface, size, wide float64) ([]string, bool) {
	words := strings.Fields(s)
	try := func(wide float64) (lines []string, ok bool) {
		ok = true
		for _, w := range words {
			if n := len(lines); n > 0 && p.width(lines[n-1]+" "+w, t, size) <= wide {
				lines[n-1] += " " + w
			} else {
				lines = append(lines, w)
			}
			ok = ok && p.width(w, t, size) <= wide
		}
		return lines, ok
	}
	lines, ok := try(wide)
	if len(lines) == 0 {
		return []string{""}, true
	}
	for w := wide - 20; ok && w > 0; w -= 20 {
		even, fits := try(w)
		if !fits || len(even) > len(lines) {
			break
		}
		lines = even
	}
	return lines, ok
}

// shape fills everywhere dist is negative, with soft edges. dist is how far
// a point is outside the shape.
func (p *painter) shape(x0, y0, x1, y1 float64, c color.RGBA, dist func(x, y float64) float64) {
	r := image.Rect(int(x0)-2, int(y0)-2, int(x1)+3, int(y1)+3).Intersect(p.img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a := min(1, 0.5-dist(float64(x)+0.5, float64(y)+0.5)); a > 0 {
				blend(p.img, x, y, c, a)
			}
		}
	}
}

func blend(img *image.RGBA, x, y int, c color.RGBA, a float64) {
	o := img.RGBAAt(x, y)
	mix := func(o, c uint8) uint8 { return uint8(float64(o)*(1-a) + float64(c)*a + 0.5) }
	img.SetRGBA(x, y, color.RGBA{mix(o.R, c.R), mix(o.G, c.G), mix(o.B, c.B), 0xff})
}

func (p *painter) box(x, y, w, h, radius float64, c color.RGBA) {
	radius = min(radius, w/2, h/2)
	p.shape(x, y, x+w, y+h, c, func(px, py float64) float64 {
		dx := math.Abs(px-x-w/2) - w/2 + radius
		dy := math.Abs(py-y-h/2) - h/2 + radius
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - radius
	})
}

type point struct{ x, y float64 }

func (p *painter) stroke(pts []point, thick float64, c color.RGBA) {
	x0, y0, x1, y1 := pts[0].x, pts[0].y, pts[0].x, pts[0].y
	for _, q := range pts {
		x0, y0, x1, y1 = min(x0, q.x), min(y0, q.y), max(x1, q.x), max(y1, q.y)
	}
	p.shape(x0-thick, y0-thick, x1+thick, y1+thick, c, func(x, y float64) float64 {
		best := math.Inf(1)
		for i := 1; i < len(pts); i++ {
			a, b := pts[i-1], pts[i]
			dx, dy := b.x-a.x, b.y-a.y
			t := max(0, min(1, ((x-a.x)*dx+(y-a.y)*dy)/(dx*dx+dy*dy)))
			best = min(best, math.Hypot(x-a.x-t*dx, y-a.y-t*dy))
		}
		return best - thick/2
	})
}

// bracePoints is the left brace of the logo, stretched to a box.
func bracePoints(x, y, w, h float64, right bool) []point {
	curves := [2][4]point{
		{{44, 14}, {20, 14}, {24, 48}, {10, 60}},
		{{10, 60}, {24, 72}, {20, 106}, {44, 106}},
	}
	var out []point
	for _, c := range curves {
		for i := range 21 {
			t := float64(i) / 20
			if i == 0 && len(out) > 0 {
				continue
			}
			at := func(a, b, c, d float64) float64 {
				u := 1 - t
				return u*u*u*a + 3*u*u*t*b + 3*u*t*t*c + t*t*t*d
			}
			px := (at(c[0].x, c[1].x, c[2].x, c[3].x) - 10) / 34
			if right {
				px = 1 - px
			}
			out = append(out, point{x + px*w, y + (at(c[0].y, c[1].y, c[2].y, c[3].y)-14)/92*h})
		}
	}
	return out
}

func (p *painter) brace(x, y, w, h, thick float64, right bool) {
	p.stroke(bracePoints(x, y, w, h, right), thick, accent)
}

// wordmark is the logo with the name beside it.
func (p *painter) wordmark(x, y, size float64) {
	k := size / 92
	p.stroke(bracePoints(x, y, 34*k, size, false), 10*k, ink)
	p.stroke(bracePoints(x+66*k, y, 34*k, size, true), 10*k, ink)
	c := point{x + 50*k, y + 46*k}
	p.stroke([]point{{c.x, c.y - 28*k}, c, {c.x + 19*k, c.y + 12*k}}, 9*k, accent)
	p.text("timecodin", mono, size*0.72, x+size*1.42, y+size*0.74, ink)
}

// portrait draws a square picture in a circle.
func (p *painter) portrait(img image.Image, x, y, size float64) {
	b := img.Bounds()
	r := size / 2
	for py := int(y); py < int(y+size); py++ {
		for px := int(x); px < int(x+size); px++ {
			fx, fy := float64(px)+0.5-x, float64(py)+0.5-y
			a := min(1, r+0.5-math.Hypot(fx-r, fy-r))
			if a <= 0 {
				continue
			}
			c := smooth(img, float64(b.Min.X)+fx/size*float64(b.Dx())-0.5, float64(b.Min.Y)+fy/size*float64(b.Dy())-0.5)
			blend(p.img, px, py, c, a*float64(c.A)/255)
		}
	}
}

// smooth is the colour between the four pixels around a place.
func smooth(img image.Image, x, y float64) color.RGBA {
	b := img.Bounds()
	x0, y0 := math.Floor(x), math.Floor(y)
	var sum [4]float64
	for _, d := range [4]point{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		w := math.Abs(1-d.x-(x-x0)) * math.Abs(1-d.y-(y-y0))
		at := color.NRGBAModel.Convert(img.At(
			max(b.Min.X, min(b.Max.X-1, int(x0+d.x))), max(b.Min.Y, min(b.Max.Y-1, int(y0+d.y))))).(color.NRGBA)
		for i, v := range [4]uint8{at.R, at.G, at.B, at.A} {
			sum[i] += w * float64(v)
		}
	}
	return color.RGBA{uint8(sum[0] + 0.5), uint8(sum[1] + 0.5), uint8(sum[2] + 0.5), uint8(sum[3] + 0.5)}
}
