package card

import (
	"image"
	"image/color"
	"math"
)

// The picture of someone without one, the same as web/src/lib/pattern.ts
// draws: four tiles that follow from the username.

var palettes = [][3]color.RGBA{
	{rgb(0xdbe6ff), rgb(0x3563e9), rgb(0x93b1fb)},
	{rgb(0xd9f0ee), rgb(0x1f7f78), rgb(0x8accc5)},
	{rgb(0xfbe7d3), rgb(0xb4581a), rgb(0xeeb27d)},
	{rgb(0xece4fb), rgb(0x6b4bc3), rgb(0xbba5ee)},
	{rgb(0xfbe0e6), rgb(0xb23a5c), rgb(0xeea0b4)},
	{rgb(0xe6ecd6), rgb(0x566f1f), rgb(0xb3c67f)},
}

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

type tile struct {
	shape, turn int
	fill        color.RGBA
}

func tiles(name string) (color.RGBA, [4]tile) {
	h := uint32(0x811c9dc5)
	for _, r := range name {
		h = (h ^ uint32(r)) * 0x01000193
	}
	pick := func(n uint32) int {
		h = (h ^ h>>15) * 0x2c1b3c6d
		h = (h ^ h>>12) * 0x297a2d39
		h ^= h >> 15
		return int(h % n)
	}
	colors := palettes[pick(uint32(len(palettes)))]
	var out [4]tile
	for i := range out {
		out[i].shape = pick(4)
		out[i].fill = colors[1]
		if pick(3) == 0 {
			out[i].fill = colors[2]
		}
		out[i].turn = pick(4)
	}
	return colors[0], out
}

// covers says whether a place in an 8 by 8 tile belongs to its shape.
func (t tile) covers(x, y float64) bool {
	for range t.turn {
		x, y = y, 8-x
	}
	switch t.shape {
	case 0: // quarter circle
		return math.Hypot(x, y) <= 8
	case 1: // half circle
		return math.Hypot(x-4, y) <= 4
	case 2: // triangle
		return y <= x
	}
	return math.Hypot(x-4, y-4) <= 4
}

func pattern(name string) image.Image {
	const size, fine = 160, 4
	ground, four := tiles(name)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.SetRGBA(x, y, ground)
			t := four[x*2/size+y*2/size*2]
			in := 0
			for i := range fine * fine {
				u := (float64(x%(size/2)) + (float64(i%fine)+0.5)/fine) * 16 / size
				v := (float64(y%(size/2)) + (float64(i/fine)+0.5)/fine) * 16 / size
				if t.covers(u, v) {
					in++
				}
			}
			blend(img, x, y, t.fill, float64(in)/(fine*fine))
		}
	}
	return img
}
