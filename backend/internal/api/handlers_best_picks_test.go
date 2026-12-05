package api

import (
	"testing"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

func bestPickTestQuote(side string, line, odds float64) providers.CornerOddsQuote {
	price := odds
	return providers.CornerOddsQuote{
		Line: line, Side: side, Decimal: &price, Status: "available",
	}
}

func TestBestPicksPicksTwoStrongestFromDifferentMatches(t *testing.T) {
	captured := "2026-12-01T09:00:00Z"
	minute := 20
	total := 3
	form := &boardTeamForm{Sample: 5, AvgTotal: 10}
	makeMatch := func(id int64, over float64) liveCornerMatch {
		return liveCornerMatch{
			EventID:      id,
			EventStatus:  "live",
			Competition:  "Test League",
			Home:         cornerTeam{ID: id * 10, Name: "Home"},
			Away:         cornerTeam{ID: id*10 + 1, Name: "Away"},
			Minute:       &minute,
			TotalCorners: &total,
			ModelOver:    map[string]float64{"9.5": over},
			PriorSource:  "team_form",
			HomeForm:     form,
			CornerOdds: &cornerOdds{
				Bookmaker:  "1xBet",
				CapturedAt: &captured,
				Status:     "available",
				Freshness:  "fresh",
				Quotes: []providers.CornerOddsQuote{
					bestPickTestQuote("over", 9.5, 1.50),
					bestPickTestQuote("under", 9.5, 1.50),
				},
			},
		}
	}
	// Match 1 has the single strongest line (under 9.5 at 0.94). Match 2's
	// under line is second; the third line from match 1 must be skipped.
	matches := []liveCornerMatch{makeMatch(1, 0.06), makeMatch(2, 0.20), makeMatch(3, 0.40)}
	got := bestPicks(matches, 2)
	if len(got) != 2 {
		t.Fatalf("bestPicks returned %d, want 2", len(got))
	}
	if got[0].EventID != 1 || got[0].Side != "under" || got[0].ModelProbability != 0.94 {
		t.Fatalf("first pick = %+v, want match 1 under 9.5 at 0.94", got[0])
	}
	if got[1].EventID != 2 || got[1].Side != "under" || got[1].ModelProbability != 0.80 {
		t.Fatalf("second pick = %+v, want match 2 under 9.5 at 0.80", got[1])
	}
	if got[0].FormSample != 5 || got[0].PriorSource != "team_form" {
		t.Fatalf("sample size missing from pick: %+v", got[0])
	}
}

func TestBestPicksSkipsStaleAndUnpriced(t *testing.T) {
	captured := "2026-12-01T09:00:00Z"
	minute := 10
	total := 1
	base := liveCornerMatch{
		EventID: 7, EventStatus: "live", ModelOver: map[string]float64{"8.5": 0.10},
		Minute: &minute, TotalCorners: &total, PriorSource: "neutral",
	}
	stale := base
	stale.CornerOdds = &cornerOdds{
		Status: "available", Freshness: "stale", CapturedAt: &captured,
		Quotes: []providers.CornerOddsQuote{bestPickTestQuote("under", 8.5, 1.5)},
	}
	if got := bestPicks([]liveCornerMatch{stale}, 2); len(got) != 0 {
		t.Fatalf("stale price produced a pick: %+v", got)
	}
	noPrice := base
	noPrice.CornerOdds = &cornerOdds{
		Status: "available", Freshness: "fresh", CapturedAt: &captured,
		Quotes: []providers.CornerOddsQuote{},
	}
	if got := bestPicks([]liveCornerMatch{noPrice}, 2); len(got) != 0 {
		t.Fatalf("unpriced match produced a pick: %+v", got)
	}
}
