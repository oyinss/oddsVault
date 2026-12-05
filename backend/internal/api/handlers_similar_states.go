package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/similarstate"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// SimilarStateMatch is one historical observation in the cohort.
type SimilarStateMatch struct {
	PickID        int64    `json:"pick_id"`
	EventID       int64    `json:"event_id"`
	Competition   string   `json:"competition"`
	Home          string   `json:"home"`
	Away          string   `json:"away"`
	CapturedAt    string   `json:"captured_at"`
	Minute        *int     `json:"minute"`
	Score         *string  `json:"score"`
	HomeCorners   *int     `json:"home_corners"`
	AwayCorners   *int     `json:"away_corners"`
	TotalCorners  *int     `json:"total_corners"`
	Side          string   `json:"side"`
	Line          float64  `json:"line"`
	Projection    *float64 `json:"projection"`
	ModelProb     *float64 `json:"model_probability"`
	HalftimeScore *string  `json:"halftime_score"`
	FirstHalf     *int     `json:"first_half_total_corners"`
	SecondHalf    *int     `json:"second_half_total_corners"`
	FullTimeScore *string  `json:"full_time_score"`
	FullTime      *int     `json:"full_time_total_corners"`
	Result        string   `json:"result"`
	Similarity    float64  `json:"similarity"`
}

// SimilarStateQuery is the normalised state the request asked about.
type SimilarStateQuery struct {
	EventID          int64    `json:"event_id,omitempty"`
	CompetitionID    int64    `json:"competition_id,omitempty"`
	CapturedAt       string   `json:"captured_at"`
	Minute           *int     `json:"minute"`
	TotalCorners     *int     `json:"total_corners"`
	HomeScore        *int     `json:"home_score"`
	AwayScore        *int     `json:"away_score"`
	ScoreState       string   `json:"score_state"`
	Line             float64  `json:"line"`
	Side             string   `json:"side"`
	Projection       *float64 `json:"projection"`
	ModelProbability *float64 `json:"model_probability"`
	Implied          *float64 `json:"bookmaker_implied_probability"`
}

// handleSimilarStates answers "what happened before in states like this one".
// It never consults the pace model and never exposes personal bets.
func (s *Server) handleSimilarStates(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	q := r.URL.Query()
	importer := store.NewImporter(s.pool, s.log)

	profile, err := similarstate.ProfileByName(strings.TrimSpace(q.Get("profile")))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_profile", err.Error())
		return
	}
	override := func(param, key string) {
		if raw := strings.TrimSpace(q.Get(param)); raw != "" {
			if value, err := strconv.ParseFloat(raw, 64); err == nil && value >= 0 {
				profile.Override(key, value)
			}
		}
	}
	override("minute_tolerance", "match_minute")
	override("corner_tolerance", "total_corners")
	override("line_tolerance", "selected_line")
	override("projection_tolerance", "projection")
	override("probability_tolerance", "model_probability")

	query := similarstate.State{}
	var cutoff time.Time
	leakageGuard := strings.ToLower(strings.TrimSpace(q.Get("mode"))) != "retrospective"

	if raw := strings.TrimSpace(q.Get("pick_id")); raw != "" {
		pickID, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || pickID <= 0 {
			writeError(w, r, http.StatusBadRequest, "invalid_pick", "invalid pick id")
			return
		}
		pick, loadErr := importer.PaperPick(r.Context(), pickID)
		if loadErr != nil {
			writeError(w, r, http.StatusNotFound, "not_found", "paper pick not found")
			return
		}
		query = stateFromPick(pick)
		cutoff = pick.CreatedAt
	}

	// Explicit fields override whatever the pick supplied, which lets the
	// board ask about a live line rather than the recorded one.
	setInt := func(param string, target **int) {
		if raw := strings.TrimSpace(q.Get(param)); raw != "" {
			if value, err := strconv.Atoi(raw); err == nil {
				*target = &value
			}
		}
	}
	setFloat := func(param string, target **float64) {
		if raw := strings.TrimSpace(q.Get(param)); raw != "" {
			if value, err := strconv.ParseFloat(raw, 64); err == nil {
				*target = &value
			}
		}
	}
	setInt("minute", &query.Minute)
	setInt("total_corners", &query.TotalCorners)
	setInt("home_score", &query.HomeScore)
	setInt("away_score", &query.AwayScore)
	if raw := strings.TrimSpace(q.Get("line")); raw != "" {
		if value, err := strconv.ParseFloat(raw, 64); err == nil {
			query.Line = value
		}
	}
	setFloat("projection", &query.Projection)
	setFloat("model_probability", &query.ModelProbability)
	setFloat("bookmaker_odds", &query.Odds)
	if value := strings.TrimSpace(q.Get("selected_side")); value != "" {
		query.Side = value
	} else if value := strings.TrimSpace(q.Get("side")); value != "" {
		query.Side = value
	}
	if raw := strings.TrimSpace(q.Get("competition_id")); raw != "" {
		if value, err := strconv.ParseInt(raw, 10, 64); err == nil {
			query.CompetitionID = value
		}
	}
	if raw := strings.TrimSpace(q.Get("fixture_id")); raw != "" {
		if value, err := strconv.ParseInt(raw, 10, 64); err == nil {
			query.EventID = value
		}
	}
	if raw := strings.TrimSpace(q.Get("event_id")); raw != "" {
		if value, err := strconv.ParseInt(raw, 10, 64); err == nil {
			query.EventID = value
		}
	}
	if raw := strings.TrimSpace(q.Get("before")); raw != "" {
		if value, err := time.Parse(time.RFC3339, raw); err == nil {
			cutoff = value
		}
	}
	if cutoff.IsZero() {
		cutoff = time.Now().UTC()
	}
	if query.CapturedAt.IsZero() || query.CapturedAt.After(cutoff) {
		query.CapturedAt = cutoff
	}
	query.ScoreState = similarstate.ScoreStateLabel(query.HomeScore, query.AwayScore)
	if raw := strings.TrimSpace(q.Get("score_state")); raw != "" {
		query.ScoreState = raw
	}
	if query.Implied == nil && query.Odds != nil && *query.Odds > 1 {
		value := 1 / *query.Odds
		query.Implied = &value
	}

	if query.Side != "over" && query.Side != "under" {
		writeError(w, r, http.StatusBadRequest, "invalid_side", "selected_side must be over or under")
		return
	}
	if query.Line <= 0 {
		writeError(w, r, http.StatusBadRequest, "missing_line", "a positive line is required")
		return
	}
	for _, feature := range profile.Features {
		if !feature.Required {
			continue
		}
		missing := (feature.Key == "match_minute" && query.Minute == nil) ||
			(feature.Key == "total_corners" && query.TotalCorners == nil) ||
			(feature.Key == "score_state" && query.ScoreState == "") ||
			(feature.Key == "selected_line" && query.Line <= 0) ||
			(feature.Key == "projection" && query.Projection == nil) ||
			(feature.Key == "model_probability" && query.ModelProbability == nil) ||
			(feature.Key == "competition" && query.CompetitionID == 0)
		if missing {
			writeError(w, r, http.StatusBadRequest, "missing_state", "the profile requires "+feature.Key)
			return
		}
	}

	modelVersion := strings.TrimSpace(q.Get("model_version"))
	if modelVersion == "" {
		modelVersion = query.ModelVersion
	}
	sameVersion := true
	if raw := strings.ToLower(strings.TrimSpace(q.Get("same_model_version"))); raw == "false" || raw == "0" {
		sameVersion = false
	}
	if !sameVersion {
		modelVersion = ""
	}

	// Only required features may narrow the candidate set in SQL. An optional
	// feature still contributes to the score, but a row outside its tolerance is
	// a zero score, not an exclusion.
	required := map[string]bool{}
	for _, feature := range profile.Features {
		if feature.Required {
			required[feature.Key] = true
		}
	}
	candidateQuery := store.SimilarCandidateQuery{
		Side:           query.Side,
		ModelVersion:   modelVersion,
		Cutoff:         cutoff,
		ExcludeEventID: query.EventID,
		LeakageGuard:   leakageGuard,
	}
	if required["match_minute"] {
		candidateQuery.Minute = query.Minute
		candidateQuery.MinuteTolerance = toleranceOf(profile, "match_minute") + 1
	}
	if required["total_corners"] {
		candidateQuery.TotalCorners = query.TotalCorners
		candidateQuery.CornerTolerance = toleranceOf(profile, "total_corners") + 1
	}
	if required["selected_line"] {
		candidateQuery.Line = &query.Line
		candidateQuery.LineTolerance = toleranceOf(profile, "selected_line")
	}
	if required["projection"] {
		candidateQuery.Projection = query.Projection
		candidateQuery.ProjectionTol = toleranceOf(profile, "projection")
	}
	if required["model_probability"] {
		candidateQuery.ModelProbability = query.ModelProbability
		candidateQuery.ProbabilityTol = toleranceOf(profile, "model_probability")
	}
	if required["score_state"] {
		candidateQuery.ScoreState = query.ScoreState
	}
	if required["competition"] {
		candidateQuery.CompetitionID = query.CompetitionID
	}
	candidates, err := importer.SimilarStateCandidates(r.Context(), candidateQuery)
	if err != nil {
		s.log.ErrorContext(r.Context(), "similar states", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read similar states")
		return
	}

	matches, excludedMissing, excludedTolerance := similarstate.Apply(query, candidates, profile)
	dedupe := strings.TrimSpace(q.Get("dedupe"))
	if dedupe == "" {
		dedupe = similarstate.DedupeDefault
	}
	deduped := similarstate.Dedupe(matches, dedupe)
	metrics := similarstate.Summarise(deduped, query)

	limit := 20
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 && value <= 100 {
			limit = value
		}
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value >= 0 {
			offset = value
		}
	}
	end := offset + limit
	if offset > len(deduped) {
		offset = len(deduped)
	}
	if end > len(deduped) {
		end = len(deduped)
	}
	page := deduped[offset:end]

	outMatches := make([]SimilarStateMatch, 0, len(page))
	for _, match := range page {
		outMatches = append(outMatches, matchJSON(match))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"query_state": SimilarStateQuery{
			EventID:          query.EventID,
			CompetitionID:    query.CompetitionID,
			CapturedAt:       query.CapturedAt.UTC().Format(time.RFC3339),
			Minute:           query.Minute,
			TotalCorners:     query.TotalCorners,
			HomeScore:        query.HomeScore,
			AwayScore:        query.AwayScore,
			ScoreState:       query.ScoreState,
			Line:             query.Line,
			Side:             query.Side,
			Projection:       query.Projection,
			ModelProbability: query.ModelProbability,
			Implied:          query.Implied,
		},
		"profile":             profile,
		"sample_size":         len(deduped),
		"settled_sample_size": metrics.SettledSampleSize,
		"sample_quality":      similarstate.Quality(metrics.SettledSampleSize),
		"metrics":             metrics,
		"diagnostics": map[string]any{
			"candidates":                len(candidates),
			"excluded_missing_required": excludedMissing,
			"excluded_out_of_tolerance": excludedTolerance,
			"deduped_from":              len(matches),
			"dedupe":                    dedupe,
			"cutoff":                    cutoff.UTC().Format(time.RFC3339),
			"leakage_guard":             leakageGuard,
			"same_model_version":        sameVersion,
		},
		"matches": outMatches,
		"pagination": map[string]any{
			"limit":  limit,
			"offset": offset,
			"total":  len(deduped),
		},
	})
}

func toleranceOf(profile similarstate.Profile, key string) float64 {
	for _, feature := range profile.Features {
		if feature.Key == key {
			return feature.Tolerance
		}
	}
	return 0
}

func stateFromPick(pick store.PaperPick) similarstate.State {
	state := similarstate.State{
		PickID:           pick.ID,
		EventID:          pick.EventID,
		CompetitionID:    pick.CompetitionID,
		Competition:      pick.Competition,
		Home:             pick.Home,
		Away:             pick.Away,
		CapturedAt:       pick.CreatedAt,
		Kickoff:          pick.Kickoff,
		Minute:           pick.Minute,
		HomeScore:        pick.HomeScore,
		AwayScore:        pick.AwayScore,
		HomeCorners:      pick.HomeCorners,
		AwayCorners:      pick.AwayCorners,
		TotalCorners:     pick.TotalCorners,
		FirstHalfSoFar:   pick.FirstHalfCornersSoFar,
		Pace:             pick.PacePerMinute,
		Projection:       pick.ProjectedTotal,
		Line:             pick.Line,
		Side:             pick.Side,
		ModelProbability: pick.SelectedModelProbability,
		Implied:          pick.BookmakerImpliedProbability,
		ModelVersion:     pick.ModelVersion,
		Status:           pick.Status,
	}
	odds := pick.Odds
	state.Odds = &odds
	state.ScoreState = similarstate.ScoreStateLabel(state.HomeScore, state.AwayScore)
	if pick.MatchPeriod != nil {
		state.Period = pick.MatchPeriod
	}
	return state
}

func matchJSON(match similarstate.Scored) SimilarStateMatch {
	out := SimilarStateMatch{
		PickID:        match.PickID,
		EventID:       match.EventID,
		Competition:   match.Competition,
		Home:          match.Home,
		Away:          match.Away,
		CapturedAt:    match.CapturedAt.UTC().Format(time.RFC3339),
		Minute:        match.Minute,
		HomeCorners:   match.HomeCorners,
		AwayCorners:   match.AwayCorners,
		TotalCorners:  match.TotalCorners,
		Side:          match.Side,
		Line:          match.Line,
		Projection:    match.Projection,
		ModelProb:     match.ModelProbability,
		HalftimeScore: scoreLine(match.HalftimeHomeScore, match.HalftimeAwayScore),
		FirstHalf:     match.FirstHalfTotal,
		SecondHalf:    match.SecondHalfTotal,
		FullTimeScore: scoreLine(match.FullTimeHomeScore, match.FullTimeAwayScore),
		FullTime:      match.FinalCorners(),
		Result:        resultOf(match.State),
		Similarity:    roundScore(match.Score),
	}
	out.Score = scoreLine(match.HomeScore, match.AwayScore)
	return out
}

func scoreLine(home, away *int) *string {
	if home == nil || away == nil {
		return nil
	}
	value := strconv.Itoa(*home) + "-" + strconv.Itoa(*away)
	return &value
}

func resultOf(state similarstate.State) string {
	if state.ResultCode != nil {
		return *state.ResultCode
	}
	return state.Status
}

func roundScore(value float64) float64 {
	return float64(int(value*1000+0.5)) / 1000
}
