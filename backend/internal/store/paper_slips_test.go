package store

import "testing"

func TestCombinedSlipOdds(t *testing.T) {
	legs := []PaperSlipLegInput{
		{Odds: 1.52}, {Odds: 1.83},
	}
	got, err := CombinedSlipOdds(legs)
	if err != nil {
		t.Fatalf("CombinedSlipOdds: %v", err)
	}
	if got != 2.7816 {
		t.Fatalf("combined odds = %v, want 2.7816", got)
	}
}

func TestCombinedSlipOddsRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		legs []PaperSlipLegInput
	}{
		{"one leg", []PaperSlipLegInput{{Odds: 1.5}}},
		{"six legs", []PaperSlipLegInput{{Odds: 1.5}, {Odds: 1.5}, {Odds: 1.5}, {Odds: 1.5}, {Odds: 1.5}, {Odds: 1.5}}},
		{"bad price", []PaperSlipLegInput{{Odds: 1.5}, {Odds: 1}}},
		{"implausible product", []PaperSlipLegInput{{Odds: 1000}, {Odds: 1000}, {Odds: 1000}, {Odds: 1000}, {Odds: 1000}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := CombinedSlipOdds(tc.legs); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestGradeSlipLeg(t *testing.T) {
	cases := []struct {
		name  string
		side  string
		line  float64
		total int
		want  string
	}{
		{"over hit", "over", 9.5, 12, "won"},
		{"over miss", "over", 9.5, 8, "lost"},
		{"under hit", "under", 9.5, 7, "won"},
		{"under miss", "under", 9.5, 11, "lost"},
		{"whole line push", "under", 9.0, 9, "push"},
		{"whole line push", "over", 10, 10, "push"},
		{"reported zero is a real result", "under", 7.5, 0, "won"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := GradeSlipLeg(tc.side, tc.line, tc.total); got != tc.want {
				t.Fatalf("GradeSlipLeg(%s, %v, %d) = %s, want %s", tc.side, tc.line, tc.total, got, tc.want)
			}
		})
	}
}

func TestAggregateSlipStatus(t *testing.T) {
	cases := []struct {
		name string
		legs []string
		want string
	}{
		{"all won", []string{"won", "won"}, "won"},
		{"one leg loses the slip", []string{"won", "lost"}, "lost"},
		{"two losses", []string{"lost", "lost"}, "lost"},
		{"push counts as 1.00", []string{"won", "push"}, "won"},
		{"void counts as 1.00", []string{"won", "void"}, "won"},
		{"all push", []string{"push", "push"}, "push"},
		{"all void", []string{"void", "void"}, "void"},
		{"open leg keeps it pending", []string{"won", "pending"}, "pending"},
		{"missing data keeps it open", []string{"won", "needs_data"}, "needs_data"},
		{"a loss outranks missing data", []string{"lost", "needs_data"}, "lost"},
		{"pending outranks missing data", []string{"pending", "needs_data"}, "pending"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AggregateSlipStatus(tc.legs); got != tc.want {
				t.Fatalf("AggregateSlipStatus(%v) = %s, want %s", tc.legs, got, tc.want)
			}
		})
	}
}
