package fotmob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

// ObservationLine is one team's normalized attacking line at a capture. Every
// field the payload did not publish stays nil and is named in Missing; a blank
// is never turned into zero.
type ObservationLine struct {
	Possession       *float64
	Shots            *int
	ShotsOnTarget    *int
	BigChances       *int
	Attacks          *int
	DangerousAttacks *int
	XG               *float64
	Passes           *int
	Corners          *int
	YellowCards      *int
	RedCards         *int
	Missing          []string
}

// Observation is one timestamped read of a live match. Status and Period come
// from the provider's own clock labels, so a capture taken at half time is not
// relabelled as second half.
type Observation struct {
	Status string
	Period string
	// Minute is the provider's own clock reading for this payload, when it
	// publishes one. It is the same observation as the statistics, not a value
	// borrowed from a later poll.
	Minute      *int
	Home        ObservationLine
	Away        ObservationLine
	PayloadHash string
}

var normalizedFields = []string{
	"possession", "shots", "shots_on_target", "big_chances",
	"attacks", "dangerous_attacks", "xg", "passes", "corners",
	"yellow_cards", "red_cards",
}

// observationPayload is the subset of matchDetails used here. It is separate
// from detailsPayload so a change to the corner reader cannot silently alter
// the observation shape.
type observationPayload struct {
	General struct {
		Started  bool `json:"started"`
		Finished bool `json:"finished"`
	} `json:"general"`
	Header struct {
		Status struct {
			Reason struct {
				Short string `json:"short"`
			} `json:"reason"`
			LiveTime struct {
				Short      string `json:"short"`
				Long       string `json:"long"`
				BasePeriod int    `json:"basePeriod"`
			} `json:"liveTime"`
		} `json:"status"`
	} `json:"header"`
	Content struct {
		Stats struct {
			Periods map[string]statPeriod `json:"Periods"`
		} `json:"stats"`
	} `json:"content"`
}

// HasData reports whether the payload carried at least one normalized field.
// A live response with no statistics is a clock tick, not an observation; the
// collector does not store it.
func (o Observation) HasData() bool {
	return len(o.Home.Missing) < len(normalizedFields) ||
		len(o.Away.Missing) < len(normalizedFields)
}

// FetchObservation reads the current statistics for one live match. The same
// matchDetails request already backs FetchCorners; the client cache serves the
// second read inside its 45 second window, so this does not double the traffic.
func (c *Client) FetchObservation(ctx context.Context, matchID int64) (Observation, error) {
	res, err := c.http.Get(ctx, providers.Request{
		Provider: "fotmob",
		CacheKey: fmt.Sprintf("match/%d", matchID),
		URL:      fmt.Sprintf("%s/matchDetails?matchId=%d", baseURL, matchID),
		MaxAge:   45 * time.Second,
		Headers:  map[string]string{"Accept": "application/json"},
	})
	if err != nil {
		return Observation{}, err
	}
	out, err := DecodeObservation(res.Body)
	if err != nil {
		return out, err
	}
	sum := sha256.Sum256(res.Body)
	out.PayloadHash = hex.EncodeToString(sum[:])
	return out, nil
}

// DecodeObservation parses the "All" period. A payload with no period
// statistics returns a fully missing observation, not an empty success, so the
// caller can decide whether to store it.
func DecodeObservation(body []byte) (Observation, error) {
	var doc observationPayload
	if err := json.Unmarshal(body, &doc); err != nil {
		return Observation{}, fmt.Errorf("fotmob: decode observation: %w", err)
	}
	status := doc.Header.Status.Reason.Short
	basePeriod := doc.Header.Status.LiveTime.BasePeriod
	out := Observation{
		Status: observationStatus(doc.General.Started, doc.General.Finished),
		Period: observationPeriod(status, basePeriod),
		Minute: observationMinute(doc.Header.Status.LiveTime.Short, doc.Header.Status.LiveTime.Long),
		Home:   ObservationLine{Missing: append([]string{}, normalizedFields...)},
		Away:   ObservationLine{Missing: append([]string{}, normalizedFields...)},
	}

	all, ok := doc.Content.Stats.Periods["All"]
	if !ok {
		return out, nil
	}
	for _, group := range all.Stats {
		for _, stat := range group.Stats {
			if len(stat.Stats) < 2 {
				continue
			}
			assign(&out.Home, stat.Title, stat.Stats[0])
			assign(&out.Away, stat.Title, stat.Stats[1])
		}
	}
	return out, nil
}

func assign(line *ObservationLine, title string, value any) {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "ball possession", "possession":
		if setFloat(&line.Possession, value) {
			present(line, "possession")
		}
	case "total shots", "shots":
		if setInt(&line.Shots, value) {
			present(line, "shots")
		}
	case "shots on target":
		if setInt(&line.ShotsOnTarget, value) {
			present(line, "shots_on_target")
		}
	case "big chances":
		if setInt(&line.BigChances, value) {
			present(line, "big_chances")
		}
	case "attacks":
		if setInt(&line.Attacks, value) {
			present(line, "attacks")
		}
	case "dangerous attacks":
		if setInt(&line.DangerousAttacks, value) {
			present(line, "dangerous_attacks")
		}
	case "expected goals (xg)", "xg":
		if setFloat(&line.XG, value) {
			present(line, "xg")
		}
	case "passes":
		if setInt(&line.Passes, value) {
			present(line, "passes")
		}
	case "corners":
		if setInt(&line.Corners, value) {
			present(line, "corners")
		}
	case "yellow cards":
		if setInt(&line.YellowCards, value) {
			present(line, "yellow_cards")
		}
	case "red cards":
		if setInt(&line.RedCards, value) {
			present(line, "red_cards")
		}
	}
}

// present removes a field from the missing list only after a value parsed.
func present(line *ObservationLine, field string) {
	for i, name := range line.Missing {
		if name == field {
			line.Missing = append(line.Missing[:i], line.Missing[i+1:]...)
			return
		}
	}
}

func observationStatus(started, finished bool) string {
	switch {
	case finished:
		return "finished"
	case started:
		return "live"
	default:
		return "scheduled"
	}
}

func observationPeriod(short string, basePeriod int) string {
	switch strings.ToUpper(strings.TrimSpace(short)) {
	case "1H":
		return "first_half"
	case "HT":
		return "half_time"
	case "2H":
		return "second_half"
	case "FT":
		return "full_time"
	case "ET":
		return "extra_time"
	}
	switch basePeriod {
	case 45:
		return "first_half"
	case 90:
		return "second_half"
	case 120:
		return "extra_time"
	default:
		return ""
	}
}

// observationMinute reads the provider clock. "43’" and "42:48" are the same
// moment; neither is invented from the wall clock.
func observationMinute(short, long string) *int {
	for _, raw := range []string{short, long} {
		var digits strings.Builder
		for _, r := range raw {
			if r >= '0' && r <= '9' {
				digits.WriteRune(r)
			} else if digits.Len() > 0 {
				break
			}
		}
		text := digits.String()
		if text == "" {
			continue
		}
		value, err := strconv.Atoi(text)
		if err == nil && value >= 0 && value <= 130 {
			return &value
		}
	}
	return nil
}

func setInt(target **int, value any) bool {
	switch typed := value.(type) {
	case float64:
		v := int(typed)
		if v < 0 {
			return false
		}
		*target = &v
		return true
	case string:
		raw := strings.TrimSpace(strings.TrimSuffix(typed, "%"))
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return false
		}
		*target = &parsed
		return true
	default:
		return false
	}
}

func setFloat(target **float64, value any) bool {
	switch typed := value.(type) {
	case float64:
		v := typed
		*target = &v
		return true
	case string:
		raw := strings.TrimSpace(strings.TrimSuffix(typed, "%"))
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return false
		}
		*target = &parsed
		return true
	default:
		return false
	}
}
