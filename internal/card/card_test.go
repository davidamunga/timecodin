package card

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCards(t *testing.T) {
	long := strings.Repeat("Internationalization ", 6)
	for name, c := range map[string]Card{
		"board": {Title: "Go coders in Kenya", Under: "Time coded in the last 7 days", Call: "Write Go in Kenya? Get on the board", Address: "timecodin.com/leaderboard/kenya/go",
			Rows: []Row{{"Amina O.", "39h 55m", 1}, {"Wanjirũ wa Kamau", "22h 29m", 0.56}, {Name: "This could be you"}}},
		"long-board": {Title: long + long, Under: long, Call: "Join", Address: long, Rows: []Row{{long, "39h 55m", 1}}},
		"nothing":    {},
	} {
		b, err := c.PNG()
		if err != nil {
			t.Fatal(name, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != Width || img.Bounds().Dy() != Height {
			t.Error(name, err, img.Bounds())
		}
		if len(b) > 250_000 {
			t.Errorf("%s takes %d bytes", name, len(b))
		}
		// CARD_DIR=some/folder go test ./internal/card, to look at them.
		if dir := os.Getenv("CARD_DIR"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".png"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{"Rust  🦀 club": "Rust club", "Zoë Nguyễn": "Zoë Nguyễn", "東京 Gophers": "x", "🦀🦀": "x", "": "x", "C++ & Go": "C++ & Go"} {
		if got := Clean(in, "x"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
