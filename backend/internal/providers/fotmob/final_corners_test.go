package fotmob

import (
	"strings"
	"testing"
)

func TestDecodeFinalCorners(t *testing.T) {
	good := `{"general":{"matchId":"123","finished":true},"header":{"status":{"finished":true,"reason":{"short":"FT"}}},"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[{"title":"Corners","stats":[0,4]}]}]}}}}}`
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{{"reported zero", good, true}, {"live", strings.ReplaceAll(good, `"finished":true`, `"finished":false`), false}, {"missing", strings.Replace(good, `[0,4]`, `[null,4]`, 1), false}, {"extra time", strings.Replace(good, `"FT"`, `"AET"`, 1), false}, {"negative", strings.Replace(good, `[0,4]`, `[-1,4]`, 1), false}, {"fractional", strings.Replace(good, `[0,4]`, `[1.5,4]`, 1), false}, {"abandoned", strings.Replace(good, `"finished":true,"reason"`, `"finished":true,"cancelled":true,"reason"`, 1), false}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeFinalCorners([]byte(tc.body))
			if (err == nil) != tc.valid {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
