// Command backtest evaluates candidate selection rules over deduplicated
// settled slip legs with flat-stake ROI, split chronologically so rules are
// judged out-of-sample. It writes an import_runs row per run and prints a
// compact report. It never writes picks or changes settlement.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"text/tabwriter"
	"time"

	"github.com/oyins/oddsvault/backend/internal/backtest"
	"github.com/oyins/oddsvault/backend/internal/config"
	"github.com/oyins/oddsvault/backend/internal/database"
	"github.com/oyins/oddsvault/backend/internal/logging"
)

func main() {
	split := flag.Float64("split", 0.7, "chronological train fraction")
	flag.Parse()

	cfg, err := config.Load("oddsvault-backtest")
	if err != nil {
		fmt.Fprintf(os.Stderr, "backtest: %v\n", err)
		os.Exit(1)
	}
	logger := logging.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "backtest: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	legs, err := backtest.Load(ctx, pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "backtest: %v\n", err)
		os.Exit(1)
	}
	train, test := backtest.Split(legs, *split)

	runID := int64(0)
	if err := pool.QueryRow(ctx, `INSERT INTO import_runs (provider, job_type, records_received, metadata) VALUES ('internal', 'backtest', $1, $2) RETURNING id`, len(legs), map[string]any{"split": *split}).Scan(&runID); err != nil {
		slog.Warn("backtest import_runs row failed", "error", err.Error())
	}
	fmt.Printf("deduplicated legs: %d (train %d, test %d)\n\n", len(legs), len(train), len(test))

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "rule\ttrain n\ttrain WR\ttrain ROI\t test n\t test WR\t test ROI\t test fixtures\t test 95%CI")
	for _, rule := range backtest.Rules() {
		tr := backtest.Evaluate(train, rule.Name, rule.Keep)
		te := backtest.Evaluate(test, rule.Name, rule.Keep)
		fmt.Fprintf(w, "%s\t%d\t%.1f%%\t%+.1f%%\t%d\t%.1f%%\t%+.1f%%\t%d\t%.1f-%.1f\n",
			rule.Name, tr.N, tr.WinPct, tr.ROI, te.N, te.WinPct, te.ROI, te.Fixtures, te.WinLow, te.WinHigh)
	}
	w.Flush()

	fmt.Println("\nLeague profiles (unders, n>=50):")
	w2 := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w2, "league\tn\twin rate")
	for _, r := range backtest.LeagueProfiles(test) {
		if r.N < 50 {
			continue
		}
		fmt.Fprintf(w2, "%s\t%d\t%.1f%%\n", r.Rule, r.N, r.WinPct)
	}
	w2.Flush()

	if runID > 0 {
		if _, err := pool.Exec(ctx, `UPDATE import_runs SET finished_at = $1, status = 'done' WHERE id = $2`, time.Now(), runID); err != nil {
			slog.Warn("backtest import_runs close failed", "error", err.Error())
		}
	}
}
