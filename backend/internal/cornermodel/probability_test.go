package cornermodel

import (
	"math"
	"testing"
)

func TestAtLeast(t *testing.T) {
	if got := AtLeast(2, 0); got != 1 {
		t.Fatalf("k=0 = %v, want 1", got)
	}
	if got := AtLeast(0, 3); got != 0 {
		t.Fatalf("lambda=0 = %v, want 0", got)
	}
	// P(X >= 1) = 1 - e^-2
	want := 1 - math.Exp(-2)
	if got := AtLeast(2, 1); math.Abs(got-want) > 1e-12 {
		t.Fatalf("AtLeast(2,1) = %v, want %v", got, want)
	}
}

func TestOverProbability(t *testing.T) {
	// Half line already beaten: every future count stays above it.
	if got := OverProbability(9, 60, 12, 8.5); got != 1 {
		t.Fatalf("already over = %v, want 1", got)
	}
	// Integer line sat exactly: a push is possible, so over is strictly below 1.
	if got := OverProbability(10, 60, 10, 10); got >= 1 {
		t.Fatalf("level integer line = %v, want < 1", got)
	}
	// With no time left and the line above the total there is no way over.
	if got := OverProbability(4, 90, 20, 8.5); got != 0 {
		t.Fatalf("no time left = %v, want 0", got)
	}
	// A bigger projection must never lower the chance of going over.
	low := OverProbability(4, 45, 8, 9.5)
	high := OverProbability(4, 45, 14, 9.5)
	if !(high > low) {
		t.Fatalf("projection monotonicity: %v !> %v", high, low)
	}
}
