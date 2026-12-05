package fotmob

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

// DecodeFinalCorners requires an explicit full-time marker and both counts in
// the same response. Extra-time and awarded results need separate rules.
//
// Period corner pairs and the halftime score are read only when the payload
// actually publishes them; otherwise they stay nil.
func DecodeFinalCorners(body []byte) (providers.FinalCorners, error) {
	var d struct {
		General struct {
			MatchID  string                `json:"matchId"`
			Home     struct{ Name string } `json:"homeTeam"`
			Away     struct{ Name string } `json:"awayTeam"`
			Date     time.Time             `json:"matchTimeUTCDate"`
			League   string                `json:"leagueName"`
			Finished bool
		}
		Header struct {
			Status struct {
				Finished, Cancelled, Awarded bool
				Reason                       struct{ Short string }
				ScoreStr                     string `json:"scoreStr"`
			}
		}
		Content struct {
			Stats      struct{ Periods map[string]statPeriod }
			MatchFacts struct {
				Events struct {
					Events []struct {
						Type         string `json:"type"`
						HalfStrShort string `json:"halfStrShort"`
						HomeScore    *int   `json:"homeScore"`
						AwayScore    *int   `json:"awayScore"`
					}
				} `json:"events"`
			} `json:"matchFacts"`
		}
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return providers.FinalCorners{}, err
	}
	if !d.General.Finished || !d.Header.Status.Finished || d.Header.Status.Cancelled || d.Header.Status.Awarded || d.Header.Status.Reason.Short != "FT" {
		return providers.FinalCorners{}, fmt.Errorf("not a confirmed regular-time final")
	}

	out := providers.FinalCorners{
		ID:          d.General.MatchID,
		Home:        d.General.Home.Name,
		Away:        d.General.Away.Name,
		Competition: d.General.League,
		Kickoff:     d.General.Date,
	}

	all, ok, err := cornersIn(d.Content.Stats.Periods["All"])
	if err != nil {
		return providers.FinalCorners{}, err
	}
	if !ok {
		return providers.FinalCorners{}, fmt.Errorf("missing final corner pair")
	}
	out.HomeCorners, out.AwayCorners = all.Home, all.Away

	if first, ok, err := cornersIn(d.Content.Stats.Periods["FirstHalf"]); err != nil {
		return providers.FinalCorners{}, err
	} else if ok {
		out.FirstHalf = &first
	}
	if second, ok, err := cornersIn(d.Content.Stats.Periods["SecondHalf"]); err != nil {
		return providers.FinalCorners{}, err
	} else if ok {
		out.SecondHalf = &second
	}

	for _, event := range d.Content.MatchFacts.Events.Events {
		if event.HalfStrShort == "HT" && event.HomeScore != nil && event.AwayScore != nil {
			out.HalftimeHomeScore = event.HomeScore
			out.HalftimeAwayScore = event.AwayScore
			break
		}
	}

	if home, away, ok := parseScoreStr(d.Header.Status.ScoreStr); ok {
		out.FullTimeHomeScore = &home
		out.FullTimeAwayScore = &away
	}

	return out, nil
}

// cornersIn returns the corner pair of one period. A period without a corners
// row is "not published", not zero.
func cornersIn(period statPeriod) (providers.CornerPair, bool, error) {
	var pair []any
	for _, group := range period.Stats {
		for _, stat := range group.Stats {
			if stat.Title != "Corners" {
				continue
			}
			if pair != nil {
				return providers.CornerPair{}, false, fmt.Errorf("duplicate corner totals")
			}
			pair = stat.Stats
		}
	}
	if pair == nil {
		return providers.CornerPair{}, false, nil
	}
	if len(pair) != 2 {
		return providers.CornerPair{}, false, fmt.Errorf("missing corner pair")
	}
	h, hok := pair[0].(float64)
	a, aok := pair[1].(float64)
	if !hok || !aok || h < 0 || a < 0 || h > 100 || a > 100 || h != float64(int(h)) || a != float64(int(a)) {
		return providers.CornerPair{}, false, fmt.Errorf("invalid corner pair")
	}
	return providers.CornerPair{Home: int(h), Away: int(a)}, true, nil
}

// parseScoreStr reads the "2 - 1" form FotMob prints in the header.
func parseScoreStr(value string) (int, int, bool) {
	parts := strings.Split(value, "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	home, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	away, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, false
	}
	if home < 0 || away < 0 {
		return 0, 0, false
	}
	return home, away, true
}
