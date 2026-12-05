package syncjob

import (
	"context"
	"errors"
	"fmt"
	"strconv"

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
	candidates, err := f.importer.ReconciliationCandidates(ctx, f.now(), 50)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}

	adapter := fotmob.New(f.http)
	byDay := map[string][]fotmob.Match{}
	sources := map[int64]string{}
	var errs []error
	fetched := 0

	for _, candidate := range candidates {
		if outcome, err := f.importer.CornerOutcome(ctx, candidate.EventID); err == nil && outcome != nil && outcome.VerificationStatus == "verified" {
			continue
		}
		source, err := f.reconcileFetch(ctx, adapter, candidate, byDay)
		if err != nil {
			errs = append(errs, fmt.Errorf("reconcile %d: %w", candidate.EventID, err))
		}
		if source != "" {
			sources[candidate.EventID] = source
			fetched++
		}
	}

	settled, err := f.importer.SettlePaperPicks(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}

	for _, candidate := range candidates {
		reason, detail := f.importer.UnresolvedPickReason(ctx, candidate.EventID)
		if reason == "" {
			// The audit settled it; no retry state is needed.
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
	if _, err := f.importer.SettlePaperPicks(ctx); err != nil {
		return err
	}
	reason, detail := f.importer.UnresolvedPickReason(ctx, eventID)
	if reason != "" {
		_ = f.importer.RecordReconciliationAttempt(ctx, eventID, reason, detail, source)
	}
	return fetchErr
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
	// used elsewhere. Never link from a similar name alone.
	var candidates []fotmob.Match
	for offset := -1; offset <= 1; offset++ {
		day := candidate.Kickoff.UTC().AddDate(0, 0, offset)
		key := day.Format("2006-01-02")
		matches, ok := byDay[key]
		if !ok {
			matches, err = adapter.FetchMatches(ctx, day)
			if err != nil {
				return "", err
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
		return "", nil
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

// reconcileFetch tries the secondary source even when FotMob lists the fixture
// but cannot publish a final pair. Both payloads stay available to the audit.
func (f *Football) reconcileFetch(ctx context.Context, adapter *fotmob.Client, candidate store.ReconciliationCandidate, byDay map[string][]fotmob.Match) (string, error) {
	source, primaryErr := f.reconcileFotmob(ctx, adapter, candidate, byDay)
	secondary, err := f.reconcileScangoal(ctx, candidate)
	if secondary != "" {
		source = secondary
	}
	return source, errors.Join(primaryErr, err)
}
