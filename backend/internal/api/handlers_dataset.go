package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/similarstate"
)

// PredictionRow is one decision-time state with its verified outcome. It is the
// shape a future model is trained and evaluated on: every field above
// "settlement" was knowable at captured_at, and nothing below it was.
type PredictionRow struct {
	PickID       int64   `json:"pick_id"`
	EventID      *int64  `json:"event_id"`
	Competition  string  `json:"competition"`
	Home         string  `json:"home_team"`
	Away         string  `json:"away_team"`
	CapturedAt   string  `json:"captured_at"`
	Kickoff      *string `json:"kickoff"`
	MatchMinute  *int    `json:"match_minute"`
	MatchPeriod  *string `json:"match_period"`
	HomeScore    *int    `json:"home_score"`
	AwayScore    *int    `json:"away_score"`
	ScoreState   *string `json:"score_state"`
	ScoreDiff    *int    `json:"score_difference"`
	HomeCorners  *int    `json:"home_corners"`
	AwayCorners  *int    `json:"away_corners"`
	TotalCorners *int    `json:"total_corners"`

	FirstHalfCornersSoFar  *int `json:"first_half_corners_so_far"`
	SecondHalfCornersSoFar *int `json:"second_half_corners_so_far"`

	Pace           *float64 `json:"pace"`
	Projection     *float64 `json:"projection"`
	ProjectionLow  *float64 `json:"projection_low"`
	ProjectionHigh *float64 `json:"projection_high"`
	PriorRate      *float64 `json:"prior_rate"`
	PriorMethod    *string  `json:"prior_method"`

	HomeFormAvgTotal *float64 `json:"home_form_avg_total"`
	AwayFormAvgTotal *float64 `json:"away_form_avg_total"`
	HomeFormSample   *int     `json:"home_form_sample"`
	AwayFormSample   *int     `json:"away_form_sample"`

	ModelName                string `json:"model_name"`
	ModelVersion             string `json:"model_version"`
	ProjectionFormulaVersion string `json:"projection_formula_version"`
	FeatureSchemaVersion     string `json:"feature_schema_version"`
	StrategyName             string `json:"strategy_name"`
	StrategyVersion          string `json:"strategy_version"`

	SelectedMarket    *string  `json:"selected_market"`
	SelectedSide      string   `json:"selected_side"`
	SelectedLine      float64  `json:"selected_line"`
	Bookmaker         string   `json:"bookmaker"`
	BookmakerOdds     float64  `json:"bookmaker_odds"`
	Implied           *float64 `json:"bookmaker_implied_probability"`
	ModelProbability  *float64 `json:"model_probability"`
	ModelMinusImplied *float64 `json:"model_minus_implied_probability"`

	Settlement *PredictionSettlement `json:"settlement"`
	Outcome    *PredictionOutcome    `json:"outcome"`

	// Stats is the manually captured panel, kept apart from provider fields.
	Stats map[string]any `json:"stats_at_save,omitempty"`
}

type PredictionSettlement struct {
	Status            string  `json:"status"`
	ResultCode        *string `json:"result_code"`
	ReasonCode        *string `json:"reason_code"`
	FinalTotal        *int    `json:"final_total"`
	EvaluatedAt       *string `json:"evaluated_at"`
	RuleVersion       *string `json:"rule_version"`
	EvaluationVersion *string `json:"evaluation_version"`
	DataSource        *string `json:"data_source"`
}

type PredictionOutcome struct {
	VerificationStatus string  `json:"verification_status"`
	ReasonCode         *string `json:"reason_code"`
	HalftimeHomeScore  *int    `json:"halftime_home_score"`
	HalftimeAwayScore  *int    `json:"halftime_away_score"`
	FullTimeHomeScore  *int    `json:"full_time_home_score"`
	FullTimeAwayScore  *int    `json:"full_time_away_score"`
	FirstHalfHome      *int    `json:"first_half_home_corners"`
	FirstHalfAway      *int    `json:"first_half_away_corners"`
	FirstHalfTotal     *int    `json:"first_half_total_corners"`
	SecondHalfHome     *int    `json:"second_half_home_corners"`
	SecondHalfAway     *int    `json:"second_half_away_corners"`
	SecondHalfTotal    *int    `json:"second_half_total_corners"`
	FullTimeHome       *int    `json:"full_time_home_corners"`
	FullTimeAway       *int    `json:"full_time_away_corners"`
	FullTimeTotal      *int    `json:"full_time_total_corners"`
	FirstHalfSource    *string `json:"first_half_corner_source"`
	SecondHalfSource   *string `json:"second_half_corner_source"`
}

// handlePredictionDataset returns decision snapshots with their outcome and
// settlement. Admin-only: personal bets are never part of it.
//
// The default set is the training-eligible rows only: a pull cannot silently
// include pending, reconstructed or unverified picks. Pass include_ineligible=1
// for the raw record, and model_rows=1 for the fitting set (provider-verified
// outcomes with a decision snapshot).
func (s *Server) handlePredictionDataset(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	q := r.URL.Query()
	limit := 200
	if raw := q.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	where := []string{"1=1"}
	args := []any{}
	if !queryFlag(q, "include_ineligible") {
		where = append(where, "EXISTS (SELECT 1 FROM paper_pick_training_verified v WHERE v.id = p.id)")
	}
	if queryFlag(q, "model_rows") {
		where = append(where, "EXISTS (SELECT 1 FROM paper_pick_model_training m WHERE m.id = p.id)")
	}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if value := strings.TrimSpace(q.Get("competition")); value != "" {
		where = append(where, "lower(c.slug) = lower("+arg(value)+")")
	}
	if value := strings.TrimSpace(q.Get("team")); value != "" {
		placeholder := arg("%" + value + "%")
		where = append(where, "(h.name ILIKE "+placeholder+" OR a.name ILIKE "+placeholder+")")
	}
	if raw := q.Get("minute_from"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			where = append(where, "p.minute >= "+arg(v))
		}
	}
	if raw := q.Get("minute_to"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			where = append(where, "p.minute <= "+arg(v))
		}
	}
	if raw := q.Get("line_from"); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			where = append(where, "p.line >= "+arg(v))
		}
	}
	if raw := q.Get("line_to"); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			where = append(where, "p.line <= "+arg(v))
		}
	}
	if value := strings.TrimSpace(q.Get("model_version")); value != "" {
		where = append(where, "p.model_version = "+arg(value))
	}
	if value := strings.TrimSpace(q.Get("result")); value != "" {
		where = append(where, "COALESCE(au.result_code, CASE p.status WHEN 'won' THEN 'hit' WHEN 'lost' THEN 'miss' WHEN 'push' THEN 'push' WHEN 'void' THEN 'void' ELSE 'pending' END) = "+arg(value))
	}
	if raw := q.Get("first_half_from"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			where = append(where, "o.first_half_total_corners >= "+arg(v))
		}
	}
	if raw := q.Get("first_half_to"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			where = append(where, "o.first_half_total_corners <= "+arg(v))
		}
	}
	switch strings.ToLower(strings.TrimSpace(q.Get("score_state"))) {
	case "leading":
		where = append(where, "p.home_is_leading")
	case "drawing":
		where = append(where, "p.is_draw")
	case "trailing":
		where = append(where, "p.away_is_leading")
	}
	if raw := strings.TrimSpace(q.Get("date_from")); raw != "" {
		if day, err := time.Parse("2006-01-02", raw); err == nil {
			where = append(where, "p.data_cutoff_at >= "+arg(day))
		}
	}
	if raw := strings.TrimSpace(q.Get("date_to")); raw != "" {
		if day, err := time.Parse("2006-01-02", raw); err == nil {
			where = append(where, "p.data_cutoff_at < "+arg(day.AddDate(0, 0, 1)))
		}
	}

	query := `
		SELECT p.id, p.event_id, c.name, h.name, a.name,
		       p.created_at, COALESCE(e.start_time, e.start_date::timestamptz),
		       p.minute, p.match_period,
		       p.home_score_at_save, p.away_score_at_save,
		       p.score_difference_at_pick, p.home_is_leading, p.away_is_leading, p.is_draw,
		       p.home_corners, p.away_corners, p.total_corners,
		       p.first_half_corners_so_far, p.second_half_corners_so_far,
		       p.pace_per_minute, p.projected_total, p.projection_low, p.projection_high,
		       p.prior_rate, p.prior_method,
		       p.home_form_avg_total, p.away_form_avg_total,
		       p.home_form_sample, p.away_form_sample,
		       p.model_name, p.model_version, p.projection_formula_version,
		       p.feature_schema_version, p.strategy_name, p.strategy_version,
		       p.market, p.side, p.line, b.name, p.odds,
		       p.bookmaker_implied_probability, p.selected_model_probability,
		       p.model_minus_implied_probability,
		       p.status, p.final_total, p.settlement_rule,
		       au.result_code, au.reason_code, au.data_source, au.audited_at,
		       au.rule_version, au.evaluation_version,
		       o.verification_status, o.reason_code,
		       o.halftime_home_score, o.halftime_away_score,
		       o.full_time_home_score, o.full_time_away_score,
		       o.first_half_home_corners, o.first_half_away_corners, o.first_half_total_corners,
		       o.second_half_home_corners, o.second_half_away_corners, o.second_half_total_corners,
		       o.full_time_home_corners, o.full_time_away_corners, o.full_time_total_corners,
		       o.first_half_corner_source, o.second_half_corner_source,
		       st.stats
		FROM paper_picks p
		JOIN competitions c ON c.id = p.competition_id
		JOIN teams h ON h.id = p.home_team_id
		JOIN teams a ON a.id = p.away_team_id
		JOIN bookmakers b ON b.slug = p.provider_slug
		LEFT JOIN events e ON e.id = p.event_id
		LEFT JOIN fixture_corner_outcomes o ON o.event_id = p.event_id
		LEFT JOIN LATERAL (
			SELECT * FROM paper_pick_settlement_audits s
			WHERE s.paper_pick_id = p.id ORDER BY s.id DESC LIMIT 1
		) au ON true
		LEFT JOIN LATERAL (
			SELECT s.stats FROM paper_pick_stats s
			WHERE s.paper_pick_id = p.id ORDER BY s.captured_at DESC, s.id DESC LIMIT 1
		) st ON true
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY p.data_cutoff_at DESC, p.id DESC
		LIMIT ` + arg(limit) + ` OFFSET ` + arg(offset)

	rows, err := s.pool.Query(r.Context(), query, args...)
	if err != nil {
		s.log.ErrorContext(r.Context(), "prediction dataset", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read the dataset")
		return
	}
	defer rows.Close()

	out := make([]PredictionRow, 0, limit)
	for rows.Next() {
		var row PredictionRow
		var capturedAt time.Time
		var kickoff *time.Time
		var homeLeading, awayLeading, draw *bool
		var auditResult, auditReason, dataSource, ruleVersion, evalVersion *string
		var auditedAt *time.Time
		var pickStatus string
		var pickFinal *int
		var pickRule *string
		var oStatus, oReason *string
		var htH, htA, ftH, ftA *int
		var fhH, fhA, fhT, shH, shA, shT, ftcH, ftcA, ftcT *int
		var fhSrc, shSrc *string
		var stats []byte
		if err := rows.Scan(
			&row.PickID, &row.EventID, &row.Competition, &row.Home, &row.Away,
			&capturedAt, &kickoff,
			&row.MatchMinute, &row.MatchPeriod,
			&row.HomeScore, &row.AwayScore,
			&row.ScoreDiff, &homeLeading, &awayLeading, &draw,
			&row.HomeCorners, &row.AwayCorners, &row.TotalCorners,
			&row.FirstHalfCornersSoFar, &row.SecondHalfCornersSoFar,
			&row.Pace, &row.Projection, &row.ProjectionLow, &row.ProjectionHigh,
			&row.PriorRate, &row.PriorMethod,
			&row.HomeFormAvgTotal, &row.AwayFormAvgTotal,
			&row.HomeFormSample, &row.AwayFormSample,
			&row.ModelName, &row.ModelVersion, &row.ProjectionFormulaVersion,
			&row.FeatureSchemaVersion, &row.StrategyName, &row.StrategyVersion,
			&row.SelectedMarket, &row.SelectedSide, &row.SelectedLine, &row.Bookmaker, &row.BookmakerOdds,
			&row.Implied, &row.ModelProbability, &row.ModelMinusImplied,
			&pickStatus, &pickFinal, &pickRule,
			&auditResult, &auditReason, &dataSource, &auditedAt, &ruleVersion, &evalVersion,
			&oStatus, &oReason,
			&htH, &htA, &ftH, &ftA,
			&fhH, &fhA, &fhT, &shH, &shA, &shT, &ftcH, &ftcA, &ftcT,
			&fhSrc, &shSrc, &stats,
		); err != nil {
			s.log.ErrorContext(r.Context(), "scan prediction row", "error", err.Error())
			writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read the dataset")
			return
		}
		row.CapturedAt = capturedAt.UTC().Format(time.RFC3339)
		if kickoff != nil {
			value := kickoff.UTC().Format(time.RFC3339)
			row.Kickoff = &value
		}
		row.ScoreState = scoreState(homeLeading, draw, awayLeading)
		rule := pickRule
		if ruleVersion != nil {
			rule = ruleVersion
		}
		row.Settlement = &PredictionSettlement{
			Status:            pickStatus,
			ResultCode:        auditResult,
			ReasonCode:        auditReason,
			FinalTotal:        pickFinal,
			RuleVersion:       rule,
			EvaluationVersion: evalVersion,
			DataSource:        dataSource,
		}
		if auditedAt != nil {
			value := auditedAt.UTC().Format(time.RFC3339)
			row.Settlement.EvaluatedAt = &value
		}
		if oStatus != nil {
			row.Outcome = &PredictionOutcome{
				VerificationStatus: *oStatus,
				ReasonCode:         oReason,
				HalftimeHomeScore:  htH, HalftimeAwayScore: htA,
				FullTimeHomeScore: ftH, FullTimeAwayScore: ftA,
				FirstHalfHome: fhH, FirstHalfAway: fhA, FirstHalfTotal: fhT,
				SecondHalfHome: shH, SecondHalfAway: shA, SecondHalfTotal: shT,
				FullTimeHome: ftcH, FullTimeAway: ftcA, FullTimeTotal: ftcT,
				FirstHalfSource: fhSrc, SecondHalfSource: shSrc,
			}
		}
		if len(stats) > 0 {
			_ = json.Unmarshal(stats, &row.Stats)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read the dataset")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(out),
		"limit":  limit,
		"offset": offset,
		"rows":   out,
	})
}

func scoreState(homeLeading, draw, awayLeading *bool) *string {
	switch {
	case draw != nil && *draw:
		value := "drawing"
		return &value
	case homeLeading != nil && *homeLeading:
		value := "leading"
		return &value
	case awayLeading != nil && *awayLeading:
		value := "trailing"
		return &value
	default:
		return nil
	}
}

type CalibrationBucket struct {
	Bucket           string   `json:"bucket"`
	Predictions      int      `json:"predictions"`
	Wins             int      `json:"wins"`
	Losses           int      `json:"losses"`
	Pushes           int      `json:"pushes"`
	HitRate          *float64 `json:"hit_rate"`
	AveragePredicted *float64 `json:"average_predicted"`
	CalibrationDiff  *float64 `json:"calibration_difference"`
}

// handleModelCalibration compares the probability the model gave with what
// actually happened. It reads every settled pick, not just the winners.
func (s *Server) handleModelCalibration(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	q := r.URL.Query()
	where := []string{
		"p.status IN ('won','lost','push')",
		"p.selected_model_probability IS NOT NULL",
	}
	args := []any{}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if value := strings.TrimSpace(q.Get("model_version")); value != "" {
		where = append(where, "p.model_version = "+arg(value))
	}
	if raw := strings.TrimSpace(q.Get("date_from")); raw != "" {
		if day, err := time.Parse("2006-01-02", raw); err == nil {
			where = append(where, "p.data_cutoff_at >= "+arg(day))
		}
	}
	if raw := strings.TrimSpace(q.Get("date_to")); raw != "" {
		if day, err := time.Parse("2006-01-02", raw); err == nil {
			where = append(where, "p.data_cutoff_at < "+arg(day.AddDate(0, 0, 1)))
		}
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT p.selected_model_probability::float8, p.status,
		       p.minute, p.line::float8, p.side, p.match_period,
		       p.home_score_at_save, p.away_score_at_save,
		       c.name, o.first_half_total_corners
		FROM paper_picks p
		JOIN competitions c ON c.id = p.competition_id
		LEFT JOIN fixture_corner_outcomes o ON o.event_id = p.event_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY p.id`, args...)
	if err != nil {
		s.log.ErrorContext(r.Context(), "calibration", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read calibration")
		return
	}
	defer rows.Close()

	order := []string{"<50%", "50-54.9%", "55-59.9%", "60-64.9%", "65-69.9%", "70-74.9%", "75-79.9%", "80%+"}
	buckets := map[string]*calibrationAcc{}
	for _, name := range order {
		buckets[name] = &calibrationAcc{}
	}
	total := &calibrationAcc{}

	groupBy := strings.ToLower(strings.TrimSpace(q.Get("group_by")))
	segments := map[string]map[string]*calibrationAcc{}
	segmentTotal := map[string]*calibrationAcc{}
	add := func(target *calibrationAcc, probability float64, status string) {
		target.n++
		target.sum += probability
		switch status {
		case "won":
			target.wins++
		case "lost":
			target.losses++
		case "push":
			target.pushes++
		}
	}
	for rows.Next() {
		var probability float64
		var status string
		var minute *int
		var line float64
		var side string
		var period *string
		var homeScore, awayScore *int
		var competition string
		var firstHalf *int
		if err := rows.Scan(&probability, &status, &minute, &line, &side, &period,
			&homeScore, &awayScore, &competition, &firstHalf); err != nil {
			writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read calibration")
			return
		}
		name := calibrationBucket(probability)
		add(buckets[name], probability, status)
		add(total, probability, status)

		if groupBy == "" {
			continue
		}
		key := segmentKey(groupBy, minute, line, side, period, homeScore, awayScore, competition, firstHalf)
		if key == "" {
			continue
		}
		if segments[key] == nil {
			segments[key] = map[string]*calibrationAcc{}
			for _, bucketName := range order {
				segments[key][bucketName] = &calibrationAcc{}
			}
			segmentTotal[key] = &calibrationAcc{}
		}
		add(segments[key][name], probability, status)
		add(segmentTotal[key], probability, status)
	}
	if err := rows.Err(); err != nil {
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not read calibration")
		return
	}

	overall := make([]CalibrationBucket, 0, len(order)+1)
	for _, name := range order {
		if bucket := renderBucket(name, buckets[name]); bucket != nil {
			overall = append(overall, *bucket)
		}
	}
	if bucket := renderBucket("all", total); bucket != nil {
		overall = append(overall, *bucket)
	}

	response := map[string]any{"buckets": overall}
	if groupBy != "" {
		keys := make([]string, 0, len(segments))
		for key := range segments {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := make([]CalibrationSegment, 0, len(keys))
		for _, key := range keys {
			rowsOut := make([]CalibrationBucket, 0, len(order)+1)
			for _, name := range order {
				if bucket := renderBucket(name, segments[key][name]); bucket != nil {
					rowsOut = append(rowsOut, *bucket)
				}
			}
			if bucket := renderBucket("all", segmentTotal[key]); bucket != nil {
				rowsOut = append(rowsOut, *bucket)
			}
			out = append(out, CalibrationSegment{Key: key, Buckets: rowsOut})
		}
		response["segments"] = out
		response["group_by"] = groupBy
	}
	writeJSON(w, http.StatusOK, response)
}

// CalibrationSegment is one slice of the calibration, e.g. a minute bucket.
type CalibrationSegment struct {
	Key     string              `json:"key"`
	Buckets []CalibrationBucket `json:"buckets"`
}

func segmentKey(groupBy string, minute *int, line float64, side string, period *string,
	homeScore, awayScore *int, competition string, firstHalf *int) string {
	switch groupBy {
	case "minute_bucket":
		if minute == nil {
			return ""
		}
		return similarstate.MinuteBucket(*minute)
	case "line_bucket":
		return similarstate.LineBucket(line)
	case "score_state":
		state := similarstate.ScoreStateLabel(homeScore, awayScore)
		return state
	case "competition":
		return competition
	case "side":
		return side
	case "first_half_bucket":
		if firstHalf == nil {
			return ""
		}
		return similarstate.FirstHalfBucket(*firstHalf)
	case "match_period":
		if period == nil {
			return ""
		}
		return *period
	default:
		return ""
	}
}

func calibrationBucket(probability float64) string {
	switch {
	case probability < 0.5:
		return "<50%"
	case probability < 0.55:
		return "50-54.9%"
	case probability < 0.6:
		return "55-59.9%"
	case probability < 0.65:
		return "60-64.9%"
	case probability < 0.7:
		return "65-69.9%"
	case probability < 0.75:
		return "70-74.9%"
	case probability < 0.8:
		return "75-79.9%"
	default:
		return "80%+"
	}
}

type calibrationAcc struct {
	n, wins, losses, pushes int
	sum                     float64
}

func renderBucket(name string, a *calibrationAcc) *CalibrationBucket {
	if a == nil || a.n == 0 {
		return nil
	}
	bucket := CalibrationBucket{
		Bucket:      name,
		Predictions: a.n,
		Wins:        a.wins,
		Losses:      a.losses,
		Pushes:      a.pushes,
	}
	settled := a.wins + a.losses
	average := a.sum / float64(a.n)
	bucket.AveragePredicted = &average
	if settled > 0 {
		hit := float64(a.wins) / float64(settled)
		bucket.HitRate = &hit
		diff := hit - average
		bucket.CalibrationDiff = &diff
	}
	return &bucket
}

// queryFlag reads a boolean query parameter written as 1, true, yes or on.
func queryFlag(q url.Values, key string) bool {
	switch strings.ToLower(strings.TrimSpace(q.Get(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
