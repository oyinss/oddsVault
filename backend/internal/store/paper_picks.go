package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/oyins/oddsvault/backend/internal/cornermodel"
)

// PaperPick is a corner selection recorded by hand with no stake. The board
// context captured with it is deliberately frozen: it is training data, and a
// value filled in after the fact would not be what the picker actually saw.
type PaperPick struct {
	ID              int64
	EventID         int64
	CompetitionID   int64
	Competition     string
	Home            string
	Away            string
	HomeTeamID      int64
	AwayTeamID      int64
	CurrentStatus   string
	Kickoff         *time.Time
	Provider        string
	ProviderSlug    string
	Side            string
	Line            float64
	Odds            float64
	Minute          *int
	HomeScore       *int
	AwayScore       *int
	TotalCorners    *int
	HomeCorners     *int
	AwayCorners     *int
	PacePerMinute   *float64
	ProjectedTotal  *float64
	ProjectionLow   *float64
	ProjectionHigh  *float64
	RecOverLine     *float64
	RecUnderLine    *float64
	Needed          *int
	NeededPerMinute *float64
	ModelRisk       bool
	EarlyPace       bool
	// Decision-time context: what the half split looked like at the pick, the
	// prior the projection used, and the form sample behind that prior.
	MatchPeriod            *string
	FirstHalfCornersSoFar  *int
	SecondHalfCornersSoFar *int
	PriorRate              *float64
	PriorMethod            *string
	HomeFormAvgTotal       *float64
	AwayFormAvgTotal       *float64
	HomeFormSample         *int
	AwayFormSample         *int
	// The strength read frozen at the decision, not recomputed later.
	HomeOddsAtPick  *float64
	DrawOddsAtPick  *float64
	AwayOddsAtPick  *float64
	MarketFavourite *string
	FormStronger    *string
	// Which model and formula produced this decision.
	ModelName                string
	ModelVersion             string
	ProjectionFormulaVersion string
	FeatureSchemaVersion     string
	StrategyName             string
	StrategyVersion          string
	// Derived from the frozen values by the database, never written later.
	BookmakerImpliedProbability  *float64
	SelectedModelProbability     *float64
	ModelMinusImpliedProbability *float64
	ScoreDifferenceAtPick        *int
	HomeIsLeading                *bool
	AwayIsLeading                *bool
	IsDraw                       *bool
	TotalGoalsAtPick             *int
	Outcome                      *PickOutcome
	// ModelOver and ModelUnder are the chance the board gave the picked line,
	// scored from the projection frozen with the pick. They stay nil when the
	// snapshot had no projection to score.
	ModelOver  *float64
	ModelUnder *float64
	// Stats is the latest match-statistics panel captured for this pick.
	Stats                json.RawMessage
	StatsCapturedAt      *time.Time
	StatsSource          *string
	StatsMinute          *int
	EventStatus          string
	Status               string
	FinalTotal           *int
	SettlementReasonCode *string
	SettlementDetail     *string
	// FinalHomeCorners and FinalAwayCorners are the verified full-time split
	// from the settlement audit. They stay nil while the pick is pending.
	FinalHomeCorners *int
	FinalAwayCorners *int
	SettlementRule   *string
	CreatedAt        time.Time
	SettledAt        *time.Time
	DataCutoffAt     time.Time
	RecoveredAt      *time.Time
	TrainingEligible bool
}

// PickOutcome is the verified post-match record attached to a pick, if any.
type PickOutcome struct {
	VerificationStatus string
	ReasonCode         *string
	HalftimeHomeScore  *int
	HalftimeAwayScore  *int
	FullTimeHomeScore  *int
	FullTimeAwayScore  *int
	FirstHalfHome      *int
	FirstHalfAway      *int
	SecondHalfHome     *int
	SecondHalfAway     *int
	FullTimeHome       *int
	FullTimeAway       *int
	FirstHalfSource    *string
	SecondHalfSource   *string
}

// PaperPickInput carries one recording. Values come from the same metrics the
// board shows, so the pick and the card cannot disagree.
type PaperPickInput struct {
	EventID         int64
	CompetitionID   int64
	HomeTeamID      int64
	AwayTeamID      int64
	ProviderSlug    string
	Side            string
	Line            float64
	Odds            float64
	Minute          *int
	HomeScore       *int
	AwayScore       *int
	HomeCorners     *int
	AwayCorners     *int
	TotalCorners    *int
	PacePerMinute   *float64
	ProjectedTotal  *float64
	ProjectionLow   *float64
	ProjectionHigh  *float64
	RecOverLine     *float64
	RecUnderLine    *float64
	Needed          *int
	NeededPerMinute *float64
	ModelRisk       bool
	EarlyPace       bool
	// Decision-time context and the model identity that produced the pick.
	MatchPeriod            *string
	FirstHalfCornersSoFar  *int
	SecondHalfCornersSoFar *int
	PriorRate              *float64
	PriorMethod            *string
	HomeFormAvgTotal       *float64
	AwayFormAvgTotal       *float64
	HomeFormSample         *int
	AwayFormSample         *int
	HomeOddsAtPick         *float64
	DrawOddsAtPick         *float64
	AwayOddsAtPick         *float64
	MarketFavourite        *string
	FormStronger           *string
	EventStatus            string
	DataCutoffAt           time.Time
}

// CreatePaperPick stores one recording and returns it.
func (im *Importer) CreatePaperPick(ctx context.Context, in PaperPickInput) (PaperPick, error) {
	var out PaperPick
	modelOver, modelUnder := pickModelProbabilities(in.Side, in.Line, in.TotalCorners, in.Minute, in.ProjectedTotal)
	err := im.pool.QueryRow(ctx, `
		INSERT INTO paper_picks (
			event_id, competition_id, home_team_id, away_team_id,
			provider_slug, side, line, odds,
			minute, home_score_at_save, away_score_at_save,
			home_corners, away_corners, total_corners,
			pace_per_minute, projected_total, projection_low, projection_high,
			rec_over_line, rec_under_line,
			needed, needed_per_minute, model_risk, early_pace,
			model_over, model_under,
			match_period, first_half_corners_so_far, second_half_corners_so_far,
			prior_rate, prior_method,
			home_form_avg_total, away_form_avg_total,
			home_form_sample, away_form_sample,
			event_status_at_save, data_cutoff_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
		        $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26,
		        $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37)
		RETURNING id, status, created_at`,
		in.EventID, in.CompetitionID, in.HomeTeamID, in.AwayTeamID,
		in.ProviderSlug, in.Side, in.Line, in.Odds,
		in.Minute, in.HomeScore, in.AwayScore,
		in.HomeCorners, in.AwayCorners, in.TotalCorners,
		in.PacePerMinute, in.ProjectedTotal, in.ProjectionLow, in.ProjectionHigh,
		in.RecOverLine, in.RecUnderLine,
		in.Needed, in.NeededPerMinute, in.ModelRisk, in.EarlyPace,
		modelOver, modelUnder,
		in.MatchPeriod, in.FirstHalfCornersSoFar, in.SecondHalfCornersSoFar,
		in.PriorRate, in.PriorMethod,
		in.HomeFormAvgTotal, in.AwayFormAvgTotal,
		in.HomeFormSample, in.AwayFormSample,
		in.EventStatus, in.DataCutoffAt).Scan(&out.ID, &out.Status, &out.CreatedAt)
	if err != nil {
		return out, fmt.Errorf("create paper pick: %w", err)
	}
	out.EventID = in.EventID
	out.ProviderSlug = in.ProviderSlug
	out.Side = in.Side
	out.Line = in.Line
	out.Odds = in.Odds
	out.Minute = in.Minute
	out.HomeScore = in.HomeScore
	out.AwayScore = in.AwayScore
	out.HomeCorners = in.HomeCorners
	out.AwayCorners = in.AwayCorners
	out.TotalCorners = in.TotalCorners
	out.PacePerMinute = in.PacePerMinute
	out.ProjectedTotal = in.ProjectedTotal
	out.ProjectionLow = in.ProjectionLow
	out.ProjectionHigh = in.ProjectionHigh
	out.RecOverLine = in.RecOverLine
	out.RecUnderLine = in.RecUnderLine
	out.Needed = in.Needed
	out.NeededPerMinute = in.NeededPerMinute
	out.ModelRisk = in.ModelRisk
	out.EarlyPace = in.EarlyPace
	out.ModelOver = modelOver
	out.ModelUnder = modelUnder
	out.MatchPeriod = in.MatchPeriod
	out.FirstHalfCornersSoFar = in.FirstHalfCornersSoFar
	out.SecondHalfCornersSoFar = in.SecondHalfCornersSoFar
	out.PriorRate = in.PriorRate
	out.PriorMethod = in.PriorMethod
	out.HomeFormAvgTotal = in.HomeFormAvgTotal
	out.AwayFormAvgTotal = in.AwayFormAvgTotal
	out.HomeFormSample = in.HomeFormSample
	out.AwayFormSample = in.AwayFormSample
	if in.HomeOddsAtPick != nil || in.DrawOddsAtPick != nil || in.AwayOddsAtPick != nil ||
		in.MarketFavourite != nil || in.FormStronger != nil {
		if _, err := im.pool.Exec(ctx, `
			UPDATE paper_picks
			SET home_odds_at_pick = $2, draw_odds_at_pick = $3,
			    away_odds_at_pick = $4, market_favourite = $5, form_stronger = $6
			WHERE id = $1`,
			out.ID, in.HomeOddsAtPick, in.DrawOddsAtPick, in.AwayOddsAtPick,
			in.MarketFavourite, in.FormStronger); err != nil {
			return out, fmt.Errorf("save pick strength: %w", err)
		}
		out.HomeOddsAtPick = in.HomeOddsAtPick
		out.DrawOddsAtPick = in.DrawOddsAtPick
		out.AwayOddsAtPick = in.AwayOddsAtPick
		out.MarketFavourite = in.MarketFavourite
		out.FormStronger = in.FormStronger
	}
	out.EventStatus = in.EventStatus
	out.DataCutoffAt = in.DataCutoffAt
	return out, nil
}

// pickModelProbabilities scores the line with the projection frozen with the
// pick, so a later re-read of the match cannot restate the chance the picker
// actually saw.
func pickModelProbabilities(side string, line float64, total *int, minute *int, projected *float64) (*float64, *float64) {
	if side != "over" && side != "under" {
		return nil, nil
	}
	if total == nil || minute == nil || projected == nil || *projected <= 0 {
		return nil, nil
	}
	if *minute < 0 || *minute > 90 {
		return nil, nil
	}
	over := round4(cornermodel.OverProbability(*total, *minute, *projected, line))
	under := round4(1 - over)
	return &over, &under
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}

const paperPickSelect = `
	SELECT p.id, p.event_id, c.id, c.name, h.name, a.name, h.id, a.id,
	       e.status, COALESCE(e.start_time, e.start_date::timestamptz),
	       b.name, p.provider_slug,
	       p.side, p.line, p.odds,
	       p.minute, p.home_score_at_save, p.away_score_at_save,
	       p.total_corners, p.home_corners, p.away_corners,
	       p.pace_per_minute, p.projected_total, p.projection_low, p.projection_high,
	       p.rec_over_line, p.rec_under_line,
	       p.needed, p.needed_per_minute, p.model_risk, p.early_pace,
	       p.event_status_at_save, p.status, p.final_total, p.settlement_rule,
	       p.created_at, p.settled_at, p.data_cutoff_at, p.recovered_at,
 EXISTS(SELECT 1 FROM paper_pick_training_verified v WHERE v.id=p.id),
 -- The verified final split lives in the append-only audit evidence: a manual
 -- final stores it flat, a provider final nests it under the first source.
 COALESCE((au.evidence->>'home_corners')::int, (au.evidence->0->'final'->>'home_corners')::int),
 COALESCE((au.evidence->>'away_corners')::int, (au.evidence->0->'final'->>'away_corners')::int),
 p.model_over, p.model_under,
 st.stats, st.captured_at, st.source_name, st.minute,
 p.match_period, p.first_half_corners_so_far, p.second_half_corners_so_far,
 p.prior_rate, p.prior_method,
 p.home_form_avg_total, p.away_form_avg_total,
 p.home_form_sample, p.away_form_sample,
 p.home_odds_at_pick, p.draw_odds_at_pick, p.away_odds_at_pick,
 p.market_favourite, p.form_stronger,
 p.model_name, p.model_version, p.projection_formula_version,
 p.feature_schema_version, p.strategy_name, p.strategy_version,
 p.bookmaker_implied_probability, p.selected_model_probability,
 p.model_minus_implied_probability,
 p.score_difference_at_pick, p.home_is_leading, p.away_is_leading,
 p.is_draw, p.total_goals_at_pick,
 o.verification_status, o.reason_code,
 o.halftime_home_score, o.halftime_away_score,
 o.full_time_home_score, o.full_time_away_score,
 o.first_half_home_corners, o.first_half_away_corners,
 o.second_half_home_corners, o.second_half_away_corners,
 o.full_time_home_corners, o.full_time_away_corners,
 o.first_half_corner_source, o.second_half_corner_source,
 p.settlement_reason_code, p.settlement_detail
	FROM paper_picks p
	JOIN competitions c ON c.id = p.competition_id
	JOIN teams h ON h.id = p.home_team_id
	JOIN teams a ON a.id = p.away_team_id
	JOIN events e ON e.id = p.event_id
	JOIN bookmakers b ON b.slug = p.provider_slug
	LEFT JOIN LATERAL (
		SELECT s.evidence FROM paper_pick_settlement_audits s
		WHERE s.paper_pick_id = p.id ORDER BY s.id DESC LIMIT 1
	) au ON true
	LEFT JOIN LATERAL (
		SELECT s.stats, s.captured_at, s.source_name, s.minute FROM paper_pick_stats s
		WHERE s.paper_pick_id = p.id ORDER BY s.captured_at DESC, s.id DESC LIMIT 1
	) st ON true
	LEFT JOIN fixture_corner_outcomes o ON o.event_id = p.event_id
	`

// PendingPickEvent is one event still carrying an unsettled paper pick.
type PendingPickEvent struct {
	EventID    int64
	HomeTeamID int64
	AwayTeamID int64
	Home       string
	Away       string
	Kickoff    time.Time
}

// PendingPickEvents lists the events behind unsettled paper picks and slip
// legs that have no FotMob link yet. Those are the ones whose final result has
// never been looked for, whichever day they were played. Slip legs are
// included because most recorded slips have no single pick on the same
// fixture: without them the bulk lookup never searched for their games, and
// the slips stayed needs_data however often the pass ran. Needs-data records
// are included for the same reason - that status only means the last look
// found no verified pair, not that the fixture should never be looked for
// again.
func (im *Importer) PendingPickEvents(ctx context.Context) ([]PendingPickEvent, error) {
	rows, err := im.pool.Query(ctx, `
		SELECT DISTINCT ON (src.event_id)
		       src.event_id, src.home_team_id, src.away_team_id, h.name, a.name,
		       COALESCE(e.start_time, e.start_date::timestamptz)
		FROM (
			SELECT event_id, home_team_id, away_team_id
			FROM paper_picks
			WHERE status IN ('pending', 'needs_data') AND event_id IS NOT NULL
			UNION
			SELECT event_id, home_team_id, away_team_id
			FROM paper_slip_legs
			WHERE status IN ('pending', 'needs_data') AND event_id IS NOT NULL
		) src
		JOIN teams h ON h.id = src.home_team_id
		JOIN teams a ON a.id = src.away_team_id
		JOIN events e ON e.id = src.event_id
		WHERE NOT EXISTS (
		      SELECT 1 FROM event_provider_ids x
		      WHERE x.event_id = e.id AND x.provider = 'fotmob'
		  )
		ORDER BY src.event_id`)
	if err != nil {
		return nil, fmt.Errorf("pending pick events: %w", err)
	}
	defer rows.Close()

	var out []PendingPickEvent
	for rows.Next() {
		var item PendingPickEvent
		if err := rows.Scan(&item.EventID, &item.HomeTeamID, &item.AwayTeamID,
			&item.Home, &item.Away, &item.Kickoff); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListPaperPicks returns recent recordings, newest first.
func (im *Importer) ListPaperPicks(ctx context.Context, limit int) ([]PaperPick, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := im.pool.Query(ctx, paperPickSelect+`
		ORDER BY p.created_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list paper picks: %w", err)
	}
	defer rows.Close()

	var out []PaperPick
	for rows.Next() {
		item, err := scanPaperPick(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// scanPaperPick reads one row of paperPickSelect. Kept in one place so a write
// response and the list cannot drift apart.
func scanPaperPick(row pgx.Row) (PaperPick, error) {
	var item PaperPick
	var oStatus, oReason *string
	var htH, htA, ftH, ftA *int
	var fhH, fhA, shH, shA, ftcH, ftcA *int
	var fhSrc, shSrc *string
	if err := row.Scan(&item.ID, &item.EventID, &item.CompetitionID, &item.Competition, &item.Home, &item.Away,
		&item.HomeTeamID, &item.AwayTeamID, &item.CurrentStatus, &item.Kickoff,
		&item.Provider, &item.ProviderSlug,
		&item.Side, &item.Line, &item.Odds,
		&item.Minute, &item.HomeScore, &item.AwayScore,
		&item.TotalCorners, &item.HomeCorners, &item.AwayCorners,
		&item.PacePerMinute, &item.ProjectedTotal, &item.ProjectionLow, &item.ProjectionHigh,
		&item.RecOverLine, &item.RecUnderLine,
		&item.Needed, &item.NeededPerMinute, &item.ModelRisk, &item.EarlyPace,
		&item.EventStatus, &item.Status, &item.FinalTotal, &item.SettlementRule,
		&item.CreatedAt, &item.SettledAt, &item.DataCutoffAt, &item.RecoveredAt, &item.TrainingEligible,
		&item.FinalHomeCorners, &item.FinalAwayCorners,
		&item.ModelOver, &item.ModelUnder,
		&item.Stats, &item.StatsCapturedAt, &item.StatsSource, &item.StatsMinute,
		&item.MatchPeriod, &item.FirstHalfCornersSoFar, &item.SecondHalfCornersSoFar,
		&item.PriorRate, &item.PriorMethod,
		&item.HomeFormAvgTotal, &item.AwayFormAvgTotal,
		&item.HomeFormSample, &item.AwayFormSample,
		&item.HomeOddsAtPick, &item.DrawOddsAtPick, &item.AwayOddsAtPick,
		&item.MarketFavourite, &item.FormStronger,
		&item.ModelName, &item.ModelVersion, &item.ProjectionFormulaVersion,
		&item.FeatureSchemaVersion, &item.StrategyName, &item.StrategyVersion,
		&item.BookmakerImpliedProbability, &item.SelectedModelProbability,
		&item.ModelMinusImpliedProbability,
		&item.ScoreDifferenceAtPick, &item.HomeIsLeading, &item.AwayIsLeading,
		&item.IsDraw, &item.TotalGoalsAtPick,
		&oStatus, &oReason, &htH, &htA, &ftH, &ftA,
		&fhH, &fhA, &shH, &shA, &ftcH, &ftcA, &fhSrc, &shSrc,
		&item.SettlementReasonCode, &item.SettlementDetail); err != nil {
		return PaperPick{}, err
	}
	if oStatus != nil {
		item.Outcome = &PickOutcome{
			VerificationStatus: *oStatus,
			ReasonCode:         oReason,
			HalftimeHomeScore:  htH,
			HalftimeAwayScore:  htA,
			FullTimeHomeScore:  ftH,
			FullTimeAwayScore:  ftA,
			FirstHalfHome:      fhH,
			FirstHalfAway:      fhA,
			SecondHalfHome:     shH,
			SecondHalfAway:     shA,
			FullTimeHome:       ftcH,
			FullTimeAway:       ftcA,
			FirstHalfSource:    fhSrc,
			SecondHalfSource:   shSrc,
		}
	}
	return item, nil
}

// PaperPick returns one recording with the same shape the list uses.
func (im *Importer) PaperPick(ctx context.Context, id int64) (PaperPick, error) {
	return scanPaperPick(im.pool.QueryRow(ctx, paperPickSelect+` WHERE p.id = $1`, id))
}

// ErrPaperPickSettled means the pick already settled, so its line and side are
// part of the record and may not be rewritten.
var ErrPaperPickSettled = errors.New("paper pick already settled")

// UpdatePaperPick corrects a recording that has not settled yet. The frozen
// context stays as captured; only the selection the user typed changes.
func (im *Importer) UpdatePaperPick(ctx context.Context, id int64, providerSlug, side string, line, odds float64) (PaperPick, error) {
	var status string
	var minute, total *int
	var projected *float64
	if err := im.pool.QueryRow(ctx, `
		SELECT status, minute, total_corners, projected_total
		FROM paper_picks WHERE id = $1`, id).
		Scan(&status, &minute, &total, &projected); err != nil {
		return PaperPick{}, fmt.Errorf("load paper pick: %w", err)
	}
	if status != "pending" && status != "needs_data" {
		return PaperPick{}, ErrPaperPickSettled
	}
	// The projection is frozen, so a corrected line is rescored against the same
	// read rather than against however the match looks now.
	modelOver, modelUnder := pickModelProbabilities(side, line, total, minute, projected)
	if _, err := im.pool.Exec(ctx, `
		UPDATE paper_picks
		SET provider_slug = $2, side = $3, line = $4, odds = $5,
		    model_over = $6, model_under = $7
		WHERE id = $1`, id, providerSlug, side, line, odds, modelOver, modelUnder); err != nil {
		return PaperPick{}, fmt.Errorf("update paper pick: %w", err)
	}
	out, err := im.PaperPick(ctx, id)
	if err != nil {
		return PaperPick{}, fmt.Errorf("reload paper pick: %w", err)
	}
	return out, nil
}

// SetManualFinal settles one pending pick from a human-verified final corner
// pair. It is for matches no provider we can reach publishes, and the source is
// stored with the label so a manual result is never mistaken for a feed one.
// The label is recorded in the same append-only audit trail as a provider final.
func (im *Importer) SetManualFinal(ctx context.Context, id int64, homeCorners, awayCorners int, source, enteredBy string) error {
	if homeCorners < 0 || awayCorners < 0 || homeCorners > 100 || awayCorners > 100 {
		return fmt.Errorf("manual final: corner counts out of range")
	}
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("manual final: %w", err)
	}
	defer tx.Rollback(ctx)

	var side, status string
	var line float64
	var eventID *int64
	var previous []byte
	if err := tx.QueryRow(ctx, `
		SELECT side, line::float8, status, event_id, to_jsonb(p)
		FROM paper_picks p WHERE id = $1 FOR UPDATE`, id).
		Scan(&side, &line, &status, &eventID, &previous); err != nil {
		return fmt.Errorf("manual final: %w", err)
	}
	if status != "pending" && status != "needs_data" {
		return ErrPaperPickSettled
	}

	total := homeCorners + awayCorners
	outcome := paperOutcome(side, line, total)
	evidence, err := json.Marshal(map[string]any{
		"provider":     "manual",
		"source":       source,
		"home_corners": homeCorners,
		"away_corners": awayCorners,
		"entered_by":   enteredBy,
		"entered_at":   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("manual final evidence: %w", err)
	}

	resultCode := map[string]string{"won": "hit", "lost": "miss", "push": "push", "void": "void"}[outcome]
	if resultCode == "" {
		resultCode = "pending"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO paper_pick_settlement_audits
			(paper_pick_id, verification_status, reason, previous_record, new_status,
			 verified_total, evidence, result_code, reason_code, data_source,
			 rule_version, evaluation_version, verification_method, entered_by)
		VALUES ($1, 'verified', $2, $3, $4, $5, $6, $7, $8, 'manual', $9, '1', 'manual_verified', NULLIF($10, ''))`,
		id, "Manually verified from "+source+"; not a provider feed", previous, outcome, total, evidence,
		resultCode, "full_time_corners_verified", "manual_verified_corners_v1", enteredBy); err != nil {
		return fmt.Errorf("manual final audit: %w", err)
	}
	if eventID != nil {
		var hasOutcome bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM fixture_corner_outcomes
				WHERE event_id = $1 AND verification_status = 'verified'
			)`, *eventID).Scan(&hasOutcome); err != nil {
			return fmt.Errorf("manual final outcome check: %w", err)
		}
		if hasOutcome {
			// A provider already verified this fixture; keep its period data and
			// do not replace it with a full-time-only manual row.
		} else if err := upsertCornerOutcome(ctx, tx, FixtureCornerOutcome{
			EventID:            *eventID,
			VerificationStatus: "verified",
			ReasonCode:         ptrString("full_time_corners_verified"),
			FullTimeHome:       &homeCorners,
			FullTimeAway:       &awayCorners,
			SourceName:         "manual",
			SourceURL:          &source,
			VerifiedAt:         time.Now().UTC(),
		}); err != nil {
			return fmt.Errorf("manual final outcome: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE paper_picks
		SET status = $2, final_total = $3, settled_at = now(),
		    settlement_rule = 'manual_verified_corners_v1',
		    settlement_reason_code = 'manual_verified',
		    settlement_detail = $4
		WHERE id = $1`, id, outcome, total, "Manually verified from "+source); err != nil {
		return fmt.Errorf("manual final update: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("manual final commit: %w", err)
	}
	return nil
}

// PaperPickStats is one captured match-statistics panel, kept append-only.
type PaperPickStats struct {
	ID         int64
	CapturedAt time.Time
	Minute     *int
	SourceName string
	SourceURL  *string
	Stats      json.RawMessage
	Note       *string
}

// AddPaperPickStats attaches the panel a person read when making the pick. It
// never touches the frozen corners/pace/projection columns: those stay what the
// feed said, and this is what the site showed.
func (im *Importer) AddPaperPickStats(ctx context.Context, pickID int64, in PaperPickStats) (PaperPickStats, error) {
	var status string
	err := im.pool.QueryRow(ctx, `SELECT status FROM paper_picks WHERE id = $1`, pickID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaperPickStats{}, ErrPaperPickNotFound
	}
	if err != nil {
		return PaperPickStats{}, fmt.Errorf("check paper pick: %w", err)
	}
	// A panel attached after the result is a reconstruction, not what was on
	// screen at the decision, so it cannot enter the training record.
	if status != "pending" {
		return PaperPickStats{}, ErrPaperPickSettled
	}
	var out PaperPickStats
	err = im.pool.QueryRow(ctx, `
		INSERT INTO paper_pick_stats (paper_pick_id, minute, source_name, source_url, stats, note)
		VALUES ($1, COALESCE($2, (SELECT minute FROM paper_picks WHERE id = $1)), $3, NULLIF($4, ''), $5, NULLIF($6, ''))
		RETURNING id, captured_at, minute, source_name, source_url, stats, note`,
		pickID, in.Minute, in.SourceName, in.SourceURL, in.Stats, in.Note).
		Scan(&out.ID, &out.CapturedAt, &out.Minute, &out.SourceName, &out.SourceURL, &out.Stats, &out.Note)
	if err != nil {
		return PaperPickStats{}, fmt.Errorf("add paper pick stats: %w", err)
	}
	return out, nil
}

// ErrPaperPickNotFound means the pick id does not exist.
var ErrPaperPickNotFound = errors.New("paper pick not found")

// DeletePaperPick removes one recording, for a mistyped line or odds.
func (im *Importer) DeletePaperPick(ctx context.Context, id int64) (bool, error) {
	tag, err := im.pool.Exec(ctx, `DELETE FROM paper_picks WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("delete paper pick: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// SettlePaperPicks uses the same versioned evidence audit for old and new picks.
// A silent feed cannot turn its last live count into a final result.
func (im *Importer) SettlePaperPicks(ctx context.Context) (int64, error) {
	return im.AuditPaperPicks(ctx)
}
