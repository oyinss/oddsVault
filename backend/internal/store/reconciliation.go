package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oyins/oddsvault/backend/internal/providers"
)

// MatchesCornerCandidate checks the same provider aliases and kickoff used by
// the settlement audit before attaching a newly discovered provider fixture.
func (im *Importer) MatchesCornerCandidate(ctx context.Context, final providers.FinalCorners, c ReconciliationCandidate, provider string) (bool, error) {
	aliases, err := loadTeamAliases(ctx, im.pool)
	if err != nil {
		return false, err
	}
	ok, _ := finalMatchesWithAlias(final, final.ID, c.Home, c.Away, c.Competition, c.Kickoff, c.EventDate, provider, c.HomeTeamID, c.AwayTeamID, aliases)
	return ok, nil
}

// ReconciliationCandidate is one finished fixture that still carries an
// unresolved corner pick and is due for another attempt.
type ReconciliationCandidate struct {
	EventID       int64
	HomeTeamID    int64
	AwayTeamID    int64
	Home          string
	Away          string
	Competition   string
	Kickoff       time.Time
	EventDate     time.Time
	EventStatus   string
	Attempts      int
	NextAttemptAt *time.Time
	ESPNRef       string
}

const reconciliationSelect = `
	SELECT e.id, hp.team_id, ap.team_id, h.name, a.name, COALESCE(cn.name, ''),
	       COALESCE(e.start_time, e.start_date::timestamptz), COALESCE(e.start_date, '0001-01-01'::date), e.status,
	       COALESCE(rs.attempts, 0), rs.next_attempt_at, COALESCE(cn.espn_code, cn.slug, '')
	FROM events e
	JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home'
	JOIN teams h ON h.id = hp.team_id
	JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away'
	JOIN teams a ON a.id = ap.team_id
	LEFT JOIN competitions cn ON cn.id = e.competition_id
	LEFT JOIN corner_reconciliation_state rs ON rs.event_id = e.id
`

func scanReconciliationCandidate(row pgx.Row) (ReconciliationCandidate, error) {
	var candidate ReconciliationCandidate
	err := row.Scan(&candidate.EventID, &candidate.HomeTeamID, &candidate.AwayTeamID,
		&candidate.Home, &candidate.Away, &candidate.Competition,
		&candidate.Kickoff, &candidate.EventDate, &candidate.EventStatus, &candidate.Attempts,
		&candidate.NextAttemptAt, &candidate.ESPNRef)
	return candidate, err
}

// ReconciliationCandidates returns finished fixtures (or old unknown ones)
// with an unresolved pick or slip leg that are due for an attempt.
func (im *Importer) ReconciliationCandidates(ctx context.Context, now time.Time, limit int) ([]ReconciliationCandidate, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := im.pool.Query(ctx, reconciliationSelect+`
		WHERE (
		    EXISTS (
		        SELECT 1 FROM paper_picks p
		        WHERE p.event_id = e.id AND p.status IN ('pending', 'needs_data')
		    )
		    OR EXISTS (
		        SELECT 1 FROM paper_slip_legs l
		        WHERE l.event_id = e.id AND l.status IN ('pending', 'needs_data')
		    )
		)
		  AND (
		      e.status = 'finished'
		      OR (e.status = 'unknown'
		          AND COALESCE(e.start_time, e.start_date::timestamptz) < ($1::timestamptz - interval '3 hours'))
		  )
		  AND COALESCE(rs.attempts, 0) < 6
		  AND (rs.next_attempt_at IS NULL OR rs.next_attempt_at <= $1)
		ORDER BY COALESCE(e.start_time, e.start_date::timestamptz) DESC
		LIMIT $2`, now.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("reconciliation candidates: %w", err)
	}
	defer rows.Close()
	out := make([]ReconciliationCandidate, 0, limit)
	for rows.Next() {
		candidate, err := scanReconciliationCandidate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, candidate)
	}
	return out, rows.Err()
}

// ReconciliationCandidateByEvent loads one fixture for a manual retry.
func (im *Importer) ReconciliationCandidateByEvent(ctx context.Context, eventID int64) (ReconciliationCandidate, error) {
	candidate, err := scanReconciliationCandidate(im.pool.QueryRow(ctx,
		reconciliationSelect+` WHERE e.id = $1`, eventID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ReconciliationCandidate{}, ErrPaperPickNotFound
	}
	if err != nil {
		return ReconciliationCandidate{}, fmt.Errorf("reconciliation candidate: %w", err)
	}
	return candidate, nil
}

// RecordReconciliationAttempt increments the retry counter and sets the next
// attempt with a widening backoff. After the sixth attempt it stops.
func (im *Importer) RecordReconciliationAttempt(ctx context.Context, eventID int64, reasonCode, detail, source string) error {
	_, err := im.pool.Exec(ctx, `
		INSERT INTO corner_reconciliation_state (
			event_id, attempts, last_attempt_at, next_attempt_at,
			last_reason_code, last_detail, last_data_source, updated_at)
		VALUES ($1, 1, now(), now() + interval '5 minutes', $2, $3, $4, now())
		ON CONFLICT (event_id) DO UPDATE SET
			attempts = corner_reconciliation_state.attempts + 1,
			last_attempt_at = now(),
			next_attempt_at = CASE
				WHEN corner_reconciliation_state.attempts + 1 >= 6 THEN NULL
				WHEN corner_reconciliation_state.attempts + 1 = 1 THEN now() + interval '5 minutes'
				WHEN corner_reconciliation_state.attempts + 1 = 2 THEN now() + interval '15 minutes'
				WHEN corner_reconciliation_state.attempts + 1 = 3 THEN now() + interval '1 hour'
				WHEN corner_reconciliation_state.attempts + 1 = 4 THEN now() + interval '6 hours'
				ELSE now() + interval '24 hours'
			END,
			last_reason_code = $2,
			last_detail = $3,
			last_data_source = $4,
			updated_at = now()`,
		eventID, nullableText(reasonCode), nullableText(detail), nullableText(source))
	if err != nil {
		return fmt.Errorf("record reconciliation attempt: %w", err)
	}
	return nil
}

// DeferReconciliation parks a fixture until the given time without counting
// an attempt, for provider refusals that say nothing about the fixture.
func (im *Importer) DeferReconciliation(ctx context.Context, eventID int64, until time.Time, reasonCode, detail, source string) error {
	_, err := im.pool.Exec(ctx, `
		INSERT INTO corner_reconciliation_state (
			event_id, attempts, last_attempt_at, next_attempt_at,
			last_reason_code, last_detail, last_data_source, updated_at)
		VALUES ($1, 0, now(), $2, $3, $4, $5, now())
		ON CONFLICT (event_id) DO UPDATE SET
			next_attempt_at = $2,
			last_reason_code = $3,
			last_detail = $4,
			last_data_source = $5,
			updated_at = now()`,
		eventID, until, nullableText(reasonCode), nullableText(detail), nullableText(source))
	if err != nil {
		return fmt.Errorf("defer reconciliation: %w", err)
	}
	return nil
}

// ResetReconciliation clears the backoff for a manual retry.
func (im *Importer) ResetReconciliation(ctx context.Context, eventID int64) error {
	if _, err := im.pool.Exec(ctx, `DELETE FROM corner_reconciliation_state WHERE event_id = $1`, eventID); err != nil {
		return fmt.Errorf("reset reconciliation: %w", err)
	}
	return nil
}

// UnresolvedPickReason returns the current reason carried by an unresolved
// pick or slip leg on the fixture, so the job can store it next to the retry
// counter. Slip-only fixtures have no pick, so their leg reason is used.
func (im *Importer) UnresolvedPickReason(ctx context.Context, eventID int64) (string, string) {
	var code, detail *string
	err := im.pool.QueryRow(ctx, `
		SELECT settlement_reason_code, settlement_detail
		FROM paper_picks
		WHERE event_id = $1 AND status IN ('pending', 'needs_data')
		ORDER BY id LIMIT 1`, eventID).Scan(&code, &detail)
	if err != nil || code == nil {
		err = im.pool.QueryRow(ctx, `
			SELECT settlement_reason_code, settlement_detail
			FROM paper_slip_legs
			WHERE event_id = $1 AND status IN ('pending', 'needs_data')
			ORDER BY id LIMIT 1`, eventID).Scan(&code, &detail)
	}
	if err != nil || code == nil {
		return "", ""
	}
	if detail == nil {
		return *code, ""
	}
	return *code, *detail
}

// ReconciliationRow is one unresolved fixture for the admin view.
type ReconciliationRow struct {
	PickID        int64      `json:"pick_id"`
	EventID       int64      `json:"event_id"`
	Home          string     `json:"home"`
	Away          string     `json:"away"`
	Competition   string     `json:"competition"`
	Kickoff       time.Time  `json:"kickoff"`
	Status        string     `json:"status"`
	ReasonCode    *string    `json:"reason_code"`
	Detail        *string    `json:"detail"`
	Attempts      int        `json:"attempts"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	DataSource    *string    `json:"data_source"`
}

// ReconciliationRows lists unresolved picked fixtures, optionally filtered.
func (im *Importer) ReconciliationRows(ctx context.Context, reasonCode, provider, competition string, eventID, pickID int64, limit int) ([]ReconciliationRow, map[string]int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	where := []string{
		"p.status IN ('pending', 'needs_data')",
		"(e.status = 'finished' OR e.status = 'unknown')",
	}
	args := []any{}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if reasonCode != "" {
		where = append(where, "COALESCE(p.settlement_reason_code, '') = "+arg(reasonCode))
	}
	if provider != "" {
		where = append(where, "EXISTS (SELECT 1 FROM event_provider_ids x WHERE x.event_id = e.id AND x.provider = "+arg(provider)+")")
	}
	if competition != "" {
		where = append(where, "(lower(cn.name) = lower("+arg(competition)+") OR lower(cn.slug) = lower("+arg(competition)+"))")
	}
	if eventID != 0 {
		where = append(where, "e.id = "+arg(eventID))
	}
	if pickID != 0 {
		where = append(where, "p.id = "+arg(pickID))
	}

	counts := map[string]int{}
	countRows, err := im.pool.Query(ctx, `
		SELECT COALESCE(p.settlement_reason_code, 'pending'), count(*)
		FROM paper_picks p
		JOIN events e ON e.id = p.event_id
		WHERE p.status IN ('pending', 'needs_data')
		GROUP BY 1`)
	if err != nil {
		return nil, nil, fmt.Errorf("reconciliation counts: %w", err)
	}
	for countRows.Next() {
		var code string
		var count int
		if err := countRows.Scan(&code, &count); err != nil {
			countRows.Close()
			return nil, nil, err
		}
		counts[code] = count
	}
	countRows.Close()
	if err := countRows.Err(); err != nil {
		return nil, nil, err
	}

	rows, err := im.pool.Query(ctx, `
		SELECT p.id, e.id, h.name, a.name, COALESCE(cn.name, ''),
		       COALESCE(e.start_time, e.start_date::timestamptz), p.status,
		       p.settlement_reason_code, p.settlement_detail,
		       COALESCE(rs.attempts, 0), rs.last_attempt_at, rs.next_attempt_at,
		       rs.last_data_source
		FROM paper_picks p
		JOIN events e ON e.id = p.event_id
		JOIN teams h ON h.id = p.home_team_id
		JOIN teams a ON a.id = p.away_team_id
		LEFT JOIN competitions cn ON cn.id = p.competition_id
		LEFT JOIN corner_reconciliation_state rs ON rs.event_id = e.id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY p.id DESC
		LIMIT `+arg(limit), args...)
	if err != nil {
		return nil, nil, fmt.Errorf("reconciliation rows: %w", err)
	}
	defer rows.Close()
	out := []ReconciliationRow{}
	for rows.Next() {
		var row ReconciliationRow
		if err := rows.Scan(&row.PickID, &row.EventID, &row.Home, &row.Away,
			&row.Competition, &row.Kickoff, &row.Status, &row.ReasonCode,
			&row.Detail, &row.Attempts, &row.LastAttemptAt,
			&row.NextAttemptAt, &row.DataSource); err != nil {
			return nil, nil, err
		}
		out = append(out, row)
	}
	return out, counts, rows.Err()
}

// SetPickNeedsData is used by the manual/administrative path to record that a
// finished fixture cannot be settled yet. It never sets a final total.
func (im *Importer) SetPickNeedsData(ctx context.Context, pickID int64, reasonCode, detail string) error {
	if _, err := im.pool.Exec(ctx, `
		UPDATE paper_picks
		SET status = 'needs_data', settlement_reason_code = $2,
		    settlement_detail = $3, final_total = NULL, settled_at = NULL,
		    settlement_rule = 'awaiting_final_corner_data'
		WHERE id = $1 AND status IN ('pending', 'needs_data')`,
		pickID, reasonCode, detail); err != nil {
		return fmt.Errorf("set needs data: %w", err)
	}
	return nil
}

func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// EventProviderIDs maps provider name to its fixture id for one event.
func (im *Importer) EventProviderIDs(ctx context.Context, eventID int64) (map[string]string, error) {
	rows, err := im.pool.Query(ctx, `
		SELECT provider, provider_event_id FROM event_provider_ids WHERE event_id = $1`, eventID)
	if err != nil {
		return nil, fmt.Errorf("event provider ids: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var provider, id string
		if err := rows.Scan(&provider, &id); err != nil {
			return nil, err
		}
		out[provider] = id
	}
	return out, rows.Err()
}
