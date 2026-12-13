// Package backtest runs deterministic historical selection-rule evaluation
// over settled paper slip legs. It never writes picks: it reads settled
// legs, deduplicates repeated selections of the same fixture line, splits
// chronologically, and reports win rate plus flat-stake ROI for candidate
// rules. Discovery and validation stay separate so rules are judged
// out-of-sample.
package backtest

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Leg is one settled slip leg with the features frozen at pick time.
type Leg struct {
	EventID      int64
	Competition  string
	CreatedAt    time.Time
	Side         string
	Line         float64
	Odds         float64
	Minute       *int
	TotalCorners *int
	ModelOver    *float64
	ModelUnder   *float64
	FormSample   int
	PriorSource  string
	Projected    *float64
	Status       string
}

// Result is a rule evaluation over one split.
type Result struct {
	Rule     string
	N        int
	Won      int
	Lost     int
	Push     int
	WinPct   float64
	ROI      float64 // flat stake, percent return on staked
	Fixtures int
	WinLow   float64 // Wilson 95% interval on win rate
	WinHigh  float64
}

// Load reads settled legs, deduplicated to the first record of each
// (fixture, side, line) so a fixture bet twenty times counts once.
func Load(ctx context.Context, pool *pgxpool.Pool) ([]Leg, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT ON (l.event_id, l.side, l.line)
		       l.event_id, COALESCE(c.name,''), s.created_at, l.side, l.line::float8,
		       l.odds::float8, l.minute, l.total_corners, l.model_over::float8,
		       l.model_under::float8, l.form_sample, l.prior_source,
		       l.projected_total::float8, l.status
		FROM paper_slip_legs l
		JOIN paper_slips s ON s.id = l.slip_id
		LEFT JOIN competitions c ON c.id = l.competition_id
		WHERE l.status IN ('won','lost','push','void') AND l.event_id IS NOT NULL
		ORDER BY l.event_id, l.side, l.line, s.created_at, l.id`)
	if err != nil {
		return nil, fmt.Errorf("backtest load: %w", err)
	}
	defer rows.Close()
	var legs []Leg
	for rows.Next() {
		var l Leg
		if err := rows.Scan(&l.EventID, &l.Competition, &l.CreatedAt, &l.Side,
			&l.Line, &l.Odds, &l.Minute, &l.TotalCorners, &l.ModelOver,
			&l.ModelUnder, &l.FormSample, &l.PriorSource, &l.Projected,
			&l.Status); err != nil {
			return nil, fmt.Errorf("backtest scan: %w", err)
		}
		legs = append(legs, l)
	}
	return legs, rows.Err()
}

// Split divides legs chronologically by FIXTURE, not by leg: every leg of
// one event lands in the same split, so the test set never contains a
// fixture the train set already saw. Ratios outside (0,1) default to 0.7.
func Split(legs []Leg, ratio float64) (train, test []Leg) {
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.7
	}
	firstSeen := map[int64]time.Time{}
	var fixtures []int64
	for _, l := range legs {
		if _, ok := firstSeen[l.EventID]; !ok {
			firstSeen[l.EventID] = l.CreatedAt
			fixtures = append(fixtures, l.EventID)
		} else if l.CreatedAt.Before(firstSeen[l.EventID]) {
			firstSeen[l.EventID] = l.CreatedAt
		}
	}
	sort.Slice(fixtures, func(i, j int) bool {
		return firstSeen[fixtures[i]].Before(firstSeen[fixtures[j]])
	})
	cut := int(float64(len(fixtures)) * ratio)
	trainFixtures := map[int64]bool{}
	for _, id := range fixtures[:cut] {
		trainFixtures[id] = true
	}
	for _, l := range legs {
		if trainFixtures[l.EventID] {
			train = append(train, l)
		} else {
			test = append(test, l)
		}
	}
	return train, test
}

func wilson(won, graded int) (float64, float64) {
	if graded == 0 {
		return 0, 0
	}
	const z = 1.96
	p := float64(won) / float64(graded)
	n := float64(graded)
	denom := 1 + z*z/n
	center := p + z*z/(2*n)
	margin := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return 100 * (center - margin) / denom, 100 * (center + margin) / denom
}

func Evaluate(legs []Leg, rule string, keep func(Leg) bool) Result {
	r := Result{Rule: rule}
	fixtures := map[int64]bool{}
	var pnl float64
	for _, l := range legs {
		if !keep(l) {
			continue
		}
		r.N++
		fixtures[l.EventID] = true
		switch l.Status {
		case "won":
			r.Won++
			pnl += l.Odds - 1
		case "lost":
			r.Lost++
			pnl--
		case "push":
			r.Push++
		}
	}
	r.Fixtures = len(fixtures)
	if graded := r.Won + r.Lost; graded > 0 {
		r.WinPct = 100 * float64(r.Won) / float64(graded)
	}
	if r.N > 0 {
		r.ROI = 100 * pnl / float64(r.N)
	}
	r.WinLow, r.WinHigh = wilson(r.Won, r.Won+r.Lost)
	if math.IsNaN(r.WinPct) || math.IsInf(r.WinPct, 0) {
		r.WinPct = 0
	}
	return r
}

// Rules are the candidate selection rules under test. Each is independent;
// the report never changes a pick, only scores history against them.
func Rules() []struct {
	Name string
	Keep func(Leg) bool
} {
	return []struct {
		Name string
		Keep func(Leg) bool
	}{
		{"all under", func(l Leg) bool { return l.Side == "under" }},
		{"all over", func(l Leg) bool { return l.Side == "over" }},
		{"under + odds<1.40", func(l Leg) bool { return l.Side == "under" && l.Odds < 1.40 }},
		{"under + odds 1.40-1.60", func(l Leg) bool { return l.Side == "under" && l.Odds >= 1.40 && l.Odds <= 1.60 }},
		{"under + form 10-14", func(l Leg) bool { return l.Side == "under" && l.FormSample >= 10 && l.FormSample <= 14 }},
		{"under + form 6-9", func(l Leg) bool { return l.Side == "under" && l.FormSample >= 6 && l.FormSample <= 9 }},
		{"under + line 9.5-11", func(l Leg) bool { return l.Side == "under" && l.Line >= 9.5 && l.Line <= 11 }},
		{"over + line 11.5+", func(l Leg) bool { return l.Side == "over" && l.Line >= 11.5 }},
		{"minute 60-75", func(l Leg) bool { return l.Minute != nil && *l.Minute >= 60 && *l.Minute <= 75 }},
		{"minute 75+", func(l Leg) bool { return l.Minute != nil && *l.Minute > 75 }},
		{"model prob 75%+", func(l Leg) bool {
			p := l.ModelUnder
			if l.Side == "over" {
				p = l.ModelOver
			}
			return p != nil && *p >= 0.75
		}},
	}
}

// LeagueProfiles returns per-competition win rate and ROI for unders,
// the league-specific lens the investigation calls for.
func LeagueProfiles(legs []Leg) []Result {
	byLeague := map[string]*Result{}
	for _, l := range legs {
		if l.Side != "under" {
			continue
		}
		r := byLeague[l.Competition]
		if r == nil {
			r = &Result{Rule: l.Competition}
			byLeague[l.Competition] = r
		}
		r.N++
		switch l.Status {
		case "won":
			r.Won++
		case "lost":
			r.Lost++
		case "push":
			r.Push++
		}
	}
	out := make([]Result, 0, len(byLeague))
	for _, r := range byLeague {
		if graded := r.Won + r.Lost; graded > 0 {
			r.WinPct = 100 * float64(r.Won) / float64(graded)
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N > out[j].N })
	return out
}
