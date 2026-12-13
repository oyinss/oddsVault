package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PaperSlip is one recorded accumulator. Its odds are the product of the leg
// prices frozen at the decision; it never borrows a later price.
type PaperSlip struct {
	ID                   int64
	CreatedAt            time.Time
	DataCutoffAt         time.Time
	LegCount             int
	CombinedOdds         float64
	Status               string
	SettledAt            *time.Time
	SettlementRule       *string
	SettlementReasonCode *string
	SettlementDetail     *string
	Source               string
	Note                 *string
	Legs                 []PaperSlipLeg
}

// PaperSlipLeg is one selection inside a slip. Names and competition are read
// from the canonical tables at list time, so they are not duplicated here.
type PaperSlipLeg struct {
	ID                       int64
	SlipID                   int64
	LegNumber                int
	EventID                  *int64
	CompetitionID            int64
	HomeTeamID               int64
	AwayTeamID               int64
	Competition              string
	Home                     string
	Away                     string
	EventStatus              *string
	HomeScore                *int
	AwayScore                *int
	Side                     string
	Line                     float64
	Odds                     float64
	ProviderSlug             string
	Provider                 string
	PriceCapturedAt          *time.Time
	Minute                   *int
	TotalCorners             *int
	ProjectedTotal           *float64
	ModelOver                *float64
	ModelUnder               *float64
	SelectedModelProbability *float64
	FormSample               int
	PriorSource              string
	Status                   string
	FinalTotal               *int
	SettledAt                *time.Time
	SettlementRule           *string
	SettlementReasonCode     *string
	SettlementDetail         *string
	Kickoff                  *time.Time
}

// PaperSlipLegInput is the frozen decision context for one leg. Numbers are
// computed by the API from the live board, never supplied by the browser.
type PaperSlipLegInput struct {
	EventID         int64
	CompetitionID   int64
	HomeTeamID      int64
	AwayTeamID      int64
	Side            string
	Line            float64
	Odds            float64
	ProviderSlug    string
	PriceCapturedAt *time.Time
	Minute          *int
	TotalCorners    *int
	ProjectedTotal  *float64
	ModelOver       *float64
	ModelUnder      *float64
	FormSample      int
	PriorSource     string
}

type PaperSlipInput struct {
	Legs         []PaperSlipLegInput
	DataCutoffAt time.Time
	Source       string
	Note         *string
}

// CombinedSlipOdds multiplies the frozen leg prices. Rounding to four places
// keeps the stored number identical to what the UI prints, and an implausible
// product is refused rather than stored.
func CombinedSlipOdds(legs []PaperSlipLegInput) (float64, error) {
	if len(legs) < 2 || len(legs) > 5 {
		return 0, fmt.Errorf("a slip needs 2 to 5 legs, got %d", len(legs))
	}
	product := 1.0
	for _, leg := range legs {
		if leg.Odds <= 1 || leg.Odds > 1000 {
			return 0, fmt.Errorf("leg odds %v are outside 1 to 1000", leg.Odds)
		}
		product *= leg.Odds
	}
	if math.IsInf(product, 0) || math.IsNaN(product) || product > 1e14 {
		return 0, fmt.Errorf("combined odds are not representable")
	}
	return math.Round(product*10000) / 10000, nil
}

// CreatePaperSlip writes the slip and its legs in one transaction. The slip
// result is derived later from verified fixture outcomes, never from a live
// corner count.
func (im *Importer) CreatePaperSlip(ctx context.Context, in PaperSlipInput) (*PaperSlip, error) {
	combined, err := CombinedSlipOdds(in.Legs)
	if err != nil {
		return nil, err
	}
	if in.Source == "" {
		in.Source = "board"
	}
	if in.DataCutoffAt.IsZero() {
		in.DataCutoffAt = time.Now().UTC()
	}

	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin paper slip: %w", err)
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO paper_slips(created_at, data_cutoff_at, leg_count, combined_odds, status, source, note)
		VALUES (now(), $1, $2, $3, 'pending', $4, $5)
		RETURNING id`, in.DataCutoffAt, len(in.Legs), combined, in.Source, in.Note).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("insert paper slip: %w", err)
	}

	for i, leg := range in.Legs {
		if leg.Side != "over" && leg.Side != "under" {
			return nil, fmt.Errorf("leg %d has invalid side %q", i+1, leg.Side)
		}
		if leg.Line <= 0 || leg.Line > 40 || math.Mod(leg.Line*2, 1) != 0 {
			return nil, fmt.Errorf("leg %d has ungradable line %v", i+1, leg.Line)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO paper_slip_legs(
				slip_id, leg_number, event_id, competition_id, home_team_id, away_team_id,
				side, line, odds, provider_slug, price_captured_at, minute, total_corners,
				projected_total, model_over, model_under, form_sample, prior_source, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,'pending')`,
			id, i+1, leg.EventID, leg.CompetitionID, leg.HomeTeamID, leg.AwayTeamID,
			leg.Side, leg.Line, leg.Odds, leg.ProviderSlug, leg.PriceCapturedAt,
			leg.Minute, leg.TotalCorners, leg.ProjectedTotal, leg.ModelOver, leg.ModelUnder,
			leg.FormSample, leg.PriorSource)
		if err != nil {
			return nil, fmt.Errorf("insert paper slip leg %d: %w", i+1, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit paper slip: %w", err)
	}
	return im.GetPaperSlip(ctx, id)
}

const paperSlipSelect = `
	SELECT s.id, s.created_at, s.data_cutoff_at, s.leg_count, s.combined_odds,
	       s.status, s.settled_at, s.settlement_rule, s.settlement_reason_code,
	       s.settlement_detail, s.source, s.note
	FROM paper_slips s`

const paperSlipLegSelect = `
	SELECT l.id, l.slip_id, l.leg_number, l.event_id, l.competition_id,
	       l.home_team_id, l.away_team_id, cn.name, h.name, a.name,
	       l.side, l.line, l.odds, l.provider_slug, COALESCE(b.name, l.provider_slug),
	       l.price_captured_at, l.minute, l.total_corners, l.projected_total,
	       l.model_over, l.model_under, l.selected_model_probability,
	       l.form_sample, l.prior_source, l.status, l.final_total, l.settled_at,
	       l.settlement_rule, l.settlement_reason_code, l.settlement_detail,
	       e.status, r.home_score, r.away_score,
	       COALESCE(e.start_time, e.start_date::timestamptz)
	FROM paper_slip_legs l
	JOIN competitions cn ON cn.id = l.competition_id
	JOIN teams h ON h.id = l.home_team_id
	JOIN teams a ON a.id = l.away_team_id
	LEFT JOIN events e ON e.id = l.event_id
	LEFT JOIN event_results r ON r.event_id = e.id
	LEFT JOIN bookmakers b ON b.slug = l.provider_slug`

func scanPaperSlip(row pgx.Row) (*PaperSlip, error) {
	var s PaperSlip
	if err := row.Scan(&s.ID, &s.CreatedAt, &s.DataCutoffAt, &s.LegCount,
		&s.CombinedOdds, &s.Status, &s.SettledAt, &s.SettlementRule,
		&s.SettlementReasonCode, &s.SettlementDetail, &s.Source, &s.Note); err != nil {
		return nil, err
	}
	s.Legs = []PaperSlipLeg{}
	return &s, nil
}

func (im *Importer) GetPaperSlip(ctx context.Context, id int64) (*PaperSlip, error) {
	s, err := scanPaperSlip(im.pool.QueryRow(ctx, paperSlipSelect+` WHERE s.id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("read paper slip %d: %w", id, err)
	}
	legs, err := im.slipLegs(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	s.Legs = legs[id]
	return s, nil
}

// CountAllLegs counts flattened slip legs, optionally for one status, so
// the single-games view can report the true total behind its pages.
func (im *Importer) CountAllLegs(ctx context.Context, status string) (int, error) {
	var n int
	var err error
	if status != "" {
		err = im.pool.QueryRow(ctx, `SELECT count(*) FROM paper_slip_legs WHERE status = $1`, status).Scan(&n)
	} else {
		err = im.pool.QueryRow(ctx, `SELECT count(*) FROM paper_slip_legs`).Scan(&n)
	}
	if err != nil {
		return 0, fmt.Errorf("count all legs: %w", err)
	}
	return n, nil
}

// ListAllLegs returns settled/open legs flattened across slips, newest
// first — the single-games view behind the paper picks tab. Pagination is
// offset-based like the slips list.
func (im *Importer) ListAllLegs(ctx context.Context, limit, offset int, status string) ([]PaperSlipLeg, error) {
	if limit < 1 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	query := paperSlipLegSelect
	args := []any{}
	if status != "" {
		query += ` WHERE l.status = $1`
		args = append(args, status)
	}
	query += fmt.Sprintf(` ORDER BY l.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, offset)
	rows, err := im.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list all legs: %w", err)
	}
	defer rows.Close()
	out := []PaperSlipLeg{}
	for rows.Next() {
		var l PaperSlipLeg
		if err := rows.Scan(&l.ID, &l.SlipID, &l.LegNumber, &l.EventID,
			&l.CompetitionID, &l.HomeTeamID, &l.AwayTeamID, &l.Competition,
			&l.Home, &l.Away, &l.Side, &l.Line, &l.Odds, &l.ProviderSlug,
			&l.Provider, &l.PriceCapturedAt, &l.Minute, &l.TotalCorners,
			&l.ProjectedTotal, &l.ModelOver, &l.ModelUnder,
			&l.SelectedModelProbability, &l.FormSample, &l.PriorSource,
			&l.Status, &l.FinalTotal, &l.SettledAt, &l.SettlementRule,
			&l.SettlementReasonCode, &l.SettlementDetail, &l.EventStatus,
			&l.HomeScore, &l.AwayScore, &l.Kickoff); err != nil {
			return nil, fmt.Errorf("scan all legs row: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// PaperSlipSummary counts slips by status over the whole table, so the
// filter tiles stay correct even though the list itself is capped.
func (im *Importer) PaperSlipSummary(ctx context.Context) (map[string]int, error) {
	rows, err := im.pool.Query(ctx, `SELECT status, count(*) FROM paper_slips GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("paper slip summary: %w", err)
	}
	defer rows.Close()
	summary := map[string]int{"pending": 0, "needs_data": 0, "won": 0, "lost": 0, "push": 0, "void": 0}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("scan paper slip summary: %w", err)
		}
		summary[status] = n
	}
	return summary, rows.Err()
}

// ListPaperSlips returns recent slips, newest first, with their legs
// attached. A non-empty status filters server-side, so older won/lost slips
// stay reachable once the unfiltered list outgrows the fetch cap.
// SlipWeek is one Monday-start week that has slips, for the week picker.
type SlipWeek struct {
	Monday string
	Count  int
}

// SlipWeeks lists every week (Monday key, YYYY-MM-DD) that has slips,
// newest first, so the week filter only offers weeks with actual data.
func (im *Importer) SlipWeeks(ctx context.Context) ([]SlipWeek, error) {
	rows, err := im.pool.Query(ctx, `
		SELECT date_trunc('week', created_at)::date::text AS monday, count(*)
		FROM paper_slips
		GROUP BY 1
		ORDER BY 1 DESC`)
	if err != nil {
		return nil, fmt.Errorf("list slip weeks: %w", err)
	}
	defer rows.Close()
	out := []SlipWeek{}
	for rows.Next() {
		var w SlipWeek
		if err := rows.Scan(&w.Monday, &w.Count); err != nil {
			return nil, fmt.Errorf("scan slip week: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (im *Importer) ListPaperSlips(ctx context.Context, limit, offset int, status string, from, to *time.Time) ([]PaperSlip, error) {
	if limit < 1 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	query := paperSlipSelect
	args := []any{}
	conditions := []string{}
	if status != "" {
		conditions = append(conditions, fmt.Sprintf(`s.status = $%d`, len(args)+1))
		args = append(args, status)
	}
	if from != nil {
		conditions = append(conditions, fmt.Sprintf(`s.created_at >= $%d`, len(args)+1))
		args = append(args, *from)
	}
	if to != nil {
		conditions = append(conditions, fmt.Sprintf(`s.created_at < $%d`, len(args)+1))
		args = append(args, *to)
	}
	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, " AND ")
	}
	query += fmt.Sprintf(` ORDER BY s.created_at DESC, s.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, offset)
	rows, err := im.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list paper slips: %w", err)
	}
	defer rows.Close()
	slips := []PaperSlip{}
	for rows.Next() {
		s, err := scanPaperSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("scan paper slip: %w", err)
		}
		slips = append(slips, *s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list paper slips rows: %w", err)
	}
	if len(slips) == 0 {
		return slips, nil
	}
	ids := make([]int64, 0, len(slips))
	for _, s := range slips {
		ids = append(ids, s.ID)
	}
	legs, err := im.slipLegs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range slips {
		slips[i].Legs = legs[slips[i].ID]
	}
	return slips, nil
}

func (im *Importer) slipLegs(ctx context.Context, slipIDs []int64) (map[int64][]PaperSlipLeg, error) {
	rows, err := im.pool.Query(ctx, paperSlipLegSelect+`
		WHERE l.slip_id = ANY($1::bigint[]) ORDER BY l.slip_id, l.leg_number`, slipIDs)
	if err != nil {
		return nil, fmt.Errorf("list paper slip legs: %w", err)
	}
	defer rows.Close()
	out := map[int64][]PaperSlipLeg{}
	for rows.Next() {
		var l PaperSlipLeg
		if err := rows.Scan(&l.ID, &l.SlipID, &l.LegNumber, &l.EventID,
			&l.CompetitionID, &l.HomeTeamID, &l.AwayTeamID, &l.Competition,
			&l.Home, &l.Away, &l.Side, &l.Line, &l.Odds, &l.ProviderSlug,
			&l.Provider, &l.PriceCapturedAt, &l.Minute, &l.TotalCorners,
			&l.ProjectedTotal, &l.ModelOver, &l.ModelUnder,
			&l.SelectedModelProbability, &l.FormSample, &l.PriorSource,
			&l.Status, &l.FinalTotal, &l.SettledAt, &l.SettlementRule,
			&l.SettlementReasonCode, &l.SettlementDetail, &l.EventStatus,
			&l.HomeScore, &l.AwayScore, &l.Kickoff); err != nil {
			return nil, fmt.Errorf("scan paper slip leg: %w", err)
		}
		out[l.SlipID] = append(out[l.SlipID], l)
	}
	return out, rows.Err()
}

// DeletePaperSlip removes an unsettled slip. A settled slip is terminal and
// must keep its audit trail, exactly like a finished pick.
func (im *Importer) DeletePaperSlip(ctx context.Context, id int64) error {
	tag, err := im.pool.Exec(ctx, `
		DELETE FROM paper_slips WHERE id = $1 AND status IN ('pending','needs_data')`, id)
	if err != nil {
		return fmt.Errorf("delete paper slip: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPaperPickSettled
	}
	return nil
}

// SetManualFinalSlipLeg settles one pending or needs-data slip leg from a
// human-verified final corner pair. It follows the same audit rules as a paper
// pick manual final: the source is stored with the label, never presented as a
// provider feed. After the leg is graded, the owning slip is re-aggregated.
func (im *Importer) SetManualFinalSlipLeg(ctx context.Context, legID int64, homeCorners, awayCorners int, source, enteredBy string) error {
	if homeCorners < 0 || awayCorners < 0 || homeCorners > 100 || awayCorners > 100 {
		return fmt.Errorf("manual final: corner counts out of range")
	}
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("manual final slip leg: %w", err)
	}
	defer tx.Rollback(ctx)

	var slipID int64
	var side, status string
	var line float64
	var eventID *int64
	var previous []byte
	if err := tx.QueryRow(ctx, `
		SELECT slip_id, side, line::float8, status, event_id, to_jsonb(l)
		FROM paper_slip_legs l WHERE id = $1 FOR UPDATE`, legID).
		Scan(&slipID, &side, &line, &status, &eventID, &previous); err != nil {
		return fmt.Errorf("manual final slip leg: %w", err)
	}
	if status != "pending" && status != "needs_data" {
		return ErrPaperPickSettled
	}

	total := homeCorners + awayCorners
	outcome := GradeSlipLeg(side, line, total)
	evidence, err := json.Marshal(map[string]any{
		"provider":     "manual",
		"source":       source,
		"home_corners": homeCorners,
		"away_corners": awayCorners,
		"entered_by":   enteredBy,
		"entered_at":   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("manual final slip leg evidence: %w", err)
	}

	resultCode := map[string]string{"won": "hit", "lost": "miss", "push": "push", "void": "void"}[outcome]
	if resultCode == "" {
		resultCode = "pending"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO paper_slip_audits(
			scope, entity_id, slip_id, verification_status, reason, previous_record,
			new_status, verified_total, evidence, result_code, reason_code, rule_version)
		VALUES('leg', $1, $2, 'verified', $3, $4::jsonb, $5, $6, $7::jsonb, $8, $9, $10)`,
		legID, slipID, "Manually verified from "+source+"; not a provider feed", previous, outcome, total, evidence,
		resultCode, "manual_verified", "manual_verified_corners_v1"); err != nil {
		return fmt.Errorf("manual final slip leg audit: %w", err)
	}

	if eventID != nil {
		var hasOutcome bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM fixture_corner_outcomes
				WHERE event_id = $1 AND verification_status = 'verified'
			)`, *eventID).Scan(&hasOutcome); err != nil {
			return fmt.Errorf("manual final slip leg outcome check: %w", err)
		}
		if !hasOutcome {
			if err := upsertCornerOutcome(ctx, tx, FixtureCornerOutcome{
				EventID:            *eventID,
				VerificationStatus: "verified",
				ReasonCode:         ptrString("full_time_corners_verified"),
				FullTimeHome:       &homeCorners,
				FullTimeAway:       &awayCorners,
				SourceName:         "manual",
				SourceURL:          &source,
				VerifiedAt:         time.Now().UTC(),
			}); err != nil {
				return fmt.Errorf("manual final slip leg outcome: %w", err)
			}
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE paper_slip_legs
		SET status = $2, final_total = $3, settled_at = now(),
		    settlement_rule = 'manual_verified_corners_v1',
		    settlement_reason_code = 'manual_verified',
		    settlement_detail = $4
		WHERE id = $1`, legID, outcome, total, "Manually verified from "+source); err != nil {
		return fmt.Errorf("manual final slip leg update: %w", err)
	}

	if err := reaggregatePaperSlip(ctx, tx, slipID); err != nil {
		return fmt.Errorf("manual final slip leg reaggregate: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("manual final slip leg commit: %w", err)
	}
	return nil
}

// reaggregatePaperSlip resolves a slip's status from its current legs and
// writes the transition audit when the slip status changes.
func reaggregatePaperSlip(ctx context.Context, tx pgx.Tx, slipID int64) error {
	legRows, err := tx.Query(ctx, `
		SELECT status FROM paper_slip_legs WHERE slip_id=$1 ORDER BY leg_number`, slipID)
	if err != nil {
		return err
	}
	statuses := []string{}
	for legRows.Next() {
		var st string
		if err := legRows.Scan(&st); err != nil {
			legRows.Close()
			return err
		}
		statuses = append(statuses, st)
	}
	if err := legRows.Err(); err != nil {
		legRows.Close()
		return err
	}
	legRows.Close()
	newStatus := AggregateSlipStatus(statuses)

	var oldStatus, oldRule, oldReason *string
	var oldRecord []byte
	if err := tx.QueryRow(ctx, `
		SELECT status, settlement_rule, settlement_reason_code, to_jsonb(s)
		FROM paper_slips s WHERE id=$1`, slipID).Scan(&oldStatus, &oldRule, &oldReason, &oldRecord); err != nil {
		return err
	}
	if oldStatus != nil && *oldStatus == newStatus {
		return nil
	}
	rule := paperSlipRuleVersion
	rc := "slip_legs_" + newStatus
	var settledAt *time.Time
	if newStatus != "pending" && newStatus != "needs_data" {
		now := time.Now().UTC()
		settledAt = &now
	}
	detail := fmt.Sprintf("Resolved from %d verified legs: %s.", len(statuses), joinStatuses(statuses))
	if _, err := tx.Exec(ctx, `
		INSERT INTO paper_slip_audits(
			scope, entity_id, slip_id, verification_status, reason, previous_record,
			new_status, verified_total, evidence, result_code, reason_code, rule_version)
		VALUES('slip',$1,$1,'verified',$2,$3::jsonb,$4,NULL,NULL,$5,$6,$7)`,
		slipID, detail, oldRecord, newStatus, newStatus, rc, rule); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE paper_slips
		SET status=$2, settled_at=$3, settlement_rule=$4,
		    settlement_reason_code=$5, settlement_detail=$6
		WHERE id=$1`, slipID, newStatus, settledAt, rule, rc, detail); err != nil {
		return err
	}
	return nil
}

// GradeSlipLeg grades one leg against a verified full-time corner total. An
// exact hit is a push; a push leg counts as 1.00 in the accumulator.
func GradeSlipLeg(side string, line float64, total int) string {
	if float64(total) == line {
		return "push"
	}
	if (side == "over" && float64(total) > line) ||
		(side == "under" && float64(total) < line) {
		return "won"
	}
	return "lost"
}

// AggregateSlipStatus resolves the slip from its legs. A single losing leg
// loses the whole slip; a pending or needs-data leg keeps the whole slip open;
// otherwise pushes and voids count as 1.00 and the slip wins.
func AggregateSlipStatus(legs []string) string {
	lost, pending, needsData, won, push := 0, 0, 0, 0, 0
	for _, s := range legs {
		switch s {
		case "lost":
			lost++
		case "pending":
			pending++
		case "needs_data":
			needsData++
		case "won":
			won++
		case "push":
			push++
		case "void":
			// A void leg is removed from the accumulator, not a lost leg.
		}
	}
	switch {
	case lost > 0:
		return "lost"
	case pending > 0:
		return "pending"
	case needsData > 0:
		return "needs_data"
	case won > 0:
		return "won"
	case push > 0:
		return "push"
	default:
		return "void"
	}
}

// slipSettlementEvidence is the provenance retained for each graded leg.
type slipSettlementEvidence struct {
	EventID            int64   `json:"event_id"`
	VerificationStatus string  `json:"verification_status"`
	HomeCorners        *int    `json:"home_corners"`
	AwayCorners        *int    `json:"away_corners"`
	TotalCorners       *int    `json:"total_corners"`
	SourceName         string  `json:"source_name"`
	SourceURL          *string `json:"source_url"`
	SourceUpdatedAt    *string `json:"source_updated_at"`
	VerifiedAt         *string `json:"verified_at"`
	ReasonCode         *string `json:"reason_code"`
}

const paperSlipRuleVersion = "accumulator_verified_corners_v1"

// SettlePaperSlips grades every open leg against the verified fixture corner
// outcome table, then resolves each slip. It never uses a live count as a final.
// Each transition writes an append-only audit row.
func (im *Importer) SettlePaperSlips(ctx context.Context) (int64, error) {
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin slip settlement: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(761047)`); err != nil {
		return 0, err
	}

	rows, err := tx.Query(ctx, `
		SELECT l.id, l.slip_id, l.event_id, l.side, l.line::float8, l.status,
		       l.final_total, l.settlement_reason_code, to_jsonb(l),
		       o.verification_status, o.full_time_home_corners, o.full_time_away_corners,
		       o.source_name, o.source_url, o.source_updated_at, o.verified_at, o.reason_code,
		       e.status,
		       COALESCE(e.start_time, e.start_date::timestamptz)
		FROM paper_slip_legs l
		JOIN paper_slips s ON s.id = l.slip_id
		LEFT JOIN events e ON e.id = l.event_id
		LEFT JOIN fixture_corner_outcomes o ON o.event_id = l.event_id
		WHERE l.status IN ('pending','needs_data')
		   OR (EXISTS (
		         SELECT 1 FROM fixture_corner_outcomes o2
		         WHERE o2.event_id = l.event_id
		           AND o2.verification_status = 'verified'
		           AND o2.full_time_home_corners IS NOT NULL
		           AND o2.full_time_away_corners IS NOT NULL)
		       AND l.status NOT IN ('won','lost','push','void'))
		ORDER BY l.slip_id, l.leg_number
		FOR UPDATE OF l`)
	if err != nil {
		return 0, fmt.Errorf("query open slip legs: %w", err)
	}
	type legRow struct {
		id, slipID                  int64
		eventID                     *int64
		side                        string
		line                        float64
		status                      string
		finalTotal                  *int
		reason                      *string
		previous                    []byte
		verification                *string
		homeCorners, awayCorners    *int
		sourceName                  *string
		sourceURL                   *string
		sourceUpdatedAt, verifiedAt *time.Time
		outcomeReason               *string
		eventStatus                 *string
		kickoff                     *time.Time
	}
	legs := []legRow{}
	for rows.Next() {
		var l legRow
		if err := rows.Scan(&l.id, &l.slipID, &l.eventID, &l.side, &l.line,
			&l.status, &l.finalTotal, &l.reason, &l.previous, &l.verification,
			&l.homeCorners, &l.awayCorners, &l.sourceName, &l.sourceURL,
			&l.sourceUpdatedAt, &l.verifiedAt, &l.outcomeReason,
			&l.eventStatus, &l.kickoff); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan open slip leg: %w", err)
		}
		legs = append(legs, l)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	var changed int64
	affected := map[int64]bool{}
	for _, l := range legs {
		status := l.status
		var total *int
		var rule *string
		var reason *string
		var detail *string
		var evidence []byte
		verification := "unverified"

		finished := l.eventStatus != nil && *l.eventStatus == "finished"
		if !finished && l.kickoff != nil && time.Since(*l.kickoff) > 3*time.Hour {
			finished = true
		}

		verified := l.verification != nil && *l.verification == "verified" &&
			l.homeCorners != nil && l.awayCorners != nil
		if verified {
			n := *l.homeCorners + *l.awayCorners
			total = &n
			status = GradeSlipLeg(l.side, l.line, n)
			r := paperSlipRuleVersion
			rule = &r
			verification = "verified"
			rc := "full_time_corners_verified"
			reason = &rc
			d := "Graded against the verified full-time corner pair; identity and provenance retained."
			detail = &d
			ev := slipSettlementEvidence{
				EventID:            derefInt64(l.eventID),
				VerificationStatus: *l.verification,
				HomeCorners:        l.homeCorners,
				AwayCorners:        l.awayCorners,
				TotalCorners:       &n,
				SourceName:         derefString(l.sourceName),
				SourceURL:          l.sourceURL,
				ReasonCode:         l.outcomeReason,
			}
			if l.sourceUpdatedAt != nil {
				v := l.sourceUpdatedAt.UTC().Format(time.RFC3339Nano)
				ev.SourceUpdatedAt = &v
			}
			if l.verifiedAt != nil {
				v := l.verifiedAt.UTC().Format(time.RFC3339Nano)
				ev.VerifiedAt = &v
			}
			evidence, _ = json.Marshal(ev)
		} else if finished {
			status = "needs_data"
			rc := "final_corner_data_missing"
			reason = &rc
			d := "The fixture is over but no verified final corner pair is available."
			detail = &d
		}

		sameTotal := (l.finalTotal == nil && total == nil) ||
			(l.finalTotal != nil && total != nil && *l.finalTotal == *total)
		sameReason := (l.reason == nil && reason == nil) ||
			(l.reason != nil && reason != nil && *l.reason == *reason)
		if l.status == status && sameTotal && sameReason {
			continue
		}

		resultCode := map[string]string{"won": "hit", "lost": "miss", "push": "push", "void": "void", "needs_data": "needs_data", "pending": "pending"}[status]
		if _, err := tx.Exec(ctx, `
			INSERT INTO paper_slip_audits(
				scope, entity_id, slip_id, verification_status, reason, previous_record,
				new_status, verified_total, evidence, result_code, reason_code, rule_version)
			VALUES('leg',$1,$2,$3,$4,$5::jsonb,$6,$7,$8::jsonb,$9,$10,$11)`,
			l.id, l.slipID, verification, auditReasonText(derefString(reason), derefString(detail)),
			l.previous, status, total, nullJSON(evidence), resultCode, reason, paperSlipRuleVersion); err != nil {
			return 0, fmt.Errorf("audit slip leg %d: %w", l.id, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE paper_slip_legs
			SET status=$2, final_total=$3,
			    settled_at=CASE WHEN $3::integer IS NOT NULL THEN now() ELSE NULL END,
			    settlement_rule=$4, settlement_reason_code=$5, settlement_detail=$6
			WHERE id=$1`, l.id, status, total, rule, reason, detail); err != nil {
			return 0, fmt.Errorf("update slip leg %d: %w", l.id, err)
		}
		affected[l.slipID] = true
		changed++
	}

	for slipID := range affected {
		legRows, err := tx.Query(ctx, `
			SELECT status FROM paper_slip_legs WHERE slip_id=$1 ORDER BY leg_number`, slipID)
		if err != nil {
			return 0, err
		}
		statuses := []string{}
		for legRows.Next() {
			var st string
			if err := legRows.Scan(&st); err != nil {
				legRows.Close()
				return 0, err
			}
			statuses = append(statuses, st)
		}
		if err := legRows.Err(); err != nil {
			legRows.Close()
			return 0, err
		}
		legRows.Close()
		newStatus := AggregateSlipStatus(statuses)

		var oldStatus, oldRule, oldReason *string
		var oldRecord []byte
		if err := tx.QueryRow(ctx, `
			SELECT status, settlement_rule, settlement_reason_code, to_jsonb(s)
			FROM paper_slips s WHERE id=$1`, slipID).Scan(&oldStatus, &oldRule, &oldReason, &oldRecord); err != nil {
			return 0, err
		}
		if oldStatus != nil && *oldStatus == newStatus {
			continue
		}
		rule := paperSlipRuleVersion
		rc := "slip_legs_" + newStatus
		var settledAt *time.Time
		if newStatus != "pending" && newStatus != "needs_data" {
			now := time.Now().UTC()
			settledAt = &now
		}
		detail := fmt.Sprintf("Resolved from %d verified legs: %s.", len(statuses), joinStatuses(statuses))
		if _, err := tx.Exec(ctx, `
			INSERT INTO paper_slip_audits(
				scope, entity_id, slip_id, verification_status, reason, previous_record,
				new_status, verified_total, evidence, result_code, reason_code, rule_version)
			VALUES('slip',$1,$1,'verified',$2,$3::jsonb,$4,NULL,NULL,$5,$6,$7)`,
			slipID, detail, oldRecord, newStatus, newStatus, rc, rule); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE paper_slips
			SET status=$2, settled_at=$3, settlement_rule=$4,
			    settlement_reason_code=$5, settlement_detail=$6
			WHERE id=$1`, slipID, newStatus, settledAt, rule, rc, detail); err != nil {
			return 0, err
		}
		changed++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit slip settlement: %w", err)
	}
	return changed, nil
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func nullJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func joinStatuses(in []string) string {
	out := ""
	for i, s := range in {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
