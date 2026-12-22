package api

import (
	"strings"
	"unicode"
)

// Every country and language has a leaderboard with an address of its own:
// /leaderboard/kenya, /leaderboard/go and /leaderboard/kenya/go. The browser
// draws the page; head.go gives it a title and preview.

// knownLanguages can have a page before anyone on this server has written
// them. Any other word gets no title: an address must not be able to put
// someone's own words on the site.
var knownLanguages = func() map[string]string {
	m := map[string]string{}
	for l := range strings.SplitSeq(`Ada|Assembly|Astro|Bash|C|C#|C++|Clojure|COBOL|CoffeeScript|Crystal|CSS|D|Dart|Elixir|Elm|Emacs Lisp|Erlang|F#|Fortran|Gleam|Go|GraphQL|Groovy|Haskell|HCL|HTML|Java|JavaScript|Jinja|Julia|Kotlin|Less|Lua|Markdown|MATLAB|Nim|Nix|Objective-C|OCaml|Odin|Pascal|Perl|PHP|PowerShell|Prolog|Python|R|Racket|Ruby|Rust|Sass|Scala|Scheme|SCSS|Solidity|SQL|Svelte|Swift|Tcl|Terraform|TypeScript|V|Vala|Verilog|VHDL|Vue|Zig`, "|") {
		m[boardSlug(l)] = l
	}
	return m
}()

var slugLetters = strings.NewReplacer("c++", "cpp", "#", "sharp", "+", "p", "’", "", "'", "",
	"å", "a", "ã", "a", "ç", "c", "é", "e", "í", "i", "ô", "o", "ü", "u")

// boardSlug is how a country or language is written in an address. The
// dashboard's lib/board-address.ts does the same.
func boardSlug(name string) string {
	return strings.Join(strings.FieldsFunc(slugLetters.Replace(strings.ToLower(name)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), "-")
}

// isLanguage returns a check for one language, however it is written, and for
// all of them when want is empty.
func isLanguage(want string) func(string) bool {
	if want == "" {
		return func(string) bool { return true }
	}
	want = boardSlug(want)
	seen := map[string]bool{}
	return func(l string) bool {
		is, ok := seen[l]
		if !ok {
			is = want != "" && boardSlug(l) == want
			seen[l] = is
		}
		return is
	}
}

// boardPlace is what a leaderboard page is about.
type boardPlace struct {
	country, language string // a code, and a name
	path              string // as it should be written
}

// readBoard reads the part of an address after /leaderboard.
func readBoard(rest string) (b boardPlace, ok bool) {
	b.path = "/leaderboard"
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' })
	if len(parts) > 0 {
		if slug := boardSlug(parts[0]); countryBySlug[slug] != "" {
			b.country = countryBySlug[slug]
			b.path += "/" + slug
			parts = parts[1:]
		}
	}
	if len(parts) == 0 {
		return b, true
	}
	slug := boardSlug(parts[0])
	b.language = knownLanguages[slug]
	b.path += "/" + slug
	return b, len(parts) == 1 && b.language != ""
}

// pick chooses the text for a country, a language, both or neither. "%c" and
// "%l" stand for their names.
func (b boardPlace) pick(neither, country, language, both string) string {
	text := both
	switch {
	case b.country == "" && b.language == "":
		text = neither
	case b.language == "":
		text = country
	case b.country == "":
		text = language
	}
	return strings.NewReplacer("%c", countries[b.country], "%l", b.language).Replace(text)
}

func (b boardPlace) title() string {
	return b.pick("Coding leaderboard", "Top coders in %c", "Top %l coders", "%l coders in %c")
}
