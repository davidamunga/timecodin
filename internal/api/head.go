package api

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/davidamunga/timecodin/internal/store"
)

// The browser draws every page from one HTML file. Search engines and apps
// that preview a link may read only that file, so its title, description and
// picture are filled in here, for the pages that anyone may open. All others
// ask search engines to stay away.

type pageHead struct {
	title, description string
	path               string // the one address this page should be known by
	picture            string // below /share; fixed, but for public groups
	alt                string // the picture in words
	hidden             bool   // from search engines
	data               map[string]any
}

const (
	homeTitle = "TimeCodin · Time tracking for Developers and Agents"
	homeAbout = "Time tracking for Developers and Agents. Your editor counts the time by itself. See your languages, projects, streaks and AI spend, and compare with friends."
)

// homeHead is for the front page. Everything without a head of its own
// borrows its picture, so a link to it still looks like something.
func homeHead() pageHead {
	return pageHead{title: homeTitle, description: homeAbout, path: "/", picture: "/home.png", alt: "Where did your coding time go? Time tracking for Developers and Agents.",
		data: map[string]any{
			"@type": "SoftwareApplication", "name": "TimeCodin", "description": homeAbout,
			"applicationCategory": "DeveloperApplication", "operatingSystem": "macOS, Linux, Windows",
			"offers": map[string]any{"@type": "Offer", "price": "0", "priceCurrency": "USD"},
		}}
}

// textHead is for the pages that only hold words.
func textHead(at, title, about string) pageHead {
	h := homeHead()
	h.title, h.description, h.path, h.data = title, about, at, nil
	return h
}

func hiddenHead() pageHead {
	h := homeHead()
	h.title, h.path, h.data, h.hidden = "TimeCodin", "", nil, true
	return h
}

func (s *Server) head(r *http.Request) pageHead {
	p := path.Clean(r.URL.Path)
	switch p {
	case "/", "/login", "/signup", "/register": // the ways in, all known by the first
		return homeHead()
	case "/about":
		return textHead(p, "About", "What TimeCodin is, who makes it, and how to help. "+homeAbout)
	case "/changelog":
		return textHead(p, "What’s new", "What changed in each version of TimeCodin, newest first.")
	case "/groups":
		h := textHead(p, "Code together", "Start a group with friends, classmates or a community, and see who coded what this week.")
		h.picture, h.alt = "/group.png", "You’re invited."
		return h
	case "/help":
		return textHead(p, "Help", "How to connect your editor, why your time may not show up, how it is counted, and what TimeCodin sends.")
	}
	if rest, ok := strings.CutPrefix(p, "/leaderboard"); ok && (rest == "" || rest[0] == '/') {
		return boardHead(rest)
	}
	kind, rest, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	if rest == "" || (kind != "u" && kind != "groups" && kind != "join") || !s.pageViews.try(s.visitor(r)) {
		return hiddenHead()
	}
	h, ok := pageHead{}, false
	token, invited := strings.CutPrefix(rest, "join/")
	switch {
	case kind == "u":
		h, ok = s.personHead(r, rest)
	case kind == "join":
		h, ok = s.inviteHead(r, rest)
	case invited:
		h, ok = s.groupInviteHead(r, token)
	default:
		h, ok = s.groupHead(r, rest)
	}
	if !ok {
		return hiddenHead()
	}
	return h
}

func boardHead(rest string) pageHead {
	b, ok := readBoard(rest)
	if !ok {
		h := hiddenHead()
		h.title = "Leaderboard"
		return h
	}
	return pageHead{title: b.title(), path: b.path, picture: "/board.png",
		description: b.pick("Who coded the most this week? See the top coders by country and language, and find out where you stand.",
			"Who codes the most in %c? See this week’s top coders and their languages, and find out where you stand.",
			"Who writes the most %l? See this week’s top %l coders around the world, and find out where you stand.",
			"Who writes the most %l in %c? See this week’s top coders, and find out where you stand."),
		alt: "Who coded the most? This week’s top coders, by country and language."}
}

func (s *Server) personHead(r *http.Request, name string) (pageHead, bool) {
	u, p, err := s.publicUserNamed(r.Context(), name)
	if err != nil {
		return pageHead{}, false
	}
	who := p.DisplayName
	if who == "" {
		who = u.Username
	}
	about := ""
	if p.Bio != "" {
		about = sentence(p.Bio)
	}
	about += "See how much " + who + " codes, in which languages and editors."
	person := map[string]any{"@type": "Person", "name": who, "alternateName": u.Username}
	if p.Bio != "" {
		person["description"] = p.Bio
	}
	at := "/u/" + u.Username
	return pageHead{title: who + "’s coding time", description: about, path: at, picture: "/profile.png", alt: "Every hour of code, on the record.",
		data: map[string]any{"@type": "ProfilePage", "mainEntity": person}}, true
}

func (s *Server) groupHead(r *http.Request, slug string) (pageHead, bool) {
	g, err := s.store.GroupBySlug(r.Context(), slug)
	if err != nil || g.Private {
		return pageHead{}, false
	}
	at := "/groups/" + g.Slug
	return pageHead{title: "Join " + g.Name, description: groupAbout(g), path: at, picture: at + ".png", alt: "You’re invited to " + g.Name + ", " + groupSize(g)}, true
}

func (s *Server) groupInviteHead(r *http.Request, token string) (pageHead, bool) {
	g, err := s.store.GroupByInvite(r.Context(), token)
	if err != nil {
		return pageHead{}, false
	}
	title := "You’re invited to " + g.Name
	return pageHead{title: title, description: groupAbout(g), picture: "/group.png", alt: "You’re invited.", hidden: true}, true
}

func (s *Server) inviteHead(r *http.Request, token string) (pageHead, bool) {
	inv, err := s.store.InviteByToken(r.Context(), token)
	if err != nil {
		return pageHead{}, false
	}
	org, err := s.store.OrgByID(r.Context(), inv.OrgID)
	if err != nil {
		return pageHead{}, false
	}
	title := "You’re invited to join " + org.Name
	return pageHead{title: title, picture: "/invite.png", alt: "Your team saved you a seat.", hidden: true,
		description: "Track your coding time together with " + org.Name + ". Your time stays yours; the organization sees totals."}, true
}

func groupAbout(g store.Group) string {
	about := ""
	if g.Description != "" {
		about = sentence(g.Description)
	}
	return about + groupSize(g) + " comparing their coding time. Join, connect your editor and see where you stand."
}

func groupSize(g store.Group) string {
	if g.Members == 1 {
		return "1 member"
	}
	return strconv.Itoa(g.Members) + " members"
}

// sentence ends someone's own words so that others can follow.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if last := []rune(s); len(last) > 0 && !unicode.IsPunct(last[len(last)-1]) {
		s += "."
	}
	return s + " "
}

// publicBase is the address people reach this server at, or "" when it
// doesn't know. Search engines and previews need whole addresses.
func (s *Server) publicBase() string {
	if u, err := url.Parse(s.cfg.PublicURL); err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimRight(s.cfg.PublicURL, "/")
}

func escapePath(p string) string { return (&url.URL{Path: p}).EscapedPath() }

const plainTitle = "<title>TimeCodin</title>"

// withHead puts a page's own title and preview into the app shell. The policy
// for scripts stays right: the only one added holds data, which never runs.
func (s *Server) withHead(shell string, h pageHead) string {
	var b strings.Builder
	tag := func(kind, name, content string) {
		b.WriteString("<meta " + kind + `="` + name + `" content="` + html.EscapeString(content) + `"/>`)
	}
	title := h.title
	if !strings.HasPrefix(title, "TimeCodin") {
		title += " · TimeCodin"
	}
	b.WriteString("<title>" + html.EscapeString(title) + "</title>")
	tag("name", "description", h.description)
	tag("property", "og:type", "website")
	tag("property", "og:site_name", "TimeCodin")
	tag("property", "og:title", h.title)
	tag("property", "og:description", h.description)
	if h.hidden {
		tag("name", "robots", "noindex")
	}
	if base := s.publicBase(); base != "" {
		if h.path != "" {
			page := base + escapePath(h.path)
			tag("property", "og:url", page)
			b.WriteString(`<link rel="canonical" href="` + html.EscapeString(page) + `"/>`)
		}
		tag("property", "og:image", base+"/share"+escapePath(h.picture))
		tag("property", "og:image:type", "image/png")
		tag("property", "og:image:width", "1200")
		tag("property", "og:image:height", "630")
		tag("property", "og:image:alt", h.alt)
		tag("name", "twitter:card", "summary_large_image")
		if h.data != nil {
			h.data["@context"] = "https://schema.org"
			h.data["url"] = base + escapePath(h.path)
			// Marshal writes <, > and & as escapes, so nothing ends the element.
			if data, err := json.Marshal(h.data); err == nil {
				b.WriteString(`<script type="application/ld+json">` + string(data) + `</script>`)
			}
		}
	}
	return strings.Replace(shell, plainTitle, b.String(), 1)
}

func writePage(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(page))
}
