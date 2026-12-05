package cornermodel

import "testing"

func pair(h, a int) *Pair { return &Pair{Home: h, Away: a} }

func TestResolvePeriods(t *testing.T) {
	ft := Pair{Home: 6, Away: 7}

	t.Run("no period data stays missing", func(t *testing.T) {
		got := ResolvePeriods(ft, nil, nil)
		if got.Status != PeriodVerified || got.Reason != ReasonMissingPeriods {
			t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
		}
		if got.First != nil || got.Second != nil {
			t.Fatal("invented a period pair")
		}
	})

	t.Run("both halves reconcile", func(t *testing.T) {
		got := ResolvePeriods(ft, pair(2, 3), pair(4, 4))
		if got.Status != PeriodVerified || got.Reason != ReasonOK {
			t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
		}
		if *got.First != (Pair{2, 3}) || *got.Second != (Pair{4, 4}) {
			t.Fatalf("pairs %v %v", got.First, got.Second)
		}
		if got.FirstSource != SourceProvider || got.SecondSource != SourceProvider {
			t.Fatal("sources not marked as provider")
		}
	})

	t.Run("second half derived from first", func(t *testing.T) {
		got := ResolvePeriods(ft, pair(2, 3), nil)
		if got.Status != PeriodVerified || got.Reason != ReasonOK {
			t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
		}
		if *got.Second != (Pair{4, 4}) {
			t.Fatalf("derived %v", got.Second)
		}
		if got.SecondSource != SourceDerived || got.FirstSource != SourceProvider {
			t.Fatal("derived half not labelled")
		}
	})

	t.Run("first half derived from second", func(t *testing.T) {
		got := ResolvePeriods(ft, nil, pair(4, 4))
		if *got.First != (Pair{2, 3}) || got.FirstSource != SourceDerived {
			t.Fatalf("derived %v source %s", got.First, got.FirstSource)
		}
	})

	t.Run("mismatch is refused", func(t *testing.T) {
		got := ResolvePeriods(ft, pair(2, 3), pair(4, 5))
		if got.Status != PeriodConflict || got.Reason != ReasonPeriodMismatch {
			t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
		}
		if got.First != nil || got.Second != nil {
			t.Fatal("kept contradictory halves")
		}
	})

	t.Run("negative derivation is refused", func(t *testing.T) {
		got := ResolvePeriods(Pair{Home: 1, Away: 9}, pair(3, 4), nil)
		if got.Status != PeriodConflict || got.Reason != ReasonPeriodMismatch {
			t.Fatalf("status=%s reason=%s", got.Status, got.Reason)
		}
		if got.Second != nil {
			t.Fatal("kept an impossible half")
		}
	})
}
