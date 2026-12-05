// Command sports-sync imports fixtures and results from public sports-data
// providers. Phase 1A covers football: OpenFootball for the schedule and
// football-data.co.uk for results.
//
// Run continuously:  sports-sync
// Run once and exit: sports-sync -once
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/oyins/oddsvault/backend/internal/config"
	"github.com/oyins/oddsvault/backend/internal/database"
	"github.com/oyins/oddsvault/backend/internal/dedupe"
	"github.com/oyins/oddsvault/backend/internal/logging"
	"github.com/oyins/oddsvault/backend/internal/providers"
	"github.com/oyins/oddsvault/backend/internal/store"
	"github.com/oyins/oddsvault/backend/internal/syncjob"
	"github.com/oyins/oddsvault/backend/internal/worker"
)

const syncInterval = 6 * time.Hour

func main() {
	once := flag.Bool("once", false, "run one sync and exit")
	live := flag.Bool("live", false, "poll live scores once and exit")
	fixtures := flag.Bool("fixtures", false, "rebuild multi-sport fixtures once and exit")
	corners := flag.Bool("corners", false, "refresh live corner counts once and exit")
	allLive := flag.Bool("alllive", false, "import every live soccer fixture once and exit")
	fotmob := flag.Bool("fotmob", false, "refresh live corners from FotMob once and exit")
	finishedCorners := flag.Bool("finished-corners", false, "close out finished matches with final corners once and exit")
	settlePending := flag.Bool("settle-pending", false, "look for final evidence for every pending paper pick once and exit")
	reconcile := flag.Bool("reconcile", false, "reconcile finished fixtures with unresolved corner picks once and exit")
	cornerForm := flag.Bool("corner-form", false, "backfill recent corner history for board teams once and exit")
	attack := flag.Bool("attack", false, "backfill goal minutes and attacking stats once and exit")
	onexbetFlag := flag.Bool("onexbet", false, "import 1xBet live football once and exit")
	onexbetOdds := flag.Bool("onexbet-odds", false, "capture 1xBet full-match corner odds once and exit")
	logos := flag.Bool("logos", false, "resolve missing team badges once and exit")
	flag.Parse()

	var err error
	switch {
	case *onexbetOdds:
		err = runOnexbetOnce(true)
	case *cornerForm:
		err = runCornerFormOnce()
	case *attack:
		err = runAttackOnce()
	case *logos:
		err = runLogosOnce()
	case *onexbetFlag:
		err = runOnexbetOnce(false)
	case *settlePending:
		err = runSettlePendingOnce()
	case *reconcile:
		err = runReconcileOnce()
	case *finishedCorners:
		err = runFinishedCornersOnce()
	case *fotmob:
		err = runFotmobOnce()
	case *allLive:
		err = runAllLiveOnce()
	case *corners:
		err = runLiveCornersOnce()
	case *fixtures:
		err = runMultiSportOnce()
	case *live:
		err = runLiveOnce()
	case *once:
		err = runOnce()
	default:
		err = worker.Boot("oddsvault-sports-sync", buildJobs)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "sports-sync: %v\n", err)
		os.Exit(1)
	}
}

// runLiveOnce refreshes live state only. Useful after adding a competition, and
// as a manual check that a provider is still answering.
func runLiveOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunLive(ctx)
}

// runMultiSportOnce rebuilds the non-football fixture list only.
func runMultiSportOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunMultiSportFixtures(ctx)
}

// runLogosOnce resolves missing badges for teams playing right now.
func runLogosOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunMissingLogos(ctx)
}

// runOnexbetOnce imports the live football feed from 1xBet once.
func runOnexbetOnce(odds bool) error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	if odds {
		return football.RunOnexbetCornerOdds(ctx)
	}
	return football.RunOnexbetLive(ctx)
}

// runFotmobOnce refreshes live corner counts from FotMob only.
func runFotmobOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunFotmobLive(ctx)
}

// runSettlePendingOnce looks for final evidence for every pending paper pick.
func runSettlePendingOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunSettlePendingPicks(ctx)
}

// runReconcileOnce retries every finished fixture with an unresolved pick.
func runReconcileOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunCornerReconciliation(ctx)
}

// runFinishedCornersOnce closes out finished tracked matches with final corners.
func runFinishedCornersOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunFinishedCorners(ctx)
}

// runCornerFormOnce fills recent corner history for the teams on the board.
func runCornerFormOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunCornerFormBackfill(ctx)
}

// runAttackOnce backfills goal timelines and attacking stats.
func runAttackOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunAttackBackfill(ctx)
}

// runAllLiveOnce imports the live fixtures found on ESPN's all-soccer board.
func runAllLiveOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunAllLive(ctx)
}

// runLiveCornersOnce refreshes corner counts for matches in progress only.
func runLiveCornersOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	return football.RunLiveCorners(ctx)
}

func runOnce() error {
	cfg, err := config.Load("oddsvault-sports-sync")
	if err != nil {
		return err
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Ping(ctx, pool, cfg.ConnectTimeout); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}

	football := syncjob.NewFootball(
		providers.NewClient(pool, logger, "OddsVault/0.1 (research)"),
		store.NewImporter(pool, logger),
		logger,
	)
	if err := football.Run(ctx); err != nil {
		return err
	}
	if err := football.RunCoverage(ctx); err != nil {
		return err
	}
	if err := football.RunCrests(ctx); err != nil {
		return err
	}
	return football.RunStats(ctx)
}

func buildJobs(_ context.Context, pool *pgxpool.Pool, log *slog.Logger, cfg config.Config) ([]worker.Job, error) {
	client := providers.NewClient(pool, log, "OddsVault/0.1 (research)")
	importer := store.NewImporter(pool, log)
	football := syncjob.NewFootball(client, importer, log)

	if cfg.RunOnStart {
		log.Info("worker runs jobs at startup", slog.String("reason", "JOB_RUN_ON_START"))
	}

	return []worker.Job{
		{
			Name:  "sync_football_fixtures",
			Every: syncInterval,
			Run:   football.Run,
		},
		{
			Name:  "sync_multi_sport_fixtures",
			Every: syncInterval,
			Run:   football.RunMultiSportFixtures,
		},
		{
			Name:  "sync_all_live_soccer",
			Every: 2 * time.Minute,
			Run:   football.RunAllLive,
		},
		{
			Name:  "cleanup_stale_live",
			Every: 15 * time.Minute,
			Run: func(ctx context.Context) error {
				updated, err := importer.CleanupStaleLive(ctx)
				if err != nil {
					return err
				}
				if updated > 0 {
					log.Info("stale live events cleared", slog.Int64("updated", updated))
				}
				return nil
			},
		},
		{
			Name:  "dedupe_live_events",
			Every: 10 * time.Minute,
			Run: func(ctx context.Context) error {
				result, err := dedupe.Run(ctx, pool, true)
				if err != nil {
					return err
				}
				if result.Merged > 0 {
					log.Info("duplicate live events merged", slog.Int("merged", result.Merged))
				}
				return nil
			},
		},
		{
			Name:  "sync_missing_logos",
			Every: 10 * time.Minute,
			Run:   football.RunMissingLogos,
		},
		{
			Name:  "sync_onexbet_live",
			Every: time.Minute,
			Run:   football.RunOnexbetLive,
		},
		{
			Name:  "sync_onexbet_corner_odds",
			Every: time.Minute,
			Run:   football.RunOnexbetCornerOdds,
		},
		{
			Name:  "sync_fotmob_corners",
			Every: 2 * time.Minute,
			Run:   football.RunFotmobLive,
		},
		{
			Name:  "sync_finished_corners",
			Every: 5 * time.Minute,
			Run:   football.RunFinishedCorners,
		},
		{
			Name:  "reconcile_corner_picks",
			Every: 5 * time.Minute,
			Run:   football.RunCornerReconciliation,
		},
		{
			Name:  "settle_pending_picks",
			Every: 30 * time.Minute,
			Run:   football.RunSettlePendingPicks,
		},
		{
			Name:  "sync_live_corners",
			Every: 90 * time.Second,
			Run:   football.RunLiveCorners,
		},
		{
			Name:  "sync_live_scores",
			Every: 2 * time.Minute,
			Run:   football.RunLive,
		},
		{
			Name:  "sync_espn_coverage",
			Every: 6 * time.Hour,
			Run:   football.RunCoverage,
		},
		{
			Name:  "sync_team_crests",
			Every: 24 * time.Hour,
			Run:   football.RunCrests,
		},
		{
			Name:  "backfill_attack_stats",
			Every: 30 * time.Minute,
			Run:   football.RunAttackBackfill,
		},
		{
			Name:  "backfill_corner_form",
			Every: 3 * time.Hour,
			Run:   football.RunCornerFormBackfill,
		},
		{
			Name:  "sync_match_stats",
			Every: 30 * time.Minute,
			Run:   football.RunStats,
		},
	}, nil
}
