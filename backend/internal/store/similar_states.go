package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/similarstate"
)

// SimilarCandidateQuery narrows the historical table in SQL before the
// similarity engine scores anything. Tolerances are the widest the active
// profile allows, so the database never throws away a row the profile would
// have accepted.
type SimilarCandidateQuery struct {
	Side             string
	ModelVersion     string
	Cutoff           time.Time
	ExcludeEventID   int64
	LeakageGuard     bool
	Minute           *int
	MinuteTolerance  float64
	TotalCorners     *int
	CornerTolerance  float64
	Line             *float64
	LineTolerance    float64
	Projection       *float64
	ProjectionTol    float64
	ModelProbability *float64
	ProbabilityTol   float64
	ScoreState       string
	CompetitionID    int64
	Limit            int
}

// SimilarStateCandidates returns the frozen snapshots that can be compared with
// a query state. It is a read-only query over paper_picks and the verified
// outcome table; personal bets are not involved.
func (im *Importer) SimilarStateCandidates(ctx context.Context, q SimilarCandidateQuery) ([]similarstate.State, error) {
	if q.Limit <= 0 || q.Limit > 5000 {
		q.Limit = 3000
	}
	where := []string{
		"p.event_id IS NOT NULL",
		"p.side = $1",
		"p.created_at < $2",
	}
	args := []any{q.Side, q.Cutoff}
	arg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	if q.ExcludeEventID != 0 {
		where = append(where, "p.event_id <> "+arg(q.ExcludeEventID))
	}
	if q.ModelVersion != "" {
		where = append(where, "p.model_version = "+arg(q.ModelVersion))
	}
	if q.LeakageGuard {
		// A live decision may only use matches that had already finished by the
		// cutoff. Kickoff plus three hours is a conservative match window.
		where = append(where, "COALESCE(e.start_time, e.start_date::timestamptz) + interval '3 hours' < $2")
	}
	if q.Minute != nil {
		where = append(where, "p.minute BETWEEN "+arg(*q.Minute-int(q.MinuteTolerance))+" AND "+arg(*q.Minute+int(q.MinuteTolerance)))
	}
	if q.TotalCorners != nil {
		where = append(where, "p.total_corners BETWEEN "+arg(*q.TotalCorners-int(q.CornerTolerance))+" AND "+arg(*q.TotalCorners+int(q.CornerTolerance)))
	}
	if q.Line != nil {
		where = append(where, "p.line BETWEEN "+arg(*q.Line-q.LineTolerance)+" AND "+arg(*q.Line+q.LineTolerance))
	}
	if q.Projection != nil && q.ProjectionTol > 0 {
		where = append(where, "p.projected_total BETWEEN "+arg(*q.Projection-q.ProjectionTol)+" AND "+arg(*q.Projection+q.ProjectionTol))
	}
	if q.ModelProbability != nil && q.ProbabilityTol > 0 {
		where = append(where, "p.selected_model_probability BETWEEN "+arg(*q.ModelProbability-q.ProbabilityTol)+" AND "+arg(*q.ModelProbability+q.ProbabilityTol))
	}
	switch q.ScoreState {
	case "leading":
		where = append(where, "p.home_is_leading")
	case "drawing", "draw":
		where = append(where, "p.is_draw")
	case "trailing":
		where = append(where, "p.away_is_leading")
	}
	if q.CompetitionID != 0 {
		where = append(where, "p.competition_id = "+arg(q.CompetitionID))
	}

	query := `
		SELECT p.id, p.event_id, p.competition_id, c.name, h.name, a.name,
		       p.created_at, COALESCE(e.start_time, e.start_date::timestamptz),
		       p.minute, p.match_period,
		       p.home_score_at_save, p.away_score_at_save,
		       p.home_is_leading, p.is_draw, p.away_is_leading,
		       p.home_corners, p.away_corners, p.total_corners,
		       p.first_half_corners_so_far,
		       p.pace_per_minute, p.projected_total,
		       p.side, p.line, p.odds,
		       p.selected_model_probability, p.bookmaker_implied_probability,
		       p.model_version, p.status,
		       COALESCE(au.result_code, CASE p.status
		           WHEN 'won' THEN 'hit' WHEN 'lost' THEN 'miss'
		           WHEN 'push' THEN 'push' WHEN 'void' THEN 'void'
		           ELSE 'pending' END),
		       o.full_time_total_corners, o.first_half_total_corners,
		       o.second_half_total_corners,
		       o.halftime_home_score, o.halftime_away_score,
		       o.full_time_home_score, o.full_time_away_score,
		       o.full_time_home_corners, o.full_time_away_corners
		FROM paper_picks p
		JOIN competitions c ON c.id = p.competition_id
		JOIN teams h ON h.id = p.home_team_id
		JOIN teams a ON a.id = p.away_team_id
		LEFT JOIN events e ON e.id = p.event_id
		LEFT JOIN fixture_corner_outcomes o ON o.event_id = p.event_id
		LEFT JOIN LATERAL (
			SELECT s.result_code FROM paper_pick_settlement_audits s
			WHERE s.paper_pick_id = p.id ORDER BY s.id DESC LIMIT 1
		) au ON true
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY p.created_at DESC
		LIMIT ` + arg(q.Limit)

	rows, err := im.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("similar state candidates: %w", err)
	}
	defer rows.Close()

	out := make([]similarstate.State, 0, 128)
	for rows.Next() {
		var s similarstate.State
		var minute, homeScore, awayScore, homeCorners, awayCorners, totalCorners *int
		var firstHalfSoFar *int
		var pace, projection, probability, implied, odds *float64
		var period, resultCode *string
		var kickoff *time.Time
		var homeLeading, draw, awayLeading *bool
		var finalTotal, firstHalfTotal, secondHalfTotal *int
		var htHome, htAway, ftHome, ftAway *int
		var ftCornersHome, ftCornersAway *int
		if err := rows.Scan(
			&s.PickID, &s.EventID, &s.CompetitionID, &s.Competition, &s.Home, &s.Away,
			&s.CapturedAt, &kickoff,
			&minute, &period, &homeScore, &awayScore,
			&homeLeading, &draw, &awayLeading,
			&homeCorners, &awayCorners, &totalCorners, &firstHalfSoFar,
			&pace, &projection,
			&s.Side, &s.Line, &odds,
			&probability, &implied,
			&s.ModelVersion, &s.Status, &resultCode,
			&finalTotal, &firstHalfTotal, &secondHalfTotal,
			&htHome, &htAway, &ftHome, &ftAway,
			&ftCornersHome, &ftCornersAway,
		); err != nil {
			return nil, fmt.Errorf("scan similar candidate: %w", err)
		}
		s.Kickoff = kickoff
		s.Minute = minute
		s.Period = period
		s.HomeScore = homeScore
		s.AwayScore = awayScore
		if draw != nil && *draw {
			s.ScoreState = "drawing"
		} else if homeLeading != nil && *homeLeading {
			s.ScoreState = "leading"
		} else if awayLeading != nil && *awayLeading {
			s.ScoreState = "trailing"
		}
		s.HomeCorners = homeCorners
		s.AwayCorners = awayCorners
		s.TotalCorners = totalCorners
		s.FirstHalfSoFar = firstHalfSoFar
		s.Pace = pace
		s.Projection = projection
		s.Odds = odds
		s.ModelProbability = probability
		s.Implied = implied
		s.ResultCode = resultCode
		s.FinalTotal = finalTotal
		s.FirstHalfTotal = firstHalfTotal
		s.SecondHalfTotal = secondHalfTotal
		s.HalftimeHomeScore = htHome
		s.HalftimeAwayScore = htAway
		s.FullTimeHomeScore = ftHome
		s.FullTimeAwayScore = ftAway
		s.FullTimeHomeCorners = ftCornersHome
		s.FullTimeAwayCorners = ftCornersAway
		out = append(out, s)
	}
	return out, rows.Err()
}
