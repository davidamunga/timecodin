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
	for name, c := range map[string]interface{ PNG() ([]byte, error) }{
		"board": Card{Title: "Go coders in Kenya", Under: "Time coded in the last 7 days", Call: "Write Go in Kenya? Get on the board", Address: "timecodin.com/leaderboard/kenya/go",
			Rows: []Row{{"Amina O.", "39h 55m", 1}, {"Wanjirũ wa Kamau", "22h 29m", 0.56}, {Name: "This could be you"}}},
		"long-board": Card{Title: long + long, Under: long, Call: "Join", Address: long, Rows: []Row{{long, "39h 55m", 1}}},
		"nothing":    Card{},
		"group": Invite{Name: "Nairobi Gophers", About: "Everyone in Nairobi who writes Go, for work or for fun. We compare weeks and drink too much coffee.",
			Size: "12 members", Address: "timecodin.com/groups/nairobi-gophers"},
		"short-group":  Invite{Name: "Night shift", Size: "1 member", Address: "timecodin.com/groups/night-shift"},
		"long-group":   Invite{Name: long, About: strings.Repeat("x", 300) + " " + long, Size: "1,000 members", Address: long},
		"empty-invite": Invite{},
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
