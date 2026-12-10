package syncjob

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/normalize"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/espn"
	"github.com/oyins/oddsvault/backend/internal/providers/fotmob"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// RunCornerReconciliation gives every finished fixture with an unresolved
// corner pick another chance to find verified final corner data, even when the
// event was already marked finished by the live feed.
//
// It never settles from a live count. After fetching, the ordinary paper-pick
// audit decides, and a fixture with no verified pair becomes needs_data with a
// specific reason instead of waiting silently.
func (f *Football) RunCornerReconciliation(ctx context.Context) error {
	// Ten per cycle, not fifty: each candidate costs several provider calls,
	// and burst volume is what gets this host throttled to 401s. The 5-minute
	// cycle still clears the backlog, just at a pace providers tolerate -
	// the same low rate the live jobs use when they cache final payloads.
	candidates, err := f.importer.ReconciliationCandidates(ctx, f.now(), 10)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}

	adapter := fotmob.New(f.http)
	byDay := map[string][]fotmob.Match{}
	sources := map[int64]string{}
	fetchErrs := map[int64]error{}
	var errs []error
	fetched := 0

	for _, candidate := range candidates {
		if outcome, err := f.importer.CornerOutcome(ctx, candidate.EventID); err == nil && outcome != nil && outcome.VerificationStatus == "verified" {
			continue
		}
		source, err := f.reconcileFetch(ctx, adapter, candidate, byDay)
		if err != nil {
			fetchErrs[candidate.EventID] = err
			errs = append(errs, fmt.Errorf("reconcile %d: %w", candidate.EventID, err))
		}
		if source != "" {
			sources[candidate.EventID] = source
			fetched++
		}
	}

	// Turn this pass's cached payloads into verified outcomes first, so
	// both settlers below grade against them in the same cycle.
	if _, err := f.importer.SyncCornerOutcomes(ctx); err != nil {
		return errors.Join(append(errs, err)...)
	}

	settled, err := f.importer.SettlePaperPicks(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	// Slips grade from the same verified outcomes this pass just fetched;
	// settle them here too so a slip-only fixture does not wait for the
	// settlement worker's next cycle.
	if _, err := f.importer.SettlePaperSlips(ctx); err != nil {
		return errors.Join(append(errs, err)...)
	}

	for _, candidate := range candidates {
		reason, detail := f.importer.UnresolvedPickReason(ctx, candidate.EventID)
		if reason == "" {
			// The audit settled it; no retry state is needed.
			continue
		}
		if err := fetchErrs[candidate.EventID]; err != nil && providerRefused(err) {
			// A provider refusing this host (401/403) is an outage, not a
			// fixture failure: park it without burning the capped retry
			// budget, so older fixtures still get their turn.
			_ = f.importer.DeferReconciliation(ctx, candidate.EventID,
				f.now().Add(6*time.Hour), reason, detail, sources[candidate.EventID])
			continue
		}
		_ = f.importer.RecordReconciliationAttempt(ctx, candidate.EventID, reason, detail, sources[candidate.EventID])
	}

	f.log.Info("corner reconciliation", "candidates", len(candidates), "fetched", fetched, "settled", settled)
	return errors.Join(errs...)
}

// ReconcileEventNow is the admin retry for one fixture. It fetches, audits and
// records the attempt immediately.
func (f *Football) ReconcileEventNow(ctx context.Context, eventID int64) error {
	candidate, err := f.importer.ReconciliationCandidateByEvent(ctx, eventID)
	if err != nil {
		return err
	}
	adapter := fotmob.New(f.http)
	source, fetchErr := f.reconcileFetch(ctx, adapter, candidate, map[string][]fotmob.Match{})
	if _, err := f.importer.SyncCornerOutcomes(ctx); err != nil {
		return err
	}
	if _, err := f.importer.SettlePaperPicks(ctx); err != nil {
		return err
	}
	if _, err := f.importer.SettlePaperSlips(ctx); err != nil {
		return err
	}
	reason, detail := f.importer.UnresolvedPickReason(ctx, eventID)
	if reason != "" && fetchErr != nil && providerRefused(fetchErr) {
		_ = f.importer.DeferReconciliation(ctx, eventID, f.now().Add(6*time.Hour), reason, detail, source)
	} else if reason != "" {
		_ = f.importer.RecordReconciliationAttempt(ctx, eventID, reason, detail, source)
	}
	return fetchErr
}

// providerRefused reports whether a fetch failure is a provider refusing
// this host outright (401/403), as opposed to the fixture not being found.
func providerRefused(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "HTTP 401") || strings.Contains(msg, "HTTP 403")
}

// reconcileFetch refreshes terminal details for one fixture. It returns the
// provider that was fetched, if any. A missing FotMob link is looked up by date
// and the exact team/kickoff identity used by the pending-pick pass.
func (f *Football) reconcileFotmob(
	ctx context.Context,
	adapter *fotmob.Client,
	candidate store.ReconciliationCandidate,
	byDay map[string][]fotmob.Match,
) (string, error) {
	providers, err := f.importer.EventProviderIDs(ctx, candidate.EventID)
	if err != nil {
		return "", err
	}

	if id, ok := providers["fotmob"]; ok {
		matchID, err := strconv.ParseInt(id, 10, 64)
		if err == nil {
			if _, err := adapter.FetchCorners(ctx, matchID); err != nil {
				return "fotmob", err
			}
			return "fotmob", nil
		}
	}

	// No FotMob link: look for the finished fixture by the same identity rules
	// used elsewhere. Never link from a similar name alone. A refused date
	// feed falls through to search discovery below instead of aborting.
	var candidates []fotmob.Match
	var feedErr error
	for offset := -1; offset <= 1; offset++ {
		day := candidate.Kickoff.UTC().AddDate(0, 0, offset)
		key := day.Format("2006-01-02")
		matches, ok := byDay[key]
		if !ok {
			matches, err = adapter.FetchMatches(ctx, day)
			if err != nil {
				feedErr = err
				break
			}
			byDay[key] = matches
		}
		candidates = append(candidates, matches...)
	}
	match := bestSettledMatch(store.PendingPickEvent{
		EventID:    candidate.EventID,
		HomeTeamID: candidate.HomeTeamID,
		AwayTeamID: candidate.AwayTeamID,
		Home:       candidate.Home,
		Away:       candidate.Away,
		Kickoff:    candidate.Kickoff,
	}, candidates)
	if match == nil {
		// The date feed can refuse this host while search still answers.
		// Discovery by team name is only a lead: the link below plus the
		// settlement audit's identity check decide whether it is the fixture.
		match, err = f.searchFinishedMatch(ctx, adapter, candidate)
		if err != nil {
			return "", err
		}
	}
	if match == nil {
		return "", feedErr
	}
	if err := f.importer.FinalizeExistingEvent(ctx, candidate.EventID, "fotmob",
		strconv.FormatInt(match.ID, 10), match.StartUTC,
		match.HomeScore, match.AwayScore); err != nil {
		return "", err
	}
	if _, err := adapter.FetchCorners(ctx, match.ID); err != nil {
		return "fotmob", err
	}
	return "fotmob", nil
}

// searchFinishedMatch finds a finished FotMob fixture by team-name search
// when the date feed yields nothing. Both team keys must agree and the match
// date must be the fixture's UTC date; a name neighbour is never linked.
func (f *Football) searchFinishedMatch(ctx context.Context, adapter *fotmob.Client, candidate store.ReconciliationCandidate) (*fotmob.Match, error) {
	homeKey := normalize.FixtureKey(candidate.Home)
	awayKey := normalize.FixtureKey(candidate.Away)
	day := candidate.Kickoff.UTC().Format("2006-01-02")
	for _, term := range []string{candidate.Home, candidate.Away} {
		matches, err := adapter.SearchMatches(ctx, term)
		if err != nil {
			return nil, fmt.Errorf("fotmob search %q: %w", term, err)
		}
		for i := range matches {
			match := &matches[i]
			if !match.Finished || match.StartUTC.IsZero() ||
				match.StartUTC.UTC().Format("2006-01-02") != day {
				continue
			}
			if discoveryTeamMatch(homeKey, normalize.FixtureKey(match.Home)) &&
				discoveryTeamMatch(awayKey, normalize.FixtureKey(match.Away)) {
				return match, nil
			}
		}
	}
	return nil, nil
}

// espnSlugByCompetition maps our competition names to ESPN league slugs
// for competitions whose stored slug is not itself an ESPN path
// (the stored slug is "italy-serie-a"; ESPN serves it at "ita.1").
var espnSlugByCompetition = map[string]string{
	"Germany. Bundesliga":                     "ger.1",
	"Italy. Serie A":                          "ita.1",
	"Spain. La Liga":                          "esp.1",
	"Spain. Segunda Division":                 "esp.2",
	"France. Ligue 2":                         "fra.2",
	"Portugal. Primeira Liga":                 "por.1",
	"Netherlands. Eredivisie":                 "ned.1",
	"Netherlands. Eerste Divisie":             "ned.2",
	"England. Championship":                   "eng.2",
	"England. FA Cup":                         "eng.fa",
	"England. National League":                "eng.5",
	"Scotland. Championship":                  "sco.2",
	"South Africa. Premier Soccer League":     "rsa.1",
	"Peru. Liga 1":                            "per.1",
	"Japan. J-League":                         "jpn.1",
	"Australia. A League":                     "aus.1",
	"Turkey. SuperLiga":                       "tur.1",
	"Russia. Premier League":                  "rus.1",
	"Mexico. Liga MX":                         "mex.1",
	"Ecuador. Serie A":                        "ecu.1",
	"Colombia. Categoria Primera A":           "col.1",
	"Venezuela. Primera Division":             "ven.1",
	"Guatemala. Liga Nacional":                "gua.1",
	"Saudi Arabia. Saudi Professional League": "ksa.1",
	"Bolivia. Primera Division":               "bol.1",
	"Honduras. Liga Nacional":                 "hon.1",
	"Austria. Bundesliga":                     "aut.1",
	"Netherlands. KNVB Beker":                 "ned.cup",
}

// reconcileESPN fetches the ESPN summary for a linked fixture. The payload
// is cached by the shared client; SyncCornerOutcomes then decodes it and
// applies the same strict identity check as every other source. A completed
// match closes the event so that sync can see it.
//
// A fixture with no ESPN link is looked up on the league scoreboard when the
// competition maps to an ESPN league code. Discovery is only a lead: the link
// is written only for a finished fixture whose teams and kickoff match, and
// the outcome sync still has to agree on names and kickoff before the pair
// can settle anything.
func (f *Football) reconcileESPN(ctx context.Context, candidate store.ReconciliationCandidate) (string, bool, error) {
	providers, err := f.importer.EventProviderIDs(ctx, candidate.EventID)
	if err != nil {
		return "", false, err
	}
	id, ok := providers["espn"]
	ref := candidate.ESPNRef
	code, mapped := espnSlugByCompetition[candidate.Competition]
	if mapped && code != "" {
		ref = code
	}
	if ref == "" {
		return "", false, nil
	}
	if !ok {
		if !mapped || code == "" {
			return "", false, nil
		}
		foundID, err := f.discoverESPNEvent(ctx, code, candidate)
		if err != nil {
			return "espn", false, err
		}
		if foundID == "" {
			return "", false, nil
		}
		id = foundID
	}
	stats, err := espn.New(f.http).FetchMatchStats(ctx, ref, id)
	if err != nil {
		return "espn", false, err
	}
	if !stats.Completed || stats.HomeCorners == nil || stats.AwayCorners == nil {
		return "espn", false, nil
	}
	if stats.HomeScore != nil && stats.AwayScore != nil {
		if err := f.importer.FinalizeExistingEvent(ctx, candidate.EventID, "espn",
			id, candidate.Kickoff, stats.HomeScore, stats.AwayScore); err != nil {
			return "espn", false, err
		}
	}
	return "espn", true, nil
}

// discoverESPNEvent looks for the finished fixture on ESPN's league
// scoreboard and links it when both teams and the kickoff agree. The
// neighbouring dates are checked because ESPN files by its own timezone, so
// a late kickoff can sit under the previous or next calendar date. It returns
// the ESPN event id, or "" when no fixture matches.
func (f *Football) discoverESPNEvent(ctx context.Context, code string, candidate store.ReconciliationCandidate) (string, error) {
	client := espn.New(f.http)
	var states []providers.LiveState
	var errs []error
	for offset := -1; offset <= 1; offset++ {
		day := candidate.Kickoff.UTC().AddDate(0, 0, offset).Format("20060102")
		batch, err := client.FetchScoreboardByCode(ctx, code, day)
		if err != nil {
			errs = append(errs, fmt.Errorf("espn scoreboard %s %s: %w", code, day, err))
			continue
		}
		states = append(states, batch...)
	}
	match := bestESPNFixture(candidate, states)
	if match == nil {
		if len(states) == 0 && len(errs) > 0 {
			return "", errors.Join(errs...)
		}
		return "", nil
	}
	if err := f.importer.FinalizeExistingEvent(ctx, candidate.EventID, "espn",
		match.ProviderEventID, match.StartUTC, match.HomeScore, match.AwayScore); err != nil {
		return "", fmt.Errorf("link espn event %d: %w", candidate.EventID, err)
	}
	return match.ProviderEventID, nil
}

// bestESPNFixture finds the finished ESPN fixture for a tracked event. Both
// team keys have to agree and the kickoff must be close, so a same-day match
// between different sides is never used - the same identity rule the FotMob
// lookup applies.
func bestESPNFixture(candidate store.ReconciliationCandidate, states []providers.LiveState) *providers.LiveState {
	homeKey := normalize.FixtureKey(candidate.Home)
	awayKey := normalize.FixtureKey(candidate.Away)
	var best *providers.LiveState
	bestDelta := 25 * time.Minute
	for i := range states {
		state := &states[i]
		if state.Status != providers.StatusFinished || state.HomeScore == nil || state.AwayScore == nil || state.StartUTC.IsZero() {
			continue
		}
		delta := state.StartUTC.Sub(candidate.Kickoff)
		if delta < 0 {
			delta = -delta
		}
		if delta > bestDelta {
			continue
		}
		if !discoveryTeamMatch(homeKey, normalize.FixtureKey(state.HomeName)) ||
			!discoveryTeamMatch(awayKey, normalize.FixtureKey(state.AwayName)) {
			continue
		}
		best = state
		bestDelta = delta
	}
	return best
}

// reconcileFetch tries ESPN first (it answers this host reliably), then
// FotMob, then the secondary source even when FotMob lists the fixture but
// cannot publish a final pair. All payloads stay available to the audit.
func (f *Football) reconcileFetch(ctx context.Context, adapter *fotmob.Client, candidate store.ReconciliationCandidate, byDay map[string][]fotmob.Match) (string, error) {
	source, espnDone, espnErr := f.reconcileESPN(ctx, candidate)
	if espnErr == nil && espnDone {
		// Payload cached; the outcome sync after fetching decides.
		return source, nil
	}
	source2, primaryErr := f.reconcileFotmob(ctx, adapter, candidate, byDay)
	if source2 != "" {
		source = source2
	}
	secondary, err := f.reconcileScangoal(ctx, candidate)
	if secondary != "" {
		source = secondary
	}
	return source, errors.Join(espnErr, primaryErr, err)
}
