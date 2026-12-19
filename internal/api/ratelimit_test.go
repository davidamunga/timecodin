package api

import (
	"testing"
	"time"
)

func TestIngestLimiter(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newIngestLimiter(3, time.Second)
	l.now = func() time.Time { return now }
	for i := range 3 {
		if ok, _ := l.allow(1); !ok {
			t.Fatalf("request %d refused inside the burst", i)
		}
	}
	ok, wait := l.allow(1)
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("over the burst: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.allow(2); !ok {
		t.Fatal("another user must have their own bucket")
	}
	now = now.Add(1500 * time.Millisecond)
	if ok, _ := l.allow(1); !ok {
		t.Fatal("a token should have come back")
	}
	if ok, _ := l.allow(1); ok {
		t.Fatal("only one token should have come back")
	}
	now = now.Add(time.Hour)
	l.prune(now)
	if len(l.buckets) != 0 {
		t.Fatalf("refilled buckets should be pruned, have %d", len(l.buckets))
	}
}
