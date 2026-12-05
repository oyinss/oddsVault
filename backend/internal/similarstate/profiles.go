package similarstate

import "fmt"

// Method is how one feature is compared.
type Method string

const (
	// MethodExact requires equality.
	MethodExact Method = "exact"
	// MethodRange accepts a numeric distance up to Tolerance and scores the
	// closeness linearly: 1 at an exact match, 0 at the tolerance edge.
	MethodRange Method = "numeric_range"
)

// Feature is one dimension of a similarity profile. Required features both gate
// the candidate set and contribute to the score; optional features contribute
// only when both sides have the value.
type Feature struct {
	Key       string  `json:"key"`
	Method    Method  `json:"method"`
	Tolerance float64 `json:"tolerance"`
	Weight    float64 `json:"weight"`
	Required  bool    `json:"required"`
}

// Profile is a named, versioned similarity definition.
type Profile struct {
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Description string    `json:"description"`
	Features    []Feature `json:"features"`
}

// Side is always a gate, not a weighted feature: an over pick is never compared
// with an under pick.
const (
	DefaultProfileName = "corner_similarity_v1"
	StrictProfileName  = "corner_similarity_strict_v1"
	BroadProfileName   = "corner_similarity_broad_v1"
)

var profiles = map[string]Profile{
	DefaultProfileName: {
		Name:        DefaultProfileName,
		Version:     "1",
		Description: "Balanced cohort: five minutes, one corner, one line, 10 percentage points.",
		Features: []Feature{
			{Key: "score_state", Method: MethodExact, Weight: 2, Required: true},
			{Key: "match_minute", Method: MethodRange, Tolerance: 5, Weight: 2, Required: true},
			{Key: "total_corners", Method: MethodRange, Tolerance: 1, Weight: 3, Required: true},
			{Key: "selected_line", Method: MethodRange, Tolerance: 1.0, Weight: 2, Required: true},
			{Key: "projection", Method: MethodRange, Tolerance: 1.5, Weight: 2},
			{Key: "model_probability", Method: MethodRange, Tolerance: 0.10, Weight: 1},
		},
	},
	StrictProfileName: {
		Name:        StrictProfileName,
		Version:     "1",
		Description: "Tight cohort: three minutes, exact corners, half a line, five points.",
		Features: []Feature{
			{Key: "score_state", Method: MethodExact, Weight: 2, Required: true},
			{Key: "match_minute", Method: MethodRange, Tolerance: 3, Weight: 2, Required: true},
			{Key: "total_corners", Method: MethodRange, Tolerance: 0, Weight: 3, Required: true},
			{Key: "selected_line", Method: MethodRange, Tolerance: 0.5, Weight: 2, Required: true},
			{Key: "projection", Method: MethodRange, Tolerance: 1.0, Weight: 2, Required: true},
			{Key: "model_probability", Method: MethodRange, Tolerance: 0.05, Weight: 1, Required: true},
			{Key: "competition", Method: MethodExact, Weight: 1},
		},
	},
	BroadProfileName: {
		Name:        BroadProfileName,
		Version:     "1",
		Description: "Wider cohort: ten minutes, two corners, 1.5 lines, 20 points.",
		Features: []Feature{
			{Key: "score_state", Method: MethodExact, Weight: 1},
			{Key: "match_minute", Method: MethodRange, Tolerance: 10, Weight: 1, Required: true},
			{Key: "total_corners", Method: MethodRange, Tolerance: 2, Weight: 2, Required: true},
			{Key: "selected_line", Method: MethodRange, Tolerance: 1.5, Weight: 1, Required: true},
			{Key: "projection", Method: MethodRange, Tolerance: 2.5, Weight: 1},
			{Key: "model_probability", Method: MethodRange, Tolerance: 0.20, Weight: 1},
		},
	},
}

// ProfileByName returns a copy, so a caller can override tolerances without
// mutating the registry.
func ProfileByName(name string) (Profile, error) {
	if name == "" {
		name = DefaultProfileName
	}
	profile, ok := profiles[name]
	if !ok {
		return Profile{}, fmt.Errorf("unknown similarity profile %q", name)
	}
	copied := profile
	copied.Features = append([]Feature(nil), profile.Features...)
	return copied, nil
}

// Profiles lists every registered profile for the API response.
func Profiles() []Profile {
	out := make([]Profile, 0, len(profiles))
	for _, name := range []string{DefaultProfileName, StrictProfileName, BroadProfileName} {
		profile := profiles[name]
		profile.Features = append([]Feature(nil), profile.Features...)
		out = append(out, profile)
	}
	return out
}

// Override replaces the tolerance of one feature when the request supplied one.
func (p *Profile) Override(key string, tolerance float64) {
	for index := range p.Features {
		if p.Features[index].Key == key {
			p.Features[index].Tolerance = tolerance
			return
		}
	}
	p.Features = append(p.Features, Feature{
		Key:       key,
		Method:    MethodRange,
		Tolerance: tolerance,
		Weight:    1,
		Required:  true,
	})
}
