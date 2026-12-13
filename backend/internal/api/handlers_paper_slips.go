package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/store"
)

// paperSlipLegRequest is a selection the person made on the board. The price,
// probability and observed counts are re-read server-side, so the request only
// names the fixture and the line.
type paperSlipLegRequest struct {
	EventID int64   `json:"event_id"`
	Side    string  `json:"side"`
	Line    float64 `json:"line"`
}

type paperSlipRequest struct {
	Legs []paperSlipLegRequest `json:"legs"`
}

type paperSlipLegResponse struct {
	ID                   int64    `json:"id"`
	SlipID               int64    `json:"slip_id"`
	LegNumber            int      `json:"leg_number"`
	EventID              *int64   `json:"event_id"`
	HomeTeamID           int64    `json:"home_team_id"`
	AwayTeamID           int64    `json:"away_team_id"`
	Competition          string   `json:"competition"`
	Home                 string   `json:"home"`
	Away                 string   `json:"away"`
	HomeCrestURL         *string  `json:"home_crest_url"`
	AwayCrestURL         *string  `json:"away_crest_url"`
	EventStatus          *string  `json:"event_status"`
	HomeScore            *int     `json:"home_score"`
	AwayScore            *int     `json:"away_score"`
	Side                 string   `json:"side"`
	Line                 float64  `json:"line"`
	Odds                 float64  `json:"odds"`
	Provider             string   `json:"provider"`
	ProviderSlug         string   `json:"provider_slug"`
	PriceCapturedAt      *string  `json:"price_captured_at"`
	Minute               *int     `json:"minute"`
	TotalCorners         *int     `json:"total_corners"`
	ModelProbability     *float64 `json:"model_probability"`
	FormSample           int      `json:"form_sample"`
	PriorSource          string   `json:"prior_source"`
	Status               string   `json:"status"`
	FinalTotal           *int     `json:"final_total"`
	SettlementReasonCode *string  `json:"settlement_reason_code"`
	SettlementDetail     *string  `json:"settlement_detail"`
	Kickoff              *string  `json:"kickoff"`
}

type paperSlipResponse struct {
	ID                   int64                  `json:"id"`
	CreatedAt            string                 `json:"created_at"`
	DataCutoffAt         string                 `json:"data_cutoff_at"`
	LegCount             int                    `json:"leg_count"`
	CombinedOdds         float64                `json:"combined_odds"`
	Status               string                 `json:"status"`
	SettledAt            *string                `json:"settled_at"`
	SettlementRule       *string                `json:"settlement_rule"`
	SettlementReasonCode *string                `json:"settlement_reason_code"`
	SettlementDetail     *string                `json:"settlement_detail"`
	Source               string                 `json:"source"`
	Legs                 []paperSlipLegResponse `json:"legs"`
}

func toPaperSlipResponse(s store.PaperSlip) paperSlipResponse {
	out := paperSlipResponse{
		ID:                   s.ID,
		CreatedAt:            s.CreatedAt.UTC().Format(time.RFC3339Nano),
		DataCutoffAt:         s.DataCutoffAt.UTC().Format(time.RFC3339Nano),
		LegCount:             s.LegCount,
		CombinedOdds:         s.CombinedOdds,
		Status:               s.Status,
		SettlementRule:       s.SettlementRule,
		SettlementReasonCode: s.SettlementReasonCode,
		SettlementDetail:     s.SettlementDetail,
		Source:               s.Source,
		Legs:                 make([]paperSlipLegResponse, 0, len(s.Legs)),
	}
	if s.SettledAt != nil {
		v := s.SettledAt.UTC().Format(time.RFC3339Nano)
		out.SettledAt = &v
	}
	for _, l := range s.Legs {
		row := paperSlipLegResponse{
			ID:                   l.ID,
			SlipID:               l.SlipID,
			LegNumber:            l.LegNumber,
			EventID:              l.EventID,
			HomeTeamID:           l.HomeTeamID,
			AwayTeamID:           l.AwayTeamID,
			Competition:          l.Competition,
			Home:                 l.Home,
			Away:                 l.Away,
			EventStatus:          l.EventStatus,
			HomeScore:            l.HomeScore,
			AwayScore:            l.AwayScore,
			Side:                 l.Side,
			Line:                 l.Line,
			Odds:                 l.Odds,
			Provider:             l.Provider,
			ProviderSlug:         l.ProviderSlug,
			Minute:               l.Minute,
			TotalCorners:         l.TotalCorners,
			FormSample:           l.FormSample,
			PriorSource:          l.PriorSource,
			Status:               l.Status,
			FinalTotal:           l.FinalTotal,
			SettlementReasonCode: l.SettlementReasonCode,
			SettlementDetail:     l.SettlementDetail,
		}
		if l.EventID != nil {
			homeCrest := crestPath(l.HomeTeamID)
			awayCrest := crestPath(l.AwayTeamID)
			row.HomeCrestURL = &homeCrest
			row.AwayCrestURL = &awayCrest
		}
		if l.PriceCapturedAt != nil {
			v := l.PriceCapturedAt.UTC().Format(time.RFC3339Nano)
			row.PriceCapturedAt = &v
		}
		if l.Kickoff != nil {
			v := l.Kickoff.UTC().Format(time.RFC3339Nano)
			row.Kickoff = &v
		}
		if l.SelectedModelProbability != nil {
			v := *l.SelectedModelProbability
			row.ModelProbability = &v
		} else if l.Side == "over" && l.ModelOver != nil {
			row.ModelProbability = l.ModelOver
		} else if l.Side == "under" && l.ModelUnder != nil {
			row.ModelProbability = l.ModelUnder
		}
		out.Legs = append(out.Legs, row)
	}
	return out
}

// handlePaperSlips lists recorded accumulators or creates one. Single paper
// picks keep their own endpoint and their own won/lost tally; a slip is a
// separate bet whose result is derived from all of its legs.
func (s *Server) handlePaperSlips(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.listPaperSlips(w, r)
	case http.MethodPost:
		s.createPaperSlip(w, r)
	default:
		writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "use GET or POST")
	}
}

// handleAllLegs lists every slip leg flattened as single games, newest
// first — the data behind the paper picks "all games" view.
func (s *Server) handleAllLegs(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			offset = parsed
		}
	}
	status := ""
	switch r.URL.Query().Get("status") {
	case "pending", "needs_data", "won", "lost", "push", "void":
		status = r.URL.Query().Get("status")
	}
	importer := store.NewImporter(s.pool, s.log)
	legs, err := importer.ListAllLegs(r.Context(), limit, offset, status)
	if err != nil {
		s.log.ErrorContext(r.Context(), "list all legs", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read legs")
		return
	}
	items := make([]paperSlipLegResponse, 0, len(legs))
	for _, l := range legs {
		row := paperSlipLegResponse{
			ID:                   l.ID,
			SlipID:               l.SlipID,
			LegNumber:            l.LegNumber,
			EventID:              l.EventID,
			HomeTeamID:           l.HomeTeamID,
			AwayTeamID:           l.AwayTeamID,
			Competition:          l.Competition,
			Home:                 l.Home,
			Away:                 l.Away,
			EventStatus:          l.EventStatus,
			HomeScore:            l.HomeScore,
			AwayScore:            l.AwayScore,
			Side:                 l.Side,
			Line:                 l.Line,
			Odds:                 l.Odds,
			Provider:             l.Provider,
			ProviderSlug:         l.ProviderSlug,
			Minute:               l.Minute,
			TotalCorners:         l.TotalCorners,
			FormSample:           l.FormSample,
			PriorSource:          l.PriorSource,
			Status:               l.Status,
			FinalTotal:           l.FinalTotal,
			SettlementReasonCode: l.SettlementReasonCode,
			SettlementDetail:     l.SettlementDetail,
		}
		if l.EventID != nil {
			homeCrest := crestPath(l.HomeTeamID)
			awayCrest := crestPath(l.AwayTeamID)
			row.HomeCrestURL = &homeCrest
			row.AwayCrestURL = &awayCrest
		}
		if l.PriceCapturedAt != nil {
			v := l.PriceCapturedAt.UTC().Format(time.RFC3339Nano)
			row.PriceCapturedAt = &v
		}
		if l.Kickoff != nil {
			v := l.Kickoff.UTC().Format(time.RFC3339Nano)
			row.Kickoff = &v
		}
		if l.SelectedModelProbability != nil {
			v := *l.SelectedModelProbability
			row.ModelProbability = &v
		} else if l.Side == "over" && l.ModelOver != nil {
			row.ModelProbability = l.ModelOver
		} else if l.Side == "under" && l.ModelUnder != nil {
			row.ModelProbability = l.ModelUnder
		}
		items = append(items, row)
	}
	total, err := importer.CountAllLegs(r.Context(), status)
	if err != nil {
		s.log.ErrorContext(r.Context(), "count all legs", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read legs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"legs": items, "total": total})
}

func (s *Server) handlePaperSlipWeeks(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	weeks, err := importer.SlipWeeks(r.Context())
	if err != nil {
		s.log.ErrorContext(r.Context(), "list slip weeks", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read slip weeks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"weeks": weeks})
}

func (s *Server) listPaperSlips(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	status := ""
	switch r.URL.Query().Get("status") {
	case "pending", "needs_data", "won", "lost", "push", "void":
		status = r.URL.Query().Get("status")
	}
	importer := store.NewImporter(s.pool, s.log)
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			offset = parsed
		}
	}
	var fromTime, toTime *time.Time
	parseDay := func(raw string) *time.Time {
		if raw == "" {
			return nil
		}
		for _, layout := range []string{"2006-01-02", time.RFC3339} {
			if parsed, err := time.Parse(layout, raw); err == nil {
				return &parsed
			}
		}
		return nil
	}
	fromTime = parseDay(r.URL.Query().Get("from"))
	toTime = parseDay(r.URL.Query().Get("to"))
	slips, err := importer.ListPaperSlips(r.Context(), limit, offset, status, fromTime, toTime)
	if err != nil {
		s.log.ErrorContext(r.Context(), "list paper slips", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read paper slips")
		return
	}
	// The summary covers every slip in the table; counting only this page
	// understated each status once the list grew past the fetch limit.
	summary, err := importer.PaperSlipSummary(r.Context())
	if err != nil {
		s.log.ErrorContext(r.Context(), "paper slip summary", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read paper slips")
		return
	}
	items := make([]paperSlipResponse, 0, len(slips))
	for _, slip := range slips {
		items = append(items, toPaperSlipResponse(slip))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(items),
		"summary": summary,
		"slips":   items,
	})
}

func roundProbability(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func (s *Server) createPaperSlip(w http.ResponseWriter, r *http.Request) {
	var body paperSlipRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "expected a JSON body")
		return
	}
	if len(body.Legs) < 2 || len(body.Legs) > 5 {
		writeError(w, r, http.StatusBadRequest, "invalid_leg_count", "a slip needs 2 to 5 legs from different matches")
		return
	}
	seen := map[int64]bool{}
	for _, leg := range body.Legs {
		if leg.EventID <= 0 || seen[leg.EventID] {
			writeError(w, r, http.StatusBadRequest, "duplicate_event", "each leg must be a different live match")
			return
		}
		seen[leg.EventID] = true
		if leg.Side != "over" && leg.Side != "under" {
			writeError(w, r, http.StatusBadRequest, "invalid_side", "side must be over or under")
			return
		}
		if leg.Line <= 0 || leg.Line > 40 || math.Mod(leg.Line*2, 1) != 0 {
			writeError(w, r, http.StatusBadRequest, "invalid_line", "line must be a half or whole number between 0 and 40")
			return
		}
	}

	inputs := make([]store.PaperSlipLegInput, 0, len(body.Legs))
	for _, leg := range body.Legs {
		event, err := s.cornerMatch(r.Context(), leg.EventID, leg.Line)
		if err != nil {
			s.log.ErrorContext(r.Context(), "paper slip event", "error", err.Error())
			writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read the match")
			return
		}
		if event == nil || event.EventStatus != "live" {
			writeError(w, r, http.StatusBadRequest, "event_not_live", "every leg must be a live match")
			return
		}
		one := []liveCornerMatch{*event}
		s.attachCornerOdds(r.Context(), one)
		event = &one[0]
		if event.CornerOdds == nil || event.CornerOdds.Status != "available" ||
			event.CornerOdds.Freshness != "fresh" || event.CornerOdds.CapturedAt == nil {
			writeError(w, r, http.StatusBadRequest, "price_unavailable", "1xBet has no fresh price on that match")
			return
		}
		var price float64
		for _, q := range event.CornerOdds.Quotes {
			if q.Side == leg.Side && math.Abs(q.Line-leg.Line) < 1e-9 &&
				q.Status == "available" && q.Decimal != nil && *q.Decimal > 1 {
				price = *q.Decimal
				break
			}
		}
		if price <= 1 {
			writeError(w, r, http.StatusBadRequest, "price_unavailable", "that line is not priced on 1xBet")
			return
		}
		capturedAt, err := time.Parse(time.RFC3339Nano, *event.CornerOdds.CapturedAt)
		if err != nil {
			capturedAt = time.Now().UTC()
		}
		key := strconv.FormatFloat(leg.Line, 'f', 1, 64)
		var modelOver, modelUnder *float64
		if p, ok := event.ModelOver[key]; ok {
			over := roundProbability(p)
			under := roundProbability(1 - p)
			modelOver, modelUnder = &over, &under
		}
		formSample := 0
		if event.HomeForm != nil && event.HomeForm.Sample >= priorMinSample {
			formSample += event.HomeForm.Sample
		}
		if event.AwayForm != nil && event.AwayForm.Sample >= priorMinSample {
			formSample += event.AwayForm.Sample
		}
		priorSource := event.PriorSource
		if priorSource == "" {
			priorSource = "neutral"
		}
		inputs = append(inputs, store.PaperSlipLegInput{
			EventID:         leg.EventID,
			CompetitionID:   event.CompetitionID,
			HomeTeamID:      event.Home.ID,
			AwayTeamID:      event.Away.ID,
			Side:            leg.Side,
			Line:            leg.Line,
			Odds:            price,
			ProviderSlug:    "1xbet",
			PriceCapturedAt: &capturedAt,
			Minute:          event.Minute,
			TotalCorners:    event.TotalCorners,
			ProjectedTotal:  event.ProjectedTotal,
			ModelOver:       modelOver,
			ModelUnder:      modelUnder,
			FormSample:      formSample,
			PriorSource:     priorSource,
		})
	}

	importer := store.NewImporter(s.pool, s.log)
	slip, err := importer.CreatePaperSlip(r.Context(), store.PaperSlipInput{
		Legs:         inputs,
		DataCutoffAt: time.Now().UTC(),
		Source:       "board",
	})
	if err != nil {
		s.log.ErrorContext(r.Context(), "create paper slip", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "save_failed", "could not save the slip")
		return
	}
	writeJSON(w, http.StatusCreated, toPaperSlipResponse(*slip))
}

// handleDeletePaperSlip removes a slip that has not settled yet. A settled slip
// is terminal and keeps its audit trail.
func (s *Server) handleDeletePaperSlip(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "invalid slip id")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	if err := importer.DeletePaperSlip(r.Context(), id); err != nil {
		if err == store.ErrPaperPickSettled {
			writeError(w, r, http.StatusConflict, "already_settled", "a settled slip cannot be deleted")
			return
		}
		s.log.ErrorContext(r.Context(), "delete paper slip", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "delete_failed", "could not delete the slip")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleManualSlipLegFinal settles one pending/needs-data slip leg from a
// human-verified final corner pair. It follows the same audit rules as a paper
// pick manual final.
func (s *Server) handleManualSlipLegFinal(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "invalid slip leg id")
		return
	}
	var body struct {
		HomeCorners int    `json:"home_corners"`
		AwayCorners int    `json:"away_corners"`
		Source      string `json:"source"`
		EnteredBy   string `json:"entered_by"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "expected a JSON body")
		return
	}
	source := strings.TrimSpace(body.Source)
	if source == "" || len(source) > 80 {
		writeError(w, r, http.StatusBadRequest, "invalid_source", "name the source you checked")
		return
	}
	if body.HomeCorners < 0 || body.AwayCorners < 0 || body.HomeCorners > 100 || body.AwayCorners > 100 {
		writeError(w, r, http.StatusBadRequest, "invalid_corners", "corner counts must be between 0 and 100")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	err = importer.SetManualFinalSlipLeg(r.Context(), id, body.HomeCorners, body.AwayCorners, source, strings.TrimSpace(body.EnteredBy))
	if errors.Is(err, store.ErrPaperPickSettled) {
		writeError(w, r, http.StatusConflict, "already_settled", "this leg is already settled")
		return
	}
	if err != nil {
		s.log.ErrorContext(r.Context(), "manual slip leg final", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "save_failed", "could not record the final")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
