package heartbeat

import "testing"

func hb(t float64, project string) Heartbeat { return Heartbeat{Time: t, Project: project} }

func TestComputeDurations(t *testing.T) {
	tests := []struct {
		name    string
		in      []Heartbeat
		timeout float64
		want    []Duration
	}{
		{"empty", nil, 0, nil},
		{"single heartbeat has no bounded duration", []Heartbeat{hb(100, "a")}, 0, nil},
		{"contiguous merge", []Heartbeat{hb(100, "a"), hb(160, "a"), hb(220, "a")}, 0,
			[]Duration{{"a", 100, 120}}},
		{"gap over timeout is capped", []Heartbeat{hb(0, "a"), hb(10000, "a")}, 900,
			[]Duration{{"a", 0, 900}}},
		{"project change splits", []Heartbeat{hb(0, "a"), hb(60, "b"), hb(120, "b")}, 0,
			[]Duration{{"a", 0, 60}, {"b", 60, 60}}},
		{"unsorted input", []Heartbeat{hb(160, "a"), hb(100, "a"), hb(220, "a")}, 0,
			[]Duration{{"a", 100, 120}}},
		{"same-timestamp heartbeats add nothing", []Heartbeat{hb(100, "a"), hb(100, "a"), hb(160, "a")}, 0,
			[]Duration{{"a", 100, 60}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeDurations(tc.in, tc.timeout)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v want %v", got, tc.want)
				}
			}
		})
	}
}

func TestParseUserAgent(t *testing.T) {
	ed, os := ParseUserAgent("wakatime/v1.102.1 (darwin-23.4.0-arm64) go1.22.2 vscode/1.89.0 vscode-wakatime/24.4.1")
	if ed != "vscode" || os != "darwin" {
		t.Fatalf("got %q %q", ed, os)
	}
}

func TestDepsUnmarshal(t *testing.T) {
	var h Heartbeat
	if err := (&h).Dependencies.UnmarshalJSON([]byte(`"a, b"`)); err != nil || len(h.Dependencies) != 2 {
		t.Fatalf("string form: %v %v", h.Dependencies, err)
	}
	if err := (&h).Dependencies.UnmarshalJSON([]byte(`["x"]`)); err != nil || len(h.Dependencies) != 1 {
		t.Fatalf("array form: %v %v", h.Dependencies, err)
	}
}
