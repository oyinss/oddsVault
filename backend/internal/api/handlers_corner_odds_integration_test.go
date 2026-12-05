package api

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// All fixture data is confined to a disposable schema and removed on exit.
func TestCornerOddsCaptureIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("corner_odds_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
	 CREATE TABLE import_runs(id bigint PRIMARY KEY);
	 CREATE TABLE bookmakers(slug text PRIMARY KEY);
	 CREATE TABLE sports(id bigint PRIMARY KEY,slug text);
	 CREATE TABLE competitions(id bigint PRIMARY KEY,onexbet_league_id bigint);
	 CREATE TABLE events(id bigint PRIMARY KEY,sport_id bigint,competition_id bigint,start_time timestamptz);
	 CREATE TABLE teams(id bigint PRIMARY KEY,name_key text);
	 CREATE TABLE event_participants(event_id bigint,team_id bigint,role text);
	 INSERT INTO import_runs VALUES (1);
	 INSERT INTO bookmakers VALUES ('1xbet');
	 INSERT INTO sports VALUES (1,'football');
	 INSERT INTO competitions VALUES (1,99);
	 INSERT INTO teams VALUES (1,'home united'),(2,'away united');
	 INSERT INTO events VALUES (1,1,1,'2026-11-20 19:00:00Z');
	 INSERT INTO event_participants VALUES (1,1,'home'),(1,2,'away');`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/0044_live_corner_odds.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	im := store.NewImporter(pool, logger)
	server := New(Options{Pool: pool, Logger: logger})
	kickoff := time.Date(2026, 11, 20, 19, 0, 0, 0, time.UTC)
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	price := 1.93
	capture := providers.CornerOddsCapture{ProviderEventID: "123", CapturedAt: at, Status: "available", Quotes: []providers.CornerOddsQuote{{Line: 9.5, Side: "over", Decimal: &price, Status: "available"}}}
	inserted, matched, err := im.SaveCornerOdds(ctx, 1, 99, "Home United", "Away United", kickoff, capture)
	if err != nil || !inserted || !matched {
		t.Fatalf("initial capture inserted=%t matched=%t err=%v", inserted, matched, err)
	}
	inserted, matched, err = im.SaveCornerOdds(ctx, 1, 99, "Home United", "Away United", kickoff, capture)
	if err != nil || inserted || !matched {
		t.Fatalf("replay inserted=%t matched=%t err=%v", inserted, matched, err)
	}
	matches := []liveCornerMatch{{EventID: 1}, {EventID: 999}}
	server.attachCornerOdds(ctx, matches)
	if matches[0].CornerOdds.Status != "available" || len(matches[0].CornerOdds.Quotes) != 1 || *matches[0].CornerOdds.Quotes[0].Decimal != price {
		t.Fatalf("price missing: %+v", matches[0].CornerOdds)
	}
	if matches[1].CornerOdds.Status != "needs_data" {
		t.Fatal("unmatched board row must have no price")
	}
	// A new empty observation removes the displayed price but preserves history.
	capture.CapturedAt = at.Add(30 * time.Second)
	capture.Status = "unavailable"
	capture.Quotes = nil
	if _, _, err = im.SaveCornerOdds(ctx, 1, 99, "Home United", "Away United", kickoff, capture); err != nil {
		t.Fatal(err)
	}
	server.attachCornerOdds(ctx, matches)
	if matches[0].CornerOdds.Status != "unavailable" || len(matches[0].CornerOdds.Quotes) != 0 {
		t.Fatal("removed line inherited an old price")
	}
	var captures, quotes int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM corner_odds_captures),(SELECT count(*) FROM corner_odds_quotes)`).Scan(&captures, &quotes); err != nil || captures != 2 || quotes != 1 {
		t.Fatalf("append-only/replay: captures=%d quotes=%d err=%v", captures, quotes, err)
	}
	// Similar names and the wrong kickoff/competition must never receive prices.
	for i, tc := range []struct {
		home   string
		league int64
		start  time.Time
	}{
		{"Home Utd Juniors", 99, kickoff}, {"Home United", 100, kickoff}, {"Home United", 99, kickoff.Add(24 * time.Hour)},
	} {
		capture.ProviderEventID = fmt.Sprint(200 + i)
		_, matched, err = im.SaveCornerOdds(ctx, 1, tc.league, tc.home, "Away United", tc.start, capture)
		if err != nil || matched {
			t.Fatalf("unsafe match: %+v, err=%v", tc, err)
		}
	}
	// Even exact names are ambiguous if two canonical fixtures fit.
	if _, err = pool.Exec(ctx, `INSERT INTO events VALUES (2,1,1,'2026-11-20 19:00:00Z'); INSERT INTO event_participants VALUES (2,1,'home'),(2,2,'away')`); err != nil {
		t.Fatal(err)
	}
	capture.ProviderEventID = "300"
	_, matched, err = im.SaveCornerOdds(ctx, 1, 99, "Home United", "Away United", kickoff, capture)
	if err != nil || matched {
		t.Fatalf("ambiguous match: %v", err)
	}
	health := server.cornerOddsHealth(ctx)
	if len(health) != 5 {
		t.Fatalf("health captures=%d, want 5", len(health))
	}
}
