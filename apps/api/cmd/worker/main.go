// Command worker runs the River client: the background jobs of HRIS (ADR 0034 §1).
// Modules register their workers and periodic jobs here in the wiring step (T14).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	workers := river.NewWorkers()
	registered := 0
	// T9, T13: river.AddWorker(workers, …); registered++ and the periodic jobs of the cleanup kinds.

	// River refuses to start without a worker. Until a module registers one, the process waits.
	if registered == 0 {
		logger.Warn("no job workers registered yet; waiting", "config", cfg)
		<-ctx.Done()
		return nil
	}
	client, err := jobs.NewWorkerClient(pool, workers, nil)
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	logger.Info("worker started", "config", cfg)

	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	logger.Info("worker stopping")
	return client.Stop(stopCtx)
}
