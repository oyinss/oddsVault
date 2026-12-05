package onexbet

import "testing"

func TestNormalizeScore(t *testing.T) {
	zero, one := 0, 1
	cases := []struct {
		name       string
		home, away *int
		live       bool
		wantHome   *int
		wantAway   *int
	}{
		{"live 0-0 omitted", nil, nil, true, &zero, &zero},
		{"scheduled unknown", nil, nil, false, nil, nil},
		{"home scored", &one, nil, true, &one, &zero},
		{"away scored", nil, &one, true, &zero, &one},
		{"published 2-1", intPtr(2), &one, true, intPtr(2), &one},
	}
	for _, tc := range cases {
		home, away := normalizeScore(tc.home, tc.away, tc.live)
		if !sameInt(home, tc.wantHome) || !sameInt(away, tc.wantAway) {
			t.Fatalf("%s: got %v-%v", tc.name, deref(home), deref(away))
		}
	}
}

func intPtr(v int) *int { return &v }
func deref(v *int) any {
	if v == nil {
		return "nil"
	}
	return *v
}
func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
