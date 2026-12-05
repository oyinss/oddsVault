package providers

import "time"

// CornerOddsCapture is a complete observation of full-match total-corner
// markets. Missing quotes in a newer capture never inherit an older price.
type CornerOddsCapture struct {
	ProviderEventID string
	CapturedAt      time.Time
	Status          string
	Unmapped        int
	Quotes          []CornerOddsQuote
}

type CornerOddsQuote struct {
	Line    float64  `json:"line"`
	Side    string   `json:"side"`
	Decimal *float64 `json:"decimal_odds"`
	Status  string   `json:"status"`
}
