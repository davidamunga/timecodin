package api

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/card"
	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// Pictures for link previews, and the two files search engines ask for.

const (
	cardsHeld  = 100 // drawn pictures kept in memory, about 50 KB each
	cardWait   = 5 * time.Second
	sitemapMax = 10_000 // people listed
)

func (s *Server) shareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /share/{path...}", s.getCard)
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
}

// cardCache keeps drawn pictures by what is on them. So one is drawn again as
// soon as something on it changes, and someone who left is not shown.
type cardCache struct {
	mu    sync.Mutex
	drawn map[string][]byte
	slot  chan struct{} // drawing takes some memory, so one at a time
}

var errCardBusy = errors.New("too many pictures to draw")

func (c *cardCache) png(ctx context.Context, d card.Card, key string) ([]byte, error) {
	portrait := d.Portrait
	d.Portrait = nil
	key = fmt.Sprintf("%s %+v", key, d)
	d.Portrait = portrait
	look := func() []byte {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.drawn[key]
	}
	if b := look(); b != nil {
		return b, nil
	}
	ctx, cancel := context.WithTimeout(ctx, cardWait)
	defer cancel()
	select {
	case c.slot <- struct{}{}:
	case <-ctx.Done():
		return nil, errCardBusy
	}
	defer func() { <-c.slot }()
	if b := look(); b != nil { // drawn while waiting
		return b, nil
	}
	b, err := d.PNG()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.drawn == nil || len(c.drawn) >= cardsHeld {
		c.drawn = map[string][]byte{}
	}
	c.drawn[key] = b
	return b, nil
}

func (s *Server) getCard(w http.ResponseWriter, r *http.Request) {
	if !s.pageViews.try(s.visitor(r)) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "too many requests, try again in a minute")
		return
	}
	what, ok := strings.CutSuffix(r.PathValue("path"), ".png")
	if !ok {
		writeErr(w, http.StatusNotFound, "no picture")
		return
	}
	d, key, err := s.cardFor(r.Context(), what)
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, errNotPublic) {
		writeErr(w, http.StatusNotFound, "no picture")
		return
	}
	var b []byte
	if err == nil {
		b, err = s.cards.png(r.Context(), d, key)
	}
	if errors.Is(err, errCardBusy) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	if err != nil {
		s.fail(w, err, "picture")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", "public, max-age=600")
	w.Write(b)
}

// cardFor decides what the picture at /share/<what>.png says. key tells apart
// what the card itself doesn't show in words.
func (s *Server) cardFor(ctx context.Context, what string) (d card.Card, key string, err error) {
	host := s.publicBase()
	if _, after, ok := strings.Cut(host, "://"); ok {
		host = after
	}
	kind, rest, _ := strings.Cut(what, "/")
	switch kind {
	case "home":
		return card.Card{Title: "Where did your coding time go?", Under: "Automatic time tracking for the editor you already use",
			Call: "Start tracking", Address: host}, "", nil
	case "leaderboard":
		b, ok := readBoard(rest)
		if !ok {
			return d, "", store.ErrNotFound
		}
		d, err = s.boardCard(ctx, b)
		d.Address = host + b.path
		return d, "", err
	case "u":
		return s.personCard(ctx, rest)
	case "groups":
		g, err := s.store.GroupBySlug(ctx, rest)
		if err == nil && g.Private {
			err = store.ErrNotFound
		}
		return groupCard(g, host+"/groups/"+g.Slug), "", err
	case "invite":
		if hash, ok := strings.CutPrefix(rest, "group/"); ok {
			g, err := s.store.GroupByInviteHash(ctx, hash)
			return groupCard(g, host), "", err
		}
		hash, ok := strings.CutPrefix(rest, "team/")
		if !ok {
			return d, "", store.ErrNotFound
		}
		inv, err := s.store.InviteByHash(ctx, hash)
		if err != nil {
			return d, "", store.ErrNotFound // used up or too old as well
		}
		org, err := s.store.OrgByID(ctx, inv.OrgID)
		return card.Card{Over: "You’re invited to join", Title: card.Clean(org.Name, "a team"), Under: "Track your coding time together",
			Call: "Accept the invite", Address: host}, "", err
	}
	return d, "", store.ErrNotFound
}

func groupCard(g store.Group, address string) card.Card {
	kind := "Public group · "
	if g.Private {
		kind = "Private group · "
	}
	return card.Card{Over: "You’re invited to", Title: card.Clean(g.Name, "a coding group"), Under: kind + groupSize(g),
		Call: "Join the group", Address: address}
}

func (s *Server) boardCard(ctx context.Context, b boardPlace) (card.Card, error) {
	all, err := s.store.BoardPeople(ctx)
	if err != nil {
		return card.Card{}, err
	}
	var people []store.Person
	for _, p := range all {
		if b.country == "" || p.Country == b.country {
			people = append(people, p)
		}
	}
	got, _ := s.daysOf(ctx, people)
	rows := rank(people, got, 7, b.language, false, 0)
	if len(rows) == 0 {
		return card.Card{
			Title: b.pick("Be the first on the board", "Be the first coder in %c", "Be the first %l coder", "Be the first %l coder in %c"),
			Under: "One command and your coding time counts", Call: "Get on the board"}, nil
	}
	d := card.Card{Title: b.pick("Who coded the most this week?", "Top coders in %c", "Top %l coders", "%l coders in %c"),
		Under: "Time coded in the last 7 days",
		Call:  b.pick("Where do you stand?", "Code in %c? Get on the board", "Write %l? Get on the board", "Write %l too? Get on the board")}
	for _, row := range rows[:min(3, len(rows))] {
		d.Rows = append(d.Rows, card.Row{Name: card.Clean(row.DisplayName, row.Username), Time: shortTime(row.Total), Share: row.Total / rows[0].Total})
	}
	for len(d.Rows) < 3 {
		d.Rows = append(d.Rows, card.Row{Name: "This could be you"})
	}
	return d, nil
}

func (s *Server) personCard(ctx context.Context, name string) (card.Card, string, error) {
	u, p, err := s.publicUserNamed(ctx, name)
	if err != nil {
		return card.Card{}, "", err
	}
	// The same 30 days as their page opens with.
	now := time.Now()
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	rg := dateRange{end.AddDate(0, 0, -29), end, time.Local}
	spans, err := s.userSpans(ctx, u.ID, rg, heartbeat.DefaultTimeout)
	if err != nil {
		return card.Card{}, "", err
	}
	total, langs := 0.0, map[string]float64{}
	d := card.Card{Username: u.Username, Name: card.Clean(p.DisplayName, u.Username), Over: "coded in the last 30 days"}
	for _, day := range heartbeat.Summaries(spans, rg.start, rg.end, rg.loc) {
		d.Days = append(d.Days, day.TotalSeconds)
		total += day.TotalSeconds
		for _, l := range day.Languages {
			langs[l.Name] += l.TotalSeconds
		}
	}
	d.Total = shortTime(total)
	if most := mostUsed(langs); len(most) > 0 {
		if l := card.Clean(most[0], ""); l != "" {
			d.Over += ", mostly in " + l
		}
	}
	var facts []string
	if d.Name != u.Username {
		facts = append(facts, u.Username)
	}
	if p.Country != "" {
		facts = append(facts, strings.TrimPrefix(countries[p.Country], "the "))
	}
	if in, err := s.publicInsights(ctx, u.ID); err == nil {
		facts = append(facts, "Level "+strconv.Itoa(in.Level.Level))
		if in.Streak.Current > 1 {
			facts = append(facts, strconv.Itoa(in.Streak.Current)+"-day streak")
		}
	}
	d.Under = strings.Join(facts, " · ")

	key := ""
	if v, err := s.store.AvatarVersion(ctx, u.ID); err == nil && v != 0 {
		if a, err := s.store.Avatar(ctx, u.ID); err == nil {
			if img, _, err := image.Decode(bytes.NewReader(a.Image)); err == nil { // our own small copy
				d.Portrait, key = img, strconv.FormatInt(v, 10)
			}
		}
	}
	return d, key, nil
}

// shortTime writes time the way the dashboard does.
func shortTime(secs float64) string {
	h, m := int(secs)/3600, int(secs)%3600/60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m == 0 && secs > 0:
		return "<1m"
	}
	return fmt.Sprintf("%dm", m)
}

// robots lets search engines in everywhere: the pages that are not for them
// say so themselves, which they can only read when they may open them.
func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, "User-agent: *\nAllow: /\n")
	if base := s.publicBase(); base != "" {
		fmt.Fprintf(w, "\nSitemap: %s/sitemap.xml\n", base)
	}
}

// sitemap lists the leaderboards that have someone on them, and the pages of
// the people there. Public groups are listed only for people with an
// account, so they are not in it.
func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	base := s.publicBase()
	if base == "" {
		writeErr(w, http.StatusNotFound, "this server doesn't know its own address: set TIMECODIN_PUBLIC_URL")
		return
	}
	if s.tooMany(w, s.visitor(r)) {
		return
	}
	people, err := s.store.BoardPeople(r.Context())
	if err != nil {
		s.fail(w, err, "sitemap")
		return
	}
	got, _ := s.daysOf(r.Context(), people)
	boards, users := map[string]bool{}, []string{}
	for _, row := range rank(people, got, boardDays, "", false, 0) {
		if row.Public && len(users) < sitemapMax {
			users = append(users, "/u/"+row.Username)
		}
		place := ""
		if row.Country != "" {
			place = "/leaderboard/" + boardSlug(strings.TrimPrefix(countries[row.Country], "the "))
			boards[place] = true
		}
		for _, l := range row.Languages {
			slug := boardSlug(l)
			if knownLanguages[slug] == "" {
				continue // its page has no title of its own
			}
			boards["/leaderboard/"+slug] = true
			if place != "" {
				boards[place+"/"+slug] = true
			}
		}
	}
	paths := []string{"/", "/leaderboard"}
	for p := range boards {
		paths = append(paths, p)
	}
	sort.Strings(paths[2:])
	sort.Strings(users)

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprint(w, xml.Header+`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`+"\n")
	for _, p := range append(paths, users...) {
		fmt.Fprint(w, "<url><loc>")
		_ = xml.EscapeText(w, []byte(base+escapePath(p)))
		fmt.Fprint(w, "</loc></url>\n")
	}
	fmt.Fprint(w, "</urlset>\n")
}
