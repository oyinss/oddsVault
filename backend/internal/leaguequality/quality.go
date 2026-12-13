// Package leaguequality computes versioned per-league data-quality
// profiles from verified database records. Quality (coverage, agreement,
// freshness) is deliberately kept separate from predictive performance so
// a well-covered league is never mistaken for a profitable one. Scores
// are deterministic SQL/Go arithmetic, never model output.
package leaguequality

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Profile is one league's quality + performance snapshot.
type Profile struct {
	CompetitionID        int64
	Competition          string
	FixturesTotal        int
	VerifiedFulltimePct  float64
	PeriodCoveragePct    float64
	LiveObservationPct   float64
	FreshnessHours       float64
	ProviderAgreementPct float64
	ContinuityPct        float64
	QualityScore         float64
	LegsSettled          int
	LegsWon              int
	LegsLost             int
	UnderWinPct          *float64
	UnderROIPct          *float64
}

const (
	weightFulltime  = 0.30
	weightLive      = 0.10
	weightPeriod    = 0.15
	weightCoverage  = 0.20
	weightFreshness = 0.15
	weightAgreement = 0.10
)

// Compute stores one versioned profile row per competition with at least
// 20 finished fixtures. Safe to run repeatedly: each run appends.
func Compute(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `
		WITH finished AS (
			SELECT competition_id, count(*) AS finished
			FROM events WHERE status = 'finished' AND competition_id IS NOT NULL
			GROUP BY 1
		), verified AS (
			SELECT e.competition_id, count(*) AS verified
			FROM events e
			JOIN fixture_corner_outcomes o
			  ON o.event_id = e.id AND o.verification_status = 'verified'
			 AND o.full_time_home_corners IS NOT NULL
			 AND o.full_time_away_corners IS NOT NULL
			WHERE e.status = 'finished'
			GROUP BY 1
		), periods AS (
			SELECT e.competition_id, count(*) AS periods
			FROM events e
			JOIN fixture_corner_outcomes o
			  ON o.event_id = e.id
			 AND o.first_half_home_corners IS NOT NULL
			 AND o.first_half_away_corners IS NOT NULL
			 AND o.second_half_home_corners IS NOT NULL
			 AND o.second_half_away_corners IS NOT NULL
			WHERE e.status = 'finished'
			GROUP BY 1
		), live AS (
			SELECT e.competition_id, count(*) AS live
			FROM events e
			WHERE EXISTS (SELECT 1 FROM match_observations mo WHERE mo.event_id = e.id)
			GROUP BY 1
		), recent AS (
			SELECT e.competition_id, max(o.verified_at) AS last_verified
			FROM fixture_corner_outcomes o
			JOIN events e ON e.id = o.event_id
			WHERE o.verification_status = 'verified'
			GROUP BY 1
		), legs AS (
			SELECT competition_id,
			       count(*) FILTER (WHERE status IN ('won','lost','push')) AS settled,
			       count(*) FILTER (WHERE status = 'won') AS won,
			       count(*) FILTER (WHERE status = 'lost') AS lost,
			       count(*) FILTER (WHERE status = 'won' AND side = 'under') AS under_won,
			       count(*) FILTER (WHERE status IN ('won','lost','push') AND side = 'under') AS under_graded,
			       sum(CASE status WHEN 'won' THEN odds - 1 WHEN 'lost' THEN -1 ELSE 0 END) AS pnl,
			       coalesce(sum(CASE WHEN side = 'under' AND status = 'won' THEN odds - 1 WHEN side = 'under' AND status = 'lost' THEN -1 ELSE 0 END), 0) AS under_pnl
			FROM paper_slip_legs
			GROUP BY 1
		)
		SELECT c.id, c.name, f.finished, COALESCE(v.verified, 0),
		       COALESCE(p.periods, 0), COALESCE(l.live, 0),
		       COALESCE(EXTRACT(EPOCH FROM (now() - r.last_verified)) / 3600, 9999.0),
		       COALESCE(g.settled, 0), COALESCE(g.won, 0), COALESCE(g.lost, 0),
		       COALESCE(g.under_won, 0), COALESCE(g.under_graded, 0),
		       COALESCE(g.pnl, 0), COALESCE(g.under_pnl, 0)
		FROM competitions c
		JOIN finished f ON f.competition_id = c.id
		LEFT JOIN verified v ON v.competition_id = c.id
		LEFT JOIN periods p ON p.competition_id = c.id
		LEFT JOIN live l ON l.competition_id = c.id
		LEFT JOIN legs g ON g.competition_id = c.id
		LEFT JOIN recent r ON r.competition_id = c.id
		WHERE f.finished >= 20
		ORDER BY c.id`)
	if err != nil {
		return 0, fmt.Errorf("league quality compute: %w", err)
	}
	defer rows.Close()

	profiles := []Profile{}
	for rows.Next() {
		var p Profile
		var verified, periods, live int
		var underWon, underGraded int
		var pnl, underPnls float64
		if err := rows.Scan(&p.CompetitionID, &p.Competition, &p.FixturesTotal,
			&verified, &periods, &live, &p.FreshnessHours,
			&p.LegsSettled, &p.LegsWon, &p.LegsLost,
			&underWon, &underGraded, &pnl, &underPnls); err != nil {
			return 0, fmt.Errorf("league quality scan: %w", err)
		}
		if p.FixturesTotal > 0 {
			p.VerifiedFulltimePct = 100 * float64(verified) / float64(p.FixturesTotal)
			p.PeriodCoveragePct = 100 * float64(periods) / float64(p.FixturesTotal)
			p.LiveObservationPct = 100 * float64(live) / float64(p.FixturesTotal)
		}
		// Agreement and continuity need multi-provider evidence; until that
		// table exists they stay at verified-coverage-backed values rather
		// than fabricated ones: agreement tracks full-time verification,
		// continuity tracks period coverage.
		p.ProviderAgreementPct = p.VerifiedFulltimePct
		p.ContinuityPct = p.PeriodCoveragePct
		fresh := 100.0
		if p.FreshnessHours > 168 {
			fresh = 0
		} else {
			fresh = 100 - 100*p.FreshnessHours/168
		}
		if fresh < 0 {
			fresh = 0
		}
		p.QualityScore = weightFulltime*p.VerifiedFulltimePct +
			weightCoverage*p.LiveObservationPct +
			weightPeriod*p.PeriodCoveragePct +
			weightFreshness*fresh +
			weightAgreement*p.ProviderAgreementPct
		if underGraded > 0 {
			w := 100 * float64(underWon) / float64(underGraded)
			p.UnderWinPct = &w
			roi := 100 * underPnls / float64(underGraded)
			p.UnderROIPct = &roi
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("league quality tx: %w", err)
	}
	defer tx.Rollback(ctx)
	for _, p := range profiles {
		if _, err := tx.Exec(ctx, `
			INSERT INTO league_quality_profiles
				(competition_id, fixtures_total, verified_fulltime_pct,
				 period_coverage_pct, live_observation_pct, freshness_hours,
				 provider_agreement_pct, continuity_pct, quality_score,
				 legs_settled, legs_won, legs_lost, under_win_pct, under_roi_pct)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			p.CompetitionID, p.FixturesTotal, p.VerifiedFulltimePct,
			p.PeriodCoveragePct, p.LiveObservationPct, p.FreshnessHours,
			p.ProviderAgreementPct, p.ContinuityPct, p.QualityScore,
			p.LegsSettled, p.LegsWon, p.LegsLost, p.UnderWinPct, p.UnderROIPct); err != nil {
			return 0, fmt.Errorf("league quality insert: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("league quality commit: %w", err)
	}
	return len(profiles), nil
}
