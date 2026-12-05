package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

type cornerOdds struct {
	Bookmaker  string                      `json:"bookmaker"`
	CapturedAt *string                     `json:"captured_at"`
	Status     string                      `json:"status"`
	Freshness  string                      `json:"freshness"`
	Quotes     []providers.CornerOddsQuote `json:"quotes"`
}

const cornerOddsMaxAge = 2 * time.Minute

func cornerOddsFreshness(at, now time.Time) string {
	if at.After(now.Add(5*time.Second)) || now.Sub(at) > cornerOddsMaxAge {
		return "stale"
	}
	return "fresh"
}

func (s *Server) attachCornerOdds(ctx context.Context, matches []liveCornerMatch) {
	if len(matches) == 0 {
		return
	}
	ids := make([]int64, 0, len(matches))
	byID := make(map[int64]int, len(matches))
	for i := range matches {
		ids = append(ids, matches[i].EventID)
		byID[matches[i].EventID] = i
		matches[i].CornerOdds = &cornerOdds{Bookmaker: "1xBet", Status: "needs_data", Freshness: "unknown", Quotes: []providers.CornerOddsQuote{}}
	}
	// Select the newest COMPLETE observation, then its quotes. A newer empty
	// capture must hide all prices from previous captures, including removals.
	rows, err := s.pool.Query(ctx, `
		WITH latest AS (
		 SELECT DISTINCT ON (event_id) id,event_id,captured_at,status
		 FROM corner_odds_captures WHERE event_id=ANY($1) AND bookmaker_slug='1xbet'
		 ORDER BY event_id,captured_at DESC,id DESC
		)
		SELECT l.event_id,l.captured_at,l.status,
		 COALESCE((SELECT jsonb_agg(jsonb_build_object('line',q.line,'side',q.side,'decimal_odds',q.decimal_odds,'status',q.status) ORDER BY q.line,q.side)
		 FROM corner_odds_quotes q WHERE q.capture_id=l.id),'[]'::jsonb)
		FROM latest l`, ids)
	if err != nil {
		s.log.ErrorContext(ctx, "corner odds query", "error", err.Error())
		return
	}
	defer rows.Close()
	now := time.Now()
	for rows.Next() {
		var eventID int64
		var at time.Time
		var status string
		var raw []byte
		if err := rows.Scan(&eventID, &at, &status, &raw); err != nil {
			s.log.ErrorContext(ctx, "corner odds scan", "error", err.Error())
			return
		}
		quotes := []providers.CornerOddsQuote{}
		if err := json.Unmarshal(raw, &quotes); err != nil {
			s.log.ErrorContext(ctx, "corner odds decode", "error", err.Error())
			return
		}
		stamp := at.UTC().Format(time.RFC3339Nano)
		matches[byID[eventID]].CornerOdds = &cornerOdds{Bookmaker: "1xBet", CapturedAt: &stamp, Status: status, Freshness: cornerOddsFreshness(at, now), Quotes: quotes}
	}
	if err := rows.Err(); err != nil {
		s.log.ErrorContext(ctx, "corner odds rows", "error", err.Error())
	}
}

type cornerOddsHealth struct {
	ProviderEventID string    `json:"provider_event_id"`
	EventID         *int64    `json:"event_id"`
	Home            string    `json:"home"`
	Away            string    `json:"away"`
	CapturedAt      time.Time `json:"captured_at"`
	Status          string    `json:"status"`
	Unmapped        int       `json:"unmapped"`
	Offers          int       `json:"offers"`
}

func (s *Server) cornerOddsHealth(ctx context.Context) []cornerOddsHealth {
	out := []cornerOddsHealth{}
	rows, err := s.pool.Query(ctx, `
		WITH latest AS (
		 SELECT DISTINCT ON (provider_event_id) * FROM corner_odds_captures
		 WHERE captured_at>now()-interval '24 hours'
		 ORDER BY provider_event_id,captured_at DESC,id DESC
		)
		SELECT provider_event_id,event_id,home_name,away_name,captured_at,status,unmapped_count,
		 (SELECT count(*) FROM corner_odds_quotes q WHERE q.capture_id=l.id AND q.status='available')
		FROM latest l ORDER BY captured_at DESC LIMIT 300`)
	if err != nil {
		s.log.ErrorContext(ctx, "corner odds health", "error", err.Error())
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var item cornerOddsHealth
		if err := rows.Scan(&item.ProviderEventID, &item.EventID, &item.Home, &item.Away, &item.CapturedAt, &item.Status, &item.Unmapped, &item.Offers); err != nil {
			s.log.ErrorContext(ctx, "corner odds health scan", "error", err.Error())
			return out
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		s.log.ErrorContext(ctx, "corner odds health rows", "error", err.Error())
	}
	return out
}
