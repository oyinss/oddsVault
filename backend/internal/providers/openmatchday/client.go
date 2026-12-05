// Package openmatchday reads the open-matchday CSV compilation: finished
// matches with full-time and, for the top leagues, first- and second-half
// corner splits.
//
// Access: the repository publishes plain CSV over raw.githubusercontent.com and
// jsDelivr with no key and no signup. Its terms allow informational,
// non-commercial use with attribution, and its own build notes name the
// upstream provider per row (football-data.co.uk, FotMob, ESPN, OpenLigaDB).
// The upstream provider's terms still apply, so rows keep that name.
package openmatchday

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/normalize"
	"github.com/oyins/oddsvault/backend/internal/providers"
)

const baseURL = "https://raw.githubusercontent.com/oladeeayo/open-matchday/master/data"

// Client fetches and normalizes open-matchday result CSVs.
type Client struct {
	http *providers.Client
}

func New(client *providers.Client) *Client { return &Client{http: client} }

// Result is one finished match row. Corner pairs stay nil when the row does not
// publish them; a blank cell is missing, not zero.
type Result struct {
	ProviderEventID string
	CompetitionSlug string
	CompetitionName string
	SourceURL       string
	Date            string
	Time            string
	Home            string
	Away            string
	Upstream        string
	FullTimeHome    *int
	FullTimeAway    *int
	HalftimeHome    *int
	HalftimeAway    *int
	FullTime        *providers.CornerPair
	FirstHalf       *providers.CornerPair
	SecondHalf      *providers.CornerPair
	Raw             map[string]string
}

// FetchSeason downloads one competition's result file. The folder is the
// repository's own folder name, for example ENG_1_premier-league.
func (c *Client) FetchSeason(ctx context.Context, competitionSlug, competitionName, seasonCode, folder string) ([]Result, error) {
	url := fmt.Sprintf("%s/%s/results_%s.csv", baseURL, folder, seasonCode)
	res, err := c.http.Get(ctx, providers.Request{
		Provider: "open-matchday",
		CacheKey: "results/" + folder + "/" + seasonCode + ".csv",
		URL:      url,
		MaxAge:   6 * time.Hour,
	})
	if err != nil {
		return nil, err
	}
	rows, err := ParseResults(res.Body, competitionSlug, competitionName, seasonCode, url)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("open-matchday %s: no rows in payload", folder)
	}
	return rows, nil
}

// ParseResults parses one result CSV. Exported for fixture tests.
func ParseResults(body []byte, competitionSlug, competitionName, seasonCode, sourceURL string) ([]Result, error) {
	body = bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse open-matchday CSV: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("open-matchday CSV has no data rows")
	}
	col := make(map[string]int, len(rows[0]))
	for i, name := range rows[0] {
		col[strings.TrimSpace(name)] = i
	}
	for _, required := range []string{"date", "home", "away"} {
		if _, ok := col[required]; !ok {
			return nil, fmt.Errorf("open-matchday CSV missing column %q", required)
		}
	}
	get := func(row []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	out := make([]Result, 0, len(rows)-1)
	for lineNo, row := range rows[1:] {
		if len(row) == 0 || strings.TrimSpace(row[0]) == "" {
			continue
		}
		date := get(row, "date")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return nil, fmt.Errorf("open-matchday row %d: invalid date %q", lineNo+2, date)
		}
		home, away := get(row, "home"), get(row, "away")
		if home == "" || away == "" {
			return nil, fmt.Errorf("open-matchday row %d: missing team", lineNo+2)
		}
		r := Result{
			CompetitionSlug: competitionSlug,
			CompetitionName: competitionName,
			SourceURL:       sourceURL,
			Date:            date,
			Time:            get(row, "time"),
			Home:            home,
			Away:            away,
			Upstream:        get(row, "source"),
			FullTimeHome:    optInt(get(row, "ft_home")),
			FullTimeAway:    optInt(get(row, "ft_away")),
			HalftimeHome:    optInt(get(row, "ht_home")),
			HalftimeAway:    optInt(get(row, "ht_away")),
			FullTime: pair(
				get(row, "home_corners"), get(row, "away_corners"),
			),
			FirstHalf: pair(
				get(row, "home_corners_1h"), get(row, "away_corners_1h"),
			),
			SecondHalf: pair(
				get(row, "home_corners_2h"), get(row, "away_corners_2h"),
			),
			Raw: map[string]string{
				"date": date, "home": home, "away": away,
				"ft_home": get(row, "ft_home"), "ft_away": get(row, "ft_away"),
				"home_corners": get(row, "home_corners"), "away_corners": get(row, "away_corners"),
				"source": get(row, "source"),
			},
		}
		// A half pair that does not add up to the published full-time pair is
		// not evidence; drop both halves rather than publish an inconsistent
		// split.
		if r.FullTime != nil && r.FirstHalf != nil && r.SecondHalf != nil {
			if r.FirstHalf.Home+r.SecondHalf.Home != r.FullTime.Home ||
				r.FirstHalf.Away+r.SecondHalf.Away != r.FullTime.Away {
				r.FirstHalf, r.SecondHalf = nil, nil
			}
		}
		r.ProviderEventID = fmt.Sprintf("om:%s:%s:%s:%s",
			seasonCode, date, normalize.Key(home), normalize.Key(away))
		out = append(out, r)
	}
	return out, nil
}

// Evidence converts the row into the payload cached as source evidence.
func (r Result) Evidence(capturedAt time.Time) providers.CornerEvidence {
	return providers.CornerEvidence{
		Provider:        "open-matchday",
		ProviderEventID: r.ProviderEventID,
		SourceURL:       r.SourceURL,
		Competition:     r.CompetitionName,
		Date:            r.Date,
		Home:            r.Home,
		Away:            r.Away,
		Upstream:        r.Upstream,
		FullTimeHome:    r.FullTimeHome,
		FullTimeAway:    r.FullTimeAway,
		HalftimeHome:    r.HalftimeHome,
		HalftimeAway:    r.HalftimeAway,
		FullTime:        r.FullTime,
		FirstHalf:       r.FirstHalf,
		SecondHalf:      r.SecondHalf,
		Raw:             r.Raw,
		CapturedAt:      capturedAt.UTC(),
	}
}

func pair(home, away string) *providers.CornerPair {
	h, okH := smallInt(home)
	a, okA := smallInt(away)
	if !okH || !okA {
		return nil
	}
	return &providers.CornerPair{Home: h, Away: a}
}

func smallInt(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

func optInt(raw string) *int {
	v, ok := smallInt(raw)
	if !ok {
		return nil
	}
	return &v
}
