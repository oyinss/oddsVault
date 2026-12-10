package syncjob

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/normalize"
	"github.com/oyins/oddsvault/backend/internal/providers/fotmob"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// RunSettlePendingPicks looks for a full-time FotMob response for every
// unsettled paper pick or slip leg that has never been linked to FotMob,
// whichever day it was played. The date feed is fetched once per day per run
// (a refused day is remembered, not re-asked for every fixture), and corners
// only for a fixture that actually matches, so the work stays proportional to
// unresolved records. When the date feed refuses the host or lists nothing
// for the fixture, team-name search is the fallback discovery - the link it
// finds is kept even if the corner fetch then fails, so a later pass only has
// to read the corners.
func (f *Football) RunSettlePendingPicks(ctx context.Context) error {
	events, err := f.importer.PendingPickEvents(ctx)
	if err != nil {
		return err
	}
	if len(events) == 0 {
		return nil
	}

	adapter := fotmob.New(f.http)
	byDay := make(map[string][]fotmob.Match)
	failedDay := make(map[string]bool)
	var errs []error
	found, saved := 0, 0

	for _, event := range events {
		// Kickoff date plus the neighbours, because a provider may file a late
		// kickoff under the next or previous UTC day.
		var candidates []fotmob.Match
		for offset := -1; offset <= 1; offset++ {
			day := event.Kickoff.UTC().AddDate(0, 0, offset)
			key := day.Format("2006-01-02")
			if failedDay[key] {
				continue
			}
			matches, ok := byDay[key]
			if !ok {
				matches, err = adapter.FetchMatches(ctx, day)
				if err != nil {
					failedDay[key] = true
					errs = append(errs, fmt.Errorf("fotmob pending %s: %w", key, err))
					continue
				}
				byDay[key] = matches
			}
			candidates = append(candidates, matches...)
		}

		match := bestSettledMatch(event, candidates)
		if match == nil {
			// The date feed can refuse this host while search still answers.
			// Discovery by team name is only a lead: the identity rule inside
			// searchFinishedMatch has to agree before anything is linked.
			match, err = f.searchFinishedMatch(ctx, adapter, store.ReconciliationCandidate{
				EventID:    event.EventID,
				HomeTeamID: event.HomeTeamID,
				AwayTeamID: event.AwayTeamID,
				Home:       event.Home,
				Away:       event.Away,
				Kickoff:    event.Kickoff,
			})
			if err != nil {
				errs = append(errs, fmt.Errorf("fotmob pending search %d: %w", event.EventID, err))
				continue
			}
		}
		if match == nil {
			continue
		}
		found++
		if err := f.importer.FinalizeExistingEvent(ctx, event.EventID, "fotmob",
			strconv.FormatInt(match.ID, 10), match.StartUTC,
			match.HomeScore, match.AwayScore); err != nil {
			errs = append(errs, fmt.Errorf("settle event %d: %w", event.EventID, err))
			continue
		}
		corners, err := adapter.FetchCorners(ctx, match.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("fotmob pending corners %d: %w", match.ID, err))
			continue
		}
		if corners.Home == nil || corners.Away == nil {
			continue
		}
		if err := f.importer.SaveFinalCorners(ctx, event.EventID, "fotmob",
			event.HomeTeamID, event.AwayTeamID, corners.Home, corners.Away); err != nil {
			errs = append(errs, err)
			continue
		}
		saved++
	}

	f.log.Info("pending picks checked", "events", len(events), "matched", found, "saved", saved)
	return errors.Join(errs...)
}

// bestSettledMatch finds the finished FotMob fixture for a tracked event. Both
// team keys have to agree, and the kickoff must be close, so a same-day match
// between different sides is never used.
func bestSettledMatch(event store.PendingPickEvent, matches []fotmob.Match) *fotmob.Match {
	homeKey := normalize.FixtureKey(event.Home)
	awayKey := normalize.FixtureKey(event.Away)
	var best *fotmob.Match
	bestDelta := 25 * time.Minute
	for i := range matches {
		match := &matches[i]
		if !match.Finished || match.HomeScore == nil || match.AwayScore == nil || match.StartUTC.IsZero() {
			continue
		}
		delta := match.StartUTC.Sub(event.Kickoff)
		if delta < 0 {
			delta = -delta
		}
		if delta > bestDelta {
			continue
		}
		if !discoveryTeamMatch(homeKey, normalize.FixtureKey(match.Home)) ||
			!discoveryTeamMatch(awayKey, normalize.FixtureKey(match.Away)) {
			continue
		}
		best = match
		bestDelta = delta
	}
	return best
}

// discoveryTeamMatch decides whether a provider team spelling can be the same
// side as our canonical key, for discovery lookups only. It accepts the strict
// sameTeamKey spellings plus the case where the shorter name's tokens all
// appear in the longer one ("Liga de Quito" inside "Liga Deportiva
// Universitaria de Quito", "Emmen" inside "SC Emmen"): providers shorten
// legal-form and institutional prefixes that our bookmaker feed keeps. The
// women's marker must agree, so a women's fixture is never linked from the
// men's game with the same club name. Settlement still re-checks identity
// with aliases before any corner pair is trusted.
func discoveryTeamMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if strings.HasSuffix(a, " w") != strings.HasSuffix(b, " w") {
		return false
	}
	if sameTeamKey(a, b) {
		return true
	}
	small, large := a, b
	if len(strings.Fields(a)) > len(strings.Fields(b)) {
		small, large = b, a
	}
	smallFields := strings.Fields(small)
	if len(smallFields) < 2 {
		return false
	}
	largeSet := make(map[string]bool, len(strings.Fields(large)))
	for _, token := range strings.Fields(large) {
		largeSet[token] = true
	}
	for _, token := range smallFields {
		if !largeSet[token] {
			return false
		}
	}
	return true
}

// sameTeamKey mirrors the importer's partial matching: exact, a five-letter
// prefix, or one name as a token prefix/suffix of the other.
func sameTeamKey(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	// Only at a word boundary: a five-letter prefix would confuse a youth side
	// with its senior team.
	return strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" ") ||
		strings.HasSuffix(a, " "+b) || strings.HasSuffix(b, " "+a)
}
