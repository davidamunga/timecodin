package api

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"html"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBoardHead(t *testing.T) {
	for rest, want := range map[string]string{
		"":               "Coding leaderboard|/leaderboard",
		"/kenya":         "Top coders in Kenya|/leaderboard/kenya",
		"/united-states": "Top coders in the United States|/leaderboard/united-states",
		"/Go":            "Top Go coders|/leaderboard/go",
		"/kenya/cpp":     "C++ coders in Kenya|/leaderboard/kenya/cpp",
		"/buy-my-pills":  "Leaderboard|",
		"/go/kenya":      "Leaderboard|",
	} {
		h := boardHead(rest)
		if got := h.title + "|" + h.path; got != want || h.hidden != (h.path == "") || strings.Contains(h.description, "%") {
			t.Errorf("%s: %q, want %q (%+v)", rest, got, want, h)
		}
	}
}

func TestHeadCannotBeBrokenOutOf(t *testing.T) {
	s := &Server{cfg: Config{PublicURL: "https://time.example/"}}
	evil := `</script></title>"><script>alert(1)</script>`
	page := s.withHead("<head>"+plainTitle+"</head>", pageHead{title: evil, description: evil, alt: evil, path: "/u/x", picture: "/u/x.png",
		data: map[string]any{"name": evil}})
	if strings.Contains(page, "<script>") || strings.Count(page, "</script>") != 1 || strings.Contains(page, `"">`) {
		t.Error(page)
	}
	if page := (&Server{}).withHead(plainTitle, homeHead()); strings.Contains(page, "og:url") || strings.Contains(page, "og:image") {
		t.Error("made up its own address")
	}
}

// Every address that can be shared says what it is about and has a picture;
// what is private says nothing.
func TestLinkPreviews(t *testing.T) {
	st := openTestStore(t)
	t.Cleanup(func() { st.Close() })
	ui := fstest.MapFS{"_shell.html": {Data: []byte("<html><head>" + plainTitle + "</head></html>")}}
	var blank bytes.Buffer
	png.Encode(&blank, image.NewGray(image.Rect(0, 0, 1200, 630)))
	for _, name := range []string{"home", "profile", "group", "invite", "open"} {
		if _, err := os.Stat("../../web/public/share/" + name + ".png"); err != nil {
			t.Error(err)
		}
		ui["share/"+name+".png"] = &fstest.MapFile{Data: blank.Bytes()}
	}
	srv := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)),
		Config{AllowSignup: true, UI: ui, PublicURL: "https://time.example"}).Handler())
	t.Cleanup(srv.Close)
	anon := newClient(t, srv)
	ada := coder(t, srv, "ada", "secret-one", "Go", 60)
	coder(t, srv, "quiet", "secret-two", "Rust", 60)
	ada.must(200, "PUT", "/api/account/profile", `{"public":true,"leaderboard":true,"display_name":"Ada <L>","country":"KE","bio":"Counts & codes"}`)

	group := func(body string) string {
		var g struct{ Slug string }
		json.Unmarshal([]byte(ada.must(201, "POST", "/api/groups", body)), &g)
		return g.Slug
	}
	open := group(`{"name":"Open gophers","private":false}`)
	closed := group(`{"name":"Secret club","private":true}`)
	var link struct{ Token string }
	json.Unmarshal([]byte(ada.must(201, "POST", "/api/groups/"+closed+"/link", "{}")), &link)

	var team struct{ Token string }
	ada.must(201, "POST", "/api/orgs", `{"slug":"crew","name":"The Crew"}`)
	json.Unmarshal([]byte(ada.must(201, "POST", "/api/orgs/crew/invites", `{"role":"member"}`)), &team)
	if link.Token == "" || team.Token == "" {
		t.Fatal("no invite links to check")
	}

	meta := func(page, name string) string {
		m := regexp.MustCompile(`"` + regexp.QuoteMeta(name) + `" content="([^"]*)"`).FindStringSubmatch(page)
		if m == nil {
			return ""
		}
		return html.UnescapeString(m[1])
	}
	for path, want := range map[string]struct {
		title  string
		hidden bool
	}{
		"/":                          {homeTitle, false},
		"/login":                     {homeTitle, false},
		"/signup":                    {homeTitle, false},
		"/about":                     {"About", false},
		"/help":                      {"Help", false},
		"/changelog":                 {"What’s new", false},
		"/leaderboard":               {"Coding leaderboard", false},
		"/leaderboard/kenya/go":      {"Go coders in Kenya", false},
		"/leaderboard/japan":         {"Top coders in Japan", false},
		"/u/ada":                     {"Ada <L>’s coding time", false},
		"/groups":                    {"Code together", false},
		"/groups/" + open:            {"Join Open gophers", false},
		"/groups/join/" + link.Token: {"You’re invited to Secret club", true},
		"/join/" + team.Token:        {"You’re invited to join The Crew", true},
		// These look alike, whether or not they exist.
		"/u/quiet":           {"TimeCodin", true},
		"/u/nobody":          {"TimeCodin", true},
		"/groups/" + closed:  {"TimeCodin", true},
		"/groups/join/wrong": {"TimeCodin", true},
		"/join/wrong":        {"TimeCodin", true},
		"/o/ada/account":     {"TimeCodin", true},
	} {
		page := anon.must(200, "GET", path, "")
		if got := meta(page, "og:title"); got != want.title {
			t.Errorf("%s: title %q, want %q", path, got, want.title)
		}
		if got := meta(page, "robots") == "noindex"; got != want.hidden {
			t.Errorf("%s: hidden %v", path, got)
		}
		if meta(page, "description") == "" {
			t.Errorf("%s: no description", path)
		}
		if strings.Contains(page, link.Token) || strings.Contains(page, team.Token) {
			t.Errorf("%s gives away the invite", path)
		}
		picture := strings.TrimPrefix(meta(page, "og:image"), "https://time.example")
		if img, err := png.Decode(bytes.NewReader([]byte(anon.must(200, "GET", picture, "")))); err != nil || img.Bounds().Dx() != 1200 {
			t.Errorf("%s: picture %s: %v", path, picture, err)
		}
	}
	for _, picture := range []string{"/share/leaderboard/buy-my-pills.png", "/share/leaderboard/kenya",
		"/share/groups/" + open, "/share/groups/" + closed + ".png", "/share/groups/nothing.png"} {
		anon.must(404, "GET", picture, "")
	}
	if anon.must(200, "GET", "/share/groups/"+open+".png", "") == blank.String() {
		t.Error("a public group has no picture of its own")
	}
	// Only a leaderboard with someone on it is drawn.
	for path, drawn := range map[string]bool{"/share/leaderboard.png": true, "/share/leaderboard/kenya/go.png": true, "/share/leaderboard/japan.png": false} {
		if got := anon.must(200, "GET", path, "") != blank.String(); got != drawn {
			t.Errorf("%s: drawn %v", path, got)
		}
	}

	var urls struct {
		Loc []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal([]byte(anon.must(200, "GET", "/sitemap.xml", "")), &urls); err != nil {
		t.Fatal(err)
	}
	const at = "https://time.example"
	if got, want := strings.Join(urls.Loc, " "), strings.Join([]string{at + "/", at + "/about", at + "/changelog", at + "/groups", at + "/help", at + "/leaderboard", at + "/leaderboard/go", at + "/leaderboard/kenya",
		at + "/leaderboard/kenya/go", at + "/u/ada"}, " "); got != want {
		t.Errorf("sitemap: %s", got)
	}
	if out := anon.must(200, "GET", "/robots.txt", ""); !strings.Contains(out, "Sitemap: https://time.example/sitemap.xml") {
		t.Error(out)
	}
}
