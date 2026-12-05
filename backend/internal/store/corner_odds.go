package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oyins/oddsvault/backend/internal/normalize"
	"github.com/oyins/oddsvault/backend/internal/providers"
)

// SaveCornerOdds stores the entire observation atomically. Matching requires
// both normalized team names, the provider's competition and a nearby kickoff.
// Ambiguous/unmatched events are kept with NULL event_id for admin review.
// Replaying a cached response is a no-op, not a new observation.
func (im *Importer) SaveCornerOdds(ctx context.Context, runID, leagueID int64, home, away string, kickoff time.Time, capture providers.CornerOddsCapture) (inserted, matched bool, err error) {
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return false, false, fmt.Errorf("begin corner prices: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	_, homeKey := normalize.Resolve(home)
	_, awayKey := normalize.Resolve(away)
	var eventID *int64
	if !kickoff.IsZero() && homeKey != "" && awayKey != "" {
		err = tx.QueryRow(ctx, `
			SELECT CASE WHEN count(*) = 1 THEN min(e.id) END
			FROM events e JOIN competitions c ON c.id=e.competition_id
			JOIN sports sp ON sp.id=e.sport_id
			JOIN event_participants hp ON hp.event_id=e.id AND hp.role='home'
			JOIN teams ht ON ht.id=hp.team_id
			JOIN event_participants ap ON ap.event_id=e.id AND ap.role='away'
			JOIN teams at ON at.id=ap.team_id
			WHERE sp.slug='football' AND c.onexbet_league_id=$1
			  AND ht.name_key=$2 AND at.name_key=$3
			  AND e.start_time BETWEEN $4::timestamptz-interval '15 minutes' AND $4::timestamptz+interval '15 minutes'`,
			leagueID, homeKey, awayKey, kickoff).Scan(&eventID)
		if err != nil {
			return false, false, fmt.Errorf("match corner price event: %w", err)
		}
	}
	var captureID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO corner_odds_captures
		(import_run_id,event_id,provider_event_id,bookmaker_slug,home_name,away_name,captured_at,status,unmapped_count)
		VALUES ($1,$2,$3,'1xbet',$4,$5,$6,$7,$8)
		ON CONFLICT (bookmaker_slug,provider_event_id,captured_at) DO NOTHING RETURNING id`,
		runID, eventID, capture.ProviderEventID, home, away, capture.CapturedAt, capture.Status, capture.Unmapped).Scan(&captureID)
	if err == pgx.ErrNoRows {
		return false, eventID != nil, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("insert corner capture: %w", err)
	}
	for _, quote := range capture.Quotes {
		if _, err = tx.Exec(ctx, `INSERT INTO corner_odds_quotes (capture_id,line,side,decimal_odds,status) VALUES ($1,$2,$3,$4,$5)`, captureID, quote.Line, quote.Side, quote.Decimal, quote.Status); err != nil {
			return false, false, fmt.Errorf("insert corner quote: %w", err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false, false, fmt.Errorf("commit corner prices: %w", err)
	}
	return true, eventID != nil, nil
}
