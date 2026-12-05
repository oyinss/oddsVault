package providers

import (
	"encoding/json"
	"fmt"
	"time"
)

// CornerEvidence is the normalized, auditable payload a secondary source
// publishes for one finished fixture. It keeps the source's own team spellings,
// date and URL, so the cached row is the evidence rather than a later
// reinterpretation of it. A field the source did not publish stays nil.
type CornerEvidence struct {
	Provider        string            `json:"provider"`
	ProviderEventID string            `json:"provider_event_id"`
	SourceURL       string            `json:"source_url"`
	Competition     string            `json:"competition,omitempty"`
	Date            string            `json:"date"`
	Home            string            `json:"home"`
	Away            string            `json:"away"`
	Upstream        string            `json:"upstream,omitempty"`
	FullTimeHome    *int              `json:"full_time_home_score,omitempty"`
	FullTimeAway    *int              `json:"full_time_away_score,omitempty"`
	HalftimeHome    *int              `json:"halftime_home_score,omitempty"`
	HalftimeAway    *int              `json:"halftime_away_score,omitempty"`
	FullTime        *CornerPair       `json:"full_time_corners,omitempty"`
	FirstHalf       *CornerPair       `json:"first_half_corners,omitempty"`
	SecondHalf      *CornerPair       `json:"second_half_corners,omitempty"`
	Raw             map[string]string `json:"raw,omitempty"`
	CapturedAt      time.Time         `json:"captured_at"`
}

// Encode serialises the evidence exactly as it will be cached.
func (e CornerEvidence) Encode() ([]byte, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("encode corner evidence: %w", err)
	}
	return body, nil
}

// DecodeCornerEvidence reads a cached evidence payload. It refuses a payload
// that has no full-time corner pair: a source with only halves cannot settle a
// full-time pick.
func DecodeCornerEvidence(body []byte) (FinalCorners, error) {
	var e CornerEvidence
	if err := json.Unmarshal(body, &e); err != nil {
		return FinalCorners{}, fmt.Errorf("decode corner evidence: %w", err)
	}
	return e.FinalCorners()
}

// FinalCorners converts the evidence into the same shape the live decoders
// produce. A half pair is only carried when both sides are present and the two
// halves add up to the full-time pair; a mismatch drops the halves instead of
// inventing a correction.
func (e CornerEvidence) FinalCorners() (FinalCorners, error) {
	if e.FullTime == nil {
		return FinalCorners{}, fmt.Errorf("corner evidence has no full-time corner pair")
	}
	if e.Home == "" || e.Away == "" || e.Date == "" {
		return FinalCorners{}, fmt.Errorf("corner evidence is missing identity fields")
	}
	kickoff, err := time.Parse("2006-01-02", e.Date)
	if err != nil {
		return FinalCorners{}, fmt.Errorf("corner evidence has an invalid date %q: %w", e.Date, err)
	}

	out := FinalCorners{
		ID:                e.ProviderEventID,
		Home:              e.Home,
		Away:              e.Away,
		Competition:       e.Competition,
		Kickoff:           kickoff,
		DateOnly:          true,
		HomeCorners:       e.FullTime.Home,
		AwayCorners:       e.FullTime.Away,
		HalftimeHomeScore: e.HalftimeHome,
		HalftimeAwayScore: e.HalftimeAway,
		FullTimeHomeScore: e.FullTimeHome,
		FullTimeAwayScore: e.FullTimeAway,
	}
	if e.FirstHalf != nil && e.SecondHalf != nil &&
		e.FirstHalf.Home+e.SecondHalf.Home == e.FullTime.Home &&
		e.FirstHalf.Away+e.SecondHalf.Away == e.FullTime.Away {
		first := *e.FirstHalf
		second := *e.SecondHalf
		out.FirstHalf = &first
		out.SecondHalf = &second
	}
	return out, nil
}

// HalvesConflict reports whether two sources disagree on the period split while
// agreeing, or not, on the full-time pair. The caller decides whether that
// blocks settlement; the helper only answers the question.
func HalvesConflict(a, b FinalCorners) bool {
	if a.FirstHalf == nil || b.FirstHalf == nil {
		return false
	}
	return *a.FirstHalf != *b.FirstHalf || *a.SecondHalf != *b.SecondHalf
}
