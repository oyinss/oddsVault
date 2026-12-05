package cornermodel

// Pair is one side's corner count for a period.
type Pair struct{ Home, Away int }

const (
	// SourceProvider means the pair came from period data the provider
	// published. SourceDerived means the other half was subtracted from a
	// verified full-time total.
	SourceProvider = "provider"
	SourceDerived  = "derived_from_verified_totals"

	PeriodVerified = "verified"
	PeriodConflict = "conflict"

	ReasonOK             = "ok"
	ReasonMissingPeriods = "missing_period_data"
	ReasonPeriodMismatch = "period_corner_mismatch"
)

// PeriodResolution is the verified or refused split of a full-time corner pair.
type PeriodResolution struct {
	First, Second *Pair
	FirstSource   string
	SecondSource  string
	Status        string
	Reason        string
}

// ResolvePeriods reconciles the halves against the full-time pair.
//
// A half is used exactly as published when it is present. When only one half
// is published and the full-time pair is verified, the other half is derived by
// subtraction and labelled. A published pair that does not add up is refused,
// never repaired: the halves are dropped and the fixture is marked so the data
// can be looked at.
func ResolvePeriods(fullTime Pair, first, second *Pair) PeriodResolution {
	out := PeriodResolution{Status: PeriodVerified, Reason: ReasonMissingPeriods}

	if first == nil && second == nil {
		return out
	}

	// Both halves published: they must reconcile with the full-time pair.
	if first != nil && second != nil {
		if first.Home+second.Home != fullTime.Home || first.Away+second.Away != fullTime.Away {
			return PeriodResolution{Status: PeriodConflict, Reason: ReasonPeriodMismatch}
		}
		out.First = first
		out.Second = second
		out.FirstSource = SourceProvider
		out.SecondSource = SourceProvider
		out.Reason = ReasonOK
		return out
	}

	// One half published: subtract it from the full-time pair.
	given, givenSource, missingFirst := first, SourceProvider, false
	if given == nil {
		given, givenSource, missingFirst = second, SourceProvider, true
	}
	derived := Pair{
		Home: fullTime.Home - given.Home,
		Away: fullTime.Away - given.Away,
	}
	if derived.Home < 0 || derived.Away < 0 {
		return PeriodResolution{Status: PeriodConflict, Reason: ReasonPeriodMismatch}
	}
	if missingFirst {
		out.First = &derived
		out.FirstSource = SourceDerived
		out.Second = given
		out.SecondSource = givenSource
	} else {
		out.First = given
		out.FirstSource = givenSource
		out.Second = &derived
		out.SecondSource = SourceDerived
	}
	out.Reason = ReasonOK
	return out
}
