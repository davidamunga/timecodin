package heartbeat

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// Built one at a time, the totals per day and project match ComputeSpans.
func TestSpanBuilderMatchesComputeSpans(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	at := 1.76e9
	var hbs []Heartbeat
	for range 5000 {
		at += rng.Float64() * []float64{5, 60, 1200}[rng.IntN(3)]
		hbs = append(hbs, Heartbeat{Time: at, Entity: "/f" + string(rune('a'+rng.IntN(5))), Project: []string{"p", "q", ""}[rng.IntN(3)], Language: []string{"Go", "TS"}[rng.IntN(2)]})
	}
	loc, _ := time.LoadLocation("Asia/Kathmandu") // 5:45 ahead: days that don't start on the hour
	start, end := time.Unix(int64(hbs[0].Time), 0).In(loc), time.Unix(int64(at), 0).In(loc)
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, loc) }
	want := ComputeSpans(hbs, 0)
	for _, files := range []bool{true, false} {
		b := NewSpanBuilder(0)
		b.Files = files
		for _, h := range hbs {
			b.Add(h)
		}
		if b.Len() >= len(want) {
			t.Fatalf("nothing joined: %d of %d", b.Len(), len(want))
		}
		x, y := Summaries(want, day(start), day(end), loc), Summaries(b.Spans(), day(start), day(end), loc)
		for i := range x {
			if math.Abs(x[i].TotalSeconds-y[i].TotalSeconds) > 0.01 || len(x[i].Projects) != len(y[i].Projects) {
				t.Fatalf("files %v, %s: %v, want %v", files, x[i].Date, y[i].TotalSeconds, x[i].TotalSeconds)
			}
			for j := range x[i].Projects {
				if math.Abs(x[i].Projects[j].TotalSeconds-y[i].Projects[j].TotalSeconds) > 0.01 {
					t.Fatalf("%s project %+v, want %+v", x[i].Date, y[i].Projects[j], x[i].Projects[j])
				}
			}
		}
	}
}
