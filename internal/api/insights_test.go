package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestInsightsAndPrefs(t *testing.T) {
	srv := accountServer(t)
	a := newClient(t, srv)
	var reg struct {
		APIKey string `json:"api_key"`
	}
	json.Unmarshal([]byte(a.must(201, "POST", "/api/auth/register", `{"username":"ines","password":"ines-password"}`)), &reg)

	// 40 minutes on one project, starting an hour ago: one focus session today.
	start := float64(time.Now().Add(-time.Hour).Unix())
	var hb []string
	for i := 0; i <= 40; i++ {
		hb = append(hb, fmt.Sprintf(`{"entity":"/s/x.go","type":"file","time":%f,"project":"deep","language":"Go"}`, start+float64(i*60)))
	}
	do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", reg.APIKey, "["+strings.Join(hb, ",")+"]")

	var in struct {
		Today struct {
			Seconds  float64 `json:"seconds"`
			Focus    int     `json:"focus"`
			Segments []struct{ Project string }
		} `json:"today"`
		Streak struct {
			Current   int  `json:"current"`
			TodayDone bool `json:"today_done"`
		} `json:"streak"`
		Goal struct {
			Target float64 `json:"target"`
		} `json:"goal"`
		Records []struct{ Key string } `json:"records"`
	}
	// The last hour must fall inside one day; near UTC midnight, look from
	// a zone twelve hours ahead.
	tz := "?timezone=UTC"
	if time.Now().UTC().Hour() < 2 {
		tz = "?timezone=Etc/GMT-12"
	}
	json.Unmarshal([]byte(a.must(200, "GET", "/api/insights"+tz, "")), &in)
	if in.Today.Seconds != 2400 || in.Today.Focus != 1 || len(in.Today.Segments) != 1 || in.Today.Segments[0].Project != "deep" {
		t.Fatalf("today: %+v", in.Today)
	}
	if in.Streak.Current != 1 || !in.Streak.TodayDone || len(in.Records) == 0 {
		t.Fatalf("streak/records: %+v", in)
	}

	a.must(400, "PUT", "/api/account/prefs", `{"weekly_goal_minutes":-5}`)
	a.must(400, "PUT", "/api/account/prefs", `{"timezone":"Mars/Olympus"}`)
	a.must(400, "PUT", "/api/account/prefs", `{"digest_enabled":true}`)
	a.must(400, "PUT", "/api/account/prefs", `{"digest_url":"ftp://hooks.example.com/x"}`)
	out := a.must(200, "PUT", "/api/account/prefs", `{"weekly_goal_minutes":600,"weekends_off":true,"digest_url":"https://hooks.slack.com/services/T/B/secret"}`)
	if !strings.Contains(out, `"digest_host":"hooks.slack.com"`) || strings.Contains(out, "secret") || !strings.Contains(out, `"weekends_off":true`) {
		t.Fatalf("prefs: %s", out)
	}
	out = a.must(200, "PUT", "/api/account/prefs", `{"project_goal":{"project":"deep","weekly_minutes":120}}`)
	if !strings.Contains(out, `"project_goals":{"deep":120}`) || !strings.Contains(out, `"weekly_goal_minutes":600`) {
		t.Fatalf("partial update lost fields or goal: %s", out)
	}
	// The goal shows straight away: the cache is dropped on change.
	json.Unmarshal([]byte(a.must(200, "GET", "/api/insights"+tz, "")), &in)
	if in.Goal.Target != 36000 {
		t.Fatalf("goal after prefs: %+v", in.Goal)
	}
	a.must(400, "GET", "/api/insights?timezone=Nope/Nope", "")
	newClient(t, srv).must(401, "GET", "/api/insights", "")
}

func TestLeaderboardRanksConsistency(t *testing.T) {
	srv := accountServer(t)
	type person struct {
		c   *client
		key string
	}
	join := func(name string) person {
		c := newClient(t, srv)
		var reg struct {
			APIKey string `json:"api_key"`
		}
		json.Unmarshal([]byte(c.must(201, "POST", "/api/auth/register", `{"username":"`+name+`","password":"`+name+`-password"}`)), &reg)
		return person{c, reg.APIKey}
	}
	marathon, steady := join("marathon"), join("steady")
	marathon.c.must(201, "POST", "/api/orgs", `{"slug":"crew","name":"Crew"}`)
	marathon.c.must(201, "POST", "/api/orgs/crew/members", `{"username":"steady","role":"member"}`)
	steady.c.must(200, "POST", "/api/account/requests/crew/accept", `{}`)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	send := func(p person, day time.Time, mins int) {
		var hb []string
		for i := 0; i <= mins; i++ {
			hb = append(hb, fmt.Sprintf(`{"entity":"/x.go","type":"file","time":%d,"project":"p"}`, day.Add(9*time.Hour).Unix()+int64(i*60)))
		}
		do(t, "POST", srv.URL+"/api/v1/users/current/heartbeats.bulk", p.key, "["+strings.Join(hb, ",")+"]")
	}
	// Last period: marathon showed up more. This period: one long day against three short ones.
	for _, d := range []int{-9, -10, -11} {
		send(marathon, today.AddDate(0, 0, d), 30)
	}
	send(steady, today.AddDate(0, 0, -9), 30)
	send(marathon, today.AddDate(0, 0, -2), 180)
	for _, d := range []int{-1, -2, -3} {
		send(steady, today.AddDate(0, 0, d), 30)
	}

	var s struct {
		Members []struct {
			Username string `json:"username"`
			Days     int    `json:"active_days"`
			Focus    int    `json:"focus_sessions"`
			Move     int    `json:"move"`
		} `json:"members"`
	}
	start, end := today.AddDate(0, 0, -6).Format("2006-01-02"), today.Format("2006-01-02")
	json.Unmarshal([]byte(marathon.c.must(200, "GET", "/api/orgs/crew/summaries?timezone=UTC&start="+start+"&end="+end, "")), &s)
	if len(s.Members) != 2 || s.Members[0].Username != "steady" || s.Members[0].Days != 3 || s.Members[0].Move != 1 {
		t.Fatalf("steady first and up one: %+v", s.Members)
	}
	if m := s.Members[1]; m.Username != "marathon" || m.Focus != 1 || m.Move != -1 {
		t.Fatalf("marathon second, one focus session, down one: %+v", m)
	}
}
