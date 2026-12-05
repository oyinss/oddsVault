package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oyins/oddsvault/backend/internal/normalize"
)

// CornerEvidenceLink is one secondary-source observation ready to be cached as
// evidence for a fixture. Identity is checked here, before anything is written:
// a row that cannot be tied to exactly one finished event is skipped and the
// reason is returned.
type CornerEvidenceLink struct {
	CompetitionSlug string
	Provider        string
	ProviderEventID string
	SourceURL       string
	Date            time.Time
	HomeName        string
	AwayName        string
	FullTimeHome    *int
	FullTimeAway    *int
	Payload         []byte
	CapturedAt      time.Time
}

// LinkCornerEvidence links a historical result row to exactly one finished
// event and caches the payload beside the existing provider payloads. It is
// idempotent: the same row can be re-imported without duplicating evidence.
//
// It never creates an event. A row that does not already exist is not ours to
// invent, and a row whose score contradicts our stored result is treated as a
// different fixture.
func (im *Importer) LinkCornerEvidence(ctx context.Context, in CornerEvidenceLink) (bool, string, error) {
	if in.Provider == "" || in.ProviderEventID == "" || len(in.Payload) == 0 {
		return false, "incomplete_evidence", nil
	}
	var sportID, competitionID int64
	if err := im.pool.QueryRow(ctx,
		`SELECT sport_id, id FROM competitions WHERE slug = $1`, in.CompetitionSlug).
		Scan(&sportID, &competitionID); err != nil {
		return false, "unknown_competition", nil
	}

	homeID, reason := im.resolveEvidenceTeam(ctx, sportID, in.Provider, in.HomeName)
	if homeID == 0 {
		return false, reason, nil
	}
	awayID, reason := im.resolveEvidenceTeam(ctx, sportID, in.Provider, in.AwayName)
	if awayID == 0 {
		return false, reason, nil
	}

	date := in.Date.UTC().Format("2006-01-02")
	var eventID int64
	err := im.pool.QueryRow(ctx, `
		SELECT e.id
		FROM events e
		JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home' AND hp.team_id = $1
		JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away' AND ap.team_id = $2
		WHERE e.competition_id = $3
		  AND e.start_date = $4::date
		  AND e.status = 'finished'`, homeID, awayID, competitionID, date).Scan(&eventID)
	if err == pgx.ErrNoRows {
		return false, "fixture_identity_unresolved", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("resolve evidence fixture: %w", err)
	}
	// One event is required. The query is not LIMIT 1 on purpose: two finished
	// events with the same pair and date would be ambiguous, not a match.
	var count int
	if err := im.pool.QueryRow(ctx, `
		SELECT count(*) FROM events e
		JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home' AND hp.team_id = $1
		JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away' AND ap.team_id = $2
		WHERE e.competition_id = $3 AND e.start_date = $4::date AND e.status = 'finished'`,
		homeID, awayID, competitionID, date).Scan(&count); err != nil {
		return false, "", fmt.Errorf("count evidence fixtures: %w", err)
	}
	if count != 1 {
		return false, "fixture_identity_unresolved", nil
	}

	// A published full-time score must agree with the stored result before the
	// row can be used as corner evidence. Missing scores are not a mismatch.
	if in.FullTimeHome != nil && in.FullTimeAway != nil {
		var home, away *int
		err := im.pool.QueryRow(ctx,
			`SELECT home_score, away_score FROM event_results WHERE event_id = $1`, eventID).
			Scan(&home, &away)
		if err == nil && home != nil && away != nil &&
			(*home != *in.FullTimeHome || *away != *in.FullTimeAway) {
			return false, "score_mismatch", nil
		}
		if err != nil && err != pgx.ErrNoRows {
			return false, "", fmt.Errorf("read stored result: %w", err)
		}
	}

	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return false, "", err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO event_provider_ids (event_id, provider, provider_event_id, observed_status, match_method)
		VALUES ($1, $2, $3, 'finished', 'date_and_teams')
		ON CONFLICT (provider, provider_event_id) DO NOTHING`,
		eventID, in.Provider, in.ProviderEventID)
	if err != nil {
		return false, "", fmt.Errorf("link evidence provider id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Already linked. If it points elsewhere, this row describes another
		// fixture and must not be duplicated under this event.
		var linked int64
		if err := tx.QueryRow(ctx,
			`SELECT event_id FROM event_provider_ids WHERE provider = $1 AND provider_event_id = $2`,
			in.Provider, in.ProviderEventID).Scan(&linked); err != nil {
			return false, "", fmt.Errorf("read evidence link: %w", err)
		}
		if linked != eventID {
			return false, "provider_id_conflict", nil
		}
	}

	sum := sha256.Sum256(in.Payload)
	hash := hex.EncodeToString(sum[:])
	captured := in.CapturedAt
	if captured.IsZero() {
		captured = time.Now().UTC()
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO provider_request_cache
			(provider, request_key, request_hash, status_code, content_type, body,
			 payload_hash, size_bytes, fetched_at)
		VALUES ($1, $2, $3, 200, 'application/json', $4, $5, $6, $7)
		ON CONFLICT (provider, request_hash) DO UPDATE SET
			request_key = EXCLUDED.request_key,
			body = EXCLUDED.body,
			payload_hash = EXCLUDED.payload_hash,
			size_bytes = EXCLUDED.size_bytes,
			fetched_at = EXCLUDED.fetched_at`,
		in.Provider, "match/"+in.ProviderEventID, hash, string(in.Payload), hash, len(in.Payload), captured); err != nil {
		return false, "", fmt.Errorf("cache evidence payload: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, "", err
	}
	return true, "linked", nil
}

func (im *Importer) resolveEvidenceTeam(ctx context.Context, sportID int64, provider, name string) (int64, string) {
	_, key := normalize.Resolve(name)
	if key == "" {
		return 0, "unknown_team"
	}
	var ids []int64
	rows, err := im.pool.Query(ctx, `
		SELECT t.id
		FROM teams t
		WHERE t.sport_id = $1
		  AND (t.name_key = $2
		       OR EXISTS (SELECT 1 FROM team_aliases ta
		                  WHERE ta.team_id = t.id AND ta.alias_key = $2
		                    AND (ta.provider = $3 OR ta.provider = '')))`,
		sportID, key, provider)
	if err != nil {
		return 0, ""
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, ""
		}
		ids = append(ids, id)
	}
	if len(ids) != 1 {
		return 0, "team_identity_unresolved"
	}
	return ids[0], "matched"
}
