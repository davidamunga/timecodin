package api

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// Every country and language has a leaderboard with an address of its own:
// /leaderboard/kenya, /leaderboard/go and /leaderboard/kenya/go. The browser
// draws the page, but search engines and apps that preview a link read only
// the HTML, so its title and description are filled in here.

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

type pageHead struct {
	title, description, path string
	hidden                   bool // from search engines
}

// boardHead says what a leaderboard page is about, from its address.
func boardHead(path string) (pageHead, bool) {
	rest, ok := strings.CutPrefix(path, "/leaderboard")
	if !ok || (rest != "" && rest[0] != '/') {
		return pageHead{}, false
	}
	h := pageHead{title: "Leaderboard", path: "/leaderboard",
		description: "Who coded the most in the last 7 days, by country and language. Join with TimeCodin."}
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return h, true
	}
	place, lang := "", ""
	if code := countryBySlug[boardSlug(parts[0])]; code != "" {
		place = countries[code]
		h.path += "/" + boardSlug(parts[0])
		parts = parts[1:]
	}
	if len(parts) > 0 {
		lang = knownLanguages[boardSlug(parts[0])]
		h.path += "/" + boardSlug(parts[0])
	}
	if len(parts) > 1 || (len(parts) == 1 && lang == "") {
		h.path, h.hidden = "/leaderboard", true
		return h, true
	}
	switch {
	case lang == "":
		h.title = "Top coders in " + place
		h.description = "Who coded the most in " + place + " in the last 7 days. Code there too? Join with TimeCodin."
	case place == "":
		h.title = "Top " + lang + " coders"
		h.description = "Who wrote " + lang + " the longest in the last 7 days. Write it too? Join with TimeCodin."
	default:
		h.title = lang + " coders in " + place
		h.description = "Who wrote " + lang + " the longest in " + place + " in the last 7 days. Join with TimeCodin."
	}
	return h, true
}

const plainTitle = "<title>TimeCodin</title>"

// withHead puts a page's own title and link preview into the app shell. The
// policy for scripts stays right: this adds none.
func (s *Server) withHead(shell string, h pageHead) string {
	var b strings.Builder
	tag := func(kind, name, content string) {
		b.WriteString("<meta " + kind + `="` + name + `" content="` + html.EscapeString(content) + `"/>`)
	}
	b.WriteString("<title>" + html.EscapeString(h.title+" · TimeCodin") + "</title>")
	tag("name", "description", h.description)
	tag("property", "og:type", "website")
	tag("property", "og:site_name", "TimeCodin")
	tag("property", "og:title", h.title)
	tag("property", "og:description", h.description)
	if h.hidden {
		tag("name", "robots", "noindex")
	}
	// Previews need whole addresses, so they get these only when the server
	// knows its own.
	if u, err := url.Parse(s.cfg.PublicURL); err == nil && u.Host != "" {
		base := strings.TrimRight(s.cfg.PublicURL, "/")
		page := base + (&url.URL{Path: h.path}).EscapedPath()
		tag("property", "og:url", page)
		tag("property", "og:image", base+"/share.png")
		tag("property", "og:image:width", "1200")
		tag("property", "og:image:height", "630")
		tag("name", "twitter:card", "summary_large_image")
		b.WriteString(`<link rel="canonical" href="` + html.EscapeString(page) + `"/>`)
	}
	return strings.Replace(shell, plainTitle, b.String(), 1)
}

func writePage(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
}
