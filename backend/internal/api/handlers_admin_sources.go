package api

import (
	"net/http"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

// sourceCoverage is one row of the admin source page. Metadata comes from the
// audited register; every count comes from real rows, never from a guess.
type sourceCoverage struct {
	Name              string  `json:"name"`
	Role              string  `json:"role"`
	Access            string  `json:"access"`
	Permitted         bool    `json:"permitted"`
	Integrated        bool    `json:"integrated"`
	Fields            string  `json:"fields"`
	Competitions      string  `json:"competitions"`
	Notes             string  `json:"notes"`
	LastSuccess       *string `json:"last_success"`
	FixturesMatched   int     `json:"fixtures_matched"`
	VerifiedFT        int     `json:"verified_full_time_corners"`
	Verified1H        int     `json:"verified_first_half_corners"`
	Verified2H        int     `json:"verified_second_half_corners"`
	Conflicts         int     `json:"conflicts"`
	RateLimitFailures int     `json:"rate_limit_failures"`
	RecoveredPicks    int     `json:"recovered_picks"`
}

// handleAdminSources reports each source's actual coverage. It is the same
// journal-gated admin surface as the health page.
func (s *Server) handleAdminSources(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	out := make([]sourceCoverage, 0, len(providers.Sources))
	for _, source := range providers.Sources {
		row := sourceCoverage{
			Name: source.Name, Role: source.Role, Access: source.Access,
			Permitted: source.Permitted, Integrated: source.Integrated,
			Fields: source.Fields, Competitions: source.Competitions,
			Notes: source.Notes,
		}
		var lastSuccess *time.Time
		err := s.pool.QueryRow(r.Context(), `
			SELECT
				(SELECT count(*) FROM event_provider_ids WHERE provider = $1),
				(SELECT count(*) FROM fixture_corner_outcomes
				  WHERE coalesce(full_time_corners_source, source_name) = $1),
				(SELECT count(*) FROM fixture_corner_outcomes
				  WHERE first_half_corner_source = $1),
				(SELECT count(*) FROM fixture_corner_outcomes
				  WHERE second_half_corner_source = $1),
				(SELECT count(*) FROM fixture_corner_outcomes
				  WHERE verification_status = 'conflict'
				    AND (source_name = $1 OR coalesce(note, '') ILIKE '%' || $1 || '%')),
				(SELECT count(*) FROM import_runs
				  WHERE provider = $1 AND status = 'failed'
				    AND (error_message ILIKE '%429%' OR error_message ILIKE '%rate limit%')),
				(SELECT count(*) FROM paper_pick_settlement_audits
				  WHERE data_source = $1 AND verification_status = 'verified'),
				(SELECT max(finished_at) FROM import_runs
				  WHERE provider = $1 AND status = 'success')`,
			source.Name).Scan(
			&row.FixturesMatched, &row.VerifiedFT, &row.Verified1H, &row.Verified2H,
			&row.Conflicts, &row.RateLimitFailures, &row.RecoveredPicks, &lastSuccess)
		if err != nil {
			s.log.ErrorContext(r.Context(), "source coverage", "provider", source.Name, "error", err.Error())
			writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read source coverage")
			return
		}
		if lastSuccess != nil {
			formatted := lastSuccess.UTC().Format(time.RFC3339)
			row.LastSuccess = &formatted
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out})
}
