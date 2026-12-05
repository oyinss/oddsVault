package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ObservationLine is one team's normalized attacking line at a capture. A field
// the source did not publish is nil and named in Missing.
type ObservationLine struct {
	Possession       *float64
	Shots            *int
	ShotsOnTarget    *int
	BigChances       *int
	Attacks          *int
	DangerousAttacks *int
	XG               *float64
	Passes           *int
	Corners          *int
	YellowCards      *int
	RedCards         *int
	Missing          []string
}

// MatchObservation is one timestamped read of a live match.
type MatchObservation struct {
	EventID    int64
	Provider   string
	HomeTeamID int64
	AwayTeamID int64
	Home, Away ObservationLine
	Status     string
	Period     string
	// Minute is the provider's own clock reading for the same payload. When it
	// is set, the live-state minute is not consulted; the two clocks must not
	// be mixed into one observation.
	Minute      *int
	CapturedAt  time.Time
	SourceURL   string
	PayloadHash string
}

// RecordMatchObservation appends one per-team observation. The minute and the
// provider timestamp behind it are read from the live state in the same
// statement, so the clock and the statistics belong to the same poll. A minute
// already recorded is not duplicated; a missing field stays NULL.
func (im *Importer) RecordMatchObservation(ctx context.Context, in MatchObservation) error {
	if in.EventID == 0 || in.Provider == "" || in.HomeTeamID == 0 || in.AwayTeamID == 0 {
		return fmt.Errorf("observation: event, provider and both teams are required")
	}
	captured := in.CapturedAt
	if captured.IsZero() {
		captured = time.Now().UTC()
	}

	minute := in.Minute
	var observedAt *time.Time
	var stateMinute *int
	var stateAt *time.Time
	var homeScore, awayScore *int
	err := im.pool.QueryRow(ctx, `
		SELECT CASE WHEN minute ~ '^[0-9]+$' THEN minute::int END,
		       captured_at, home_score, away_score
		FROM event_live_states WHERE event_id = $1`, in.EventID).
		Scan(&stateMinute, &stateAt, &homeScore, &awayScore)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read live state for observation: %w", err)
	}
	if minute != nil {
		// The payload carried its own clock; that is the source time.
		observedAt = &captured
	} else {
		// No clock in the payload: fall back to the live state's own clock and
		// capture time, and keep them together.
		minute = stateMinute
		observedAt = stateAt
	}

	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	for _, row := range []struct {
		teamID int64
		home   bool
		line   ObservationLine
		goals  *int
	}{
		{in.HomeTeamID, true, in.Home, homeScore},
		{in.AwayTeamID, false, in.Away, awayScore},
	} {
		missing := row.line.Missing
		if missing == nil {
			missing = []string{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO match_observations (
				event_id, provider, team_id, is_home, captured_at, source_observed_at,
				minute, match_period, status, goals, corners,
				possession, shots, shots_on_target, big_chances,
				attacks, dangerous_attacks, xg, passes, yellow_cards, red_cards,
				missing_fields, source_url, payload_hash
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
			ON CONFLICT DO NOTHING`,
			in.EventID, in.Provider, row.teamID, row.home, captured, observedAt,
			minute, in.Period, in.Status, row.goals, row.line.Corners,
			row.line.Possession, row.line.Shots, row.line.ShotsOnTarget, row.line.BigChances,
			row.line.Attacks, row.line.DangerousAttacks, row.line.XG, row.line.Passes,
			row.line.YellowCards, row.line.RedCards,
			missing, in.SourceURL, in.PayloadHash); err != nil {
			return fmt.Errorf("record match observation: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit match observation: %w", err)
	}
	return nil
}
