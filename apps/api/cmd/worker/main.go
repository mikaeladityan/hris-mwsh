// Command worker runs the River client: the background jobs of HRIS (ADR 0034 §1).
// jobs.go registers the workers and the periodic jobs of the modules.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/logging"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

// buildPushSender builds the one Web Push sender of the process, with the one address-checked HTTP client (A06).
// It returns nil while the VAPID settings are missing: push is off (BR42).
func buildPushSender(cfg config.Config) (push.Sender, error) {
	if !cfg.PushEnabled() {
		return nil, nil
	}
	sender, err := push.New(push.Config{PublicKey: cfg.VAPIDPublicKey, PrivateKey: cfg.VAPIDPrivateKey, Subject: cfg.VAPIDSubject}, push.NewHTTPClient())
	if err != nil {
		return nil, fmt.Errorf("build the push sender: %w", err)
	}
	return sender, nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(logger)
	if !cfg.ImportCredentialKeyEnabled() {
		logger.Warn("IMPORT_CREDENTIAL_KEY is not set: the publish of an import that creates accounts fails with IMPORT_CREDENTIAL_KEY_MISSING")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	sender, err := buildPushSender(cfg)
	if err != nil {
		return err
	}
	// The retention job deletes selfie objects. The S3 client makes no network call at start (as in cmd/api).
	objects, err := storage.New(storage.Config{
		Endpoint: cfg.S3Endpoint, Region: cfg.S3Region, Bucket: cfg.S3Bucket,
		AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey,
	})
	if err != nil {
		return err
	}
	workers, periodic, err := buildJobs(cfg, pool, logger, sender, objects)
	if err != nil {
		return err
	}
	client, err := jobs.NewWorkerClient(pool, workers, periodic)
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
