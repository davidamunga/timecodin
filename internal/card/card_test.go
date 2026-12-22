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
	days := make([]float64, 30)
	for i := range days {
		days[i] = float64((i * 7) % 11)
	}
	for name, c := range map[string]Card{
		"home":   {Title: "Where did your coding time go?", Under: "Automatic time tracking for the editor you already use", Call: "Start tracking", Address: "timecodin.com"},
		"empty":  {Title: "Be the first Rust coder in the United States", Under: "Nobody is on this leaderboard yet", Call: "Get on the board", Address: "timecodin.com/leaderboard/united-states/rust"},
		"invite": {Over: "You’re invited to", Title: "The Nairobi night shift coding club", Under: "Private group · 12 members", Call: "Join the group", Address: "timecodin.com"},
		"board": {Title: "Go coders in Kenya", Under: "Time coded in the last 7 days", Call: "Write Go in Kenya? Get on the board", Address: "timecodin.com/leaderboard/kenya/go",
			Rows: []Row{{"Amina O.", "39h 55m", 1}, {"Wanjirũ wa Kamau", "22h 29m", 0.56}, {Name: "This could be you"}}},
		"person":      {Name: "Ada", Username: "ada", Under: "ada · United Kingdom · Level 12 · 9-day streak", Total: "90h 12m", Over: "coded in the last 30 days, mostly in Go", Days: days},
		"long":        {Over: long, Title: long + long, Under: long + long, Call: "Join", Address: long + long},
		"long-board":  {Title: long + long, Under: long, Call: "Join", Address: long, Rows: []Row{{long, "39h 55m", 1}}},
		"long-person": {Name: long, Username: "x", Under: long + long, Total: "8,760h 59m", Over: "coded", Days: days},
		"nothing":     {},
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

func TestPatternMatchesTheDashboard(t *testing.T) {
	// What patternSvg in web/src/lib/pattern.ts draws for these names.
	want := map[string][4]tile{
		"demo":  {{1, 2, rgb(0xb23a5c)}, {2, 2, rgb(0xeea0b4)}, {2, 0, rgb(0xb23a5c)}, {0, 1, rgb(0xeea0b4)}},
		"Zoë_9": {{3, 1, rgb(0x566f1f)}, {0, 1, rgb(0xb3c67f)}, {1, 0, rgb(0xb3c67f)}, {2, 0, rgb(0x566f1f)}},
	}
	for name, w := range want {
		if _, got := tiles(name); got != w {
			t.Errorf("%s: %v, want %v", name, got, w)
		}
	}
}
