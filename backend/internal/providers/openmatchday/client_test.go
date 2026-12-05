package openmatchday

import "testing"

func TestParseResults(t *testing.T) {
	body := []byte(`gw,date,time,home,away,ft_home,ft_away,ft_result,ht_home,ht_away,ht_result,home_corners,away_corners,home_corners_1h,away_corners_1h,home_corners_2h,away_corners_2h,source
12,2026-11-15,16:00,Tondela,Farense,2,0,H,1,0,H,1,7,1,3,0,4,fd.co.uk
12,2026-11-16,16:00,Home,Away,1,1,D,,,,,,,,,,espn
`)
	rows, err := ParseResults(body, "primeira-liga", "Primeira Liga", "2627", "https://example.test/results.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows %d", len(rows))
	}
	first := rows[0]
	if first.FullTime == nil || first.FullTime.Home != 1 || first.FullTime.Away != 7 {
		t.Fatalf("full time %+v", first.FullTime)
	}
	if first.FirstHalf == nil || first.FirstHalf.Away != 3 {
		t.Fatalf("first half %+v", first.FirstHalf)
	}
	if first.SecondHalf == nil || first.SecondHalf.Away != 4 {
		t.Fatalf("second half %+v", first.SecondHalf)
	}
	if first.Upstream != "fd.co.uk" {
		t.Fatalf("upstream %q", first.Upstream)
	}
	second := rows[1]
	if second.FullTime != nil || second.FirstHalf != nil {
		t.Fatal("blank stats must stay missing")
	}
}

func TestParseResultsDropsBadHalves(t *testing.T) {
	body := []byte(`date,home,away,home_corners,away_corners,home_corners_1h,away_corners_1h,home_corners_2h,away_corners_2h
2026-11-15,Home,Away,1,7,1,3,2,4
`)
	rows, err := ParseResults(body, "x", "X", "2627", "u")
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].FirstHalf != nil || rows[0].SecondHalf != nil {
		t.Fatal("halves that do not add up must be dropped")
	}
}
