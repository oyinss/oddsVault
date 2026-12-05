package similarstate

import (
	"math"
	"sort"
	"strconv"
	"time"
)

// Scored is one historical state with its reproducible similarity score.
type Scored struct {
	State
	Score float64
}

func numericValue(s State, key string) (*float64, bool) {
	var value *float64
	switch key {
	case "match_minute":
		if s.Minute != nil {
			v := float64(*s.Minute)
			value = &v
		}
	case "total_corners":
		if s.TotalCorners != nil {
			v := float64(*s.TotalCorners)
			value = &v
		}
	case "selected_line":
		if s.Line > 0 {
			v := s.Line
			value = &v
		}
	case "projection":
		value = s.Projection
	case "model_probability":
		value = s.ModelProbability
	case "first_half_so_far":
		if s.FirstHalfSoFar != nil {
			v := float64(*s.FirstHalfSoFar)
			value = &v
		}
	}
	return value, value != nil
}

func exactValue(s State, key string) (string, bool) {
	switch key {
	case "score_state":
		return s.ScoreState, s.ScoreState != ""
	case "period":
		if s.Period != nil {
			return *s.Period, true
		}
	case "competition":
		if s.CompetitionID != 0 {
			return strconv.FormatInt(s.CompetitionID, 10), true
		}
	}
	return "", false
}

// Score applies one profile to one candidate. It is deterministic and returns
// the missing required features when it refuses a row, so a caller can report
// how many candidates were dropped for missing data rather than pretending the
// sample is complete.
func Score(query, candidate State, profile Profile) (float64, bool, []string) {
	totalWeight := 0.0
	weighted := 0.0
	missing := []string{}

	for _, feature := range profile.Features {
		var featureScore float64
		var ok bool
		var matched bool

		switch feature.Method {
		case MethodExact:
			var q, c string
			q, ok = exactValue(query, feature.Key)
			if ok {
				c, ok = exactValue(candidate, feature.Key)
			}
			if ok {
				matched = q == c
				if matched {
					featureScore = 1
				}
			}
		case MethodRange:
			var q, c *float64
			q, ok = numericValue(query, feature.Key)
			if ok {
				c, ok = numericValue(candidate, feature.Key)
			}
			if ok {
				diff := math.Abs(*q - *c)
				matched = diff <= feature.Tolerance
				if feature.Tolerance > 0 {
					featureScore = 1 - diff/feature.Tolerance
					if featureScore < 0 {
						featureScore = 0
					}
				} else if diff == 0 {
					featureScore = 1
				}
			}
		default:
			ok = false
		}

		if !ok {
			if feature.Required {
				missing = append(missing, feature.Key)
				return 0, false, missing
			}
			continue
		}
		if feature.Required && !matched {
			return 0, false, missing
		}
		if !matched {
			featureScore = 0
		}
		weighted += feature.Weight * featureScore
		totalWeight += feature.Weight
	}
	if totalWeight == 0 {
		return 0, false, missing
	}
	return weighted / totalWeight, true, missing
}

// Apply scores every candidate against the query and keeps the matches.
func Apply(query State, candidates []State, profile Profile) ([]Scored, int, int) {
	matches := make([]Scored, 0, len(candidates))
	excludedMissing := 0
	excludedTolerance := 0
	for _, candidate := range candidates {
		score, ok, missing := Score(query, candidate, profile)
		if !ok {
			if len(missing) > 0 {
				excludedMissing++
			} else {
				excludedTolerance++
			}
			continue
		}
		matches = append(matches, Scored{State: candidate, Score: score})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return matches[i].CapturedAt.After(matches[j].CapturedAt)
		}
		return matches[i].Score > matches[j].Score
	})
	return matches, excludedMissing, excludedTolerance
}

const (
	DedupeNone     = "none"
	DedupeClosest  = "closest_state_per_fixture"
	DedupeEarliest = "earliest_pick_per_fixture"
	DedupeDefault  = DedupeClosest
)

// Dedupe reduces several snapshots of one fixture to one observation, when the
// caller does not want a single match to dominate the cohort.
func Dedupe(items []Scored, mode string) []Scored {
	if mode == "" {
		mode = DedupeDefault
	}
	if mode == DedupeNone {
		return items
	}
	chosen := map[int64]Scored{}
	for _, item := range items {
		existing, seen := chosen[item.EventID]
		if !seen {
			chosen[item.EventID] = item
			continue
		}
		switch mode {
		case DedupeEarliest:
			if item.CapturedAt.Before(existing.CapturedAt) {
				chosen[item.EventID] = item
			}
		default: // closest
			if item.Score > existing.Score ||
				(item.Score == existing.Score && item.CapturedAt.After(existing.CapturedAt)) {
				chosen[item.EventID] = item
			}
		}
	}
	out := make([]Scored, 0, len(chosen))
	for _, item := range chosen {
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].CapturedAt.After(out[j].CapturedAt)
		}
		return out[i].Score > out[j].Score
	})
	return out
}

// Metrics is the empirical answer for a cohort. A nil rate means the
// denominator was zero; it is never rendered as 0%.
type Metrics struct {
	SampleSize        int `json:"sample_size"`
	SettledSampleSize int `json:"settled_sample_size"`
	OutcomeSampleSize int `json:"outcome_sample_size"`

	Hits      int `json:"hits"`
	Misses    int `json:"misses"`
	Pushes    int `json:"pushes"`
	Voids     int `json:"voids"`
	NeedsData int `json:"needs_data"`
	Pending   int `json:"pending"`

	HitRate *float64 `json:"hit_rate"`

	AverageFinalCorners *float64 `json:"average_final_corners"`
	MedianFinalCorners  *float64 `json:"median_final_corners"`
	AverageSecondHalf   *float64 `json:"average_second_half_corners"`
	MedianSecondHalf    *float64 `json:"median_second_half_corners"`
	AverageRemaining    *float64 `json:"average_remaining_corners"`
	MedianRemaining     *float64 `json:"median_remaining_corners"`
	P25Remaining        *float64 `json:"p25_remaining_corners"`
	P75Remaining        *float64 `json:"p75_remaining_corners"`

	OverRate  *float64 `json:"over_rate_at_selected_line"`
	UnderRate *float64 `json:"under_rate_at_selected_line"`
	PushRate  *float64 `json:"push_rate_at_selected_line"`

	AverageModelProbability *float64 `json:"average_model_probability"`
	AverageImplied          *float64 `json:"average_bookmaker_implied"`

	HistoricalMinusModel   *float64 `json:"historical_minus_model"`
	HistoricalMinusImplied *float64 `json:"historical_minus_implied"`
}

// Summarise computes the cohort metrics. Hit rate only uses hits and misses;
// voids, needs-data and pending are counted but never treated as losses.
func Summarise(items []Scored, query State) Metrics {
	m := Metrics{SampleSize: len(items)}
	var finals, secondHalves, remainings []float64
	var over, under, push int

	for _, item := range items {
		switch resultCode(item.State) {
		case "hit":
			m.Hits++
		case "miss":
			m.Misses++
		case "push":
			m.Pushes++
		case "void":
			m.Voids++
		case "needs_data":
			m.NeedsData++
		default:
			m.Pending++
		}
		m.SettledSampleSize = m.Hits + m.Misses

		final := item.FinalCorners()
		if final != nil {
			finals = append(finals, float64(*final))
			if query.Line > 0 {
				switch {
				case float64(*final) > query.Line:
					over++
				case float64(*final) < query.Line:
					under++
				default:
					push++
				}
			}
			if item.TotalCorners != nil && *final >= *item.TotalCorners {
				remainings = append(remainings, float64(*final-*item.TotalCorners))
			}
			m.OutcomeSampleSize++
		}
		if item.SecondHalfTotal != nil {
			secondHalves = append(secondHalves, float64(*item.SecondHalfTotal))
		}
		if item.ModelProbability != nil {
			if m.AverageModelProbability == nil {
				m.AverageModelProbability = new(float64)
			}
			*m.AverageModelProbability += *item.ModelProbability
		}
		if item.Implied != nil {
			if m.AverageImplied == nil {
				m.AverageImplied = new(float64)
			}
			*m.AverageImplied += *item.Implied
		}
	}

	if m.Hits+m.Misses > 0 {
		rate := float64(m.Hits) / float64(m.Hits+m.Misses)
		m.HitRate = &rate
	}
	m.AverageFinalCorners = average(finals)
	m.MedianFinalCorners = median(finals)
	m.AverageSecondHalf = average(secondHalves)
	m.MedianSecondHalf = median(secondHalves)
	m.AverageRemaining = average(remainings)
	m.MedianRemaining = median(remainings)
	m.P25Remaining = percentile(remainings, 0.25)
	m.P75Remaining = percentile(remainings, 0.75)

	if total := over + under + push; total > 0 && query.Line > 0 {
		o := float64(over) / float64(total)
		u := float64(under) / float64(total)
		p := float64(push) / float64(total)
		m.OverRate, m.UnderRate, m.PushRate = &o, &u, &p
	}

	if m.SampleSize > 0 {
		if m.AverageModelProbability != nil {
			value := *m.AverageModelProbability / float64(m.SampleSize)
			m.AverageModelProbability = &value
		}
		if m.AverageImplied != nil {
			value := *m.AverageImplied / float64(m.SampleSize)
			m.AverageImplied = &value
		}
	}
	if m.HitRate != nil {
		if query.ModelProbability != nil {
			diff := *m.HitRate - *query.ModelProbability
			m.HistoricalMinusModel = &diff
		}
		if query.Implied != nil {
			diff := *m.HitRate - *query.Implied
			m.HistoricalMinusImplied = &diff
		}
	}
	return m
}

func resultCode(s State) string {
	if s.ResultCode != nil {
		return *s.ResultCode
	}
	switch s.Status {
	case "won":
		return "hit"
	case "lost":
		return "miss"
	case "push":
		return "push"
	case "void":
		return "void"
	}
	return "pending"
}

func average(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	out := sum / float64(len(values))
	return &out
}

func median(values []float64) *float64 {
	return percentile(values, 0.5)
}

// percentile uses linear interpolation between the nearest ranks, so a small
// cohort still gives a stable, explainable number.
func percentile(values []float64, q float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if len(sorted) == 1 {
		return &sorted[0]
	}
	position := q * float64(len(sorted)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return &sorted[lower]
	}
	weight := position - float64(lower)
	out := sorted[lower]*(1-weight) + sorted[upper]*weight
	return &out
}

// Quality labels a cohort by its settled size. These are sample labels, not
// statistical guarantees.
func Quality(settled int) string {
	switch {
	case settled < 10:
		return "insufficient"
	case settled < 25:
		return "very_low"
	case settled < 50:
		return "low"
	case settled < 100:
		return "moderate"
	default:
		return "stronger"
	}
}

// MinuteBucket groups a minute for analytics. Ranges are query logic, never
// stored facts.
func MinuteBucket(minute int) string {
	switch {
	case minute < 15:
		return "0-14"
	case minute < 25:
		return "15-24"
	case minute < 35:
		return "25-34"
	case minute <= 45:
		return "35-45"
	case minute < 60:
		return "46-59"
	case minute < 70:
		return "60-69"
	case minute < 80:
		return "70-79"
	default:
		return "80+"
	}
}

// CornerBucket groups the current total.
func CornerBucket(total int) string {
	switch {
	case total <= 2:
		return "0-2"
	case total <= 4:
		return "3-4"
	case total <= 6:
		return "5-6"
	case total <= 8:
		return "7-8"
	default:
		return "9+"
	}
}

// LineBucket groups the selected line.
func LineBucket(line float64) string {
	switch {
	case line < 7.5:
		return "<7.5"
	case line <= 8.5:
		return "7.5-8.5"
	case line <= 9.5:
		return "9-9.5"
	case line <= 10.5:
		return "10-10.5"
	case line <= 11.5:
		return "11-11.5"
	default:
		return "12+"
	}
}

// FirstHalfBucket groups verified first-half corners.
func FirstHalfBucket(total int) string {
	switch {
	case total <= 2:
		return "0-2"
	case total <= 4:
		return "3-4"
	case total <= 6:
		return "5-6"
	default:
		return "7+"
	}
}

// Now is a variable so tests can pin the clock if a caller needs to.
var Now = time.Now
