package totp

import (
	"encoding/base32"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1, truncated to six digits.
func TestRFCVectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		got, err := CodeAt(secret, unix/Step)
		if err != nil || got != want {
			t.Errorf("t=%d: %s, want %s (%v)", unix, got, want, err)
		}
	}
}

func TestVerifyDriftAndReplay(t *testing.T) {
	s := NewSecret()
	now := time.Unix(1_800_000_000, 0)
	prev, _ := CodeAt(s, StepAt(now)-1)
	step, ok := Verify(s, prev, now, 0)
	if !ok || step != StepAt(now)-1 {
		t.Fatal("previous step should be accepted")
	}
	if _, ok := Verify(s, prev, now, step); ok {
		t.Fatal("a code must not work twice")
	}
	old, _ := CodeAt(s, StepAt(now)-3)
	if _, ok := Verify(s, old, now, 0); ok {
		t.Fatal("a code from 90 seconds ago must fail")
	}
	cur, _ := CodeAt(s, StepAt(now))
	if _, ok := Verify(s, cur[:3]+" "+cur[3:], now, 0); !ok {
		t.Fatal("a spaced code should be accepted")
	}
}
