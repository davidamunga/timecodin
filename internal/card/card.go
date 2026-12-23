// Package card draws the picture that chat apps and social networks show for
// a link to a group: 1200 by 630 pixels, in the colours of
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
	accent = color.RGBA{0x6f, 0x9c, 0xf2, 0xff}
	button = color.RGBA{0x2f, 0x62, 0xee, 0xff}
	white  = color.RGBA{0xff, 0xff, 0xff, 0xff}
)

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
