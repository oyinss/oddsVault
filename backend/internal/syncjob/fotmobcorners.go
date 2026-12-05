package syncjob

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/fotmob"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// RunFotmobLive discovers live fixtures FotMob carries that ESPN did not list,
// then fills corner counts from FotMob for every live match it can match.
//
// Discovery only creates a competition and an event for a pairing that is not
// already stored, so a fixture ESPN already imported is never duplicated. A
// fixture imported here is marked provisional: the team-name match is weaker
// than an ESPN id.
func (f *Football) RunFotmobLive(ctx context.Context) error {
	adapter := fotmob.New(f.http)

	matches, err := adapter.FetchMatches(ctx, f.now().UTC())
	if err != nil {
		return fmt.Errorf("fotmob matches: %w", err)
	}

	live := make([]fotmob.Match, 0, len(matches))
	for _, match := range matches {
		if match.Live {
			live = append(live, match)
		}
	}
	if len(live) == 0 {
		return nil
	}

	var errs []error

	// Pass 1: import fixtures we do not already have.
	states := make([]providers.LiveState, 0, len(live))
	for _, match := range live {
		existing, err := f.importer.FindEventByPartialTeams(ctx, "football", match.Home, match.Away, match.StartUTC)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if existing != nil {
			// A fixture we discovered earlier keeps its clock and score fresh.
			// An ESPN-owned event is left alone: its state belongs to ESPN.
			linked, linkErr := f.importer.EventLinkedToProvider(ctx, existing.EventID, "fotmob")
			if linkErr != nil {
				errs = append(errs, linkErr)
				continue
			}
			if linked {
				if err := f.importer.RefreshLiveState(ctx, existing.EventID, "fotmob",
					match.Detail, match.HomeScore, match.AwayScore); err != nil {
					errs = append(errs, err)
				}
			}
			continue
		}

		slug, err := f.importer.EnsureCompetitionByFotmob(ctx, "football", match.LeagueID, match.LeagueName)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		states = append(states, providers.LiveState{
			Provider:        "fotmob",
			ProviderEventID: strconv.FormatInt(match.ID, 10),
			Sport:           "football",
			CompetitionSlug: slug,
			StartUTC:        match.StartUTC,
			Status:          providers.StatusLive,
			Detail:          match.Detail,
			HomeName:        match.Home,
			AwayName:        match.Away,
			HomeScore:       match.HomeScore,
			AwayScore:       match.AwayScore,
		})
	}

	if len(states) > 0 {
		stats, applyErr := f.importer.ApplyLive(ctx, states)
		f.importer.LogLive(stats, applyErr)
		if applyErr != nil {
			errs = append(errs, applyErr)
		}
	}

	// Pass 2: fill corners for every live match that now has an event.
	saved := 0
	unmatched := 0
	for _, match := range live {
		event, err := f.importer.FindEventByPartialTeams(ctx, "football", match.Home, match.Away, match.StartUTC)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if event == nil {
			unmatched++
			continue
		}

		corners, err := adapter.FetchCorners(ctx, match.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("fotmob corners %d: %w", match.ID, err))
			continue
		}
		// The attacking line is collected even when no corner pair is published;
		// the two use the same payload but answer different questions.
		f.captureObservation(ctx, adapter, match.ID, event.EventID,
			event.HomeTeamID, event.AwayTeamID)
		// A missing pair never overwrites a count another provider published.
		if corners.Home == nil || corners.Away == nil {
			continue
		}

		if err := f.importer.SaveCorners(ctx, event.EventID, "fotmob",
			event.HomeTeamID, event.AwayTeamID, corners.Home, corners.Away); err != nil {
			errs = append(errs, err)
			continue
		}
		saved++
	}

	// Pass 3: every live match we already link to FotMob, even if it did not
	// appear on today's board. A match that kicked off before midnight is still
	// live, and its corners must keep updating.
	staleSaved := 0
	candidates, err := f.importer.LiveFotmobCandidates(ctx, 80)
	if err != nil {
		errs = append(errs, err)
	}
	for _, candidate := range candidates {
		id, convErr := strconv.ParseInt(candidate.ProviderEventID, 10, 64)
		if convErr != nil {
			continue
		}
		corners, err := adapter.FetchCorners(ctx, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("fotmob corners %d: %w", id, err))
			continue
		}
		// Collect the attacking line before the corner guard: a live match can
		// publish shots and possession without a usable corner pair yet.
		f.captureObservation(ctx, adapter, id, candidate.EventID,
			candidate.HomeTeamID, candidate.AwayTeamID)
		// An absent pair never clears a count another provider published.
		if corners.Home == nil || corners.Away == nil {
			continue
		}
		if err := f.importer.SaveCorners(ctx, candidate.EventID, "fotmob",
			candidate.HomeTeamID, candidate.AwayTeamID, corners.Home, corners.Away); err != nil {
			errs = append(errs, err)
			continue
		}
		_ = f.importer.RecordCornerSnapshot(ctx, candidate.EventID,
			parseClockMinute(candidate.Detail), *corners.Home, *corners.Away)
		staleSaved++
	}

	f.log.Info("fotmob live refreshed",
		"live", len(live),
		"discovered", len(states),
		"corners", saved,
		"linked_refreshed", len(candidates),
		"linked_saved", staleSaved,
		"unmatched", unmatched)
	return errors.Join(errs...)
}

// captureObservation stores the attacking line the same matchDetails payload
// carries. It is one cache read after the corner fetch, not a second request,
// and the write is append-only and per minute so a repeated poll is a no-op.
func (f *Football) captureObservation(ctx context.Context, adapter *fotmob.Client,
	matchID, eventID, homeTeamID, awayTeamID int64) {
	obs, err := adapter.FetchObservation(ctx, matchID)
	if err != nil {
		f.log.Debug("match observation unavailable",
			"slog", "fotmob", "match", matchID, "error", err.Error())
		return
	}
	if obs.Status == "scheduled" || !obs.HasData() {
		return
	}
	if err := f.importer.RecordMatchObservation(ctx, store.MatchObservation{
		EventID:     eventID,
		Provider:    "fotmob",
		HomeTeamID:  homeTeamID,
		AwayTeamID:  awayTeamID,
		Home:        observationLine(obs.Home),
		Away:        observationLine(obs.Away),
		Status:      obs.Status,
		Period:      obs.Period,
		Minute:      obs.Minute,
		CapturedAt:  f.now().UTC(),
		SourceURL:   fmt.Sprintf("https://www.fotmob.com/match/%d", matchID),
		PayloadHash: obs.PayloadHash,
	}); err != nil {
		f.log.Warn("match observation not stored", "event", eventID, "error", err.Error())
	}
}

func observationLine(line fotmob.ObservationLine) store.ObservationLine {
	return store.ObservationLine{
		Possession:       line.Possession,
		Shots:            line.Shots,
		ShotsOnTarget:    line.ShotsOnTarget,
		BigChances:       line.BigChances,
		Attacks:          line.Attacks,
		DangerousAttacks: line.DangerousAttacks,
		XG:               line.XG,
		Passes:           line.Passes,
		Corners:          line.Corners,
		YellowCards:      line.YellowCards,
		RedCards:         line.RedCards,
		Missing:          line.Missing,
	}
}
