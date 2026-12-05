package api

import "testing"

func TestCalibrationBucket(t *testing.T) {
	cases := []struct {
		probability float64
		want        string
	}{
		{0.2, "<50%"},
		{0.5, "50-54.9%"},
		{0.549, "50-54.9%"},
		{0.55, "55-59.9%"},
		{0.62, "60-64.9%"},
		{0.699, "65-69.9%"},
		{0.7, "70-74.9%"},
		{0.77, "75-79.9%"},
		{0.8, "80%+"},
		{0.99, "80%+"},
	}
	for _, c := range cases {
		if got := calibrationBucket(c.probability); got != c.want {
			t.Fatalf("bucket(%v) = %q, want %q", c.probability, got, c.want)
		}
	}
}

func TestScoreState(t *testing.T) {
	yes, no := true, false
	if got := scoreState(&yes, &no, &no); got == nil || *got != "leading" {
		t.Fatalf("leading = %v", got)
	}
	if got := scoreState(&no, &yes, &no); got == nil || *got != "drawing" {
		t.Fatalf("drawing = %v", got)
	}
	if got := scoreState(&no, &no, &yes); got == nil || *got != "trailing" {
		t.Fatalf("trailing = %v", got)
	}
	if got := scoreState(nil, nil, nil); got != nil {
		t.Fatalf("missing score = %v, want nil", *got)
	}
}

func TestPeriodAt(t *testing.T) {
	value := func(v int) *int { return &v }
	cases := []struct {
		minute *int
		want   string
	}{
		{nil, ""},
		{value(0), "pre_match"},
		{value(25), "first_half"},
		{value(45), "first_half"},
		{value(46), "second_half"},
		{value(90), "second_half"},
		{value(95), "extra_time"},
	}
	for _, c := range cases {
		got := periodAt(c.minute)
		if c.want == "" {
			if got != nil {
				t.Fatalf("minute %v = %v, want nil", c.minute, *got)
			}
			continue
		}
		if got == nil || *got != c.want {
			t.Fatalf("minute %v = %v, want %s", c.minute, got, c.want)
		}
	}
}
