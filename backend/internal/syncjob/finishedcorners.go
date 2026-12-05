package syncjob

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/oyins/oddsvault/backend/internal/providers/fotmob"
)

// RunFinishedCorners closes out tracked events whose match has ended.
//
// 1xBet removes a fixture from its live feed at full time and GetGameZip stops
// answering for it, so the last live corner count can never become a final
// result. FotMob keeps publishing the finished match with an explicit FT marker
// and the final corner pair. This pass links that response to the event we
// already track, replaces the last live count, marks the event finished and
// records the result. The paper-pick audit can then settle against the cached
// full-time response instead of guessing from elapsed time.
func (f *Football) RunFinishedCorners(ctx context.Context) error {
	adapter := fotmob.New(f.http)
	var errs []error
	checked, saved := 0, 0

	// Today and yesterday, because a late kickoff can finish after midnight UTC.
	for offset := 0; offset <= 1; offset++ {
		day := f.now().UTC().AddDate(0, 0, -offset)
		matches, err := adapter.FetchMatches(ctx, day)
		if err != nil {
			errs = append(errs, fmt.Errorf("fotmob finished %s: %w", day.Format("2006-01-02"), err))
			continue
		}
		for _, match := range matches {
			if !match.Finished || match.HomeScore == nil || match.AwayScore == nil || match.StartUTC.IsZero() {
				continue
			}
			event, err := f.importer.FindEventByPartialTeams(ctx, "football", match.Home, match.Away, match.StartUTC)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if event == nil {
				continue
			}
			// Already closed: do not re-fetch its corners on every run.
			status, err := f.importer.EventStatus(ctx, event.EventID)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if status == "finished" {
				continue
			}
			checked++

			// Link the full-time provider id and close the existing event. This
			// never creates an event, so a slightly different spelling cannot
			// duplicate a fixture we already track.
			if err := f.importer.FinalizeExistingEvent(ctx, event.EventID, "fotmob",
				strconv.FormatInt(match.ID, 10), match.StartUTC,
				match.HomeScore, match.AwayScore); err != nil {
				errs = append(errs, fmt.Errorf("finish event %d: %w", event.EventID, err))
				continue
			}

			// FetchCorners caches the full-time payload under match/<id>, which
			// is the evidence the settlement audit reads.
			corners, err := adapter.FetchCorners(ctx, match.ID)
			if err != nil {
				errs = append(errs, fmt.Errorf("fotmob final corners %d: %w", match.ID, err))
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
	}

	f.log.Info("finished corners closed", "checked", checked, "saved", saved)
	return errors.Join(errs...)
}
