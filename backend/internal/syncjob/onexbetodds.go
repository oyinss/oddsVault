package syncjob

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/onexbet"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// RunOnexbetCornerOdds captures only live matches with published corner counts,
// the same set eligible for the corner board. It never creates fixtures.
func (f *Football) RunOnexbetCornerOdds(ctx context.Context) (runErr error) {
	runID, err := f.importer.StartRun(ctx, "onexbet", "sync_corner_odds")
	if err != nil {
		return err
	}
	stats := store.ImportStats{}
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		runErr = errors.Join(runErr, f.importer.FinishRun(finishCtx, runID, stats, runErr))
	}()
	adapter := onexbet.New(f.http)
	events, err := adapter.FetchLive(ctx)
	if err != nil {
		return fmt.Errorf("corner odds live events: %w", err)
	}
	var errs []error
	unmatched, unmapped, quotes := 0, 0, 0
	for _, event := range events {
		if event.Status != providers.StatusLive || event.HomeCorners == nil || event.AwayCorners == nil {
			continue
		}
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		stats.Received++
		capture, err := adapter.FetchCornerOdds(ctx, event.ProviderEventID)
		if err != nil {
			errs = append(errs, err)
			stats.Skipped++
			continue
		}
		inserted, matched, err := f.importer.SaveCornerOdds(ctx, runID, event.LeagueID, event.Home, event.Away, event.StartUTC, capture)
		if err != nil {
			errs = append(errs, fmt.Errorf("corner odds event %s: %w", event.ProviderEventID, err))
			stats.Skipped++
			continue
		}
		if inserted {
			stats.Inserted++
			quotes += len(capture.Quotes)
		} else {
			stats.Skipped++
		}
		if !matched {
			unmatched++
		}
		unmapped += capture.Unmapped
	}
	f.log.InfoContext(ctx, "1xbet corner odds captured", "run_id", runID, "events", stats.Received, "captures", stats.Inserted, "quotes", quotes, "unmatched", unmatched, "unmapped", unmapped, "errors", len(errs))
	return errors.Join(errs...)
}
