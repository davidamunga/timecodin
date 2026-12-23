package store

import (
	"context"
	"testing"
	"time"
)

// Nothing is sent on behalf of a suspended account.
func TestSuspendedStopsSending(t *testing.T) {
	ctx := context.Background()
	for name, open := range backends(t) {
		t.Run(name, func(t *testing.T) {
			st := open(t)
			defer st.Close()
			u, _, err := st.CreateUser(ctx, "alice")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetPrefs(ctx, u.ID, Prefs{DigestURL: "https://example.com/hook", DigestEnabled: true}); err != nil {
				t.Fatal(err)
			}
			count := func() [2]int {
				t.Helper()
				d, err := st.DigestDue(ctx)
				if err != nil {
					t.Fatal(err)
				}
				f, err := st.EnabledForwards(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.ReportTargets(ctx); err != nil {
					t.Fatal(err)
				}
				return [2]int{len(d), len(f)}
			}
			before := count()
			if before[0] != 1 {
				t.Fatalf("before: %v", before)
			}
			if err := st.SetSuspended(ctx, u.ID, true); err != nil {
				t.Fatal(err)
			}
			if got := count(); got != [2]int{} {
				t.Fatalf("suspended: %v", got)
			}
			stats, err := st.UserStats(ctx)
			if err != nil || !stats[0].Suspended {
				t.Fatalf("%+v %v", stats, err)
			}
			if err := st.SetSuspended(ctx, u.ID, false); err != nil {
				t.Fatal(err)
			}
			if got := count(); got != before {
				t.Fatalf("let back in: %v", got)
			}
			// Deleting a suspended account leaves nothing for the next one's id.
			if err := st.SetSuspended(ctx, u.ID, true); err != nil {
				t.Fatal(err)
			}
			if err := st.DeleteUser(ctx, u.ID); err != nil {
				t.Fatal(err)
			}
			if off, err := st.Suspended(ctx, u.ID); err != nil || off {
				t.Fatalf("after deleting: %v %v", off, err)
			}
			if _, err := st.Health(ctx, time.Now()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
