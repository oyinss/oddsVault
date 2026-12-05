package onexbet

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

// These identifiers were verified against GetGameZip's full-match Corners
// sub-event. G=4 on the parent event is GOALS and must never be used here.
type priceEvent struct {
	ID         int64        `json:"I"`
	ParentID   int64        `json:"MG"`
	TypeID     int          `json:"TI"`
	Label      string       `json:"TG"`
	Period     int          `json:"P"`
	PeriodName string       `json:"PN"`
	Blocked    bool         `json:"B"`
	Groups     []priceGroup `json:"GE"`
	SubGames   []priceEvent `json:"SG"`
}
type priceGroup struct {
	ID   int                `json:"G"`
	Rows [][]priceSelection `json:"E"`
}
type priceSelection struct {
	Group   int      `json:"G"`
	Type    int      `json:"T"`
	Line    *float64 `json:"P"`
	Decimal *float64 `json:"C"`
	Blocked bool     `json:"B"`
}

type priceDocument struct {
	Success bool
	Error   string
	Value   *priceEvent
}

func fullMatchCorners(event priceEvent, parentID int64) bool {
	return event.TypeID == 2 && strings.EqualFold(strings.TrimSpace(event.Label), "Corners") &&
		event.ParentID == parentID && event.Period == 0 && strings.TrimSpace(event.PeriodName) == ""
}

// FetchCornerOdds uses the shared retry/cache client. FetchedAt (including cache
// hits) is the observation time; a cache hit cannot make an old quote fresh.
func (c *Client) FetchCornerOdds(ctx context.Context, eventID string) (providers.CornerOddsCapture, error) {
	id, err := strconv.ParseInt(eventID, 10, 64)
	if err != nil || id <= 0 {
		return providers.CornerOddsCapture{}, fmt.Errorf("1xbet: invalid event id %q", eventID)
	}
	res, err := c.fetchPriceEvent(ctx, eventID)
	if err != nil {
		return providers.CornerOddsCapture{}, err
	}
	doc, err := decodePriceDocument(res.Body, id)
	if err != nil {
		return providers.CornerOddsCapture{}, err
	}
	// Some parent responses contain only sub-event references. Follow only an
	// explicitly identified full-match Corners reference, never the goals market.
	for i, sub := range doc.Value.SubGames {
		if !fullMatchCorners(sub, id) || len(sub.Groups) != 0 || sub.ID <= 0 {
			continue
		}
		detail, err := c.fetchPriceEvent(ctx, strconv.FormatInt(sub.ID, 10))
		if err != nil {
			return providers.CornerOddsCapture{}, fmt.Errorf("1xbet corner sub-event %d: %w", sub.ID, err)
		}
		child, err := decodePriceDocument(detail.Body, sub.ID)
		if err != nil {
			return providers.CornerOddsCapture{}, err
		}
		if !fullMatchCorners(*child.Value, id) {
			return providers.CornerOddsCapture{}, fmt.Errorf("1xbet: mismatched full-match corner sub-event %d for parent %d", sub.ID, id)
		}
		child.Value.Blocked = child.Value.Blocked || sub.Blocked
		doc.Value.SubGames[i] = *child.Value
		// A cache hit on either response cannot refresh the observation time.
		if detail.FetchedAt.Before(res.FetchedAt) {
			res.FetchedAt = detail.FetchedAt
		}
	}
	return normalizeCornerOdds(doc.Value, id, res.FetchedAt)
}

func (c *Client) fetchPriceEvent(ctx context.Context, eventID string) (providers.Result, error) {
	query := url.Values{"id": {eventID}, "lng": {"en"}, "isSubGames": {"true"}, "GroupEvents": {"true"}, "countevents": {"250"}, "grMode": {"2"}, "country": {"190"}}
	res, err := c.http.Get(ctx, providers.Request{
		Provider: "onexbet", CacheKey: "corner-odds/" + eventID,
		URL: "https://1xbet.ng/service-api/LiveFeed/GetGameZip?" + query.Encode(), MaxAge: 30 * time.Second,
		Headers: map[string]string{"Accept": "application/json", "Referer": "https://1xbet.ng/en/live/football", "X-Requested-With": "XMLHttpRequest"},
	})
	if err != nil {
		return providers.Result{}, fmt.Errorf("1xbet corner odds %s: %w", eventID, err)
	}
	return res, nil
}

func decodePriceDocument(body []byte, expectedID int64) (priceDocument, error) {
	var doc priceDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return priceDocument{}, fmt.Errorf("1xbet: decode corner prices: %w", err)
	}
	if !doc.Success || doc.Value == nil || doc.Value.ID != expectedID {
		return priceDocument{}, fmt.Errorf("1xbet: missing or mismatched price event %d (success=%t)", expectedID, doc.Success)
	}
	return doc, nil
}

func decodeCornerOdds(body []byte, expectedID int64, at time.Time) (providers.CornerOddsCapture, error) {
	doc, err := decodePriceDocument(body, expectedID)
	if err != nil {
		return providers.CornerOddsCapture{}, err
	}
	return normalizeCornerOdds(doc.Value, expectedID, at)
}

func normalizeCornerOdds(event *priceEvent, expectedID int64, at time.Time) (providers.CornerOddsCapture, error) {
	out := providers.CornerOddsCapture{ProviderEventID: strconv.FormatInt(expectedID, 10), CapturedAt: at, Status: "unavailable", Quotes: []providers.CornerOddsQuote{}}
	seen := make(map[string]bool)
	for _, sub := range event.SubGames {
		if !fullMatchCorners(sub, expectedID) {
			continue
		}
		if event.Blocked || sub.Blocked {
			out.Status = "suspended"
		}
		for _, group := range sub.Groups {
			if group.ID != 4 {
				out.Unmapped++
				continue
			}
			for _, row := range group.Rows {
				for _, raw := range row {
					if raw.Group != 4 || (raw.Type != 9 && raw.Type != 10) || raw.Line == nil || math.IsNaN(*raw.Line) || math.IsInf(*raw.Line, 0) || *raw.Line <= 0 || *raw.Line > 100 {
						out.Unmapped++
						continue
					}
					side := "over"
					if raw.Type == 10 {
						side = "under"
					}
					key := fmt.Sprintf("%.2f:%s", *raw.Line, side)
					if seen[key] {
						return providers.CornerOddsCapture{}, fmt.Errorf("1xbet: duplicate corner selection %s", key)
					}
					seen[key] = true
					quote := providers.CornerOddsQuote{Line: *raw.Line, Side: side, Status: "unavailable"}
					if event.Blocked || sub.Blocked || raw.Blocked {
						quote.Status = "suspended"
					} else if raw.Decimal != nil && *raw.Decimal > 1 && *raw.Decimal < 100000 && !math.IsNaN(*raw.Decimal) && !math.IsInf(*raw.Decimal, 0) {
						quote.Status = "available"
						quote.Decimal = raw.Decimal
					}
					out.Quotes = append(out.Quotes, quote)
				}
			}
		}
	}
	if out.Status != "suspended" {
		for _, quote := range out.Quotes {
			if quote.Status == "suspended" {
				out.Status = "suspended"
			}
		}
		for _, quote := range out.Quotes {
			if quote.Status == "available" {
				out.Status = "available"
				break
			}
		}
	}
	return out, nil
}
