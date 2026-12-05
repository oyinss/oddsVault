package fotmob

import "testing"

func TestDecodeObservation(t *testing.T) {
	body := []byte(`{
		"general":{"started":true,"finished":false},
		"header":{"status":{"reason":{"short":"2H"}}},
		"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[
			{"title":"Ball possession","stats":["55%","45%"]},
			{"title":"Total shots","stats":[9,4]},
			{"title":"Shots on target","stats":[4,1]},
			{"title":"Corners","stats":[5,2]},
			{"title":"Big chances","stats":[2,0]},
			{"title":"Dangerous attacks","stats":[31,18]},
			{"title":"Expected goals (xG)","stats":["1.24","0.41"]}
		]}]}}}}}`)
	obs, err := DecodeObservation(body)
	if err != nil {
		t.Fatal(err)
	}
	if obs.Status != "live" || obs.Period != "second_half" {
		t.Fatalf("status=%s period=%s", obs.Status, obs.Period)
	}
	home := obs.Home
	if home.Possession == nil || *home.Possession != 55 {
		t.Fatalf("possession %v", home.Possession)
	}
	if home.Shots == nil || *home.Shots != 9 || home.ShotsOnTarget == nil || *home.ShotsOnTarget != 4 {
		t.Fatalf("shots %v %v", home.Shots, home.ShotsOnTarget)
	}
	if home.Corners == nil || *home.Corners != 5 {
		t.Fatalf("corners %v", home.Corners)
	}
	if home.DangerousAttacks == nil || *home.DangerousAttacks != 31 {
		t.Fatalf("dangerous attacks %v", home.DangerousAttacks)
	}
	if home.XG == nil || *home.XG != 1.24 {
		t.Fatalf("xg %v", home.XG)
	}
	for _, missing := range home.Missing {
		if missing == "possession" || missing == "shots" || missing == "corners" {
			t.Fatalf("%s published but listed missing", missing)
		}
	}
	if len(home.Missing) != 4 { // attacks, passes, yellow and red cards
		t.Fatalf("missing %v", home.Missing)
	}
}

func TestDecodeObservationMissingStaysMissing(t *testing.T) {
	body := []byte(`{
		"general":{"started":true,"finished":false},
		"header":{"status":{"reason":{"short":"1H"}}},
		"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[
			{"title":"Ball possession","stats":["50%","50%"]},
			{"title":"Corners","stats":[1,0]}
		]}]}}}}}`)
	obs, err := DecodeObservation(body)
	if err != nil {
		t.Fatal(err)
	}
	if obs.Home.Shots != nil || obs.Home.XG != nil {
		t.Fatal("absent statistics must stay nil")
	}
	found := false
	for _, field := range obs.Home.Missing {
		if field == "shots" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing list %v", obs.Home.Missing)
	}
}

func TestDecodeObservationNoStats(t *testing.T) {
	obs, err := DecodeObservation([]byte(`{"general":{"started":false},"content":{"stats":{"Periods":{}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if obs.Status != "scheduled" {
		t.Fatalf("status %s", obs.Status)
	}
	if obs.Home.Possession != nil || len(obs.Home.Missing) == 0 {
		t.Fatal("no payload must read as fully missing")
	}
}

func TestDecodeObservationLiveClock(t *testing.T) {
	body := []byte(`{
		"general":{"started":true,"finished":false},
		"header":{"status":{"reason":{"short":""},"liveTime":{"short":"43’","long":"42:48","basePeriod":45}}},
		"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[{"title":"Corners","stats":[3,1]}]}]}}}}}`)
	obs, err := DecodeObservation(body)
	if err != nil {
		t.Fatal(err)
	}
	if obs.Minute == nil || *obs.Minute != 43 {
		t.Fatalf("minute %v", obs.Minute)
	}
	if obs.Period != "first_half" {
		t.Fatalf("period %q", obs.Period)
	}
}
