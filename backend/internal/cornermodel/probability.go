// Package cornermodel holds the corner-count probability arithmetic shared by
// the live board and the paper-pick record, so a stored pick is scored with the
// exact same assumption the card showed.
package cornermodel

import "math"

// AtLeast returns P(X >= k) for X ~ Poisson(lambda).
func AtLeast(lambda float64, k int) float64 {
	if k <= 0 {
		return 1
	}
	if lambda <= 0 {
		return 0
	}
	cdf := 0.0
	term := math.Exp(-lambda)
	cdf += term
	for i := 1; i < k; i++ {
		term *= lambda / float64(i)
		cdf += term
	}
	if cdf >= 1 {
		return 0
	}
	return 1 - cdf
}

// OverProbability is the chance the match finishes above line, given the
// corners already counted, the minute they were counted at, and the frozen
// full-match projection. Remaining corners are the only random part, so the
// answer is P(Poisson(lambda) >= floor(line-total)+1).
func OverProbability(total, minute int, projected, line float64) float64 {
	remaining := 90 - minute
	if remaining < 0 {
		remaining = 0
	}
	if remaining > 90 {
		remaining = 90
	}
	lambda := projected / 90 * float64(remaining)
	need := int(math.Floor(line-float64(total))) + 1
	return AtLeast(lambda, need)
}
