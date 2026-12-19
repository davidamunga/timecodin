// Package qr encodes short text as a QR code (byte mode, error correction
// level M, versions 1 to 10: up to 213 bytes), enough for an otpauth:// link.
// It follows ISO/IEC 18004 and the structure of Nayuki's reference encoder.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// Code is a square of modules; true is dark.
type Code struct {
	Size    int
	modules [][]bool
}

func (c *Code) Dark(x, y int) bool { return c.modules[y][x] }

// blocks for level M, per version: error correction codewords per block,
// then the data codewords of each block.
var levelM = [11]struct {
	ec     int
	blocks []int
}{
	{},
	{10, []int{16}},
	{16, []int{28}},
	{26, []int{44}},
	{18, []int{32, 32}},
	{24, []int{43, 43}},
	{16, []int{27, 27, 27, 27}},
	{18, []int{31, 31, 31, 31}},
	{22, []int{38, 38, 39, 39}},
	{22, []int{36, 36, 36, 37, 37}},
	{26, []int{43, 43, 43, 43, 44}},
}

var alignment = [11][]int{{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50}}

var ErrTooLong = errors.New("qr: text too long")

// Encode makes the smallest code that holds text.
func Encode(text string) (*Code, error) {
	data := []byte(text)
	for v := 1; v <= 10; v++ {
		capacity := 0
		for _, n := range levelM[v].blocks {
			capacity += n
		}
		countBits := 8
		if v >= 10 {
			countBits = 16
		}
		if 4+countBits+8*len(data) > capacity*8 {
			continue
		}
		return build(v, data, capacity, countBits), nil
	}
	return nil, ErrTooLong
}

type bits []bool

func (b *bits) add(v, n int) {
	for i := n - 1; i >= 0; i-- {
		*b = append(*b, (v>>i)&1 == 1)
	}
}

func build(v int, data []byte, capacity, countBits int) *Code {
	var bb bits
	bb.add(0b0100, 4) // byte mode
	bb.add(len(data), countBits)
	for _, d := range data {
		bb.add(int(d), 8)
	}
	bb.add(0, min(4, capacity*8-len(bb)))
	bb.add(0, (8-len(bb)%8)%8)
	for pad := 0xEC; len(bb) < capacity*8; pad ^= 0xEC ^ 0x11 {
		bb.add(pad, 8)
	}
	codewords := make([]byte, capacity)
	for i, bit := range bb {
		if bit {
			codewords[i/8] |= 0x80 >> (i % 8)
		}
	}

	// Split into blocks, add error correction, interleave.
	spec := levelM[v]
	divisor := rsDivisor(spec.ec)
	var dataBlocks, ecBlocks [][]byte
	off, longest := 0, 0
	for _, n := range spec.blocks {
		blk := codewords[off : off+n]
		off += n
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, divisor))
		longest = max(longest, n)
	}
	var final []byte
	for i := range longest {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				final = append(final, blk[i])
			}
		}
	}
	for i := range spec.ec {
		for _, blk := range ecBlocks {
			final = append(final, blk[i])
		}
	}

	c := newCode(v)
	c.drawFunctions(v)
	c.drawCodewords(final)
	best, bestPenalty := 0, -1
	for mask := range 8 {
		c.applyMask(mask)
		c.drawFormat(mask)
		if p := c.penalty(); bestPenalty < 0 || p < bestPenalty {
			best, bestPenalty = mask, p
		}
		c.applyMask(mask) // undo: masking is its own inverse
	}
	c.applyMask(best)
	c.drawFormat(best)
	return &c.Code
}

type canvas struct {
	Code
	function [][]bool
}

func newCode(v int) *canvas {
	size := 17 + 4*v
	c := &canvas{Code: Code{Size: size}}
	c.modules = make([][]bool, size)
	c.function = make([][]bool, size)
	for i := range size {
		c.modules[i] = make([]bool, size)
		c.function[i] = make([]bool, size)
	}
	return c
}

func (c *canvas) set(x, y int, dark bool) {
	c.modules[y][x] = dark
	c.function[y][x] = true
}

func (c *canvas) drawFunctions(v int) {
	n := c.Size
	for i := range n {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= n || y >= n {
					continue
				}
				d := max(abs(dx), abs(dy))
				c.set(x, y, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(n-4, 3)
	finder(3, n-4)
	pos := alignment[v]
	last := len(pos) - 1
	for i := range pos {
		for j := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == last) || (i == last && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c.set(pos[i]+dx, pos[j]+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	c.drawFormat(0) // reserves the area; redrawn once the mask is chosen
	if v >= 7 {
		rem := v
		for range 12 {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		all := v<<12 | rem
		for i := range 18 {
			bit := (all>>i)&1 == 1
			a, b := n-11+i%3, i/3
			c.set(a, b, bit)
			c.set(b, a, bit)
		}
	}
}

func (c *canvas) drawFormat(mask int) {
	data := 0<<3 | mask // level M is 00
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	f := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (f>>i)&1 == 1 }
	n := c.Size
	for i := 0; i <= 5; i++ {
		c.set(8, i, bit(i))
	}
	c.set(8, 7, bit(6))
	c.set(8, 8, bit(7))
	c.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		c.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		c.set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, n-15+i, bit(i))
	}
	c.set(8, n-8, true) // the dark module
}

func (c *canvas) drawCodewords(data []byte) {
	n, i := c.Size, 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range n {
			for j := range 2 {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = n - 1 - vert
				}
				if !c.function[y][x] && i < len(data)*8 {
					c.modules[y][x] = (data[i>>3]>>(7-i&7))&1 == 1
					i++
				}
			}
		}
	}
}

func (c *canvas) applyMask(mask int) {
	for y := range c.Size {
		for x := range c.Size {
			if c.function[y][x] {
				continue
			}
			var flip bool
			switch mask {
			case 0:
				flip = (x+y)%2 == 0
			case 1:
				flip = y%2 == 0
			case 2:
				flip = x%3 == 0
			case 3:
				flip = (x+y)%3 == 0
			case 4:
				flip = (x/3+y/2)%2 == 0
			case 5:
				flip = x*y%2+x*y%3 == 0
			case 6:
				flip = (x*y%2+x*y%3)%2 == 0
			case 7:
				flip = ((x+y)%2+x*y%3)%2 == 0
			}
			if flip {
				c.modules[y][x] = !c.modules[y][x]
			}
		}
	}
}

// penalty scores runs, 2x2 blocks and dark/light balance (rules 1, 2, 4);
// lower is easier to scan.
func (c *canvas) penalty() int {
	n, p, dark := c.Size, 0, 0
	for y := range n {
		for _, horizontal := range []bool{true, false} {
			run, prev := 0, false
			for x := range n {
				m := c.modules[y][x]
				if !horizontal {
					m = c.modules[x][y]
				}
				if x > 0 && m == prev {
					run++
					if run == 5 {
						p += 3
					} else if run > 5 {
						p++
					}
				} else {
					run, prev = 1, m
				}
			}
		}
		for x := range n {
			if c.modules[y][x] {
				dark++
			}
			if x < n-1 && y < n-1 {
				m := c.modules[y][x]
				if m == c.modules[y][x+1] && m == c.modules[y+1][x] && m == c.modules[y+1][x+1] {
					p += 3
				}
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10) + total - 1) / total
	return p + max(0, k-1)*10
}

func rsDivisor(degree int) []byte {
	res := make([]byte, degree)
	res[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range degree {
			res[j] = gfMul(res[j], root)
			if j+1 < degree {
				res[j] ^= res[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return res
}

func rsRemainder(data, divisor []byte) []byte {
	res := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ res[0]
		copy(res, res[1:])
		res[len(res)-1] = 0
		for i, d := range divisor {
			res[i] ^= gfMul(d, factor)
		}
	}
	return res
}

func gfMul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11D)
		z ^= int((y>>i)&1) * int(x)
	}
	return byte(z)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// SVG draws the code dark on light with a quiet zone, scaling to its box.
func (c *Code) SVG() string {
	const quiet = 4
	var path strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			if c.modules[y][x] {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	n := c.Size + 2*quiet
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path d="%s" fill="#000"/></svg>`,
		n, n, n, n, path.String())
}
