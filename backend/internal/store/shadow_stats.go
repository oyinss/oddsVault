package store

import (
	"context"
	"fmt"
	"math"
	"time"
)

// StrategyStatsRow is one strategy's settled record.
// Drawdown is the worst peak-to-trough dip of cumulative flat-stake ROI
// in settlement order, as a percentage of staked bets.
type StrategyStatsRow struct {
	Strategy string  `json:"strategy"`
	N        int     `json:"n"`
	Fixtures int     `json:"fixtures"`
	Won      int     `json:"won"`
	Lost     int     `json:"lost"`
	Push     int     `json:"push"`
	WinPct   float64 `json:"win_pct"`
	WinLow   float64 `json:"win_low"`
	WinHigh  float64 `json:"win_high"`
	ROI      float64 `json:"roi_pct"`
	Drawdown float64 `json:"drawdown_pct"`
}

// StrategyStats returns settled stats for one strategy: "paper_picks"
// (V1 baseline) or "shadow_v2" (frozen under + form 10-14 rule).
func (im *Importer) StrategyStats(ctx context.Context, which string) (StrategyStatsRow, error) {
	var row StrategyStatsRow
	var table, cond string
	if which == "shadow_v2" {
		table = "shadow_picks"
		cond = "strategy = 'v2'"
	} else {
		table = "paper_picks"
		cond = "status IN ('won','lost','push','void')"
	}
	row.Strategy = which
	var roi float64
	err := im.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT count(*),
		       count(DISTINCT event_id),
		       count(*) FILTER (WHERE status = 'won'),
		       count(*) FILTER (WHERE status = 'lost'),
		       count(*) FILTER (WHERE status = 'push'),
		       COALESCE(sum(CASE status WHEN 'won' THEN odds - 1 WHEN 'lost' THEN -1 ELSE 0 END), 0)
		FROM %s WHERE %s AND status IN ('won','lost','push','void')`, table, cond)).
		Scan(&row.N, &row.Fixtures, &row.Won, &row.Lost, &row.Push, &roi)
	if err != nil {
		return StrategyStatsRow{}, fmt.Errorf("strategy stats: %w", err)
	}
	if graded := row.Won + row.Lost; graded > 0 {
		row.WinPct = 100 * float64(row.Won) / float64(graded)
		row.WinLow, row.WinHigh = wilson95(float64(row.Won), float64(graded))
	}
	if row.N > 0 {
		row.ROI = 100 * roi / float64(row.N)
	}
	rows, err := im.pool.Query(ctx, fmt.Sprintf(`
		SELECT status, odds::float8 FROM %s
		WHERE %s AND status IN ('won','lost','push','void')
		ORDER BY settled_at NULLS LAST, id`, table, cond))
	if err != nil {
		return StrategyStatsRow{}, fmt.Errorf("strategy drawdown: %w", err)
	}
	defer rows.Close()
	var cumulative, peak, worst float64
	for rows.Next() {
		var status string
		var odds float64
		if err := rows.Scan(&status, &odds); err != nil {
			return StrategyStatsRow{}, err
		}
		switch status {
		case "won":
			cumulative += odds - 1
		case "lost":
			cumulative--
		}
		if cumulative > peak {
			peak = cumulative
		}
		if dd := peak - cumulative; dd > worst {
			worst = dd
		}
	}
	if row.N > 0 {
		row.Drawdown = 100 * worst / float64(row.N)
	}
	return row, rows.Err()
}

func wilson95(won, graded float64) (float64, float64) {
	if graded == 0 {
		return 0, 0
	}
	const z = 1.96
	p := won / graded
	n := graded
	denom := 1 + z*z/n
	center := p + z*z/(2*n)
	margin := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return 100 * (center - margin) / denom, 100 * (center + margin) / denom
}

// LeagueQualityRow is the newest profile per competition.
type LeagueQualityRow struct {
	CompetitionID int64    `json:"competition_id"`
	Competition   string   `json:"competition"`
	ComputedAt    time.Time `json:"computed_at"`
	Fixtures      int      `json:"fixtures"`
	Fulltime      float64  `json:"fulltime_pct"`
	Periods       float64  `json:"periods_pct"`
	Live          float64  `json:"live_pct"`
	Freshness     float64  `json:"freshness_hours"`
	Quality       float64  `json:"quality_score"`
	Legs          int      `json:"legs"`
	Won           int      `json:"won"`
	Lost          int      `json:"lost"`
	UnderWin      *float64 `json:"under_win_pct"`
	UnderROI      *float64 `json:"under_roi_pct"`
}

func (im *Importer) LeagueQualityLatest(ctx context.Context) ([]LeagueQualityRow, error) {
	rows, err := im.pool.Query(ctx, `
		SELECT DISTINCT ON (q.competition_id)
		       q.competition_id, COALESCE(c.name,''), q.computed_at,
		       q.fixtures_total, q.verified_fulltime_pct, q.period_coverage_pct,
		       q.live_observation_pct, q.freshness_hours, q.quality_score,
		       q.legs_settled, q.legs_won, q.legs_lost, q.under_win_pct, q.under_roi_pct
		FROM league_quality_profiles q
		LEFT JOIN competitions c ON c.id = q.competition_id
		ORDER BY q.competition_id, q.computed_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("league quality list: %w", err)
	}
	defer rows.Close()
	out := []LeagueQualityRow{}
	for rows.Next() {
		var r LeagueQualityRow
		if err := rows.Scan(&r.CompetitionID, &r.Competition, &r.ComputedAt,
			&r.Fixtures, &r.Fulltime, &r.Periods, &r.Live, &r.Freshness,
			&r.Quality, &r.Legs, &r.Won, &r.Lost, &r.UnderWin, &r.UnderROI); err != nil {
			return nil, fmt.Errorf("league quality scan: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
