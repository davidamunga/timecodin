package client

import "testing"

func TestZone(t *testing.T) {
	t.Setenv("TZ", ":Europe/Berlin")
	t.Setenv("TIMECODIN_TIMEZONE", "Africa/Nairobi")
	if got := Zone(); got != "Africa/Nairobi" {
		t.Errorf("the editor's zone: %q", got)
	}
	// A name nobody knows is passed over.
	t.Setenv("TIMECODIN_TIMEZONE", "Mars/Olympus")
	if got := Zone(); got != "Europe/Berlin" {
		t.Errorf("TZ: %q", got)
	}
}
