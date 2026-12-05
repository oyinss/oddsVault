package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/store"
	"github.com/oyins/oddsvault/backend/internal/syncjob"
)

// handleReconciliation lists finished or stale fixtures with an unresolved
// corner pick, grouped by the specific reason code.
func (s *Server) handleReconciliation(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	q := r.URL.Query()
	limit := 100
	if raw := q.Get("limit"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 && value <= 500 {
			limit = value
		}
	}
	var eventID, pickID int64
	if raw := strings.TrimSpace(q.Get("fixture")); raw != "" {
		eventID, _ = strconv.ParseInt(raw, 10, 64)
	}
	if raw := strings.TrimSpace(q.Get("pick")); raw != "" {
		pickID, _ = strconv.ParseInt(raw, 10, 64)
	}
	rows, counts, err := store.NewImporter(s.pool, s.log).ReconciliationRows(
		r.Context(),
		strings.TrimSpace(q.Get("reason_code")),
		strings.TrimSpace(q.Get("provider")),
		strings.TrimSpace(q.Get("competition")),
		eventID, pickID, limit,
	)
	if err != nil {
		s.log.ErrorContext(r.Context(), "reconciliation rows", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read reconciliation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"counts": counts,
		"rows":   rows,
	})
}

// handleReconciliationRetry clears the backoff for one fixture and fetches its
// terminal details immediately, then runs the normal settlement audit.
func (s *Server) handleReconciliationRetry(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	eventID, err := strconv.ParseInt(r.PathValue("event_id"), 10, 64)
	if err != nil || eventID <= 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_fixture", "invalid fixture id")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	if err := importer.ResetReconciliation(r.Context(), eventID); err != nil {
		writeError(w, r, http.StatusInternalServerError, "retry_failed", "could not reset the retry")
		return
	}
	football := syncjob.NewFootball(
		providers.NewClient(s.pool, s.log, "OddsVault/0.1 (research)"),
		importer,
		s.log,
	)
	// A provider outage is reported in the reason, not hidden as a failed
	// request: the audit still records what happened.
	if err := football.ReconcileEventNow(r.Context(), eventID); err != nil {
		s.log.WarnContext(r.Context(), "reconciliation retry", "fixture", eventID, "error", err.Error())
	}
	reason, detail := importer.UnresolvedPickReason(r.Context(), eventID)
	writeJSON(w, http.StatusOK, map[string]any{
		"fixture":     eventID,
		"reason_code": reason,
		"detail":      detail,
	})
}
