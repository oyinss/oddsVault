// Package syncjob orchestrates provider fetches into the importer.
package syncjob

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/oyins/oddsvault/backend/internal/competitions"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/providers/footballdata"
	"github.com/oyins/oddsvault/backend/internal/providers/openfootball"
	"github.com/oyins/oddsvault/backend/internal/providers/openmatchday"
	"github.com/oyins/oddsvault/backend/internal/store"
)

// Football syncs the enabled football competitions.
type Football struct {
	http     *providers.Client
	importer *store.Importer
	log      *slog.Logger
	now      func() time.Time
	// formMisses remembers matches a provider lists without statistics, so a
	// bounded backfill does not spend its request budget on them twice.
	formMisses sync.Map
}

// NewFootball builds the football sync job.
func NewFootball(client *providers.Client, importer *store.Importer, log *slog.Logger) *Football {
	if log == nil {
		log = slog.Default()
	}
	return &Football{http: client, importer: importer, log: log, now: time.Now}
}

// Run syncs every enabled competition. A failure in one provider does not stop
// the others; all errors are returned together.
func (f *Football) Run(ctx context.Context) error {
	selected, err := competitions.Selected()
	if err != nil {
		return err
	}
	season := competitions.CurrentSeason(f.now().UTC())

	var errs []error
	for _, comp := range selected {
		if err := f.syncOpenFootball(ctx, comp, season); err != nil {
			errs = append(errs, err)
		}
		if err := f.syncFootballData(ctx, comp, season); err != nil {
			errs = append(errs, err)
		}
		if err := f.syncOpenMatchday(ctx, comp, season); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (f *Football) syncOpenFootball(ctx context.Context, comp competitions.Competition, season competitions.Season) error {
	const provider = "openfootball"
	const jobType = "sync_football_fixtures"

	runID, err := f.importer.StartRun(ctx, provider, jobType)
	if err != nil {
		return err
	}

	stats, syncErr := func() (store.ImportStats, error) {
		adapter := openfootball.New(f.http)
		fixtures, err := adapter.FetchSeason(ctx, comp.Slug, season.Name, season.Directory, comp.OpenFootballFile, true)
		if err != nil {
			return store.ImportStats{}, err
		}
		return f.importer.ImportFixtures(ctx, comp, season, fixtures, true)
	}()

	if finishErr := f.importer.FinishRun(ctx, runID, stats, syncErr); finishErr != nil {
		f.log.Error("failed to record import run", slog.String("error", finishErr.Error()))
	}
	if syncErr != nil {
		return fmt.Errorf("%s %s: %w", provider, comp.Slug, syncErr)
	}
	f.log.Info("fixtures imported",
		slog.String("provider", provider),
		slog.String("competition", comp.Slug),
		slog.String("season", season.Name),
		slog.Int("received", stats.Received),
		slog.Int("inserted", stats.Inserted),
		slog.Int("updated", stats.Updated),
		slog.Int("skipped", stats.Skipped))
	return nil
}

func (f *Football) syncFootballData(ctx context.Context, comp competitions.Competition, season competitions.Season) error {
	const provider = "football-data"
	const jobType = "sync_football_results"

	runID, err := f.importer.StartRun(ctx, provider, jobType)
	if err != nil {
		return err
	}

	var evidenceStats store.ImportStats
	stats, syncErr := func() (store.ImportStats, error) {
		adapter := footballdata.New(f.http)
		fixtures, err := adapter.FetchSeason(ctx, comp.Slug, season.Name, season.Code, comp.FootballDataDivision, true)
		if err != nil {
			return store.ImportStats{}, err
		}
		stats, err := f.importer.ImportFixtures(ctx, comp, season, fixtures, true)
		if err != nil {
			return stats, err
		}
		// Link evidence after the import, so a first run can tie rows to the
		// events it just created rather than skipping them.
		evidenceStats = f.linkFixtureCorners(ctx, comp, fixtures,
			fmt.Sprintf("https://www.football-data.co.uk/mmz4281/%s/%s.csv", season.Code, comp.FootballDataDivision))
		return stats, nil
	}()

	if finishErr := f.importer.FinishRun(ctx, runID, stats, syncErr); finishErr != nil {
		f.log.Error("failed to record import run", slog.String("error", finishErr.Error()))
	}
	if syncErr != nil {
		return fmt.Errorf("%s %s: %w", provider, comp.Slug, syncErr)
	}
	f.log.Info("results imported",
		slog.String("provider", provider),
		slog.String("competition", comp.Slug),
		slog.String("season", season.Name),
		slog.Int("received", stats.Received),
		slog.Int("inserted", stats.Inserted),
		slog.Int("updated", stats.Updated),
		slog.Int("skipped", stats.Skipped),
		slog.Int("corner_evidence_linked", evidenceStats.Inserted),
		slog.Int("corner_evidence_skipped", evidenceStats.Skipped))
	return nil
}

// linkFixtureCorners turns each finished row that publishes a corner pair into
// cached source evidence. The import itself has already created or matched the
// events; this step only links a row to exactly one of them and never invents a
// fixture.
func (f *Football) linkFixtureCorners(ctx context.Context, comp competitions.Competition, fixtures []providers.Fixture, sourceURL string) store.ImportStats {
	stats := store.ImportStats{}
	now := f.now().UTC()
	for _, fixture := range fixtures {
		if fixture.Corners == nil || !fixture.Finished() {
			continue
		}
		stats.Received++
		payload, err := providers.CornerEvidence{
			Provider:        fixture.Provider,
			ProviderEventID: fixture.ProviderEventID,
			SourceURL:       sourceURL,
			Competition:     comp.Name,
			Date:            fixture.StartDate.UTC().Format("2006-01-02"),
			Home:            fixture.Home.Name,
			Away:            fixture.Away.Name,
			FullTimeHome:    fixture.HomeScore,
			FullTimeAway:    fixture.AwayScore,
			HalftimeHome:    fixture.HomeScoreHT,
			HalftimeAway:    fixture.AwayScoreHT,
			FullTime:        fixture.Corners,
			CapturedAt:      now,
		}.Encode()
		if err != nil {
			f.log.Warn("corner evidence encode failed", slog.String("error", err.Error()))
			stats.Skipped++
			continue
		}
		linked, reason, err := f.importer.LinkCornerEvidence(ctx, store.CornerEvidenceLink{
			CompetitionSlug: comp.Slug,
			Provider:        fixture.Provider,
			ProviderEventID: fixture.ProviderEventID,
			SourceURL:       sourceURL,
			Date:            fixture.StartDate,
			HomeName:        fixture.Home.Name,
			AwayName:        fixture.Away.Name,
			FullTimeHome:    fixture.HomeScore,
			FullTimeAway:    fixture.AwayScore,
			Payload:         payload,
			CapturedAt:      now,
		})
		switch {
		case err != nil:
			f.log.Warn("corner evidence link failed", slog.String("error", err.Error()))
			stats.Skipped++
		case linked:
			stats.Inserted++
		default:
			stats.Skipped++
			f.log.Debug("corner evidence skipped", slog.String("reason", reason),
				slog.String("home", fixture.Home.Name), slog.String("away", fixture.Away.Name))
		}
	}
	return stats
}

// syncOpenMatchday adds the historical compilation for the competitions it
// covers. It is results-only, so it never creates fixtures; a row is linked to
// an existing finished event or skipped.
func (f *Football) syncOpenMatchday(ctx context.Context, comp competitions.Competition, season competitions.Season) error {
	if comp.OpenMatchdayFolder == "" {
		return nil
	}
	const provider = "open-matchday"
	const jobType = "backfill_corner_evidence"

	runID, err := f.importer.StartRun(ctx, provider, jobType)
	if err != nil {
		return err
	}
	var stats store.ImportStats
	syncErr := func() error {
		adapter := openmatchday.New(f.http)
		rows, err := adapter.FetchSeason(ctx, comp.Slug, comp.Name, season.Code, comp.OpenMatchdayFolder)
		if err != nil {
			return err
		}
		now := f.now().UTC()
		for _, row := range rows {
			if row.FullTime == nil {
				continue
			}
			stats.Received++
			payload, err := row.Evidence(now).Encode()
			if err != nil {
				stats.Skipped++
				continue
			}
			linked, reason, err := f.importer.LinkCornerEvidence(ctx, store.CornerEvidenceLink{
				CompetitionSlug: comp.Slug,
				Provider:        provider,
				ProviderEventID: row.ProviderEventID,
				SourceURL:       row.SourceURL,
				Date:            mustDate(row.Date),
				HomeName:        row.Home,
				AwayName:        row.Away,
				FullTimeHome:    row.FullTimeHome,
				FullTimeAway:    row.FullTimeAway,
				Payload:         payload,
				CapturedAt:      now,
			})
			switch {
			case err != nil:
				f.log.Warn("open-matchday evidence link failed", slog.String("error", err.Error()))
				stats.Skipped++
			case linked:
				stats.Inserted++
			default:
				stats.Skipped++
				f.log.Debug("open-matchday evidence skipped", slog.String("reason", reason),
					slog.String("home", row.Home), slog.String("away", row.Away))
			}
		}
		return nil
	}()
	if finishErr := f.importer.FinishRun(ctx, runID, stats, syncErr); finishErr != nil {
		f.log.Error("failed to record import run", slog.String("error", finishErr.Error()))
	}
	if syncErr != nil {
		return fmt.Errorf("%s %s: %w", provider, comp.Slug, syncErr)
	}
	f.log.Info("historical corner evidence linked",
		slog.String("provider", provider),
		slog.String("competition", comp.Slug),
		slog.String("season", season.Name),
		slog.Int("rows", stats.Received),
		slog.Int("linked", stats.Inserted),
		slog.Int("skipped", stats.Skipped))
	return nil
}

func mustDate(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
