package api

import (
	"math"
	"sort"
	"strconv"
)

const (
	// Emife's winning two-leg examples in the journal use leg prices near 1.5.
	// Keep the shortlist within that observed price profile; the resulting pair
	// is typically near 2.2 combined odds, but is still only a model suggestion.
	bestPickMinOdds = 1.45
	bestPickMaxOdds = 1.55
)

// bestPick is one priced line ranked by the model's chance of winning. It is
// a recommendation from the same Poisson projection the board already shows,
// not a historical hit rate, so the sample behind it travels with it.
type bestPick struct {
	EventID          int64   `json:"event_id"`
	Competition      string  `json:"competition"`
	Home             string  `json:"home"`
	Away             string  `json:"away"`
	Kickoff          string  `json:"kickoff"`
	Side             string  `json:"side"`
	Line             float64 `json:"line"`
	Odds             float64 `json:"odds"`
	ModelProbability float64 `json:"model_probability"`
	// FormSample is the number of finished corner matches behind the prior;
	// zero with a neutral prior means the model had no team-form sample.
	FormSample      int     `json:"form_sample"`
	PriorSource     string  `json:"prior_source"`
	Minute          *int    `json:"minute"`
	TotalCorners    *int    `json:"total_corners"`
	PriceCapturedAt *string `json:"price_captured_at"`
	Freshness       string  `json:"freshness"`
	ModelRisk       bool    `json:"model_risk"`
}

// bestPicks ranks every available priced line on the live board by its model
// probability and returns the strongest two from different matches. The sample
// size is part of the result: a percentage without its sample is never sent.
func bestPicks(matches []liveCornerMatch, limit int) []bestPick {
	type candidate struct {
		pick  bestPick
		score float64
	}
	candidates := []candidate{}
	for _, m := range matches {
		if m.EventStatus != "live" || m.CornerOdds == nil ||
			m.CornerOdds.Status != "available" || m.CornerOdds.Freshness != "fresh" ||
			m.CornerOdds.CapturedAt == nil || m.ModelOver == nil {
			continue
		}
		formSample := 0
		if m.HomeForm != nil && m.HomeForm.Sample >= priorMinSample {
			formSample += m.HomeForm.Sample
		}
		if m.AwayForm != nil && m.AwayForm.Sample >= priorMinSample {
			formSample += m.AwayForm.Sample
		}
		priorSource := m.PriorSource
		if priorSource == "" {
			priorSource = "neutral"
		}
		for _, quote := range m.CornerOdds.Quotes {
			if quote.Status != "available" || quote.Decimal == nil ||
				*quote.Decimal < bestPickMinOdds || *quote.Decimal > bestPickMaxOdds ||
				(quote.Side != "over" && quote.Side != "under") {
				continue
			}
			key := strconv.FormatFloat(quote.Line, 'f', 1, 64)
			overProb, ok := m.ModelOver[key]
			if !ok {
				continue
			}
			chance := overProb
			if quote.Side == "under" {
				chance = 1 - overProb
			}
			if chance <= 0 || chance >= 1 || math.IsNaN(chance) {
				continue
			}
			candidates = append(candidates, candidate{
				pick: bestPick{
					EventID:          m.EventID,
					Competition:      m.Competition,
					Home:             m.Home.Name,
					Away:             m.Away.Name,
					Kickoff:          m.Kickoff,
					Side:             quote.Side,
					Line:             quote.Line,
					Odds:             *quote.Decimal,
					ModelProbability: roundProbability(chance),
					FormSample:       formSample,
					PriorSource:      priorSource,
					Minute:           m.Minute,
					TotalCorners:     m.TotalCorners,
					PriceCapturedAt:  m.CornerOdds.CapturedAt,
					Freshness:        m.CornerOdds.Freshness,
					ModelRisk:        m.ModelRisk,
				},
				score: chance,
			})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].pick.EventID < candidates[j].pick.EventID
	})
	out := make([]bestPick, 0, limit)
	used := map[int64]bool{}
	for _, c := range candidates {
		if used[c.pick.EventID] {
			continue
		}
		used[c.pick.EventID] = true
		out = append(out, c.pick)
		if len(out) == limit {
			break
		}
	}
	return out
}
