package api

import (
	"math"
	"testing"
)

func intPtr(v int) *int { return &v }

func TestParseMinute(t *testing.T) {
	tests := []struct {
		detail string
		want   *int
	}{
		{detail: "67'", want: intPtr(67)},
		{detail: "45'+2'", want: intPtr(45)},
		{detail: "HT", want: intPtr(45)},
		{detail: "90+4'", want: intPtr(90)},
		// A descriptive string must never be read as a minute.
		{detail: "Fri, November 13th at 12:00 PM EST", want: nil},
		{detail: "", want: nil},
		{detail: "FT", want: nil},
		{detail: "51 minutes", want: intPtr(51)},
	}
	for _, tc := range tests {
		got := parseMinute(tc.detail)
		switch {
		case got == nil && tc.want == nil:
		case got == nil || tc.want == nil:
			t.Fatalf("parseMinute(%q) = %v, want %v", tc.detail, ptrString(got), ptrString(tc.want))
		case *got != *tc.want:
			t.Fatalf("parseMinute(%q) = %d, want %d", tc.detail, *got, *tc.want)
		}
	}
}

func ptrString(v *int) string {
	if v == nil {
		return "nil"
	}
	return string(rune('0' + *v%10))
}

func nearly(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %.2f", label, want)
	}
	if math.Abs(*got-want) > 0.011 {
		t.Fatalf("%s = %.2f, want %.2f", label, *got, want)
	}
}

func TestApplyCornerMetrics(t *testing.T) {
	home, away := 5, 3
	// 8 corners by the 30th minute. With no team history the read blends the
	// neutral 9.5 prior, so it lands well below a straight 24 extrapolation.
	fast := liveCornerMatch{HomeCorners: &home, AwayCorners: &away, Minute: intPtr(30)}
	applyCornerMetrics(&fast, 10)
	if fast.TotalCorners == nil || *fast.TotalCorners != 8 {
		t.Fatalf("total = %v, want 8", fast.TotalCorners)
	}
	nearly(t, "projection", fast.ProjectedTotal, 16.75)
	if fast.PriorSource != "neutral" {
		t.Fatalf("prior source = %q, want neutral", fast.PriorSource)
	}
	if fast.Pace != "above" {
		t.Fatalf("pace = %q, want above", fast.Pace)
	}
	nearly(t, "pace line", fast.PaceLine, 14.5)

	lowHome, lowAway := 2, 1
	// 3 corners by the 60th minute is behind a line of 10.
	slow := liveCornerMatch{HomeCorners: &lowHome, AwayCorners: &lowAway, Minute: intPtr(60)}
	applyCornerMetrics(&slow, 10)
	if slow.Needed == nil || *slow.Needed != 7 {
		t.Fatalf("needed = %v, want 7", slow.Needed)
	}
	if slow.Pace != "below" {
		t.Fatalf("pace = %q, want below", slow.Pace)
	}
	nearly(t, "slow projection", slow.ProjectedTotal, 6.17)
	nearly(t, "slow pace line", slow.PaceLine, 7.5)

	// Both sides can qualify around a narrow range. Pace then uses the line
	// nearest the projection, not an arbitrary side.
	midHome, midAway := 3, 2
	mid := liveCornerMatch{HomeCorners: &midHome, AwayCorners: &midAway, Minute: intPtr(45)}
	applyCornerMetrics(&mid, 10)
	if mid.RecOverLine == nil || mid.RecUnderLine == nil {
		t.Fatalf("both sides should qualify: over=%v under=%v", mid.RecOverLine, mid.RecUnderLine)
	}
	nearly(t, "mid projection", mid.ProjectedTotal, 9.8)
	nearly(t, "pace line", mid.PaceLine, 10)
	if mid.Pace != "on_pace" {
		t.Fatalf("pace = %q, want on_pace", mid.Pace)
	}

	// The read now exists before the 15th, carried by the prior. It is still
	// labelled early so the card can say the sample is thin.
	early := liveCornerMatch{HomeCorners: intPtr(1), AwayCorners: intPtr(1), Minute: intPtr(8)}
	applyCornerMetrics(&early, 10)
	nearly(t, "early projection", early.ProjectedTotal, 12.24)
	if !early.EarlyPace {
		t.Fatal("an 8th-minute read must stay flagged early")
	}
	if early.ModelOver == nil {
		t.Fatal("an early read should still carry model chances")
	}

	// A zero count used to produce a 100% under on every line. The prior stops
	// that: a 24th-minute 0-0 reads as a low but real total.
	zeroHome, zeroAway := 0, 0
	zero := liveCornerMatch{HomeCorners: &zeroHome, AwayCorners: &zeroAway, Minute: intPtr(24)}
	applyCornerMetrics(&zero, 10)
	nearly(t, "zero projection", zero.ProjectedTotal, 5.28)
	if zero.ModelOver == nil {
		t.Fatal("zero count should now get a prior-backed read")
	}
	if chance := zero.ModelOver["4.5"]; chance >= 0.6 {
		t.Fatalf("over 4.5 = %.2f, want a sane chance, not a near-lock", chance)
	}

	// Team history replaces the neutral prior when it has a usable sample.
	homeForm := newBoardTeamForm()
	homeForm.Sample, homeForm.AvgTotal = 5, 12
	awayForm := newBoardTeamForm()
	awayForm.Sample, awayForm.AvgTotal = 4, 8
	withForm := liveCornerMatch{
		HomeCorners: &home, AwayCorners: &away, Minute: intPtr(30),
		HomeForm: homeForm, AwayForm: awayForm,
	}
	applyCornerMetrics(&withForm, 10)
	nearly(t, "prior total", withForm.PriorTotal, 10)
	if withForm.PriorSource != "team_form" {
		t.Fatalf("prior source = %q, want team_form", withForm.PriorSource)
	}
	nearly(t, "form projection", withForm.ProjectedTotal, 17)

	// A thin sample is not history yet; the neutral prior stays.
	thin := newBoardTeamForm()
	thin.Sample, thin.AvgTotal = 2, 20
	thinMatch := liveCornerMatch{
		HomeCorners: &home, AwayCorners: &away, Minute: intPtr(30),
		HomeForm: thin,
	}
	applyCornerMetrics(&thinMatch, 10)
	if thinMatch.PriorSource != "neutral" {
		t.Fatalf("prior source = %q, want neutral for a 2-match sample", thinMatch.PriorSource)
	}

	// Missing counts stay missing.
	missing := liveCornerMatch{Minute: intPtr(55)}
	applyCornerMetrics(&missing, 10)
	if missing.TotalCorners != nil || missing.ProjectedTotal != nil {
		t.Fatalf("missing data produced a value: %+v", missing)
	}
}
