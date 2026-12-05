package similarstate

import (
	"math"
	"testing"
	"time"
)

func intp(v int) *int           { return &v }
func floatp(v float64) *float64 { return &v }
func strp(v string) *string     { return &v }

func baseState() State {
	return State{
		EventID:          1,
		CapturedAt:       time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
		Minute:           intp(30),
		TotalCorners:     intp(4),
		ScoreState:       "leading",
		Line:             9.5,
		Side:             "over",
		Projection:       floatp(10.8),
		ModelProbability: floatp(0.72),
		CompetitionID:    7,
	}
}

func TestScoreExactMatch(t *testing.T) {
	query := baseState()
	candidate := baseState()
	profile, _ := ProfileByName(DefaultProfileName)
	score, ok, missing := Score(query, candidate, profile)
	if !ok || len(missing) != 0 {
		t.Fatalf("ok=%v missing=%v", ok, missing)
	}
	if math.Abs(score-1) > 1e-9 {
		t.Fatalf("score=%v, want 1", score)
	}
}

func TestScoreToleranceEdges(t *testing.T) {
	query := baseState()
	profile, _ := ProfileByName(DefaultProfileName)

	// Minute is exactly at the five minute edge: accepted, zero contribution.
	candidate := baseState()
	candidate.Minute = intp(35)
	score, ok, _ := Score(query, candidate, profile)
	if !ok {
		t.Fatal("edge minute refused")
	}
	if score >= 1 {
		t.Fatalf("edge score=%v, want below 1", score)
	}

	// One minute beyond the edge: refused because minute is required.
	candidate.Minute = intp(36)
	if _, ok, _ := Score(query, candidate, profile); ok {
		t.Fatal("minute beyond tolerance accepted")
	}

	// Corners are required: a two-corner gap is refused.
	candidate = baseState()
	candidate.TotalCorners = intp(6)
	if _, ok, _ := Score(query, candidate, profile); ok {
		t.Fatal("corner gap beyond tolerance accepted")
	}
}

func TestScoreRequiresSameScoreState(t *testing.T) {
	query := baseState()
	candidate := baseState()
	candidate.ScoreState = "trailing"
	profile, _ := ProfileByName(DefaultProfileName)
	if _, ok, _ := Score(query, candidate, profile); ok {
		t.Fatal("different score state accepted")
	}
}

func TestScoreMissingOptionalFeatureDegrades(t *testing.T) {
	query := baseState()
	query.ModelProbability = nil
	candidate := baseState()
	candidate.ModelProbability = nil
	profile, _ := ProfileByName(DefaultProfileName)
	score, ok, _ := Score(query, candidate, profile)
	if !ok {
		t.Fatal("optional missing feature refused the row")
	}
	if math.Abs(score-1) > 1e-9 {
		t.Fatalf("score=%v, want 1 after skipping the optional feature", score)
	}

	// A missing required feature is a refusal, reported as missing.
	query = baseState()
	query.Line = 0
	if _, ok, missing := Score(query, candidate, profile); ok || len(missing) == 0 {
		t.Fatalf("missing required feature ok=%v missing=%v", ok, missing)
	}
}

func TestStrictProfileVersioning(t *testing.T) {
	profile, err := ProfileByName(StrictProfileName)
	if err != nil || profile.Version != "1" {
		t.Fatalf("strict profile %v %v", profile.Name, err)
	}
	profile.Override("match_minute", 1)
	for _, feature := range profile.Features {
		if feature.Key == "match_minute" && feature.Tolerance != 1 {
			t.Fatalf("override did not apply: %v", feature.Tolerance)
		}
	}
	// The registry itself must not change.
	fresh, _ := ProfileByName(StrictProfileName)
	for _, feature := range fresh.Features {
		if feature.Key == "match_minute" && feature.Tolerance != 3 {
			t.Fatal("profile registry was mutated")
		}
	}
}

func TestDedupeModes(t *testing.T) {
	older := Scored{State: State{EventID: 1, CapturedAt: time.Unix(100, 0)}, Score: 0.4}
	newer := Scored{State: State{EventID: 1, CapturedAt: time.Unix(200, 0)}, Score: 0.9}
	other := Scored{State: State{EventID: 2, CapturedAt: time.Unix(150, 0)}, Score: 0.7}
	items := []Scored{older, newer, other}

	if got := Dedupe(items, DedupeNone); len(got) != 3 {
		t.Fatalf("none kept %d", len(got))
	}
	closest := Dedupe(items, DedupeClosest)
	if len(closest) != 2 {
		t.Fatalf("closest kept %d", len(closest))
	}
	for _, item := range closest {
		if item.EventID == 1 && item.CapturedAt.Unix() != 200 {
			t.Fatal("closest kept the weaker snapshot")
		}
	}
	earliest := Dedupe(items, DedupeEarliest)
	for _, item := range earliest {
		if item.EventID == 1 && item.CapturedAt.Unix() != 100 {
			t.Fatal("earliest kept the later snapshot")
		}
	}
}

func TestMetricsDenominator(t *testing.T) {
	query := baseState()
	query.Line = 9.5
	items := []Scored{
		{State: State{ResultCode: strp("hit"), FinalTotal: intp(11), TotalCorners: intp(4), SecondHalfTotal: intp(5)}},
		{State: State{ResultCode: strp("hit"), FinalTotal: intp(10), TotalCorners: intp(3), SecondHalfTotal: intp(4)}},
		{State: State{ResultCode: strp("miss"), FinalTotal: intp(8), TotalCorners: intp(4), SecondHalfTotal: intp(2)}},
		{State: State{ResultCode: strp("push"), FinalTotal: intp(9), TotalCorners: intp(4)}},
		{State: State{ResultCode: strp("needs_data"), FinalTotal: nil, TotalCorners: intp(4)}},
		{State: State{ResultCode: strp("void"), FinalTotal: intp(7)}},
	}
	metrics := Summarise(items, query)
	if metrics.HitRate == nil || math.Abs(*metrics.HitRate-2.0/3.0) > 1e-9 {
		t.Fatalf("hit rate=%v, want 2/3", metrics.HitRate)
	}
	if metrics.Misses != 1 || metrics.Hits != 2 || metrics.NeedsData != 1 || metrics.Voids != 1 {
		t.Fatalf("counts %+v", metrics)
	}
	if metrics.SettledSampleSize != 3 {
		t.Fatalf("settled=%d", metrics.SettledSampleSize)
	}
	if metrics.OverRate == nil || math.Abs(*metrics.OverRate-0.4) > 1e-9 {
		t.Fatalf("over rate=%v, want 0.4", metrics.OverRate)
	}
	if metrics.RemainingMedian() != 6 {
		t.Fatalf("remaining median=%v", metrics.RemainingMedian())
	}
}

// RemainingMedian is a test helper that fails loudly instead of dereferencing a
// nil pointer.
func (m Metrics) RemainingMedian() float64 {
	if m.MedianRemaining == nil {
		return -1
	}
	return *m.MedianRemaining
}

func TestQualityLabels(t *testing.T) {
	cases := map[int]string{0: "insufficient", 9: "insufficient", 10: "very_low", 24: "very_low", 25: "low", 49: "low", 50: "moderate", 99: "moderate", 100: "stronger"}
	for settled, want := range cases {
		if got := Quality(settled); got != want {
			t.Fatalf("quality(%d)=%s want %s", settled, got, want)
		}
	}
}

func TestBuckets(t *testing.T) {
	if MinuteBucket(45) != "35-45" || MinuteBucket(46) != "46-59" || MinuteBucket(80) != "80+" {
		t.Fatal("minute buckets")
	}
	if CornerBucket(2) != "0-2" || CornerBucket(5) != "5-6" || CornerBucket(9) != "9+" {
		t.Fatal("corner buckets")
	}
	if LineBucket(7.5) != "7.5-8.5" || LineBucket(10.5) != "10-10.5" || LineBucket(12) != "12+" {
		t.Fatal("line buckets")
	}
	if FirstHalfBucket(6) != "5-6" || FirstHalfBucket(7) != "7+" {
		t.Fatal("first half buckets")
	}
}

func TestScoreMarginState(t *testing.T) {
	cases := []struct {
		home, away int
		want       string
	}{
		{1, 0, "home_1"}, {2, 0, "home_2plus"}, {0, 0, "draw"},
		{0, 1, "away_1"}, {0, 2, "away_2plus"},
	}
	for _, c := range cases {
		if got := ScoreMarginState(intp(c.home), intp(c.away)); got != c.want {
			t.Fatalf("%d-%d = %s want %s", c.home, c.away, got, c.want)
		}
	}
	if got := ScoreStateLabel(intp(0), intp(1)); got != "trailing" {
		t.Fatalf("label = %s", got)
	}
}
