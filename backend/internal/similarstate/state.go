// Package similarstate answers "what happened before in states like this one"
// without touching the pace model. It is deterministic, auditable and always
// reports its denominator.
package similarstate

import "time"

// State is one frozen decision snapshot, whether it is the query the user is
// asking about or a historical candidate.
type State struct {
	PickID        int64
	EventID       int64
	CompetitionID int64
	Competition   string
	Home          string
	Away          string

	CapturedAt time.Time
	Kickoff    *time.Time

	Minute     *int
	Period     *string
	HomeScore  *int
	AwayScore  *int
	ScoreState string

	HomeCorners    *int
	AwayCorners    *int
	TotalCorners   *int
	FirstHalfSoFar *int

	Pace       *float64
	Projection *float64

	Line             float64
	Side             string
	ModelProbability *float64
	Implied          *float64
	Odds             *float64
	ModelVersion     string

	Status     string
	ResultCode *string

	FinalTotal      *int
	FirstHalfTotal  *int
	SecondHalfTotal *int

	HalftimeHomeScore *int
	HalftimeAwayScore *int
	FullTimeHomeScore *int
	FullTimeAwayScore *int

	FullTimeHomeCorners *int
	FullTimeAwayCorners *int
}

// FinalCorners returns the full-time total, preferring the stored total and
// falling back to the pair only when it is complete.
func (s State) FinalCorners() *int {
	if s.FinalTotal != nil {
		return s.FinalTotal
	}
	if s.FullTimeHomeCorners != nil && s.FullTimeAwayCorners != nil {
		total := *s.FullTimeHomeCorners + *s.FullTimeAwayCorners
		return &total
	}
	return nil
}

// ScoreStateLabel is the three-way state a profile matches on.
func ScoreStateLabel(home, away *int) string {
	switch {
	case home == nil || away == nil:
		return ""
	case *home > *away:
		return "leading"
	case *home < *away:
		return "trailing"
	default:
		return "drawing"
	}
}

// ScoreMarginState is the richer grouping used by analytics.
func ScoreMarginState(home, away *int) string {
	if home == nil || away == nil {
		return ""
	}
	diff := *home - *away
	switch {
	case diff == 0:
		return "draw"
	case diff == 1:
		return "home_1"
	case diff >= 2:
		return "home_2plus"
	case diff == -1:
		return "away_1"
	default:
		return "away_2plus"
	}
}
