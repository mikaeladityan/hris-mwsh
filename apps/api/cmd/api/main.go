// Command api is the HTTP server. It binds to loopback: the BFF is its one client (ADR 0031 §8).
// internal/app mounts the modules; this file builds the process: config, pool, Redis, jobs, storage, server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/logging"
	platformredis "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/redis"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadAPI()
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(logger)
	if !cfg.ImportCredentialKeyEnabled() {
		logger.Warn("IMPORT_CREDENTIAL_KEY is not set: an import that creates accounts and the credential download answer 503 IMPORT_CREDENTIAL_KEY_MISSING")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	rdb, err := platformredis.New(ctx, platformredis.Options{
		Host: cfg.RedisHost, Port: cfg.RedisPort, Password: cfg.RedisPassword, DB: cfg.RedisDB,
	})
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	// The insert-only client lets a module enqueue a job. It runs no job (ADR 0034 §1).
	jobClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		return err
	}

	// The S3 client makes no network call at start: a missing key shows at the first upload.
	objects, err := storage.New(storage.Config{
		Endpoint: cfg.S3Endpoint, Region: cfg.S3Region, Bucket: cfg.S3Bucket,
		AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey,
	})
	if err != nil {
		return err
	}

	handler, err := app.NewHandler(app.ProcessDeps{
		Config: cfg, Pool: pool, Redis: rdb, Jobs: jobClient, Storage: objects, Logger: logger, Started: time.Now(),
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "config", cfg)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		logger.Info("api shutting down")
		return srv.Shutdown(shutdownCtx)
	}
}
