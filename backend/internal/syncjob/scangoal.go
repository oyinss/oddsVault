package syncjob

import (
	"context"
	"errors"
	"fmt"

	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/scangoal"
	"github.com/oyins/oddsvault/backend/internal/store"
)

func (f *Football) reconcileScangoal(ctx context.Context, c store.ReconciliationCandidate) (source string, resultErr error) {
	runID, err := f.importer.StartRun(ctx, "scangoal", "reconcile_final_corners")
	if err != nil {
		return "", err
	}
	stats := store.ImportStats{}
	defer func() { resultErr = errors.Join(resultErr, f.importer.FinishRun(ctx, runID, stats, resultErr)) }()
	adapter := scangoal.New(f.http)
	ids, err := f.importer.EventProviderIDs(ctx, c.EventID)
	if err != nil {
		return "", err
	}
	slugs := []string{}
	if id := ids["scangoal"]; id != "" {
		slugs = append(slugs, id)
	} else {
		slugs, err = adapter.Search(ctx, c.Kickoff, c.Home)
		if err != nil {
			return "", err
		}
	}
	// A broad search must not turn a retry into an unbounded crawl.
	if len(slugs) > 20 {
		return "", fmt.Errorf("scangoal: fixture search is ambiguous (%d links)", len(slugs))
	}
	var matched *providers.FinalCorners
	var fetchErrors []error
	for _, id := range slugs {
		stats.Received++
		final, err := adapter.Fetch(ctx, id)
		if err != nil {
			stats.Skipped++
			fetchErrors = append(fetchErrors, fmt.Errorf("scangoal %s: %w", id, err))
			continue
		}
		ok, err := f.importer.MatchesCornerCandidate(ctx, final, c, "scangoal")
		if err != nil {
			return "", err
		}
		if !ok {
			stats.Skipped++
			continue
		}
		if matched != nil {
			return "", fmt.Errorf("scangoal: multiple fixtures match event %d", c.EventID)
		}
		matched = &final
	}
	if matched == nil {
		return "", errors.Join(fetchErrors...)
	}
	// Link only; this source must never overwrite an existing final score.
	if err := f.importer.LinkProviderID(ctx, c.EventID, "scangoal", matched.ID, matched.Kickoff, "finished"); err != nil {
		return "", err
	}
	stats.Updated++
	return "scangoal", nil
}
