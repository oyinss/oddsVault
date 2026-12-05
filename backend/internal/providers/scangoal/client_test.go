package scangoal

import (
	"strings"
	"testing"
)

const matchPage = `<script type="application/ld+json">{"@graph":[{"@type":"SportsEvent","url":"https://scangoal.ru/match/real-kashmir-vs-dempo-sc-20261123","startDate":"2026-11-23T13:00:00Z","name":"Real Kashmir 3:1 Dempo SC","description":"Football match Real Kashmir vs Dempo SC in I-League on 2026-11-23. Final score: Real Kashmir 3-1 Dempo SC.","homeTeam":{"name":"Real Kashmir"},"awayTeam":{"name":"Dempo SC"},"organizer":{"name":"I-League"}}]}</script>
<div class='stat-bar-row'><span class='sb-val-h'>12</span><span class='sb-lbl'>Shots on target</span><span class='sb-val-a'>8</span></div>
<div class='sgc-row'><div class='sgc-b'></div><span class='sgc-sv sgc-sv-h'>4</span><span class='sgc-sl'>Угловые</span><span class='sgc-sv sgc-sv-a'>10</span></div>
<div class='stat-bar-row'><span class='sb-val-h'>4</span><span class='sb-lbl'>Corners</span><span class='sb-val-a'>10</span></div>`

func TestDecodeMatchPage(t *testing.T) {
	f, err := DecodeFinalCorners([]byte(matchPage))
	if err != nil {
		t.Fatalf("decode match page: %v", err)
	}
	if f.ID != "real-kashmir-vs-dempo-sc-20261123" || f.HomeCorners != 4 || f.AwayCorners != 10 {
		t.Fatalf("wrong fixture or pair: %+v", f)
	}
	if f.FullTimeHomeScore == nil || *f.FullTimeHomeScore != 3 || *f.FullTimeAwayScore != 1 {
		t.Fatalf("wrong final score: %+v", f)
	}
	if f.Competition != "I-League" {
		t.Fatalf("wrong competition: %q", f.Competition)
	}
}

// withoutScore removes both places a final result is published.
var withoutScore = strings.NewReplacer(
	"Real Kashmir 3:1 Dempo SC", "Real Kashmir vs Dempo SC",
	"Final score: Real Kashmir 3-1 Dempo SC.", "",
).Replace(matchPage)

func TestDecodeMatchPageRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"no final score", withoutScore},
		{"live page", withoutScore},
		{"disagreeing rows", strings.Replace(matchPage, "<span class='sb-val-a'>10</span>", "<span class='sb-val-a'>11</span>", 1)},
		{"no corners", strings.NewReplacer("Corners", "Shots", "Угловые", "Подачи").Replace(matchPage)},
		{"other host", strings.Replace(matchPage, "scangoal.ru", "example.com", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if f, err := DecodeFinalCorners([]byte(tc.body)); err == nil {
				body := tc.body
				_ = body
				t.Fatalf("expected refusal, got %+v", f)
			}
		})
	}
}

func TestDecodeMatchIdentityWithoutCorners(t *testing.T) {
	body := strings.NewReplacer("Corners", "Shots", "Угловые", "Подачи").Replace(matchPage)
	f, err := DecodeMatchIdentity([]byte(body))
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	if f.Home != "Real Kashmir" || f.Away != "Dempo SC" || f.Kickoff.IsZero() {
		t.Fatalf("wrong identity: %+v", f)
	}
}

// A finished match page can still embed the live row from the board for the
// same fixture. The published final score outranks that stale row.
const staleLiveRow = `<script type="application/ld+json">{"@graph":[{"@type":"SportsEvent","url":"https://scangoal.ru/match/legia-u19-vs-nova-u19-20261125","startDate":"2026-11-25T11:00:00Z","name":"Legia U19 1:0 Nova U19","description":"Football match Legia U19 vs Nova U19. Final score: Legia U19 1-0 Nova U19.","homeTeam":{"name":"Legia U19"},"awayTeam":{"name":"Nova U19"},"organizer":{"name":"Youth League"}}]}</script>
<table><tr data-slug='legia-u19-vs-nova-u19-20261125' data-status='LIVE'><td>91'</td></tr></table>
<div class='stat-bar-row'><span class='sb-val-h'>10</span><span class='sb-lbl'>Corners</span><span class='sb-val-a'>2</span></div>`

func TestDecodeFinalCornersStaleLiveRow(t *testing.T) {
	f, err := DecodeFinalCorners([]byte(staleLiveRow))
	if err != nil {
		t.Fatalf("finished page with a live row: %v", err)
	}
	if f.HomeCorners != 10 || f.AwayCorners != 2 {
		t.Fatalf("wrong pair: %+v", f)
	}
}

func TestDecodePeriodCorners(t *testing.T) {
	body := []byte(`<div class='ms-period-panels'>
<div class='ms-period-panel ms-panel-1h'>
<div class='ms-row'><div class='ms-bar'></div><span class='ms-val-h'>0</span><span class='ms-lbl'><span class='ms-icon'></span><a class="gl-link" href="/glossary/corners-betting">Угловые</a></span><span class='ms-val-a'>2</span></div></div>
<div class='ms-period-panel ms-panel-2h'>
<div class='ms-row'><div class='ms-bar'></div><span class='ms-val-h'>1</span><span class='ms-lbl'><span class='ms-icon'></span><a class="gl-link" href="/glossary/corners-betting">Угловые</a></span><span class='ms-val-a'>5</span></div></div>
</div>`)
	first, second := decodePeriodCorners(body)
	if first == nil || first.Home != 0 || first.Away != 2 {
		t.Fatalf("first half %+v", first)
	}
	if second == nil || second.Home != 1 || second.Away != 5 {
		t.Fatalf("second half %+v", second)
	}
}

func TestDecodePeriodCornersMissing(t *testing.T) {
	if first, second := decodePeriodCorners([]byte(`<html></html>`)); first != nil || second != nil {
		t.Fatal("missing panels must stay nil")
	}
}
