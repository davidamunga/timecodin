package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// coder signs up and codes for some minutes, ending just now.
func coder(t *testing.T, srv *httptest.Server, name, project, lang string, minutes int) *client {
	t.Helper()
	c := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(c.must(201, "POST", "/api/auth/register", `{"username":"`+name+`","password":"a-long-password"}`)), &reg)
	start := float64(time.Now().Unix() - int64(minutes*60) - 60)
	var hb []string
	for i := 0; i <= minutes; i++ {
		hb = append(hb, fmt.Sprintf(`{"entity":"/s/%s/x","type":"file","time":%f,"project":"%s","language":"%s"}`, project, start+float64(i*60), project, lang))
	}
	if code, out := do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, "["+strings.Join(hb, ",")+"]"); code != 201 {
		t.Fatalf("heartbeats: %d %s", code, out)
	}
	return c
}

type boardReply struct {
	Data      []boardRow
	People    int
	Countries []boardCountry
	Languages []string
	Language  string
	Matches   int
	Page      int
	Pages     int
	You       *boardRow
}

func board(t *testing.T, c *client, query string) boardReply {
	t.Helper()
	var b boardReply
	if err := json.Unmarshal([]byte(c.must(200, "GET", "/api/public/leaderboard"+query, "")), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func names(rows []boardRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Username)
	}
	return strings.Join(out, " ")
}

func TestLeaderboard(t *testing.T) {
	srv := accountServer(t)
	amina := coder(t, srv, "amina", "secret-one", "Go", 60)
	bo := coder(t, srv, "bobo", "secret-two", "Rust", 30)
	coder(t, srv, "quiet", "secret-three", "Go", 90)
	cy := coder(t, srv, "cyan", "secret-four", "Go", 45)
	anon := newClient(t, srv)

	if b := board(t, anon, ""); len(b.Data) != 0 {
		t.Fatalf("nobody chose to be on it: %+v", b.Data)
	}
	// The leaderboard needs a public page too.
	if out := amina.must(200, "PUT", "/api/account/profile", `{"public":false,"leaderboard":true}`); !strings.Contains(out, `"leaderboard":false`) {
		t.Fatalf("on the leaderboard while private: %s", out)
	}
	amina.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true,"country":"ke","display_name":"Amina  O."}`)
	bo.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true,"country":"KE"}`)
	cy.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true,"country":"FI"}`)

	// An hour typed in by hand moves nobody up.
	now := time.Now().Unix()
	bo.must(201, "POST", "/api/account/entries", fmt.Sprintf(`{"start":%d,"minutes":240,"project":"made-up","note":""}`, now-3*86400))

	raw := anon.must(200, "GET", "/api/public/leaderboard", "")
	if strings.Contains(raw, "secret-") || strings.Contains(raw, "quiet") {
		t.Fatalf("shows too much: %s", raw)
	}
	b := board(t, anon, "")
	if names(b.Data) != "amina cyan bobo" || b.Data[0].DisplayName != "Amina O." || b.Data[2].Total > 1900 || strings.Join(b.Data[0].Languages, " ") != "Go" {
		t.Fatalf("everyone: %+v", b.Data)
	}
	if len(b.Countries) != 2 || b.Countries[0].Code != "KE" || b.Countries[0].People != 2 {
		t.Fatalf("countries: %+v", b.Countries)
	}
	if b := board(t, bo, "?country=KE&days=30"); names(b.Data) != "amina bobo" || !b.Data[1].You || b.Data[1].Rank != 2 || len(b.Countries) != 2 {
		t.Fatalf("Kenya: %+v", b)
	}
	if b := board(t, anon, "?language=haskell"); len(b.Data) != 0 || b.Language != "Haskell" {
		t.Fatalf("a language nobody writes: %+v", b)
	}
	if b := board(t, anon, "?language=buy-my-pills"); b.Language != "" {
		t.Fatalf("a made-up language: %q", b.Language)
	}
	if b := board(t, anon, "?language=rust"); names(b.Data) != "bobo" || b.Language != "Rust" {
		t.Fatalf("Rust: %+v", b.Data)
	}
	anon.must(400, "GET", "/api/public/leaderboard?country=XX", "")
	// Someone found by name keeps their place among everyone.
	for find, want := range map[string]string{"BOB": "bobo", "amina+o.": "amina", "an": "cyan", "nobody": "", "quiet": ""} {
		b := board(t, bo, "?q="+find)
		if names(b.Data) != want || b.People != 3 || b.You != nil || want == "bobo" && b.Data[0].Rank != 3 {
			t.Errorf("looking for %s: %+v", find, b)
		}
	}
	anon.must(400, "GET", "/api/public/leaderboard?q="+strings.Repeat("a", boardFind+1), "")

	// Leaving works at once, though the days are kept for a while.
	cy.must(200, "PUT", "/api/account/profile", `{"leaderboard":false}`)
	if b := board(t, anon, ""); names(b.Data) != "amina bobo" {
		t.Fatalf("after leaving: %+v", b.Data)
	}
	// The first account runs the server, and can take someone off.
	var admin struct {
		Users []struct {
			ID       int64
			Username string
		}
	}
	json.Unmarshal([]byte(amina.must(200, "GET", "/api/admin", "")), &admin)
	for _, u := range admin.Users {
		if u.Username == "bobo" {
			path := fmt.Sprintf("/api/admin/users/%d/leaderboard", u.ID)
			bo.must(403, "PUT", path, `{"off":false}`)
			amina.must(204, "PUT", path, `{"off":true}`)
		}
	}
	if out := bo.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true}`); !strings.Contains(out, `"off_leaderboard":true`) {
		t.Fatalf("bobo isn't told: %s", out)
	}
	if b := board(t, anon, ""); names(b.Data) != "amina" {
		t.Fatalf("after the admin took bobo off: %+v", b.Data)
	}
}

func TestProfileDetails(t *testing.T) {
	srv := accountServer(t)
	c := coder(t, srv, "dora", "hush-hush", "Go", 60)
	for _, bad := range []string{`{"country":"Kenya"}`, `{"country":"XX"}`, `{"display_name":"` + strings.Repeat("a", 41) + `"}`,
		"{\"display_name\":\"\u200d\u200d\"}", `{"bio":"` + strings.Repeat("b", 161) + `"}`} {
		c.must(400, "PUT", "/api/account/profile", bad)
	}
	// Characters that hide or reorder text are dropped.
	out := c.must(200, "PUT", "/api/account/profile", "{\"public\":true,\"display_name\":\"Do\u202era\u200b\",\"bio\":\"Line one\\nline two\",\"country\":\"TZ\"}")
	if !strings.Contains(out, `"display_name":"Dora"`) || !strings.Contains(out, `"bio":"Line one line two"`) {
		t.Fatalf("cleaned: %s", out)
	}
	// Sending one setting keeps the others.
	if out = c.must(200, "PUT", "/api/account/profile", `{"show_projects":false}`); !strings.Contains(out, `"country":"TZ"`) || !strings.Contains(out, `"public":true`) {
		t.Fatalf("kept: %s", out)
	}
	// Open to work is said only on a public page, and off until chosen.
	page := func() string { return newClient(t, srv).must(200, "GET", "/api/public/users/dora", "") }
	if strings.Contains(page(), "hireable") {
		t.Error("open to work without saying so")
	}
	c.must(200, "PUT", "/api/account/profile", `{"hireable":true,"leaderboard":true}`)
	if !strings.Contains(page(), `"hireable":true`) || !board(t, c, "").Data[0].Hireable {
		t.Error("doesn't say open to work")
	}
	if out := c.must(200, "PUT", "/api/account/profile", `{"public":false}`); !strings.Contains(out, `"hireable":false`) {
		t.Errorf("open to work while private: %s", out)
	}
	c.must(200, "PUT", "/api/account/profile", `{"public":true}`)
	out = newClient(t, srv).must(200, "GET", "/api/public/users/dora", "")
	for _, want := range []string{`"level":{"level":1`, `"achievements":[`, `"streak":{"current":`, `"country":"TZ"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "hush-hush") {
		t.Errorf("names a project: %s", out)
	}
}

type groupReply struct {
	Group     store.Group
	Role      string
	Data      []boardRow
	Removed   []string
	CanDelete bool `json:"can_delete"`
}

func TestPrivateGroup(t *testing.T) {
	srv := accountServer(t)
	coder(t, srv, "root", "p", "Go", 1) // the first account is the server's admin
	eve := coder(t, srv, "evelyn", "secret-app", "Go", 60)
	fay := coder(t, srv, "fayola", "secret-app", "Go", 30)
	gus := coder(t, srv, "gustav", "secret-app", "Go", 10)

	var g store.Group
	json.Unmarshal([]byte(eve.must(201, "POST", "/api/groups", `{"name":"Quiet Corner","description":"just us"}`)), &g)
	if !g.Private || strings.Contains(g.Slug, "quiet") {
		t.Fatalf("private is the default, and its address keeps the name to itself: %+v", g)
	}
	path := "/api/groups/" + g.Slug
	// To others it isn't there.
	fay.must(404, "GET", path, "")
	fay.must(404, "GET", "/api/public"+strings.TrimPrefix(path, "/api"), "")
	fay.must(404, "POST", path+"/join", "{}")
	fay.must(404, "DELETE", path, "")
	if out := fay.must(200, "GET", "/api/groups?q=quiet", ""); strings.Contains(out, "Quiet Corner") {
		t.Fatalf("listed: %s", out)
	}

	link := func() string {
		var l struct{ Token string }
		json.Unmarshal([]byte(eve.must(201, "POST", path+"/link", "{}")), &l)
		return l.Token
	}
	old := link()
	tok := link()
	fay.must(404, "GET", "/api/group-invites/"+old, "") // a new link ends the old one
	if out := newClient(t, srv).must(200, "GET", "/api/group-invites/"+tok, ""); !strings.Contains(out, "Quiet Corner") || strings.Contains(out, "evelyn") {
		t.Fatalf("invite: %s", out)
	}
	fay.must(200, "POST", "/api/group-invites/"+tok+"/accept", "{}")
	fay.must(200, "POST", "/api/group-invites/"+tok+"/accept", "{}") // twice changes nothing
	gus.must(200, "POST", "/api/group-invites/"+tok+"/accept", "{}")

	out := fay.must(200, "GET", path, "")
	var r groupReply
	json.Unmarshal([]byte(out), &r)
	if names(r.Data) != "evelyn fayola gustav" || r.Role != "member" || r.CanDelete || r.Data[0].Role != "owner" || strings.Contains(out, "secret-app") {
		t.Fatalf("members see: %s", out)
	}
	for _, call := range [][2]string{{"PATCH", path}, {"DELETE", path}, {"POST", path + "/link"}, {"DELETE", path + "/members/gustav"}} {
		fay.must(403, call[0], call[1], `{"name":"Mine now"}`)
	}
	// Its members agreed to be seen by each other only.
	eve.must(400, "PATCH", path, `{"private":false}`)
	eve.must(200, "PATCH", path, `{"name":"Quieter Corner"}`)

	// Someone removed loses sight of it, and the link won't let them back.
	eve.must(204, "DELETE", path+"/members/gustav", "")
	gus.must(404, "GET", path, "")
	gus.must(404, "POST", "/api/group-invites/"+tok+"/accept", "{}")
	tok = link()
	gus.must(409, "POST", "/api/group-invites/"+tok+"/accept", "{}")
	eve.must(204, "POST", path+"/members/gustav/allow", "{}")
	gus.must(200, "POST", "/api/group-invites/"+tok+"/accept", "{}")
	eve.must(404, "DELETE", path+"/members/evelyn", "") // the owner leaves instead

	// The group outlives its owner, and passes to who has been there longest.
	eve.must(204, "POST", path+"/leave", "{}")
	eve.must(404, "GET", path, "")
	json.Unmarshal([]byte(fay.must(200, "GET", path, "")), &r)
	if len(r.Data) != 2 || r.Role != "owner" {
		t.Fatalf("after the owner left: %+v", r)
	}
	fay.must(204, "DELETE", "/api/account", `{"password":"a-long-password","confirm":"fayola"}`)
	json.Unmarshal([]byte(gus.must(200, "GET", path, "")), &r)
	if len(r.Data) != 1 || r.Role != "owner" {
		t.Fatalf("after the next owner's account went: %+v", r)
	}
	gus.must(204, "POST", path+"/leave", "{}")
	gus.must(404, "GET", path, "")
}

func TestPublicGroup(t *testing.T) {
	srv := accountServer(t)
	admin := coder(t, srv, "root", "p", "Go", 1)
	hal := coder(t, srv, "halima", "p", "Go", 20)
	ivy := coder(t, srv, "ivyivy", "p", "Go", 40)
	for _, bad := range []string{`{"name":"x"}`, `{"name":"   "}`, "{\"name\":\"\u200b\u200b\u200b\"}", `{"name":"ok name","description":"` + strings.Repeat("d", 201) + `"}`} {
		hal.must(400, "POST", "/api/groups", bad)
	}
	var g store.Group
	json.Unmarshal([]byte(hal.must(201, "POST", "/api/groups", `{"name":"Nairobi Gophers","private":false}`)), &g)
	if g.Slug != "nairobi-gophers" {
		t.Fatalf("slug: %+v", g)
	}
	path := "/api/groups/" + g.Slug
	newClient(t, srv).must(401, "GET", path, "")
	// Its address works as an invite for anyone, without saying who is in it.
	if out := newClient(t, srv).must(200, "GET", "/api/public/groups/"+g.Slug, ""); !strings.Contains(out, "Nairobi Gophers") || strings.Contains(out, "halima") {
		t.Fatalf("invite: %s", out)
	}
	var again store.Group
	json.Unmarshal([]byte(ivy.must(201, "POST", "/api/groups", `{"name":"Nairobi Gophers","private":false}`)), &again)
	if again.Slug == g.Slug || !strings.HasPrefix(again.Slug, "nairobi-gophers-") {
		t.Fatalf("same name twice: %+v", again)
	}
	if out := ivy.must(200, "GET", "/api/groups?q=GOPHER", ""); !strings.Contains(out, g.Slug) {
		t.Fatalf("search: %s", out)
	}
	if out := ivy.must(200, "GET", "/api/groups?q=%25", ""); !strings.Contains(out, `"public":[]`) {
		t.Fatalf("a percent sign is just a character: %s", out)
	}
	ivy.must(201, "POST", "/api/groups", `{"name":"École 42","private":false}`)
	if out := hal.must(200, "GET", "/api/groups?q=%C3%89COLE", ""); !strings.Contains(out, "École 42") {
		t.Fatalf("search ignoring case: %s", out)
	}
	ivy.must(200, "POST", path+"/join", "{}")
	var r groupReply
	json.Unmarshal([]byte(ivy.must(200, "GET", path, "")), &r)
	if names(r.Data) != "ivyivy halima" || r.Role != "member" || !r.Data[0].You {
		t.Fatalf("group: %+v", r)
	}
	// Whoever runs the server can delete what is listed on it.
	ivy.must(403, "DELETE", path, "")
	admin.must(204, "DELETE", path, "")
	ivy.must(404, "GET", path, "")

	for i := range groupsOwned {
		hal.call("POST", "/api/groups", fmt.Sprintf(`{"name":"Group %d"}`, i))
	}
	if code, out := hal.call("POST", "/api/groups", `{"name":"One more"}`); code != 409 && code != 429 {
		t.Fatalf("no limit on groups: %d %s", code, out)
	}
}

func testPicture(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{200, uint8(x), uint8(y), 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func TestShrinkPicture(t *testing.T) {
	out, err := shrinkPicture(testPicture(300, 200))
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil || img.Bounds().Dx() != avatarSize || img.Bounds().Dy() != avatarSize {
		t.Fatalf("size: %v %v", img.Bounds(), err)
	}
	if _, err := shrinkPicture(testPicture(3, 5)); err != nil {
		t.Errorf("a tiny picture: %v", err)
	}
	for name, raw := range map[string][]byte{"not a picture": []byte("<svg onload=alert(1)>"), "empty": nil, "too wide": testPicture(avatarMaxSide+1, 1)} {
		if _, err := shrinkPicture(raw); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestPictureFromSignIn(t *testing.T) {
	f := newFakeIssuer(t)
	pics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(testPicture(200, 200)) }))
	t.Cleanup(pics.Close)
	f.users["sub-ana"]["picture"] = pics.URL + "/ana.png"
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	s := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{AllowSignup: true, ForwardPrivate: true,
		OAuth: []*OAuthProvider{OIDCProvider("oidc", "SSO", f.URL, "timecodin", "shh")}})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)

	ana := &client{t: t, srv: srv, c: browser(t)}
	signIn(t, ana.c, srv.URL, f, "sub-ana", "")
	const pic = "/api/public/users/ana-lee/avatar"
	for i := 0; ; i++ { // it is copied in the background
		if code, _ := ana.call("GET", pic, ""); code == 200 {
			break
		}
		if i > 200 {
			t.Fatal("the picture never came")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if out := ana.must(200, "GET", "/api/auth/me", ""); !strings.Contains(out, `"avatar":`) {
		t.Fatalf("me: %s", out)
	}

	anon, ben := newClient(t, srv), newClient(t, srv)
	ben.must(201, "POST", "/api/auth/register", `{"username":"benben","password":"a-long-password"}`)
	// Seen only by those who can see the person.
	anon.must(404, "GET", pic, "")
	ben.must(404, "GET", pic, "")
	anon.must(404, "GET", "/api/public/users/nobody/avatar", "")
	var g store.Group
	json.Unmarshal([]byte(ana.must(201, "POST", "/api/groups", `{"name":"Two of us"}`)), &g)
	var l struct{ Token string }
	json.Unmarshal([]byte(ana.must(201, "POST", "/api/groups/"+g.Slug+"/link", "{}")), &l)
	ben.must(200, "POST", "/api/group-invites/"+l.Token+"/accept", "{}")
	ben.must(200, "GET", pic, "")
	anon.must(404, "GET", pic, "")
	ana.must(200, "PUT", "/api/account/profile", `{"public":true}`)
	anon.must(200, "GET", pic, "")
	// The drawn picture instead.
	ana.must(200, "PUT", "/api/account/profile", `{"plain_picture":true}`)
	anon.must(404, "GET", pic, "")
	ben.must(404, "GET", pic, "")

	// Their own picture shows at once, in place of the drawn one, and a later
	// sign-in leaves it.
	ana.must(200, "PUT", "/api/account/profile", `{"public":false}`)
	anon.must(401, "PUT", "/api/account/picture", string(testPicture(300, 200)))
	ana.must(204, "PUT", "/api/account/picture", string(testPicture(300, 200)))
	if out := ana.must(200, "GET", "/api/account/profile", ""); !strings.Contains(out, `"own_picture":true`) || !strings.Contains(out, `"plain_picture":false`) {
		t.Fatalf("after uploading: %s", out)
	}
	ben.must(200, "GET", pic, "")
	anon.must(404, "GET", pic, "")
	u, _, err := st.UserForLogin(context.Background(), "ana-lee")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAvatar(context.Background(), u.ID, store.Avatar{Provider: "oidc", Image: []byte("x"), Updated: 1}); err != nil {
		t.Fatal(err)
	}
	first, _ := st.Avatar(context.Background(), u.ID)
	if first.Provider != store.OwnPicture {
		t.Fatal("a sign-in replaced the uploaded picture")
	}
	ana.must(204, "PUT", "/api/account/picture", string(testPicture(64, 64)))
	if second, _ := st.Avatar(context.Background(), u.ID); second.Updated <= first.Updated {
		t.Fatal("a new picture has the old one's address")
	}
	ana.must(400, "PUT", "/api/account/picture", "<svg onload=alert(1)>")
	ana.must(413, "PUT", "/api/account/picture", strings.Repeat("x", avatarMaxBytes+1))
	ana.must(204, "DELETE", "/api/account/picture", "")
	ana.must(404, "GET", pic, "")

	// On a public server, a picture address can't reach into the network.
	s.cfg.ForwardPrivate = false
	if err := s.saveAvatar(context.Background(), 99, "oidc", strings.Replace(pics.URL, "http://", "https://", 1)); err == nil || !strings.Contains(err.Error(), "blocked address") {
		t.Fatalf("reached a private address: %v", err)
	}
}

// The dashboard keeps its own list of countries, to name and offer them.
func TestCountriesMatchTheDashboard(t *testing.T) {
	src, err := os.ReadFile("../../web/src/lib/countries.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), countryTable) {
		t.Error("the dashboard has another list of countries")
	}
	if len(countries) != 250 || len(countryBySlug) != len(countries) {
		t.Errorf("%d countries with %d addresses", len(countries), len(countryBySlug))
	}
	for slug := range countryBySlug {
		if knownLanguages[slug] != "" || slug == "join" || strings.Trim(slug, "abcdefghijklmnopqrstuvwxyz-") != "" {
			t.Errorf("address %q", slug)
		}
	}
}

func TestBoardSlug(t *testing.T) {
	// The same cases as in web/src/lib/board-address.test.ts.
	for name, want := range map[string]string{"C++": "cpp", "C#": "csharp", "C": "c", "Objective-C++": "objective-cpp",
		"Emacs Lisp": "emacs-lisp", ".NET": "net", "Côte d’Ivoire": "cote-divoire", "Türkiye": "turkiye", "???": ""} {
		if got := boardSlug(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestBoardPages(t *testing.T) {
	rows := make([]boardRow, 2*boardPage+1)
	for i := range rows {
		rows[i].Rank = i + 1
	}
	for _, c := range []struct {
		asked             string
		page, first, size int
	}{{"", 1, 1, boardPage}, {"2", 2, boardPage + 1, boardPage}, {"3", 3, 2*boardPage + 1, 1}, {"99", 3, 2*boardPage + 1, 1}, {"-1", 1, 1, boardPage}, {"x", 1, 1, boardPage}} {
		cut, page, pages := pageOf(rows, c.asked)
		if pages != 3 || page != c.page || len(cut) != c.size || cut[0].Rank != c.first {
			t.Errorf("page %q: %d of %d, %d rows", c.asked, page, pages, len(cut))
		}
	}
	if cut, page, pages := pageOf(nil, "2"); len(cut) != 0 || page != 1 || pages != 1 {
		t.Errorf("an empty board: %d of %d", page, pages)
	}
}

func TestBoardWindow(t *testing.T) {
	today := utcDay(time.Now())
	d := &personDays{at: time.Now(), today: today.AddDate(0, 0, -2)}
	d.days[boardDays-1] = map[string]float64{"Go": 60}
	if d.keep() != boardTTL || (&personDays{}).keep() != boardRetry {
		t.Error("someone new isn't looked at sooner")
	}
	m := d.on(today)
	if m.days[boardDays-1] != nil || m.days[boardDays-3]["Go"] != 60 {
		t.Errorf("two days on: %v", m.days)
	}
	if d.on(d.today) != d || d.on(today.AddDate(0, 0, 40)).days[0] != nil {
		t.Error("same day, or long after")
	}
}

// Whatever a client calls its languages, others get a short list of readable
// names, and the server keeps little.
func TestBoardLanguages(t *testing.T) {
	total := map[string]float64{"Go": 1e6, "Ru\u202est": 1e5, "": 5, strings.Repeat("x", 200): 1e4}
	for i := range 5000 {
		total[fmt.Sprintf("made-up-%d", i)] = 1
	}
	shown := boardLanguages(total)
	names := map[string]bool{}
	for _, n := range shown {
		names[n] = true
		if len(n) > boardLangName {
			t.Errorf("long: %q", n)
		}
	}
	if len(names) > boardLangs+2 || shown["Go"] != "Go" || shown["Ru\u202est"] != "Rust" || shown[""] != "" {
		t.Errorf("%d names, %v", len(names), shown["Go"])
	}
}

func TestDroppedResultsStayDropped(t *testing.T) {
	var c insightsCache
	v := c.version(7)
	c.forget(7)
	c.put("7|x", heartbeat.Insights{}, 7, v)
	if _, ok := c.get("7|x"); ok {
		t.Error("kept what was worked out before the change")
	}
	c.put("7|x", heartbeat.Insights{}, 7, c.version(7))
	if _, ok := c.get("7|x"); !ok {
		t.Error("not kept")
	}
}

// People leaving at the same moment never leave a group without an owner.
func TestLeavingTogether(t *testing.T) {
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	var ids []int64
	for i := range 6 {
		u, _, err := st.CreateUser(ctx, fmt.Sprintf("leaver%d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
	}
	for round := range 15 {
		g, err := st.CreateGroup(ctx, ids[0], store.Group{Slug: fmt.Sprintf("round-%d", round), Name: "Round", Private: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids[1:] {
			if err := st.JoinGroup(ctx, g.ID, id); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		for _, id := range ids[:5] {
			wg.Go(func() {
				if err := st.LeaveGroup(ctx, g.ID, id); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if role, err := st.GroupRole(ctx, g.ID, ids[5]); role != store.GroupOwner {
			t.Fatalf("the last one is %q, %v", role, err)
		}
	}
}
