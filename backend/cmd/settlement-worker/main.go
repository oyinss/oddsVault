// Command settlement-worker evaluates market selections against verified
// results. Settlement rules are deterministic and versioned.
//
// Run continuously:  settlement-worker
// Run once and exit: settlement-worker -once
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
	"github.com/oyins/oddsvault/backend/internal/leaguequality"
	"github.com/oyins/oddsvault/backend/internal/logging"
	"github.com/oyins/oddsvault/backend/internal/settlement"
	"github.com/oyins/oddsvault/backend/internal/store"
	"github.com/oyins/oddsvault/backend/internal/worker"
)

func main() {
	once := flag.Bool("once", false, "run one settlement pass and exit")
	flag.Parse()

	var err error
	if *once {
		err = runOnce()
	} else {
		err = worker.Boot("oddsvault-settlement-worker", buildJobs)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "settlement-worker: %v\n", err)
		os.Exit(1)
	}
}

func runOnce() error {
	cfg, err := config.Load("oddsvault-settlement-worker")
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

	engine := settlement.New(pool, logger)
	if _, err := engine.Run(ctx); err != nil {
		return err
	}
	if _, err := engine.SettleModelBets(ctx); err != nil {
		return err
	}
	importer := store.NewImporter(pool, logger)
	if _, err := importer.SettlePaperPicks(ctx); err != nil {
		return err
	}
	if _, err := importer.SettlePaperSlips(ctx); err != nil {
		return err
	}
	// Fill period and full-time outcomes for finished fixtures that have a
	// cached terminal payload, whether or not a pick exists on them.
	if _, err := importer.SyncCornerOutcomes(ctx); err != nil {
		return err
	}
	if _, err := importer.ShadowV2Scan(ctx); err != nil {
		return err
	}
	if _, err := importer.SettleShadowPicks(ctx); err != nil {
		return err
	}
	_, err = leaguequality.Compute(ctx, pool)
	return err
}

func buildJobs(_ context.Context, pool *pgxpool.Pool, log *slog.Logger, _ config.Config) ([]worker.Job, error) {
	engine := settlement.New(pool, log)
	importer := store.NewImporter(pool, log)
	return []worker.Job{
		{
			Name:  "settle_finished_events",
			Every: 10 * time.Minute,
			Run: func(ctx context.Context) error {
				_, err := engine.Run(ctx)
				return err
			},
		},
		{
			Name:  "settle_paper_picks",
			Every: 5 * time.Minute,
			Run: func(ctx context.Context) error {
				settled, err := importer.SettlePaperPicks(ctx)
				if err != nil {
					return err
				}
				if settled > 0 {
					log.Info("paper picks settled", slog.Int64("picks", settled))
				}
				return nil
			},
		},
		{
			Name:  "settle_paper_slips",
			Every: 5 * time.Minute,
			Run: func(ctx context.Context) error {
				settled, err := importer.SettlePaperSlips(ctx)
				if err != nil {
					return err
				}
				if settled > 0 {
					log.Info("paper slips settled", slog.Int64("changes", settled))
				}
				return nil
			},
		},
		{
			Name:  "settle_model_bets",
			Every: 10 * time.Minute,
			Run: func(ctx context.Context) error {
				_, err := engine.SettleModelBets(ctx)
				return err
			},
		},
		{
			Name:  "sync_corner_outcomes",
			Every: 15 * time.Minute,
			Run: func(ctx context.Context) error {
				_, err := importer.SyncCornerOutcomes(ctx)
				return err
			},
		},
		{
			// V2 shadow strategy: frozen rule (under, form sample 10-14),
			// paper-only, one shadow per fixture line.
			Name:  "shadow_v2_scan",
			Every: 5 * time.Minute,
			Run: func(ctx context.Context) error {
				inserted, err := importer.ShadowV2Scan(ctx)
				if err != nil {
					return err
				}
				if inserted > 0 {
					log.Info("shadow v2 picks created", slog.Int("picks", inserted))
				}
				return nil
			},
		},
		{
			Name:  "settle_shadow_picks",
			Every: 5 * time.Minute,
			Run: func(ctx context.Context) error {
				_, err := importer.SettleShadowPicks(ctx)
				return err
			},
		},
		{
			// League data-quality profiles refresh hourly (versioned rows).
			Name:  "league_quality_compute",
			Every: time.Hour,
			Run: func(ctx context.Context) error {
				_, err := leaguequality.Compute(ctx, pool)
				return err
			},
		},
	}, nil
}
