package api

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/card"
	"github.com/davidamunga/timecodin/internal/store"
)

// The pictures for links to a group, and the two files search engines ask for.

const (
	cardsHeld  = 50 // drawn pictures kept in memory, about 70 KB each
	cardWait   = 5 * time.Second
	sitemapMax = 10_000 // people listed
)

func (s *Server) shareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /share/groups/{file}", s.getGroupCard)
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
}

// cardCache keeps drawn pictures by what is on them. So one is drawn again as
// soon as something on it changes.
type cardCache struct {
	mu    sync.Mutex
	drawn map[string][]byte
	slot  chan struct{} // drawing takes some memory, so one at a time
}

var errCardBusy = errors.New("too many pictures to draw")

func (c *cardCache) png(ctx context.Context, d card.Invite) ([]byte, error) {
	key := fmt.Sprintf("%+v", d)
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

// mayDraw turns away someone asking for pictures faster than a person would.
func (s *Server) mayDraw(w http.ResponseWriter, r *http.Request) bool {
	if s.pageViews.try(s.visitor(r)) {
		return true
	}
	w.Header().Set("Retry-After", "60")
	writeErr(w, http.StatusTooManyRequests, "too many requests, try again in a minute")
	return false
}

// getGroupCard is a public group's invite: its name, what it is for and its
// size, as on the page. A private one looks missing.
func (s *Server) getGroupCard(w http.ResponseWriter, r *http.Request) {
	if !s.mayDraw(w, r) {
		return
	}
	slug, ok := strings.CutSuffix(r.PathValue("file"), ".png")
	g, err := s.store.GroupBySlug(r.Context(), slug)
	if !ok || (err == nil && g.Private) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, err, "picture")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=600")
	name := card.Clean(g.Name, "")
	if name == "" { // in letters the font doesn't have
		http.ServeFileFS(w, r, s.cfg.UI, "share/group.png")
		return
	}
	_, host, _ := strings.Cut(s.publicBase(), "://")
	s.sendCard(w, r, card.Invite{Name: name, About: card.Clean(g.Description, ""), Size: groupSize(g), Address: host + "/groups/" + g.Slug})
}

func (s *Server) sendCard(w http.ResponseWriter, r *http.Request, d card.Invite) {
	img, err := s.cards.png(r.Context(), d)
	if err != nil {
		w.Header().Del("Cache-Control")
		if errors.Is(err, errCardBusy) {
			w.Header().Set("Retry-After", "10")
			writeErr(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		s.fail(w, err, "picture")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(img)))
	w.Write(img)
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
// account, so the sitemap leaves them out.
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
	paths := []string{"/", "/about", "/changelog", "/groups", "/help", "/leaderboard"}
	for p := range boards {
		paths = append(paths, p)
	}
	sort.Strings(paths[6:])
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
