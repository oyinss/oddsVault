package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oyins/oddsvault/backend/internal/providers"
)

func TestPaperOutcome(t *testing.T) {
	for _, tc := range []struct {
		side  string
		line  float64
		total int
		want  string
	}{{"over", 8.5, 9, "won"}, {"over", 8.5, 8, "lost"}, {"under", 8.5, 8, "won"}, {"under", 8.5, 9, "lost"}, {"over", 8, 8, "push"}, {"under", 8, 8, "push"}} {
		if got := paperOutcome(tc.side, tc.line, tc.total); got != tc.want {
			t.Fatalf("%+v got %s", tc, got)
		}
	}
}

func TestPaperAuditIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("paper_audit_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TABLE teams(id bigint PRIMARY KEY,name text);
 CREATE TABLE competitions(id bigint PRIMARY KEY,name text);
 CREATE TABLE events(id bigint PRIMARY KEY,start_time timestamptz,start_date date,status text);
 CREATE TABLE paper_picks(id bigint PRIMARY KEY,event_id bigint,home_team_id bigint,away_team_id bigint,competition_id bigint,side text,line numeric,odds numeric,status text,final_total int,settlement_rule text,settled_at timestamptz,event_status_at_save text DEFAULT 'live',recovered_at timestamptz,created_at timestamptz DEFAULT now(),data_cutoff_at timestamptz DEFAULT now(),settlement_reason_code text,settlement_detail text);
 CREATE TABLE event_provider_ids(event_id bigint,provider text,provider_event_id text);
 CREATE TABLE team_aliases(provider text, alias_key text, team_id bigint);
 CREATE TABLE provider_request_cache(provider text,request_key text,body text,fetched_at timestamptz);
 CREATE TABLE fixture_corner_outcomes(event_id bigint PRIMARY KEY, verification_status text, reason_code text, halftime_home_score int, halftime_away_score int, full_time_home_score int, full_time_away_score int, first_half_home_corners int, first_half_away_corners int, second_half_home_corners int, second_half_away_corners int, full_time_home_corners int, full_time_away_corners int, first_half_corner_source text, second_half_corner_source text, full_time_corners_source text, full_time_score_source text, source_name text, source_url text, source_updated_at timestamptz, verified_at timestamptz default now(), note text);
 INSERT INTO teams VALUES(1,'Home'),(2,'Away');
 INSERT INTO competitions VALUES(1,'A League');
 INSERT INTO events VALUES(1,'2026-11-16T19:30:00Z','2026-11-16','finished');
 INSERT INTO paper_picks(id,event_id,home_team_id,away_team_id,competition_id,side,line,odds,status,final_total,settlement_rule) VALUES(1,1,1,2,1,'under',8.5,1.8,'won',2,'total_corners_after_timeout');
 INSERT INTO event_provider_ids VALUES(1,'fotmob','123');`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/0046_paper_pick_verification.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	view, err := os.ReadFile("../../migrations/0055_training_view_settlement_metadata.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(view)); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `ALTER TABLE paper_pick_settlement_audits
		ADD COLUMN reason_code text, ADD COLUMN verification_method text,
		ADD COLUMN result_code text, ADD COLUMN data_source text,
		ADD COLUMN source_updated_at timestamptz, ADD COLUMN rule_version text,
		ADD COLUMN evaluation_version text`); err != nil {
		t.Fatal(err)
	}
	im := NewImporter(pool, nil)
	n, err := im.AuditPaperPicks(ctx)
	if err != nil || n != 1 {
		t.Fatalf("quarantine n=%d err=%v", n, err)
	}
	var status string
	var total *int
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=1").Scan(&status, &total)
	if (status != "pending" && status != "needs_data") || total != nil {
		t.Fatalf("live count retained as a label: %s %v", status, total)
	}
	n, err = im.AuditPaperPicks(ctx)
	if err != nil || n != 0 {
		t.Fatalf("not idempotent n=%d err=%v", n, err)
	}
	body := `{"general":{"matchId":"123","homeTeam":{"name":"Home"},"awayTeam":{"name":"Away"},"matchTimeUTCDate":"2026-11-16T19:30:00Z","finished":true},"header":{"status":{"finished":true,"reason":{"short":"FT"}}},"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[{"title":"Corners","stats":[6,4]}]}]}}}}}`
	_, err = pool.Exec(ctx, "INSERT INTO provider_request_cache VALUES('fotmob','match/123',$1,now())", body)
	if err != nil {
		t.Fatal(err)
	}
	n, err = im.AuditPaperPicks(ctx)
	if err != nil || n != 1 {
		t.Fatalf("final n=%d err=%v", n, err)
	}
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=1").Scan(&status, &total)
	if status != "lost" || total == nil || *total != 10 {
		t.Fatal("final result not corrected")
	}
	var eligible int
	pool.QueryRow(ctx, "SELECT count(*) FROM paper_pick_training_verified").Scan(&eligible)
	if eligible != 1 {
		t.Fatal("verified decision not eligible")
	}
	var oldStatus string
	pool.QueryRow(ctx, "SELECT previous_record->>'status' FROM paper_pick_settlement_audits ORDER BY id LIMIT 1").Scan(&oldStatus)
	if oldStatus != "won" {
		t.Fatal("old result lost")
	}
	// Changes to a frozen decision immediately invalidate training eligibility.
	pool.Exec(ctx, "UPDATE paper_picks SET odds=2.1 WHERE id=1")
	pool.QueryRow(ctx, "SELECT count(*) FROM paper_pick_training_verified").Scan(&eligible)
	if eligible != 0 {
		t.Fatal("edited historical context eligible")
	}
	// A replay of the audit must not launder an edited historical decision.
	n, err = im.AuditPaperPicks(ctx)
	if err != nil || n != 0 {
		t.Fatalf("replay n=%d err=%v", n, err)
	}
	pool.QueryRow(ctx, "SELECT count(*) FROM paper_pick_training_verified").Scan(&eligible)
	if eligible != 0 {
		t.Fatal("audit laundered history")
	}
	// A settled, audited result is terminal: a later conflicting source must not
	// withdraw or replace it. Conflict handling for a still-open pick is covered
	// by TestPaperAuditSecondaryEvidence.
	conflict := `{"header":{"id":"456","competitions":[{"date":"2026-11-16T19:30Z","status":{"type":{"completed":true,"name":"STATUS_FULL_TIME"}}}]},"boxscore":{"teams":[{"homeAway":"home","team":{"displayName":"Home"},"statistics":[{"name":"wonCorners","displayValue":"4"}]},{"homeAway":"away","team":{"displayName":"Away"},"statistics":[{"name":"wonCorners","displayValue":"7"}]}]}}`
	pool.Exec(ctx, "INSERT INTO event_provider_ids VALUES(1,'espn','456')")
	if _, err = pool.Exec(ctx, "INSERT INTO provider_request_cache VALUES('espn','league/summary/456',$1,now())", conflict); err != nil {
		t.Fatal(err)
	}
	if _, err = im.AuditPaperPicks(ctx); err != nil {
		t.Fatal(err)
	}
	var verification string
	pool.QueryRow(ctx, "SELECT verification_status FROM paper_pick_settlement_audits ORDER BY id DESC LIMIT 1").Scan(&verification)
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=1").Scan(&status, &total)
	if verification != "verified" || status != "lost" || total == nil || *total != 10 {
		t.Fatalf("terminal result changed: verification=%s status=%s total=%v", verification, status, total)
	}

}

func TestFinalIdentity(t *testing.T) {
	at := time.Date(2026, 11, 16, 19, 30, 0, 0, time.UTC)
	f := providers.FinalCorners{ID: "123", Home: "Home", Away: "Away", Kickoff: at}
	if !finalMatches(f, "123", "Home", "Away", "", at) {
		t.Fatal("valid identity rejected")
	}
	if finalMatches(f, "999", "Home", "Away", "", at) || finalMatches(f, "123", "Away", "Home", "", at) || finalMatches(f, "123", "Home", "Away", "", at.Add(time.Hour)) {
		t.Fatal("mismatched final accepted")
	}

	// A women's pick must not be settled by the men's fixture of the same club.
	women := providers.FinalCorners{ID: "456", Home: "Canberra United FC", Away: "Brisbane Roar FC", Competition: "A-League Women", Kickoff: at}
	if !finalMatches(women, "456", "Canberra United (Women)", "Brisbane Roar (Women)", "Australia. A League Women", at) {
		t.Fatal("women's fixture rejected")
	}
	if finalMatches(women, "456", "Canberra United", "Brisbane Roar", "Australia. A League", at) {
		t.Fatal("women's final settled a men's pick")
	}
}

func TestAuditPayloadHTML(t *testing.T) {
	body := []byte(`<tr data-status='FT'><td>3</td></tr>`)
	raw := auditPayload(body)
	var decoded string
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != string(body) {
		t.Fatalf("HTML evidence changed: %q %v", decoded, err)
	}
	api := []byte(`{"finished":true}`)
	if string(auditPayload(api)) != string(api) {
		t.Fatal("JSON evidence changed")
	}
}

func TestDateOnlyEvidenceIdentity(t *testing.T) {
	kickoff := time.Date(2026, 11, 15, 16, 0, 0, 0, time.UTC)
	final := providers.FinalCorners{
		ID:   "fd:2627:E0:2026-11-15:tondela:farense",
		Home: "Tondela", Away: "Farense",
		Kickoff:  time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
		DateOnly: true,
	}
	ok, detail := finalMatchesWithAlias(final, final.ID, "Tondela", "Farense", "Segunda Liga", kickoff, kickoff, "football-data", 1, 2, nil)
	if !ok {
		t.Fatalf("same date rejected: %s", detail)
	}
	final.Kickoff = time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	if ok, _ := finalMatchesWithAlias(final, final.ID, "Tondela", "Farense", "Segunda Liga", kickoff, kickoff, "football-data", 1, 2, nil); ok {
		t.Fatal("a different date must not match")
	}
}

func TestFinalIdentityPartialSpellings(t *testing.T) {
	at := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	// ESPN publishes the shortened club name; the linked provider id and the
	// exact kickoff are already matched by the caller, so the partial
	// spelling resolves to the canonical side.
	final := providers.FinalCorners{ID: "espn-1", Home: "Cruz Azul", Away: "Toluca", Kickoff: at}
	ok, detail := finalMatchesWithAlias(final, "espn-1", "Cruz Azul", "Deportivo Toluca", "Mexico. Liga MX", at, at, "espn", 11, 12, nil)
	if !ok {
		t.Fatalf("suffix spelling rejected: %s", detail)
	}
	// Every token of the provider spelling appears in the canonical name.
	quito := providers.FinalCorners{ID: "espn-2", Home: "Liga de Quito", Away: "Independiente del Valle", Kickoff: at}
	ok, detail = finalMatchesWithAlias(quito, "espn-2", "Liga Deportiva Universitaria de Quito", "Independiente del Valle", "Ecuador. Serie A", at, at, "espn", 21, 22, nil)
	if !ok {
		t.Fatalf("token-subset spelling rejected: %s", detail)
	}
	// An abbreviation contraction is not a partial spelling: it needs an
	// explicit alias row.
	sporting := providers.FinalCorners{ID: "espn-3", Home: "Sporting CP", Away: "Maritimo", Kickoff: at}
	if ok, _ := finalMatchesWithAlias(sporting, "espn-3", "Sporting Clube de Portugal", "Maritimo", "Portugal. Primeira Liga", at, at, "espn", 31, 32, nil); ok {
		t.Fatal("abbreviation accepted without an alias row")
	}
	aliases := map[string]int64{"espn|sporting cp": 31}
	if ok, detail := finalMatchesWithAlias(sporting, "espn-3", "Sporting Clube de Portugal", "Maritimo", "Portugal. Primeira Liga", at, at, "espn", 31, 32, aliases); !ok {
		t.Fatalf("explicit alias rejected: %s", detail)
	}
	// The women's marker must agree: a men's provider spelling must not
	// settle a women's fixture by the partial rule.
	womenFinal := providers.FinalCorners{ID: "espn-4", Home: "Arsenal", Away: "Chelsea", Kickoff: at}
	if ok, _ := finalMatchesWithAlias(womenFinal, "espn-4", "Arsenal (Women)", "Chelsea (Women)", "Women's Super League", at, at, "espn", 41, 42, nil); ok {
		t.Fatal("men's spelling accepted for a women's fixture")
	}
}

func TestDecodeFinalEvidenceProviders(t *testing.T) {
	body := []byte(`{"provider":"football-data","provider_event_id":"fd:x","date":"2026-11-15","home":"H","away":"A","full_time_corners":{"home":3,"away":5}}`)
	for _, provider := range []string{"football-data", "open-matchday"} {
		final, err := decodeFinal(provider, body)
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if final.HomeCorners != 3 || final.AwayCorners != 5 {
			t.Fatalf("%s corners %+v", provider, final)
		}
	}
}

func TestPaperAuditSecondaryEvidence(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("paper_evidence_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
CREATE TABLE teams(id bigint PRIMARY KEY,name text);
CREATE TABLE competitions(id bigint PRIMARY KEY,name text);
CREATE TABLE events(id bigint PRIMARY KEY,start_time timestamptz,start_date date,status text);
CREATE TABLE paper_picks(id bigint PRIMARY KEY,event_id bigint,home_team_id bigint,away_team_id bigint,competition_id bigint,side text,line numeric,odds numeric,status text,final_total int,settlement_rule text,settled_at timestamptz,event_status_at_save text DEFAULT 'live',recovered_at timestamptz,created_at timestamptz DEFAULT now(),data_cutoff_at timestamptz DEFAULT now(),settlement_reason_code text,settlement_detail text);
CREATE TABLE event_provider_ids(event_id bigint,provider text,provider_event_id text);
CREATE TABLE team_aliases(provider text, alias_key text, team_id bigint);
CREATE TABLE provider_request_cache(provider text,request_key text,body text,fetched_at timestamptz);
CREATE TABLE fixture_corner_outcomes(
  event_id bigint PRIMARY KEY, verification_status text, reason_code text,
  halftime_home_score int, halftime_away_score int,
  full_time_home_score int, full_time_away_score int,
  first_half_home_corners int, first_half_away_corners int,
  second_half_home_corners int, second_half_away_corners int,
  full_time_home_corners int, full_time_away_corners int,
  first_half_corner_source text, second_half_corner_source text,
  full_time_corners_source text, full_time_score_source text,
  source_name text, source_url text, source_updated_at timestamptz,
  verified_at timestamptz default now(), note text);
INSERT INTO teams VALUES(1,'Home'),(2,'Away');
INSERT INTO competitions VALUES(1,'A League');
INSERT INTO events VALUES
 (1,NULL,'2026-11-15','finished'),
 (2,'2026-11-15T19:30:00Z','2026-11-15','finished'),
 (3,'2026-11-15T16:00:00Z','2026-11-15','finished');
INSERT INTO paper_picks(id,event_id,home_team_id,away_team_id,competition_id,side,line,odds,status)
 VALUES (1,1,1,2,1,'under',8.5,1.8,'pending'),
        (2,2,1,2,1,'under',10.5,1.8,'pending'),
        (3,3,1,2,1,'under',8.5,1.8,'pending');`)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/0046_paper_pick_verification.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	// Later migrations add these audit columns; the isolated schema only runs
	// the base verification migration.
	if _, err = pool.Exec(ctx, `ALTER TABLE paper_pick_settlement_audits
		ADD COLUMN reason_code text, ADD COLUMN verification_method text,
		ADD COLUMN result_code text, ADD COLUMN data_source text,
		ADD COLUMN source_updated_at timestamptz, ADD COLUMN rule_version text,
		ADD COLUMN evaluation_version text`); err != nil {
		t.Fatal(err)
	}
	// Event 1: football-data only, 6-4 corners (10) settles the under 8.5 as lost.
	// Event 3's evidence is dated a day later, so identity must refuse it.
	for _, row := range []struct {
		event         int
		id, date, key string
	}{
		{1, "fd:one", "2026-11-15", "fd:one"},
		{2, "fd:two", "2026-11-15", "fd:two"},
		{3, "fd:three", "2026-11-16", "fd:three"},
	} {
		f, _ := pool.Exec(ctx, `INSERT INTO event_provider_ids VALUES($1,'football-data',$2)`, row.event, row.id)
		_ = f
		body := fmt.Sprintf(`{"provider":"football-data","provider_event_id":%q,"date":%q,"home":"Home","away":"Away","full_time_home_score":1,"full_time_away_score":0,"full_time_corners":{"home":6,"away":%d}}`, row.id, row.date, map[string]int{"fd:one": 4, "fd:two": 5, "fd:three": 4}[row.key])
		if _, err = pool.Exec(ctx, `INSERT INTO provider_request_cache VALUES('football-data',$1,$2,now())`, "match/"+row.id, body); err != nil {
			t.Fatal(err)
		}
	}
	// Event 2 also has a FotMob final that disagrees on the pair: 6-4 vs 6-5.
	fotmob := `{"general":{"matchId":"456","homeTeam":{"name":"Home"},"awayTeam":{"name":"Away"},"matchTimeUTCDate":"2026-11-15T19:30:00Z","finished":true},"header":{"status":{"finished":true,"reason":{"short":"FT"}}},"content":{"stats":{"Periods":{"All":{"stats":[{"stats":[{"title":"Corners","stats":[6,4]}]}]}}}}}`
	if _, err = pool.Exec(ctx, `INSERT INTO event_provider_ids VALUES(2,'fotmob','456')`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO provider_request_cache VALUES('fotmob','match/456',$1,now())`, fotmob); err != nil {
		t.Fatal(err)
	}

	im := NewImporter(pool, nil)
	if _, err = im.AuditPaperPicks(ctx); err != nil {
		t.Fatal(err)
	}
	var status1, status2, status3 string
	var total1, total2, total3 *int
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=1").Scan(&status1, &total1)
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=2").Scan(&status2, &total2)
	pool.QueryRow(ctx, "SELECT status,final_total FROM paper_picks WHERE id=3").Scan(&status3, &total3)
	if status1 != "lost" || total1 == nil || *total1 != 10 {
		t.Fatalf("secondary evidence did not settle: %s %v", status1, total1)
	}
	if status2 != "needs_data" || total2 != nil {
		t.Fatalf("conflict must not settle: %s %v", status2, total2)
	}
	if status3 != "needs_data" || total3 != nil {
		t.Fatalf("wrong-date evidence must not settle: %s %v", status3, total3)
	}
	var source string
	var ftSource *string
	if err := pool.QueryRow(ctx, "SELECT source_name,full_time_corners_source FROM fixture_corner_outcomes WHERE event_id=1").Scan(&source, &ftSource); err != nil {
		t.Fatal(err)
	}
	if source != "football-data" || ftSource == nil || *ftSource != "football-data" {
		t.Fatalf("provenance %s %v", source, ftSource)
	}
	var conflict string
	if err := pool.QueryRow(ctx, "SELECT verification_status FROM fixture_corner_outcomes WHERE event_id=2").Scan(&conflict); err != nil {
		t.Fatal(err)
	}
	if conflict != "conflict" {
		t.Fatalf("conflict status %q", conflict)
	}
	// A second pass is a no-op, not a second settlement.
	n, err := im.AuditPaperPicks(ctx)
	if err != nil || n != 0 {
		t.Fatalf("idempotent n=%d err=%v", n, err)
	}
}
