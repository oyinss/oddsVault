package onexbet

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

type priceResponses struct {
	responses map[string]providers.Result
	requested []string
}

func (f *priceResponses) Get(_ context.Context, req providers.Request) (providers.Result, error) {
	u, _ := url.Parse(req.URL)
	id := u.Query().Get("id")
	f.requested = append(f.requested, id)
	if response, ok := f.responses[id]; ok {
		return response, nil
	}
	return providers.Result{}, fmt.Errorf("unexpected price request %s", id)
}

func TestFetchReferencedCornerMarket(t *testing.T) {
	at := time.Now().UTC()
	parent := `{"Success":true,"Value":{"I":123,"GE":[{"G":4,"E":[[{"G":4,"T":9,"P":2.5,"C":9.9}]]}],"SG":[{"I":124,"MG":123,"TI":2,"TG":"Corners","PN":""},{"I":125,"MG":123,"TI":2,"TG":"Corners","P":1,"PN":"1st half"}]}}`
	child := `{"Success":true,"Value":{"I":124,"MG":123,"TI":2,"TG":"Corners","PN":"","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":9.5,"C":1.208}],[{"G":4,"T":10,"P":9.5,"C":4.48}]]}]}}`
	fake := &priceResponses{responses: map[string]providers.Result{
		"123": {Body: []byte(parent), FetchedAt: at},
		"124": {Body: []byte(child), FetchedAt: at.Add(-20 * time.Second), FromCache: true},
	}}
	got, err := (&Client{http: fake}).FetchCornerOdds(context.Background(), "123")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(fake.requested) != "[123 124]" || got.ProviderEventID != "123" || got.Status != "available" || len(got.Quotes) != 2 {
		t.Fatalf("requests=%v capture=%+v", fake.requested, got)
	}
	if !got.CapturedAt.Equal(at.Add(-20*time.Second)) || got.Quotes[0].Line != 9.5 || *got.Quotes[0].Decimal != 1.208 || got.Quotes[1].Side != "under" {
		t.Fatalf("wrong observation or market: %+v", got)
	}
}

func TestReferencedCornerMarketFailsClosed(t *testing.T) {
	for _, tc := range []struct{ name, child string }{
		{"fetch failure", ""},
		{"wrong id", `{"Success":true,"Value":{"I":999,"MG":123,"TI":2,"TG":"Corners"}}`},
		{"wrong parent", `{"Success":true,"Value":{"I":124,"MG":999,"TI":2,"TG":"Corners"}}`},
		{"wrong market", `{"Success":true,"Value":{"I":124,"MG":123,"TI":8,"TG":"Yellow Cards"}}`},
		{"period market", `{"Success":true,"Value":{"I":124,"MG":123,"TI":2,"TG":"Corners","P":1,"PN":"1st half"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &priceResponses{responses: map[string]providers.Result{
				"123": {Body: []byte(`{"Success":true,"Value":{"I":123,"SG":[{"I":124,"MG":123,"TI":2,"TG":"Corners"}]}}`), FetchedAt: time.Now()},
			}}
			if tc.child != "" {
				fake.responses["124"] = providers.Result{Body: []byte(tc.child), FetchedAt: time.Now()}
			}
			if _, err := (&Client{http: fake}).FetchCornerOdds(context.Background(), "123"); err == nil {
				t.Fatal("unverified child must fail")
			}
		})
	}
}

func TestReferencedCornerSuspensionAndEmbeddedPrices(t *testing.T) {
	for _, referenced := range []bool{false, true} {
		t.Run(fmt.Sprint(referenced), func(t *testing.T) {
			sub := priceEvent{ID: 124, ParentID: 123, TypeID: 2, Label: "Corners", Blocked: true}
			line, price := 9.5, 1.9
			child := sub
			child.Blocked = false
			child.Groups = []priceGroup{{ID: 4, Rows: [][]priceSelection{{{Group: 4, Type: 9, Line: &line, Decimal: &price}}}}}
			if !referenced {
				sub.Groups = child.Groups
			}
			parentBody, _ := json.Marshal(priceDocument{Success: true, Value: &priceEvent{ID: 123, SubGames: []priceEvent{sub}}})
			childBody, _ := json.Marshal(priceDocument{Success: true, Value: &child})
			fake := &priceResponses{responses: map[string]providers.Result{"123": {Body: parentBody, FetchedAt: time.Now()}, "124": {Body: childBody, FetchedAt: time.Now()}}}
			got, err := (&Client{http: fake}).FetchCornerOdds(context.Background(), "123")
			if err != nil || got.Status != "suspended" || len(got.Quotes) != 1 || got.Quotes[0].Decimal != nil {
				t.Fatalf("capture=%+v err=%v", got, err)
			}
			if !referenced && len(fake.requested) != 1 {
				t.Fatal("embedded market should not require another request")
			}
		})
	}
}

// Fixtures are confined to tests; no synthetic offers enter a running database.
func TestCornerMarketBoundary(t *testing.T) {
	at := time.Date(2026, 11, 20, 19, 0, 0, 0, time.UTC)
	body := []byte(`{"Success":true,"Value":{"I":123,"GE":[{"G":4,"E":[[{"G":4,"T":9,"P":2.5,"C":9.9}]]}],"SG":[
	 {"I":124,"MG":123,"TI":2,"TG":"Corners","PN":"","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":9.5,"C":2.13}],[{"G":4,"T":10,"P":9.5,"C":1.665}]]},{"G":3,"E":[]}]},
	 {"I":125,"MG":123,"TI":2,"TG":"Corners","P":1,"PN":"1st half","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":4.5,"C":4.4}]]}]},
	 {"I":126,"MG":123,"TI":52,"TG":"Players' stats","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":1.5,"C":6.6}]]}]},
	 {"I":127,"MG":999,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":8.5,"C":7.7}]]}]}
	]}}`)
	got, err := decodeCornerOdds(body, 123, at)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "available" || len(got.Quotes) != 2 || got.Unmapped != 1 || !got.CapturedAt.Equal(at) {
		t.Fatalf("unexpected capture: %+v", got)
	}
	for i, q := range got.Quotes {
		if q.Line != 9.5 || q.Decimal == nil || q.Status != "available" {
			t.Fatalf("unexpected quote: %+v", q)
		}
		if i == 0 && (q.Side != "over" || *q.Decimal != 2.13) {
			t.Fatalf("over mapping: %+v", q)
		}
		if i == 1 && (q.Side != "under" || *q.Decimal != 1.665) {
			t.Fatalf("under mapping: %+v", q)
		}
	}
}

func TestCornerOddsMissingSuspendedAndInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, body, status string
		quotes             int
		wantErr            bool
	}{
		{"missing corners", `{"Success":true,"Value":{"I":123}}`, "unavailable", 0, false},
		{"empty totals", `{"Success":true,"Value":{"I":123,"SG":[{"MG":123,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[]}]}]}}`, "unavailable", 0, false},
		{"blocked event", `{"Success":true,"Value":{"I":123,"B":true,"SG":[{"MG":123,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":9.5,"C":1.9}]]}]}]}}`, "suspended", 1, false},
		{"blocked quote", `{"Success":true,"Value":{"I":123,"SG":[{"MG":123,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":9.5,"B":true,"C":1.9}]]}]}]}}`, "suspended", 1, false},
		{"zero price", `{"Success":true,"Value":{"I":123,"SG":[{"MG":123,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[[{"G":4,"T":9,"P":9.5,"C":0}]]}]}]}}`, "unavailable", 1, false},
		{"unknown selection", `{"Success":true,"Value":{"I":123,"SG":[{"MG":123,"TI":2,"TG":"Corners","GE":[{"G":4,"E":[[{"G":4,"T":888,"P":9.5,"C":1.9}]]}]}]}}`, "unavailable", 0, false},
		{"wrong event", `{"Success":true,"Value":{"I":999}}`, "", 0, true},
		{"failed response", `{"Success":false,"Value":{"I":123}}`, "", 0, true},
		{"invalid JSON", `<html>blocked</html>`, "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeCornerOdds([]byte(tc.body), 123, time.Now())
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v", err)
			}
			if tc.wantErr {
				return
			}
			if got.Status != tc.status || len(got.Quotes) != tc.quotes {
				t.Fatalf("capture=%+v", got)
			}
			for _, q := range got.Quotes {
				if q.Status != "available" && q.Decimal != nil {
					t.Fatal("unavailable price leaked")
				}
			}
			if tc.name == "blocked quote" && got.Quotes[0].Status != "suspended" {
				t.Fatal("suspension lost")
			}
		})
	}
}

func TestDuplicateCornerSelectionRejected(t *testing.T) {
	var sub priceEvent
	sub.ParentID = 123
	sub.TypeID = 2
	sub.Label = "Corners"
	line, price := 9.5, 1.9
	q := priceSelection{Group: 4, Type: 9, Line: &line, Decimal: &price}
	sub.Groups = []priceGroup{{ID: 4, Rows: [][]priceSelection{{q, q}}}}
	body, _ := json.Marshal(struct {
		Success bool
		Value   priceEvent
	}{true, priceEvent{ID: 123, SubGames: []priceEvent{sub}}})
	if _, err := decodeCornerOdds(body, 123, time.Now()); err == nil {
		t.Fatal("duplicate must fail closed")
	}
}
