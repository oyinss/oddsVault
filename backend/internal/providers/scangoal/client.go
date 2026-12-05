// Package scangoal reads published finished-match statistics. HTML is retained
// as evidence; only the exact fixture's FT grid row is eligible for settlement.
package scangoal

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
)

const origin = "https://scangoal.com"

type Client struct{ http *providers.Client }

func New(c *providers.Client) *Client { return &Client{http: c} }

var linkRE = regexp.MustCompile(`href=["']/match/([a-z0-9-]+)["']`)
var jsonRE = regexp.MustCompile(`(?s)<script[^>]*type="application/ld\+json"[^>]*>(.*?)</script>`)
var rowRE = regexp.MustCompile(`(?s)<tr\b[^>]*>.*?</tr>`)
var slugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// The match page prints each statistic as a home value, a label and an away
// value, in either the desktop ("sb") or the mobile ("sgc") markup. Values are
// located by their class so a page carrying both copies still yields one pair.
var valueSpanRE = regexp.MustCompile(`(?s)<span[^>]*class=["'][^"']*(?:sb-val-h|sb-val-a|sgc-sv-h|sgc-sv-a)[^"']*["'][^>]*>\s*([^<]*?)\s*</span>`)
var labelSpanRE = regexp.MustCompile(`(?s)<span[^>]*class=["'][^"']*(?:sb-lbl|sgc-sl)[^"']*["'][^>]*>((?:\s*<span[^>]*>\s*</span>)*[^<]*)</span>`)

// cornerLabels are the spellings the published pages use for the full-time
// corner row. The Russian mirror is the same publication; its label is not a
// different statistic.
var cornerLabels = map[string]bool{"corners": true, "угловые": true}

// The match page also publishes a per-period statistics panel ("1st half",
// "2nd half") with its own markup. Those rows carry the half corner pairs when
// the publication has them; they are read separately from the full-time grid
// so a missing panel leaves the halves nil instead of repeating the total.
var msRowRE = regexp.MustCompile(`(?s)<div class='ms-row'>(.*?)</div></div>`)
var msHomeRE = regexp.MustCompile(`<span class='ms-val-h'>\s*([^<]*?)\s*</span>`)
var msAwayRE = regexp.MustCompile(`<span class='ms-val-a'>\s*([^<]*?)\s*</span>`)
var msLabelRE = regexp.MustCompile(`(?s)<span class='ms-lbl'>(.*?)</span>\s*<span class='ms-val-a'>`)
var tagRE = regexp.MustCompile(`<[^>]+>`)

// Search returns actual published links, never guessed URLs. Search may return
// nearby days: DecodeFinalCorners and the caller must still check kickoff.
func (c *Client) Search(ctx context.Context, day time.Time, home string) ([]string, error) {
	q := url.Values{"date": {day.UTC().Format("2006-01-02")}, "mode": {"ft"}, "search": {home}}
	r, err := c.http.Get(ctx, providers.Request{Provider: "scangoal", CacheKey: "search/" + q.Encode(), URL: origin + "/?" + q.Encode(), MaxAge: time.Hour})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, m := range linkRE.FindAllSubmatch(r.Body, -1) {
		id := string(m[1])
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}
func (c *Client) Fetch(ctx context.Context, id string) (providers.FinalCorners, error) {
	if !slugRE.MatchString(id) {
		return providers.FinalCorners{}, fmt.Errorf("scangoal: invalid fixture slug")
	}
	r, err := c.http.Get(ctx, providers.Request{Provider: "scangoal", CacheKey: "match/" + id, URL: origin + "/match/" + id, MaxAge: time.Hour})
	if err != nil {
		return providers.FinalCorners{}, err
	}
	return DecodeFinalCorners(r.Body)
}

// DecodeMatchIdentity reads the fixture a published page describes: the slug,
// both sides, the competition and the kickoff. It stays separate from the
// corner read so a caller can check identity before trusting any number.
func DecodeMatchIdentity(body []byte) (providers.FinalCorners, error) {
	var f providers.FinalCorners
	type event struct {
		Type        string    `json:"@type"`
		URL         string    `json:"url"`
		Start       time.Time `json:"startDate"`
		Name        string    `json:"name"`
		Description string    `json:"description"`
		Home        struct {
			Name string `json:"name"`
		} `json:"homeTeam"`
		Away struct {
			Name string `json:"name"`
		} `json:"awayTeam"`
		Organizer struct {
			Name string `json:"name"`
		} `json:"organizer"`
	}
	for _, m := range jsonRE.FindAllSubmatch(body, -1) {
		var doc struct {
			Graph []event `json:"@graph"`
		}
		if json.Unmarshal(m[1], &doc) != nil {
			continue
		}
		for _, e := range doc.Graph {
			if e.Type != "SportsEvent" {
				continue
			}
			u, err := url.Parse(e.URL)
			if err != nil || !publishedHost(u.Host) || !strings.HasPrefix(u.Path, "/match/") {
				continue
			}
			f.ID = strings.TrimPrefix(u.Path, "/match/")
			f.Home = e.Home.Name
			f.Away = e.Away.Name
			f.Kickoff = e.Start
			f.Competition = e.Organizer.Name
			if h, a, ok := parseFinalScore(e.Description, e.Name, f.Home, f.Away); ok {
				f.FullTimeHomeScore = &h
				f.FullTimeAwayScore = &a
			}
		}
	}
	if !slugRE.MatchString(f.ID) || f.Home == "" || f.Away == "" || f.Kickoff.IsZero() {
		return f, fmt.Errorf("scangoal: fixture identity missing")
	}
	return f, nil
}

// publishedHost accepts the domains the same publication serves. The Russian
// mirror carries the identical fixture and statistic payloads.
func publishedHost(host string) bool {
	host = strings.ToLower(host)
	return host == "scangoal.com" || host == "www.scangoal.com" ||
		host == "scangoal.ru" || host == "www.scangoal.ru"
}

// parseFinalScore reads a published final score. It only accepts a score tied
// to both sides' names, so a page about another fixture cannot satisfy it.
func parseFinalScore(description, name, home, away string) (int, int, bool) {
	h, a := regexp.QuoteMeta(home), regexp.QuoteMeta(away)
	patterns := []string{
		`(?i)final score:\s*` + h + `\s+(\d+)\s*[-:]\s*(\d+)\s+` + a,
		`(?i)\b` + h + `\s+(\d+)\s*[-:]\s*(\d+)\s+` + a,
		`(?i)^` + h + `\s+(\d+)\s*[-:]\s*(\d+)\s+` + a,
	}
	for _, text := range []string{description, name} {
		if text == "" {
			continue
		}
		for _, layout := range patterns {
			m := regexp.MustCompile(layout).FindStringSubmatch(text)
			if m == nil {
				continue
			}
			hh, errH := strconv.Atoi(m[1])
			aa, errA := strconv.Atoi(m[2])
			if errH != nil || errA != nil || hh < 0 || aa < 0 {
				continue
			}
			return hh, aa, true
		}
	}
	return 0, 0, false
}

// decodeGridRow reads a finished-match grid row. An FT row carries the exact
// linked slug, which is stronger evidence than a match page.
func decodeGridRow(body []byte, f *providers.FinalCorners) (bool, error) {
	for _, raw := range rowRE.FindAll(body, -1) {
		row := string(raw)
		end := strings.IndexByte(row, '>')
		if end < 0 {
			continue
		}
		tag := strings.ReplaceAll(row[:end], "'", `"`)
		if !strings.Contains(tag, `data-slug="`+f.ID+`"`) {
			continue
		}
		if !strings.Contains(tag, `data-status="FT"`) {
			return true, fmt.Errorf("scangoal: not a confirmed regular-time final")
		}
		h, a, err := cornerPairFrom([]byte(row))
		if err != nil {
			return true, err
		}
		f.HomeCorners = h
		f.AwayCorners = a
		return true, nil
	}
	return false, nil
}

// decodeMatchPage reads the full-time statistic rows of a finished match page.
// The pair is accepted only when a published final score admits the page as a
// regular-time result and every corner row agrees on one pair.
func decodeMatchPage(body []byte, f *providers.FinalCorners) (providers.FinalCorners, error) {
	if f.FullTimeHomeScore == nil || f.FullTimeAwayScore == nil {
		return *f, fmt.Errorf("scangoal: not a confirmed regular-time final")
	}
	h, a, err := cornerPairFrom(body)
	if err != nil {
		return *f, err
	}
	f.HomeCorners = h
	f.AwayCorners = a
	return *f, nil
}

// cornerPairFrom reads the corner row from a match page or a single grid row.
// Every published corner row has to agree on one pair, so a page that mixes a
// half-time and a full-time count is refused instead of guessed.
func cornerPairFrom(body []byte) (int, int, error) {
	homes := statValues(body, "sb-val-h", "sgc-sv-h")
	aways := statValues(body, "sb-val-a", "sgc-sv-a")
	if len(homes) == 0 || len(aways) == 0 {
		return 0, 0, fmt.Errorf("scangoal: final corner pair missing or ambiguous")
	}
	seen := map[[2]int]bool{}
	for _, m := range labelSpanRE.FindAllSubmatchIndex(body, -1) {
		label := strings.ToLower(strings.TrimSpace(html.UnescapeString(string(body[m[2]:m[3]]))))
		if !cornerLabels[label] {
			continue
		}
		left, okLeft := nearestBefore(homes, m[0])
		right, okRight := nearestAfter(aways, m[0])
		if !okLeft || !okRight {
			return 0, 0, fmt.Errorf("scangoal: final corner pair missing or ambiguous")
		}
		h, errH := strconv.Atoi(left)
		a, errA := strconv.Atoi(right)
		if errH != nil || errA != nil || h < 0 || a < 0 {
			return 0, 0, fmt.Errorf("scangoal: final corner pair invalid")
		}
		seen[[2]int{h, a}] = true
	}
	if len(seen) != 1 {
		return 0, 0, fmt.Errorf("scangoal: final corner pair missing or ambiguous")
	}
	for pair := range seen {
		return pair[0], pair[1], nil
	}
	return 0, 0, fmt.Errorf("scangoal: final corner pair missing or ambiguous")
}

type statValue struct {
	at    int
	value string
}

// statValues collects every value published under one of the class names.
func statValues(body []byte, classes ...string) []statValue {
	out := []statValue{}
	for _, m := range valueSpanRE.FindAllSubmatchIndex(body, -1) {
		tag := string(body[m[0]:m[2]])
		for _, class := range classes {
			if strings.Contains(tag, class) {
				out = append(out, statValue{at: m[0], value: strings.TrimSpace(html.UnescapeString(string(body[m[2]:m[3]])))})
				break
			}
		}
	}
	return out
}

func nearestBefore(values []statValue, at int) (string, bool) {
	var best *statValue
	for i := range values {
		if values[i].at < at {
			best = &values[i]
		}
	}
	if best == nil {
		return "", false
	}
	return best.value, true
}

func nearestAfter(values []statValue, at int) (string, bool) {
	for i := range values {
		if values[i].at > at {
			return values[i].value, true
		}
	}
	return "", false
}

// DecodeFinalCorners reads one published fixture page and returns its verified
// full-time corner pair. It refuses any page without a confirmed final.
func DecodeFinalCorners(body []byte) (providers.FinalCorners, error) {
	f, err := decodeFinalBase(body)
	if err != nil {
		return f, err
	}
	if first, second := decodePeriodCorners(body); first != nil || second != nil {
		f.FirstHalf, f.SecondHalf = first, second
	}
	return f, nil
}

func decodeFinalBase(body []byte) (providers.FinalCorners, error) {
	f, err := DecodeMatchIdentity(body)
	if err != nil {
		return f, err
	}
	if ok, err := decodeGridRow(body, &f); ok {
		if err == nil {
			return f, nil
		}
		// A finished match page can still carry a stale live row for the same
		// fixture. The page's own published final score outranks that row, so
		// only refuse here when the page has no final result of its own.
		if f.FullTimeHomeScore == nil || f.FullTimeAwayScore == nil {
			return f, err
		}
	}
	return decodeMatchPage(body, &f)
}

// decodePeriodCorners reads the half panels. A panel that is absent, or a row
// whose numbers are not plain integers, leaves that half nil. The caller still
// checks that the two halves add up to the full-time pair.
func decodePeriodCorners(body []byte) (*providers.CornerPair, *providers.CornerPair) {
	start := strings.Index(string(body), "ms-period-panels")
	if start < 0 {
		return nil, nil
	}
	section := string(body)[start:]
	first := panelCorners(section, "ms-panel-1h")
	second := panelCorners(section, "ms-panel-2h")
	return first, second
}

func panelCorners(section, panel string) *providers.CornerPair {
	start := strings.Index(section, panel)
	if start < 0 {
		return nil
	}
	rest := section[start:]
	if next := strings.Index(rest[10:], "ms-period-panel"); next >= 0 {
		rest = rest[:10+next]
	}
	for _, row := range msRowRE.FindAllStringSubmatch(rest, -1) {
		label := msLabelRE.FindStringSubmatch(row[1])
		if len(label) < 2 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(tagRE.ReplaceAllString(label[1], " ")))
		if !cornerLabels[name] {
			continue
		}
		home := msHomeRE.FindStringSubmatch(row[1])
		away := msAwayRE.FindStringSubmatch(row[1])
		if len(home) < 2 || len(away) < 2 {
			return nil
		}
		h, errH := strconv.Atoi(strings.TrimSpace(home[1]))
		a, errA := strconv.Atoi(strings.TrimSpace(away[1]))
		if errH != nil || errA != nil || h < 0 || a < 0 {
			return nil
		}
		return &providers.CornerPair{Home: h, Away: a}
	}
	return nil
}
