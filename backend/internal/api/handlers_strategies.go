package api

import (
	"math"
	"net/http"

	"github.com/oyins/oddsvault/backend/internal/store"
)

// handleStrategies compares shadow strategies against the journal baseline.
// Every figure is computed from settled records only; win rates carry
// Wilson 95% intervals and fixture counts, because legs on one fixture
// are not independent observations.
func (s *Server) handleStrategies(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	out := map[string]any{}

	// V1 baseline: settled paper picks (the frozen pace-model journal).
	v1, err := importer.StrategyStats(r.Context(), "paper_picks")
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read strategy stats")
		return
	}
	out["v1"] = v1
	// V2 shadow: frozen under + form 10-14 rule on live fixtures.
	v2, err := importer.StrategyStats(r.Context(), "shadow_v2")
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read strategy stats")
		return
	}
	out["v2"] = v2

	profiles, err := importer.LeagueQualityLatest(r.Context())
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read league quality")
		return
	}
	out["league_quality"] = profiles
	writeJSON(w, http.StatusOK, out)
}

// wilson95 returns a Wilson score interval for a proportion.
func wilson95(won, graded int) (float64, float64) {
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
