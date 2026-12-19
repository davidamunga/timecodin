package qr

import (
	"strings"
	"testing"
)

func TestEncodeSizes(t *testing.T) {
	for n, size := range map[int]int{1: 21, 14: 21, 15: 25, 100: 41, 154: 53, 213: 57} {
		c, err := Encode(strings.Repeat("a", n))
		if err != nil || c.Size != size {
			t.Errorf("%d bytes: size %v, err %v; want %d", n, c, err, size)
		}
	}
	if _, err := Encode(strings.Repeat("a", 214)); err != ErrTooLong {
		t.Fatalf("too long: %v", err)
	}
	c, _ := Encode("x")
	// Finder pattern corners and the timing row.
	if !c.Dark(0, 0) || !c.Dark(6, 6) || c.Dark(7, 7) || !c.Dark(8, 6) || c.Dark(9, 6) {
		t.Fatal("function patterns misplaced")
	}
	if !strings.HasPrefix(c.SVG(), "<svg") {
		t.Fatal("svg")
	}
}
