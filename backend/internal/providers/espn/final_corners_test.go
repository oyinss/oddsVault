package espn

import (
	"strings"
	"testing"
)

func TestDecodeFinalCornerEvidence(t *testing.T) {
	good := `{"header":{"id":"123","competitions":[{"date":"2026-11-16T19:45Z","status":{"type":{"completed":true,"name":"STATUS_FULL_TIME"}}}]},"boxscore":{"teams":[{"homeAway":"home","team":{"displayName":"Home"},"statistics":[{"name":"wonCorners","displayValue":"0"}]},{"homeAway":"away","team":{"displayName":"Away"},"statistics":[{"name":"wonCorners","displayValue":"5"}]}]}}`
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{{"full time", good, true}, {"in play", strings.Replace(good, `"completed":true`, `"completed":false`, 1), false}, {"extra time", strings.Replace(good, `STATUS_FULL_TIME`, `STATUS_FINAL_AET`, 1), false}, {"missing", strings.Replace(good, `"5"`, `"-"`, 1), false}, {"bad date", strings.Replace(good, `2026-11-16T19:45Z`, `invalid`, 1), false}} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := DecodeFinalCorners([]byte(tc.body))
			if (err == nil) != tc.valid {
				t.Fatalf("err=%v", err)
			}
			if tc.valid && (f.HomeCorners != 0 || f.AwayCorners != 5 || f.ID != "123") {
				t.Fatalf("final=%+v", f)
			}
		})
	}
}
