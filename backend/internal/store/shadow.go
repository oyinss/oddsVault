package store

import (
	"context"
	"fmt"
	"time"
)

// ShadowV2Scan creates V2 shadow paper picks for live fixtures: an under
// corners line with a current price whose combined historical form sample
// (verified matches behind the prior, home + away) sits in [10, 14]. The
// rule is frozen from the backtest; paper-only, never staked. One shadow
// per (fixture, line) is enforced by the unique index, so rescans are
// idempotent.
func (im *Importer) ShadowV2Scan(ctx context.Context) (int, error) {
	rows, err := im.pool.Query(ctx, `
		WITH priced_under AS (
			SELECT c.event_id, q.line::float8, max(q.decimal_odds)::float8 AS odds
			FROM corner_odds_quotes q
			JOIN corner_odds_captures c ON c.id = q.capture_id
			WHERE q.side = 'under' AND q.status = 'available'
			  AND q.decimal_odds IS NOT NULL
			  AND q.decimal_odds > 1
			  AND c.event_id IS NOT NULL
			GROUP BY c.event_id, q.line
		), form AS (
			SELECT e.id,
			       (SELECT count(*) FROM fixture_corner_outcomes o2
			         JOIN event_participants p2 ON p2.event_id = o2.event_id
			        WHERE p2.team_id = hp.team_id
			          AND o2.verification_status = 'verified'
			          AND o2.event_id <> e.id) AS home_sample,
			       (SELECT count(*) FROM fixture_corner_outcomes o3
			         JOIN event_participants p3 ON p3.event_id = o3.event_id
			        WHERE p3.team_id = ap.team_id
			          AND o3.verification_status = 'verified'
			          AND o3.event_id <> e.id) AS away_sample
			FROM events e
			JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home'
			JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away'
			WHERE e.status = 'live'
		)
		SELECT p.event_id, p.line, p.odds,
		       f.home_sample + f.away_sample AS form_sample
		FROM priced_under p
		JOIN form f ON f.id = p.event_id
		WHERE f.home_sample + f.away_sample BETWEEN 10 AND 14
		  AND NOT EXISTS (
		       SELECT 1 FROM shadow_picks sp
		       WHERE sp.event_id = p.event_id AND sp.strategy = 'v2' AND sp.line = p.line)`)
	if err != nil {
		return 0, fmt.Errorf("shadow v2 scan: %w", err)
	}
	type candidate struct {
		eventID int64
		line    float64
		odds    float64
		sample  int
	}
	var cands []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.eventID, &c.line, &c.odds, &c.sample); err != nil {
			rows.Close()
			return 0, fmt.Errorf("shadow v2 scan row: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	inserted := 0
	for _, c := range cands {
		tag, err := im.pool.Exec(ctx, `
			INSERT INTO shadow_picks (event_id, strategy, side, line, odds, form_sample, data_cutoff_at)
			VALUES ($1, 'v2', 'under', $2, $3, $4, $5)
			ON CONFLICT (event_id, strategy, side, line) DO NOTHING`,
			c.eventID, c.line, c.odds, c.sample, time.Now().UTC())
		if err != nil {
			return inserted, fmt.Errorf("shadow v2 insert: %w", err)
		}
		if tag.RowsAffected() > 0 {
			inserted++
		}
	}
	return inserted, nil
}

// SettleShadowPicks grades open shadow picks against verified full-time
// outcomes. Terminal results are never re-graded.
func (im *Importer) SettleShadowPicks(ctx context.Context) (int, error) {
	tag, err := im.pool.Exec(ctx, `
		UPDATE shadow_picks sp
		SET status = CASE
			WHEN o.full_time_home_corners + o.full_time_away_corners = sp.line THEN 'push'
			WHEN sp.side = 'under'
			 AND o.full_time_home_corners + o.full_time_away_corners < sp.line THEN 'won'
			WHEN sp.side = 'over'
			 AND o.full_time_home_corners + o.full_time_away_corners > sp.line THEN 'won'
			ELSE 'lost' END,
			final_total = o.full_time_home_corners + o.full_time_away_corners,
			settled_at = now()
		FROM fixture_corner_outcomes o
		WHERE o.event_id = sp.event_id
		  AND o.verification_status = 'verified'
		  AND o.full_time_home_corners IS NOT NULL
		  AND o.full_time_away_corners IS NOT NULL
		  AND sp.status = 'pending'`)
	if err != nil {
		return 0, fmt.Errorf("settle shadow picks: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
