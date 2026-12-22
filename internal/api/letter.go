package api

import (
	"encoding/json"
	"strings"
)

// letter is an account email: some paragraphs, a link, and what to know
// about it. It is kept in parts because a service with templates of its own,
// such as Loops, wants the parts and not the finished email.
type letter struct {
	Intro []string // paragraphs before the link
	Label string   // what the link does, as a template's button says it
	Link  string
	Outro []string // paragraphs after it
}

// text is the email as plain text, wrapped the way people write them.
func (l letter) text() string {
	parts := make([]string, 0, len(l.Intro)+len(l.Outro)+1)
	for _, p := range l.Intro {
		parts = append(parts, wrap(p, 76))
	}
	parts = append(parts, l.Link)
	for _, p := range l.Outro {
		parts = append(parts, wrap(p, 76))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// data is what a template fills in.
func (l letter) data() string {
	return mailData(map[string]any{"intro": texts(l.Intro), "label": l.Label, "link": l.Link, "outro": texts(l.Outro)})
}

// texts gives each paragraph a name, as a template's list needs.
func texts(paragraphs []string) []map[string]string {
	out := make([]map[string]string, len(paragraphs))
	for i, p := range paragraphs {
		out[i] = map[string]string{"text": p}
	}
	return out
}

func mailData(v map[string]any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "" // only strings go in, so this can't happen
	}
	return string(b)
}

// wrap breaks a paragraph into lines of at most width characters. A word
// longer than that, such as a link, stays whole.
func wrap(s string, width int) string {
	var b strings.Builder
	col := 0
	for i, w := range strings.Fields(s) {
		n := len([]rune(w))
		switch {
		case i == 0:
		case col+1+n > width:
			b.WriteByte('\n')
			col = 0
		default:
			b.WriteByte(' ')
			col++
		}
		b.WriteString(w)
		col += n
	}
	return b.String()
}
