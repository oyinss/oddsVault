package api

import (
	"context"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/cornermodel"
)

type cornerTeam struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	CrestURL string `json:"crest_url"`
}

type liveCornerMatch struct {
	EventID            int64      `json:"event_id"`
	EventStatus        string     `json:"event_status"`
	CompetitionID      int64      `json:"competition_id"`
	Competition        string     `json:"competition"`
	CompetitionCountry *string    `json:"competition_country"`
	CompetitionSlug    string     `json:"competition_slug"`
	CompetitionLogo    *string    `json:"competition_logo"`
	Kickoff            string     `json:"kickoff"`
	Home               cornerTeam `json:"home"`
	Away               cornerTeam `json:"away"`
	HomeScore          *int       `json:"home_score"`
	AwayScore          *int       `json:"away_score"`
	Clock              string     `json:"clock"`
	Minute             *int       `json:"minute"`
	HomeCorners        *int       `json:"home_corners"`
	AwayCorners        *int       `json:"away_corners"`
	TotalCorners       *int       `json:"total_corners"`
	ProjectedTotal     *float64   `json:"projected_total"`
	ProjectionLow      *float64   `json:"projection_low"`
	ProjectionHigh     *float64   `json:"projection_high"`
	RecOverLine        *float64   `json:"rec_over_line"`
	RecUnderLine       *float64   `json:"rec_under_line"`
	LineGap            *float64   `json:"line_gap"`
	ModelRisk          bool       `json:"model_risk"`
	ModelRiskReason    string     `json:"model_risk_reason,omitempty"`
	CornersPerMin      *float64   `json:"corners_per_minute"`
	// 1X2 live prices from the same 1xBet feed. The shorter home/away price is
	// the market's favourite, shown beside the team line.
	HomeOdds      *float64 `json:"home_odds"`
	DrawOdds      *float64 `json:"draw_odds"`
	AwayOdds      *float64 `json:"away_odds"`
	EarlyPace     bool     `json:"early_pace"`
	RemainingMins *int     `json:"remaining_minutes"`
	Needed        *int     `json:"needed"`
	NeededPerMin  *float64 `json:"needed_per_minute"`
	CapturedAt    *string  `json:"captured_at"`
	Pace          string   `json:"pace"`
	// PaceLine is the line the pace comparison used: the card's own qualifying
	// line when it has one, otherwise the board-wide line. The badge names it so
	// a read never compares two matches against an unrelated total.
	PaceLine *float64 `json:"pace_line"`
	// PriorTotal is the historical total the live rate is blended with, and
	// PriorSource says where it came from: team_form or the neutral base.
	PriorTotal  *float64 `json:"prior_total"`
	PriorSource string   `json:"prior_source,omitempty"`
	// OnexbetLeagueID and OnexbetEventID are the provider's own identifiers,
	// used only to open the same fixture on 1xBet. They are omitted when the
	// fixture was not matched to that bookmaker.
	OnexbetLeagueID *int64           `json:"onexbet_league_id,omitempty"`
	OnexbetEventID  *string          `json:"onexbet_event_id,omitempty"`
	BetHistory      *matchBetHistory `json:"bet_history,omitempty"`
	HomeForm        *boardTeamForm   `json:"home_form,omitempty"`
	AwayForm        *boardTeamForm   `json:"away_form,omitempty"`
	// The half split comes from the snapshots we captured, so it is derived
	// from observed counts, never estimated.
	FirstHalfCorners  *int             `json:"first_half_corners"`
	SecondHalfCorners *int             `json:"second_half_corners"`
	PaperPicks        []paperPickBadge `json:"paper_picks,omitempty"`
	// ModelOver is the chance the match finishes above each standard half line,
	// from the same Poisson assumption the range uses, so a price can be judged
	// against the model instead of read on its own.
	ModelOver  map[string]float64 `json:"model_over,omitempty"`
	CornerOdds *cornerOdds        `json:"corner_odds"`
}

// paperPickBadge marks a live row that already has a paper pick recorded, so the
// board shows the record without opening the match.
type paperPickBadge struct {
	ID           int64   `json:"id"`
	Side         string  `json:"side"`
	Line         float64 `json:"line"`
	Odds         float64 `json:"odds"`
	Provider     string  `json:"provider"`
	ProviderSlug string  `json:"provider_slug"`
}

// minutePattern only accepts a clock written with a minute mark, so a
// descriptive provider string like "Fri, November 13th at 12:00 PM EST" cannot
// be mistaken for the 13th minute.
var minutePattern = regexp.MustCompile(`(\d{1,3})(?:\+\d{1,2})?[\s\x{200e}\x{200f}]*['\x{2019}]`)

// minutesPattern accepts 1xBet's plain "51 minutes" clock.
var minutesPattern = regexp.MustCompile(`^(\d{1,3})\s+minutes?$`)

// parseMinute reads the elapsed minute from a provider clock. Only a clock with
// a minute mark is trusted: "HT" is treated as 45, anything else stays unknown.
func parseMinute(detail string) *int {
	trimmed := strings.TrimSpace(detail)
	if trimmed == "HT" || trimmed == "Half Time" {
		v := 45
		return &v
	}
	match := minutePattern.FindStringSubmatch(trimmed)
	if len(match) < 2 {
		match = minutesPattern.FindStringSubmatch(trimmed)
	}
	if len(match) < 2 {
		return nil
	}
	value, err := strconv.Atoi(match[1])
	if err != nil || value < 0 || value > 120 {
		return nil
	}
	return &value
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

// handleLiveCorners returns corner counts and pace for football matches in
// progress. The projection is a straight extrapolation, labelled as such; it is
// not a prediction and no probability is invented.
func (s *Server) handleLiveCorners(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}

	line := 10.0
	if raw := r.URL.Query().Get("line"); raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil || parsed < 0 || parsed > 40 {
			writeError(w, r, http.StatusBadRequest, "invalid_line", "line must be between 0 and 40")
			return
		}
		line = parsed
	}

	// Followed fixtures that have already finished stay on the board when the
	// Following filter is on. The browser sends their ids; they are returned
	// beside the live rows with their final corners and result.
	followed := parseFollowedIDs(r.URL.Query().Get("followed"))
	where := `
		WHERE sp.slug = 'football'
		  -- A corner board with no corner count has nothing to read: short
		  -- football, subsoccer and simulated leagues publish none, and an
		  -- unpublished count is missing data, not zero corners.
		  AND hs.corners IS NOT NULL
		  AND as_.corners IS NOT NULL`
	args := []any{}
	if len(followed) > 0 {
		where += `
		  AND (
		    (e.status = 'live' AND l.captured_at > now() - interval '15 minutes')
		    OR e.id = ANY($1::bigint[])
		  )`
		args = append(args, followed)
	} else {
		where += `
		  AND e.status = 'live'
		  -- A live match whose state has not been refreshed recently is a
		  -- stale row, not a game in progress.
		  AND l.captured_at > now() - interval '15 minutes'`
	}
	matches, err := s.queryCornerMatches(r.Context(), cornerMatchSelect+where+`
		ORDER BY COALESCE(e.start_time, e.start_date::timestamptz) ASC
		LIMIT 300`, args...)
	if err != nil {
		s.log.ErrorContext(r.Context(), "live corners", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not load live corners")
		return
	}

	s.attachMatchBetHistory(r.Context(), matches)
	s.attachBoardTeamForms(r.Context(), matches)
	// The projection blends the teams' recent totals, so the forms above are
	// part of the read rather than decoration.
	for i := range matches {
		applyCornerMetrics(&matches[i], line)
	}
	s.attachHalfSplits(r.Context(), matches)
	s.attachPaperPicks(r.Context(), matches)
	s.attachCornerOdds(r.Context(), matches)

	// Sorting is the operator's choice and can be layered: "competition,remaining"
	// groups by competition first, then by time. Stable passes applied from the
	// least significant key to the most produce that order.
	sortRaw := r.URL.Query().Get("sort")
	if sortRaw == "" {
		sortRaw = "remaining"
	}

	intDesc := func(value func(m liveCornerMatch) *int) func(i, j int) bool {
		return func(i, j int) bool {
			left, right := value(matches[i]), value(matches[j])
			switch {
			case left == nil && right == nil:
				return matches[i].EventID < matches[j].EventID
			case left == nil:
				return false
			case right == nil:
				return true
			default:
				return *left > *right
			}
		}
	}
	floatDesc := func(value func(m liveCornerMatch) *float64) func(i, j int) bool {
		return func(i, j int) bool {
			left, right := value(matches[i]), value(matches[j])
			switch {
			case left == nil && right == nil:
				return matches[i].EventID < matches[j].EventID
			case left == nil:
				return false
			case right == nil:
				return true
			default:
				return *left > *right
			}
		}
	}

	comparators := map[string]func(i, j int) bool{
		"remaining": intDesc(func(m liveCornerMatch) *int { return m.RemainingMins }),
		"remaining_asc": func(i, j int) bool {
			left, right := matches[i].RemainingMins, matches[j].RemainingMins
			switch {
			case left == nil && right == nil:
				return matches[i].Kickoff < matches[j].Kickoff
			case left == nil:
				return false
			case right == nil:
				return true
			default:
				return *left < *right
			}
		},
		"kickoff":    func(i, j int) bool { return matches[i].Kickoff < matches[j].Kickoff },
		"projection": floatDesc(func(m liveCornerMatch) *float64 { return m.ProjectedTotal }),
		"pace":       floatDesc(func(m liveCornerMatch) *float64 { return m.CornersPerMin }),
		"corners":    intDesc(func(m liveCornerMatch) *int { return m.TotalCorners }),
		"competition": func(i, j int) bool {
			if matches[i].Competition == matches[j].Competition {
				return matches[i].Kickoff < matches[j].Kickoff
			}
			return matches[i].Competition < matches[j].Competition
		},
		// The journal sorts put the matches you have actually recorded a corner
		// pick on first. More legs means a stronger record, and kickoff keeps
		// the order stable among matches with the same count.
		"played": func(i, j int) bool {
			left, right := betHistoryLegs(matches[i]), betHistoryLegs(matches[j])
			if left != right {
				return left > right
			}
			return matches[i].Kickoff < matches[j].Kickoff
		},
		"played_league": func(i, j int) bool {
			return journalSortLess(matches[i], matches[j], true)
		},
		"played_teams": func(i, j int) bool {
			return journalSortLess(matches[i], matches[j], false)
		},
	}

	var applied []string
	for _, key := range strings.Split(sortRaw, ",") {
		key = strings.TrimSpace(key)
		if _, ok := comparators[key]; ok {
			applied = append(applied, key)
		}
	}
	if len(applied) == 0 {
		applied = []string{"remaining"}
	}
	for index := len(applied) - 1; index >= 0; index-- {
		sort.SliceStable(matches, comparators[applied[index]])
	}
	sortBy := strings.Join(applied, ",")

	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"line":         line,
		"sort":         sortBy,
		"count":        len(matches),
		"matches":      matches,
		// The two strongest priced lines on the whole board, each from a
		// different match, with the sample behind its probability.
		"best_picks": bestPicks(matches, 2),
	})
}

// handleLiveCornerMatch returns the board's own card payload for one live
// fixture, so the detail page can render the same snapshot the card shows
// instead of recomputing a second version of it.
func (s *Server) handleLiveCornerMatch(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "invalid event id")
		return
	}
	line := 10.0
	if raw := r.URL.Query().Get("line"); raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil || parsed < 0 || parsed > 40 {
			writeError(w, r, http.StatusBadRequest, "invalid_line", "line must be between 0 and 40")
			return
		}
		line = parsed
	}

	matches, err := s.queryCornerMatches(r.Context(), cornerMatchSelect+`
		WHERE e.id = $1
		  AND e.status = 'live'
		  AND sp.slug = 'football'
		  AND hs.corners IS NOT NULL
		  AND as_.corners IS NOT NULL
		  AND l.captured_at > now() - interval '15 minutes'
		LIMIT 1`, id)
	if err != nil {
		s.log.ErrorContext(r.Context(), "live corner match", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "query_failed", "could not load the match")
		return
	}
	if len(matches) == 0 {
		writeError(w, r, http.StatusNotFound, "not_live", "this match is not on the live board")
		return
	}

	s.attachMatchBetHistory(r.Context(), matches)
	s.attachBoardTeamForms(r.Context(), matches)
	for i := range matches {
		applyCornerMetrics(&matches[i], line)
	}
	s.attachHalfSplits(r.Context(), matches)
	s.attachPaperPicks(r.Context(), matches)
	s.attachCornerOdds(r.Context(), matches)

	writeJSON(w, http.StatusOK, map[string]any{"match": matches[0]})
}

// cornerMatchSelect is the column list shared by the live board and the match
// detail page, so both show the same numbers from the same joins.
const cornerMatchSelect = `
		SELECT e.id, e.status, c.id, c.name, co.iso2, c.slug,
		       EXISTS (
		           SELECT 1 FROM media_assets ma
		           WHERE ma.entity_type = 'competition' AND ma.entity_id = c.id
		             AND ma.asset_type = 'competition_logo' AND ma.active
		       ) AS has_logo,
		       COALESCE(e.start_time, e.start_date::timestamptz),
		       ht.id, ht.name, at.id, at.name,
		       COALESCE(l.home_score, r.home_score), COALESCE(l.away_score, r.away_score),
		       l.home_odds, l.draw_odds, l.away_odds,
		       COALESCE(l.detail, ''), COALESCE(l.captured_at, r.captured_at),
		       hs.corners, as_.corners,
		       c.onexbet_league_id,
		       (SELECT ep.provider_event_id FROM event_provider_ids ep
		         WHERE ep.event_id = e.id AND ep.provider = 'onexbet' LIMIT 1)
		FROM events e
		JOIN competitions c ON c.id = e.competition_id
		LEFT JOIN countries co ON co.id = c.country_id
		JOIN sports sp ON sp.id = e.sport_id
		JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home'
		JOIN teams ht ON ht.id = hp.team_id
		JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away'
		JOIN teams at ON at.id = ap.team_id
		LEFT JOIN event_live_states l ON l.event_id = e.id
		LEFT JOIN event_results r ON r.event_id = e.id
		LEFT JOIN team_match_stats hs ON hs.event_id = e.id AND hs.team_id = hp.team_id
		LEFT JOIN team_match_stats as_ ON as_.event_id = e.id AND as_.team_id = ap.team_id
		`

// poissonAtLeast returns P(X >= k) for X ~ Poisson(lambda).
func poissonAtLeast(lambda float64, k int) float64 {
	return cornermodel.AtLeast(lambda, k)
}

// queryCornerMatches runs one corner query and scans each row. Metrics are
// applied by the caller, after the team forms are attached, because the
// projection blends the teams' history.
func (s *Server) queryCornerMatches(ctx context.Context, sql string, args ...any) ([]liveCornerMatch, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matches := make([]liveCornerMatch, 0, 16)
	for rows.Next() {
		var m liveCornerMatch
		var clock string
		var kickoff time.Time
		var capturedAt *time.Time
		var hasLogo bool
		if err := rows.Scan(&m.EventID, &m.EventStatus, &m.CompetitionID, &m.Competition, &m.CompetitionCountry, &m.CompetitionSlug, &hasLogo, &kickoff,
			&m.Home.ID, &m.Home.Name, &m.Away.ID, &m.Away.Name,
			&m.HomeScore, &m.AwayScore,
			&m.HomeOdds, &m.DrawOdds, &m.AwayOdds,
			&clock, &capturedAt, &m.HomeCorners, &m.AwayCorners,
			&m.OnexbetLeagueID, &m.OnexbetEventID); err != nil {
			return nil, err
		}

		if hasLogo {
			logo := "/api/v1/competitions/" + m.CompetitionSlug + "/logo"
			m.CompetitionLogo = &logo
		}
		m.Kickoff = kickoff.UTC().Format(time.RFC3339)
		m.Clock = clock
		if m.EventStatus == "finished" && m.Clock == "" {
			m.Clock = "FT"
		}
		m.Minute = parseMinute(clock)
		m.Home.CrestURL = crestPath(m.Home.ID)
		m.Away.CrestURL = crestPath(m.Away.ID)
		if capturedAt != nil {
			formatted := capturedAt.UTC().Format(time.RFC3339)
			m.CapturedAt = &formatted
		}

		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return matches, nil
}

// cornerMatch loads one event with the same metrics the board shows.
func (s *Server) cornerMatch(ctx context.Context, eventID int64, line float64) (*liveCornerMatch, error) {
	matches, err := s.queryCornerMatches(ctx, cornerMatchSelect+`
		WHERE e.id = $1`, eventID)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, nil
	}
	// The projection blends team history, so the forms must be attached first.
	s.attachBoardTeamForms(ctx, matches)
	applyCornerMetrics(&matches[0], line)
	return &matches[0], nil
}

func ptrFloat(v float64) *float64 { return &v }

const (
	// cornerPriorMinutes is how many minutes of prior evidence the historical
	// rate is worth. It keeps a 2nd-minute sample from shouting and lets the
	// live rate take over as the match runs.
	cornerPriorMinutes = 30.0
	// neutralPriorTotal is the fallback when neither side has a usable sample:
	// the 338-match base rate the line guide is built on.
	neutralPriorTotal = 9.5
	priorMinSample    = 3
)

// cornerPriorTotal blends what the two teams have actually produced lately.
// A team's last five finished matches with a corner count are a better start
// than zero, and the live rate replaces them as the match supplies its own.
func cornerPriorTotal(m *liveCornerMatch) (float64, string) {
	var sum float64
	var seen int
	if m.HomeForm != nil && m.HomeForm.Sample >= priorMinSample {
		sum += m.HomeForm.AvgTotal
		seen++
	}
	if m.AwayForm != nil && m.AwayForm.Sample >= priorMinSample {
		sum += m.AwayForm.AvgTotal
		seen++
	}
	if seen == 0 {
		return neutralPriorTotal, "neutral"
	}
	return sum / float64(seen), "team_form"
}

// applyCornerMetrics derives pace and projection from the counts already
// reported, blended with the teams' recent corner totals. The blend is why the
// read no longer waits for the 15th minute: the prior carries the estimate
// while the sample is small, and the live rate takes over as it grows.
func applyCornerMetrics(m *liveCornerMatch, line float64) {
	m.Pace = "unknown"
	if m.HomeCorners == nil || m.AwayCorners == nil {
		return
	}

	total := *m.HomeCorners + *m.AwayCorners
	m.TotalCorners = &total
	if m.Minute == nil || *m.Minute < 1 {
		return
	}

	elapsed := float64(*m.Minute)
	perMinute := float64(total) / elapsed
	m.CornersPerMin = ptrFloat(round2(perMinute))

	remaining := 90 - *m.Minute
	if remaining < 0 {
		remaining = 0
	}
	m.RemainingMins = &remaining

	needed := int(math.Ceil(line)) - total
	if needed < 0 {
		needed = 0
	}
	m.Needed = &needed
	if remaining > 0 {
		m.NeededPerMin = ptrFloat(round2(float64(needed) / float64(remaining)))
	}

	// A posterior rate: the historical total sets the starting rate, and the
	// corners counted so far pull it toward what this match is actually doing.
	prior, source := cornerPriorTotal(m)
	m.PriorTotal = ptrFloat(round2(prior))
	m.PriorSource = source
	postRate := (float64(total) + (prior/90)*cornerPriorMinutes) /
		(elapsed + cornerPriorMinutes)
	m.EarlyPace = *m.Minute < 15

	projected := postRate * 90
	m.ProjectedTotal = ptrFloat(round2(projected))

	// A point projection hides how thin four corners in sixteen minutes is.
	// Show the range a Poisson process would produce for the remaining time.
	lambdaRemaining := postRate * float64(remaining)
	spread := 1.28 * math.Sqrt(math.Max(lambdaRemaining, 0.01))
	low := float64(total) + math.Max(0, lambdaRemaining-spread)
	high := float64(total) + lambdaRemaining + spread
	m.ProjectionLow = ptrFloat(round2(low))
	m.ProjectionHigh = ptrFloat(round2(high))

	// P(final total above line) for the half lines a book actually hangs. The
	// remaining corners are Poisson(lambda), so over the line means at least
	// floor(line - total) + 1 more.
	// Half-step grid, the way a book hangs totals: 4.5, 5, 5.5 and so on.
	probs := make(map[string]float64, 32)
	for line := 4.5; line <= 15.5; line += 0.5 {
		need := int(math.Floor(line-float64(total))) + 1
		prob := poissonAtLeast(lambdaRemaining, need)
		probs[strconv.FormatFloat(line, 'f', 1, 64)] = round2(prob)
	}
	m.ModelOver = probs

	// Both sides, computed from the same band, so a card never has to hide one
	// of them behind a single selected line.
	for line := 6.5; line <= 15.5; line += 1 {
		if line < low {
			value := line
			m.RecOverLine = &value
		}
	}
	for line := 6.5; line <= 15.5; line += 1 {
		if line > high {
			value := line
			m.RecUnderLine = &value
			break
		}
	}
	m.LineGap = ptrFloat(round2(projected - line))

	// Early bursts regress. Flag a projection that is far above the line before
	// the half-hour mark as model risk, not as value.
	if *m.Minute < 30 && projected > line*1.4 {
		m.ModelRisk = true
		m.ModelRiskReason = "early projection: the sample is still small"
	}

	// Pace compares the current rate with the rate needed to clear the line this
	// card actually reads, so an under read is not graded against a board line
	// that has nothing to do with it. When both sides qualify around a narrow
	// range, grade against the line nearest the projection, the fair total.
	paceLine := line
	if m.RecOverLine != nil && m.RecUnderLine != nil {
		paceLine = math.Round(projected*2) / 2
	} else if m.RecUnderLine != nil {
		paceLine = *m.RecUnderLine
	} else if m.RecOverLine != nil {
		paceLine = *m.RecOverLine
	}
	m.PaceLine = ptrFloat(paceLine)
	if remaining > 0 {
		paceNeeded := math.Max(0, math.Ceil(paceLine)-float64(total))
		pacePerMin := paceNeeded / float64(remaining)
		switch {
		case perMinute > pacePerMin*1.2:
			m.Pace = "above"
		case perMinute < pacePerMin*0.8:
			m.Pace = "below"
		default:
			m.Pace = "on_pace"
		}
	}
}

// betHistoryLegs is the number of linked journal legs behind a row, or zero.
func betHistoryLegs(match liveCornerMatch) int {
	if match.BetHistory == nil {
		return 0
	}
	return match.BetHistory.Legs
}

// journalSortLess orders rows with a league (or team) record first, then by how
// many legs back that record.
func journalSortLess(left, right liveCornerMatch, league bool) bool {
	leftFlag, rightFlag := false, false
	if left.BetHistory != nil {
		leftFlag = left.BetHistory.League
		if !league {
			leftFlag = left.BetHistory.Teams
		}
	}
	if right.BetHistory != nil {
		rightFlag = right.BetHistory.League
		if !league {
			rightFlag = right.BetHistory.Teams
		}
	}
	if leftFlag != rightFlag {
		return leftFlag
	}
	leftLegs, rightLegs := betHistoryLegs(left), betHistoryLegs(right)
	if leftLegs != rightLegs {
		return leftLegs > rightLegs
	}
	return left.Kickoff < right.Kickoff
}

// parseFollowedIDs reads the browser's followed event ids. The list is small
// and only used to keep finished fixtures visible; invalid values are dropped.
func parseFollowedIDs(raw string) []int64 {
	if raw == "" {
		return nil
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, 20)
	for _, part := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) == 20 {
			break
		}
	}
	return out
}
