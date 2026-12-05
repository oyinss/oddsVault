package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// FixtureCornerOutcome is the verified post-match record for one fixture. The
// first-half and second-half pairs are nil when the provider did not publish
// them; the database computes the totals from the pairs.
type FixtureCornerOutcome struct {
	EventID            int64
	VerificationStatus string
	ReasonCode         *string

	HalftimeHomeScore *int
	HalftimeAwayScore *int
	FullTimeHomeScore *int
	FullTimeAwayScore *int

	FirstHalfHome  *int
	FirstHalfAway  *int
	SecondHalfHome *int
	SecondHalfAway *int
	FullTimeHome   *int
	FullTimeAway   *int

	FirstHalfSource  *string
	SecondHalfSource *string

	// Which source supplied the stored full-time corner pair and score. They
	// are separate because a fixture can be completed from more than one place.
	FullTimeCornersSource *string
	FullTimeScoreSource   *string

	SourceName      string
	SourceURL       *string
	SourceUpdatedAt *time.Time
	VerifiedAt      time.Time
	Note            *string
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// UpsertCornerOutcome writes the post-match record. It is keyed by fixture, so
// repeated settlement passes overwrite the same row instead of appending.
func (im *Importer) UpsertCornerOutcome(ctx context.Context, out FixtureCornerOutcome) error {
	return upsertCornerOutcome(ctx, im.pool, out)
}

func upsertCornerOutcome(ctx context.Context, ex execer, out FixtureCornerOutcome) error {
	if out.VerifiedAt.IsZero() {
		out.VerifiedAt = time.Now().UTC()
	}
	_, err := ex.Exec(ctx, `
		INSERT INTO fixture_corner_outcomes (
			event_id, verification_status, reason_code,
			halftime_home_score, halftime_away_score,
			full_time_home_score, full_time_away_score,
			first_half_home_corners, first_half_away_corners,
			second_half_home_corners, second_half_away_corners,
			full_time_home_corners, full_time_away_corners,
			first_half_corner_source, second_half_corner_source,
			full_time_corners_source, full_time_score_source,
			source_name, source_url, source_updated_at, verified_at, note
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
		ON CONFLICT (event_id) DO UPDATE SET
			verification_status = EXCLUDED.verification_status,
			reason_code = EXCLUDED.reason_code,
			halftime_home_score = EXCLUDED.halftime_home_score,
			halftime_away_score = EXCLUDED.halftime_away_score,
			full_time_home_score = EXCLUDED.full_time_home_score,
			full_time_away_score = EXCLUDED.full_time_away_score,
			-- A verified row that only carries the full-time pair must not erase
			-- a half split already verified for the same pair. When the new
			-- full-time pair differs, the old halves no longer belong to it and
			-- are dropped rather than mixed into another result.
			first_half_home_corners = CASE
				WHEN EXCLUDED.first_half_home_corners IS NOT NULL THEN EXCLUDED.first_half_home_corners
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.first_half_home_corners ELSE NULL END,
			first_half_away_corners = CASE
				WHEN EXCLUDED.first_half_away_corners IS NOT NULL THEN EXCLUDED.first_half_away_corners
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.first_half_away_corners ELSE NULL END,
			second_half_home_corners = CASE
				WHEN EXCLUDED.second_half_home_corners IS NOT NULL THEN EXCLUDED.second_half_home_corners
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.second_half_home_corners ELSE NULL END,
			second_half_away_corners = CASE
				WHEN EXCLUDED.second_half_away_corners IS NOT NULL THEN EXCLUDED.second_half_away_corners
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.second_half_away_corners ELSE NULL END,
			full_time_home_corners = COALESCE(EXCLUDED.full_time_home_corners, fixture_corner_outcomes.full_time_home_corners),
			full_time_away_corners = COALESCE(EXCLUDED.full_time_away_corners, fixture_corner_outcomes.full_time_away_corners),
			first_half_corner_source = CASE
				WHEN EXCLUDED.first_half_corner_source IS NOT NULL THEN EXCLUDED.first_half_corner_source
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.first_half_corner_source ELSE NULL END,
			second_half_corner_source = CASE
				WHEN EXCLUDED.second_half_corner_source IS NOT NULL THEN EXCLUDED.second_half_corner_source
				WHEN EXCLUDED.full_time_home_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_home_corners
				 AND EXCLUDED.full_time_away_corners IS NOT DISTINCT FROM fixture_corner_outcomes.full_time_away_corners
				THEN fixture_corner_outcomes.second_half_corner_source ELSE NULL END,
			full_time_corners_source = EXCLUDED.full_time_corners_source,
			full_time_score_source = EXCLUDED.full_time_score_source,
			source_name = EXCLUDED.source_name,
			source_url = EXCLUDED.source_url,
			source_updated_at = EXCLUDED.source_updated_at,
			verified_at = EXCLUDED.verified_at,
			note = EXCLUDED.note
		-- A conflict or missing-data pass must not erase a verified full-time
		-- pair. Only another verified row can replace one.
		WHERE fixture_corner_outcomes.verification_status <> 'verified'
		   OR EXCLUDED.verification_status = 'verified'`,
		out.EventID, out.VerificationStatus, out.ReasonCode,
		out.HalftimeHomeScore, out.HalftimeAwayScore,
		out.FullTimeHomeScore, out.FullTimeAwayScore,
		out.FirstHalfHome, out.FirstHalfAway,
		out.SecondHalfHome, out.SecondHalfAway,
		out.FullTimeHome, out.FullTimeAway,
		out.FirstHalfSource, out.SecondHalfSource,
		out.FullTimeCornersSource, out.FullTimeScoreSource,
		out.SourceName, out.SourceURL, out.SourceUpdatedAt, out.VerifiedAt, out.Note)
	if err != nil {
		return fmt.Errorf("upsert corner outcome: %w", err)
	}
	return nil
}

// CornerOutcome returns the stored post-match record, or nil when absent.
func (im *Importer) CornerOutcome(ctx context.Context, eventID int64) (*FixtureCornerOutcome, error) {
	out := FixtureCornerOutcome{EventID: eventID}
	err := im.pool.QueryRow(ctx, `
		SELECT verification_status, reason_code,
		       halftime_home_score, halftime_away_score,
		       full_time_home_score, full_time_away_score,
		       first_half_home_corners, first_half_away_corners,
		       second_half_home_corners, second_half_away_corners,
		       full_time_home_corners, full_time_away_corners,
		       first_half_corner_source, second_half_corner_source,
		       full_time_corners_source, full_time_score_source,
		       source_name, source_url, source_updated_at, verified_at, note
		FROM fixture_corner_outcomes WHERE event_id = $1`, eventID).
		Scan(&out.VerificationStatus, &out.ReasonCode,
			&out.HalftimeHomeScore, &out.HalftimeAwayScore,
			&out.FullTimeHomeScore, &out.FullTimeAwayScore,
			&out.FirstHalfHome, &out.FirstHalfAway,
			&out.SecondHalfHome, &out.SecondHalfAway,
			&out.FullTimeHome, &out.FullTimeAway,
			&out.FirstHalfSource, &out.SecondHalfSource,
			&out.FullTimeCornersSource, &out.FullTimeScoreSource,
			&out.SourceName, &out.SourceURL, &out.SourceUpdatedAt, &out.VerifiedAt, &out.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load corner outcome: %w", err)
	}
	return &out, nil
}
