package api

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// The global leaderboard ranks everyone who chose to be on it by time coded
// in the last 7 or 30 days. Only time an editor or agent recorded counts, not
// time typed in by hand. Groups rank their members the same way.
//
// Adding up a month for many people is heavy for a small server, so each
// person's days are kept for a while and added up again in the background, one
// person at a time. Who is on the board is asked every time, so someone who
// leaves it is gone at once.

const (
	boardDays = 30
	boardPage = 50     // people on one page
	boardFind = 60     // longest search
	boardHeld = 20_000 // most people whose days are kept in memory

	// Language names come from whoever sends the time, so a person keeps only
	// their biggest ones; the rest count as "Other".
	boardLangs    = 20
	boardLangName = 40
	boardShown    = 4           // languages listed for one person
	boardRetry    = time.Minute // after adding someone up failed
)

// These are variables so tests need not wait.
var (
	boardTTL  = 10 * time.Minute
	boardWait = 5 * time.Second // how long a request waits for missing people
)

type personDays struct {
	at    time.Time // when these were added up, zero when that never worked
	tried time.Time
	today time.Time                     // the UTC day the last one is
	days  [boardDays]map[string]float64 // seconds by language; today last
}

// on returns the days as seen on a later day: the window moves along, with
// nothing yet in its newest days.
func (d *personDays) on(today time.Time) *personDays {
	n := int(today.Sub(d.today).Hours() / 24)
	if n <= 0 {
		return d
	}
	moved := &personDays{at: d.at, tried: d.tried, today: today}
	if n < boardDays {
		copy(moved.days[:], d.days[n:])
	}
	return moved
}

// keep is how long the days are good for. Someone without any time may just
// have started, and is quick to add up, so they are looked at again sooner.
func (d *personDays) keep() time.Duration {
	for _, day := range d.days {
		if len(day) > 0 {
			return boardTTL
		}
	}
	return min(boardRetry, boardTTL)
}

func utcDay(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

type boardCache struct {
	mu      sync.Mutex
	people  map[int64]*personDays
	queue   map[int64]bool
	running bool
	filling int64         // who is being added up now
	changed bool          // what counts for them changed meanwhile
	idle    chan struct{} // closed when the queue has been worked off
}

// boardRow is one person in a ranking.
type boardRow struct {
	Rank        int      `json:"rank"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name,omitempty"`
	Country     string   `json:"country,omitempty"`
	Avatar      int64    `json:"avatar,omitempty"`
	Public      bool     `json:"public"`
	Hireable    bool     `json:"hireable,omitempty"`
	Total       float64  `json:"total_seconds"`
	ActiveDays  int      `json:"active_days"`
	Languages   []string `json:"languages"` // most used first
	You         bool     `json:"you,omitempty"`
	Role        string   `json:"role,omitempty"`

	id    int64
	langs map[string]float64
}

// daysOf returns the kept days of these people. Old ones are renewed in the
// background. Missing and very old ones are waited for, but not for long:
// pending says some are still being added up.
func (s *Server) daysOf(ctx context.Context, people []store.Person) (got map[int64]*personDays, pending bool) {
	b := &s.board
	collect := func() (missing int, idle chan struct{}) {
		b.mu.Lock()
		defer b.mu.Unlock()
		got = make(map[int64]*personDays, len(people))
		now := time.Now()
		today := utcDay(now)
		for _, p := range people {
			d := b.people[p.ID]
			if d != nil {
				got[p.ID] = d.on(today)
			}
			if d == nil || now.Sub(d.at) > 2*boardTTL {
				missing++
			}
			if d == nil || (now.Sub(d.at) > d.keep() && now.Sub(d.tried) > min(boardRetry, boardTTL)) {
				if b.queue == nil {
					b.queue = map[int64]bool{}
				}
				b.queue[p.ID] = true
			}
		}
		if len(b.queue) > 0 && !b.running {
			b.running, b.idle = true, make(chan struct{})
			go s.fillBoard()
		}
		if !b.running {
			return missing, nil
		}
		return missing, b.idle
	}
	missing, idle := collect()
	if missing == 0 || idle == nil {
		return got, missing > 0
	}
	t := time.NewTimer(boardWait)
	defer t.Stop()
	select {
	case <-idle:
	case <-t.C:
	case <-ctx.Done():
	}
	missing, _ = collect()
	return got, missing > 0
}

// fillBoard works off the queue, one person at a time.
func (s *Server) fillBoard() {
	b := &s.board
	for {
		b.mu.Lock()
		var id int64
		for id = range b.queue {
			break
		}
		if len(b.queue) == 0 {
			b.running = false
			close(b.idle)
			b.mu.Unlock()
			return
		}
		b.filling, b.changed = id, false
		b.mu.Unlock()

		d, err := s.addUpDays(context.Background(), id, time.Now())
		if err != nil {
			s.log.Error("leaderboard", "user", id, "err", err)
		}
		b.mu.Lock()
		b.filling = 0
		if b.changed {
			// Added up with what counted before: throw it away. Whoever asks
			// next, or is waiting now, gets it added up again.
			b.mu.Unlock()
			continue
		}
		delete(b.queue, id)
		if b.people == nil || len(b.people) >= boardHeld {
			b.people = map[int64]*personDays{}
		}
		if err != nil {
			// Keep what there was, and try again later.
			kept := personDays{today: d.today}
			if old := b.people[id]; old != nil {
				kept = *old
			}
			kept.tried = time.Now()
			d = &kept
		}
		b.people[id] = d
		b.mu.Unlock()
	}
}

func (s *Server) addUpDays(ctx context.Context, userID int64, now time.Time) (*personDays, error) {
	today := utcDay(now)
	d := &personDays{at: now, tried: now, today: today}
	first := today.AddDate(0, 0, -(boardDays - 1))
	spans, _, _, err := s.recorded(ctx, userID, float64(first.Unix()), float64(now.Unix()), s.timeout, false)
	if err != nil {
		return d, err
	}
	total := map[string]float64{}
	for key, day := range heartbeat.SplitByDay(spans, time.UTC) {
		t, err := time.Parse(time.DateOnly, key)
		if err != nil {
			continue
		}
		i := int(t.Sub(first).Hours() / 24)
		if i < 0 || i >= boardDays {
			continue
		}
		langs := map[string]float64{}
		for _, sp := range day {
			langs[sp.Language] += sp.Duration
			total[sp.Language] += sp.Duration
		}
		d.days[i] = langs
	}
	shown := boardLanguages(total)
	for i, day := range d.days {
		if day == nil {
			continue
		}
		few := map[string]float64{}
		for l, secs := range day {
			few[shown[l]] += secs
		}
		d.days[i] = few
	}
	return d, nil
}

// boardLanguages gives the name each language is shown under to others.
func boardLanguages(total map[string]float64) map[string]string {
	names := make([]string, 0, len(total))
	for l := range total {
		names = append(names, l)
	}
	sort.Slice(names, func(i, j int) bool {
		if total[names[i]] != total[names[j]] {
			return total[names[i]] > total[names[j]]
		}
		return names[i] < names[j]
	})
	shown := make(map[string]string, len(names))
	for i, l := range names {
		clean := []rune(cleanLine(l))
		switch {
		case l == "":
			shown[l] = ""
		case i >= boardLangs || len(clean) == 0:
			shown[l] = "Other"
		default:
			shown[l] = string(clean[:min(len(clean), boardLangName)])
		}
	}
	return shown
}

// tooMany turns away someone opening rankings faster than a person would.
func (s *Server) tooMany(w http.ResponseWriter, who string) bool {
	if s.boardViews.try(who) {
		return false
	}
	w.Header().Set("Retry-After", "60")
	writeErr(w, http.StatusTooManyRequests, "too many requests, try again in a minute")
	return true
}

// rank orders people by time over the last days, in one language when lang
// is set. People with none are left out unless all is set.
func rank(people []store.Person, got map[int64]*personDays, days int, lang string, all bool, me int64) []boardRow {
	rows := make([]boardRow, 0, len(people))
	counts := isLanguage(lang)
	for _, p := range people {
		row := boardRow{id: p.ID, Username: p.Username, DisplayName: p.DisplayName, Country: p.Country, Avatar: p.Avatar,
			Public: p.Public, Hireable: p.Hireable, Role: p.Role, You: p.ID == me, langs: map[string]float64{}}
		if d := got[p.ID]; d != nil {
			for _, day := range d.days[boardDays-days:] {
				var t float64
				for l, secs := range day {
					row.langs[l] += secs
					if counts(l) {
						t += secs
					}
				}
				row.Total += t
				if t > 0 {
					row.ActiveDays++
				}
			}
		}
		if row.Total == 0 && !all {
			continue
		}
		row.Languages = mostUsed(row.langs)
		row.Languages = row.Languages[:min(len(row.Languages), boardShown)]
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Total > rows[j].Total })
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].Total == rows[i-1].Total {
			rows[i].Rank = rows[i-1].Rank
		}
	}
	return rows
}

// mostUsed lists languages by time, without the time that has none.
func mostUsed(langs map[string]float64) []string {
	list := make([]string, 0, len(langs))
	for l, secs := range langs {
		if l != "" && l != "Other" && secs > 0 {
			list = append(list, l)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if langs[list[i]] != langs[list[j]] {
			return langs[list[i]] > langs[list[j]]
		}
		return list[i] < list[j]
	})
	return list
}

func boardPeriod(r *http.Request) int {
	if r.URL.Query().Get("days") == "30" {
		return 30
	}
	return 7
}

func (s *Server) boardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/public/leaderboard", s.getBoard)
}

func isYou(r boardRow) bool { return r.You }

// findPeople keeps those with find, in lower case, in their name or
// username. They keep the place they have among everyone.
func findPeople(rows []boardRow, find string) []boardRow {
	out := []boardRow{}
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Username), find) || strings.Contains(strings.ToLower(r.DisplayName), find) {
			out = append(out, r)
		}
	}
	return out
}

// pageOf cuts out the page asked for, or the nearest there is.
func pageOf(rows []boardRow, asked string) (cut []boardRow, page, pages int) {
	pages = max(1, (len(rows)+boardPage-1)/boardPage)
	page, _ = strconv.Atoi(asked)
	page = min(max(page, 1), pages)
	from := (page - 1) * boardPage
	return rows[from:min(from+boardPage, len(rows))], page, pages
}

type boardCountry struct {
	Code   string  `json:"code"`
	People int     `json:"people"`
	Total  float64 `json:"total_seconds"`
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	if s.tooMany(w, s.visitor(r)) {
		return
	}
	country := strings.ToUpper(r.URL.Query().Get("country"))
	if country != "" && countries[country] == "" {
		writeErr(w, http.StatusBadRequest, "unknown country")
		return
	}
	lang := r.URL.Query().Get("language")
	days := boardPeriod(r)
	people, err := s.store.BoardPeople(r.Context())
	if err != nil {
		s.fail(w, err, "leaderboard")
		return
	}
	got, pending := s.daysOf(r.Context(), people)
	me := s.viewer(r).ID

	// Countries and languages are counted over everyone, so they can be
	// picked from whatever is being shown.
	everyone := rank(people, got, days, lang, false, me)
	byCode := map[string]*boardCountry{}
	langTime := map[string]float64{}
	for _, row := range rank(people, got, days, "", false, me) {
		for l, secs := range row.langs {
			langTime[l] += secs
		}
	}
	for _, row := range everyone {
		if row.Country != "" {
			c := byCode[row.Country]
			if c == nil {
				c = &boardCountry{Code: row.Country}
				byCode[row.Country] = c
			}
			c.People++
			c.Total += row.Total
		}
	}
	shown := everyone
	if country != "" {
		var there []store.Person
		for _, p := range people {
			if p.Country == country {
				there = append(there, p)
			}
		}
		shown = rank(there, got, days, lang, false, me)
	}
	list := make([]boardCountry, 0, len(byCode))
	for _, c := range byCode {
		list = append(list, *c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Total != list[j].Total {
			return list[i].Total > list[j].Total
		}
		return list[i].Code < list[j].Code
	})
	// One entry for each address, under the name most time was sent with. The
	// language asked for is named the same way, or as we know it; "" says
	// there is no such leaderboard.
	langs, asked := []string{}, boardSlug(lang)
	name, slugs := knownLanguages[asked], map[string]bool{}
	for _, l := range mostUsed(langTime) {
		slug := boardSlug(l)
		if slug == "" || slugs[slug] {
			continue
		}
		slugs[slug] = true
		langs = append(langs, l)
		if slug == asked {
			name = l
		}
	}

	total := len(shown)
	find := strings.ToLower(cleanLine(r.URL.Query().Get("q")))
	if len([]rune(find)) > boardFind {
		writeErr(w, http.StatusBadRequest, "search for something shorter")
		return
	}
	if find != "" {
		shown = findPeople(shown, find)
	}
	rows, page, pages := pageOf(shown, r.URL.Query().Get("page"))
	resp := map[string]any{"days": days, "people": total, "matches": len(shown), "page": page, "pages": pages, "data": rows, "countries": list, "language": name, "languages": langs[:min(len(langs), 30)], "pending": pending}
	if find == "" && !slices.ContainsFunc(rows, isYou) {
		if i := slices.IndexFunc(shown, isYou); i >= 0 {
			resp["you"] = shown[i] // on another page
		}
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	writeJSON(w, http.StatusOK, resp)
}
