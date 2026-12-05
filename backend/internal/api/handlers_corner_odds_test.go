package api

import (
	"testing"
	"time"
)

func TestCornerOddsFreshness(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		age  time.Duration
		want string
	}{
		{0, "fresh"}, {119 * time.Second, "fresh"}, {120 * time.Second, "fresh"}, {121 * time.Second, "stale"}, {-6 * time.Second, "stale"},
	} {
		if got := cornerOddsFreshness(now.Add(-tc.age), now); got != tc.want {
			t.Errorf("age=%v: %s, want %s", tc.age, got, tc.want)
		}
	}
}
