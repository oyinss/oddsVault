package providers

import "time"

// CornerPair is one side's corner count for a period.
type CornerPair struct {
	Home int `json:"home"`
	Away int `json:"away"`
}

// FinalCorners is the verified regular-time result a provider published.
//
// The two corner counts are required. Everything else is optional and stays nil
// when the payload does not publish it, so a missing half is never turned into a
// zero or guessed from the full-time total. Period pairs are exactly what the
// provider said; deriving a half from the other is the caller's job and is
// labelled as such.
type FinalCorners struct {
	ID          string    `json:"id"`
	Home        string    `json:"home"`
	Away        string    `json:"away"`
	Competition string    `json:"competition,omitempty"`
	Kickoff     time.Time `json:"kickoff"`
	// DateOnly marks a source that publishes a calendar date but no kickoff
	// time. Identity then compares the date, never a made-up clock value.
	DateOnly bool `json:"date_only,omitempty"`
	HomeCorners int       `json:"home_corners"`
	AwayCorners int       `json:"away_corners"`

	FirstHalf  *CornerPair `json:"first_half,omitempty"`
	SecondHalf *CornerPair `json:"second_half,omitempty"`

	HalftimeHomeScore *int `json:"halftime_home_score,omitempty"`
	HalftimeAwayScore *int `json:"halftime_away_score,omitempty"`
	FullTimeHomeScore *int `json:"full_time_home_score,omitempty"`
	FullTimeAwayScore *int `json:"full_time_away_score,omitempty"`
}
