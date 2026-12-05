package providers

import (
	"testing"
	"time"
)

func TestDecodeCornerEvidence(t *testing.T) {
	body := []byte(`{
		"provider":"open-matchday","provider_event_id":"om:2627:2026-11-15:a:b",
		"source_url":"https://example.test/results.csv","date":"2026-11-15",
		"home":"Home","away":"Away",
		"full_time_home_score":2,"full_time_away_score":0,
		"full_time_corners":{"home":1,"away":7},
		"first_half_corners":{"home":1,"away":3},
		"second_half_corners":{"home":0,"away":4}
	}`)
	final, err := DecodeCornerEvidence(body)
	if err != nil {
		t.Fatal(err)
	}
	if final.HomeCorners != 1 || final.AwayCorners != 7 {
		t.Fatalf("full time %+v", final)
	}
	if !final.DateOnly {
		t.Fatal("historical evidence must be date-only")
	}
	if final.FirstHalf == nil || final.SecondHalf == nil {
		t.Fatal("consistent halves were dropped")
	}
	if final.FirstHalf.Home != 1 || final.SecondHalf.Away != 4 {
		t.Fatalf("halves %+v %+v", final.FirstHalf, final.SecondHalf)
	}
}

func TestDecodeCornerEvidenceDropsInconsistentHalves(t *testing.T) {
	body := []byte(`{
		"provider":"open-matchday","provider_event_id":"x","date":"2026-11-15",
		"home":"Home","away":"Away",
		"full_time_corners":{"home":1,"away":7},
		"first_half_corners":{"home":1,"away":3},
		"second_half_corners":{"home":2,"away":4}
	}`)
	final, err := DecodeCornerEvidence(body)
	if err != nil {
		t.Fatal(err)
	}
	if final.FirstHalf != nil || final.SecondHalf != nil {
		t.Fatal("inconsistent halves must not be published")
	}
}

func TestDecodeCornerEvidenceRequiresFullTime(t *testing.T) {
	body := []byte(`{"provider":"open-matchday","provider_event_id":"x","date":"2026-11-15","home":"H","away":"A","first_half_corners":{"home":1,"away":2}}`)
	if _, err := DecodeCornerEvidence(body); err == nil {
		t.Fatal("halves alone must not settle a full-time pick")
	}
}

func TestHalvesConflict(t *testing.T) {
	ft := CornerPair{Home: 5, Away: 4}
	a := FinalCorners{HomeCorners: 5, AwayCorners: 4,
		FirstHalf: &CornerPair{Home: 2, Away: 1}, SecondHalf: &CornerPair{Home: 3, Away: 3}}
	b := FinalCorners{HomeCorners: 5, AwayCorners: 4,
		FirstHalf: &CornerPair{Home: 1, Away: 2}, SecondHalf: &CornerPair{Home: 4, Away: 2}}
	if !HalvesConflict(a, b) {
		t.Fatal("disagreeing halves not detected")
	}
	b.FirstHalf = &CornerPair{Home: 2, Away: 1}
	b.SecondHalf = &CornerPair{Home: 3, Away: 3}
	if HalvesConflict(a, b) {
		t.Fatal("agreeing halves flagged")
	}
	_ = ft
}

func TestEvidenceDateParses(t *testing.T) {
	body := []byte(`{"provider":"football-data","provider_event_id":"fd:x","date":"2026-11-15","home":"H","away":"A","full_time_corners":{"home":3,"away":5}}`)
	final, err := DecodeCornerEvidence(body)
	if err != nil {
		t.Fatal(err)
	}
	if final.Kickoff != time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("kickoff %s", final.Kickoff)
	}
}
