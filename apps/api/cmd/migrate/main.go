// Command migrate brings the database up to date: the embedded goose files first, then River's own
// tables, so one run sets up every table (ADR 0031 §2, ADR 0034 §2).
// Usage: migrate [up|down|status|seed-atasan]. The default is up. down reverts one goose migration only.
// seed-atasan writes the first workflow version of the five time off processes; up never does.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
	"github.com/mikaeladityan/hris-mwsh/apps/api/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "up"
	if len(args) > 0 {
		command = args[0]
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}

	switch command {
	case "up":
		results, err := provider.Up(ctx)
		if err != nil {
			return fmt.Errorf("goose up: %w", err)
		}
		for _, r := range results {
			fmt.Printf("goose: applied %s\n", r.Source.Path)
		}
		if err := jobs.Migrate(ctx, pool); err != nil {
			return err
		}
		fmt.Println("river: migrations are current")
		zone, err := syncCatalog(ctx, pool, cfg)
		if err != nil {
			return err
		}
		result, err := seed.PostSync(ctx, pool, time.Now().In(zone))
		if err != nil {
			return err
		}
		fmt.Println(result)
	case "down":
		result, err := provider.Down(ctx)
		if err != nil {
			return fmt.Errorf("goose down: %w", err)
		}
		fmt.Printf("goose: reverted %s\n", result.Source.Path)
	case "status":
		return printStatus(ctx, provider)
	case "seed-atasan":
		// Not part of "up": it runs once, after the API, the BFF, and the step editor are deployed (plan N5, T89).
		zone, err := time.LoadLocation(cfg.BusinessTimeZone)
		if err != nil {
			return fmt.Errorf("business time zone: %w", err)
		}
		result, err := seed.SeedAtasan(ctx, pool, time.Now().In(zone))
		if err != nil {
			return err
		}
		fmt.Println(result)
	default:
		return fmt.Errorf("unknown command %q (use up, down, status, or seed-atasan)", command)
	}
	return nil
}

// syncCatalog writes the module catalogs to the tables after goose (ADR 0036 §2). The seeded
// versions start on the business date in the zone of BUSINESS_TIME_ZONE. It returns that zone for the post-sync seed.
func syncCatalog(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (*time.Location, error) {
	zone, err := time.LoadLocation(cfg.BusinessTimeZone)
	if err != nil {
		return nil, fmt.Errorf("business time zone: %w", err)
	}
	reg, err := app.NewCatalog()
	if err != nil {
		return nil, err
	}
	result, err := app.SyncCatalog(ctx, pool, reg, time.Now().In(zone))
	if err != nil {
		return nil, err
	}
	fmt.Println(result)
	return zone, nil
}

func printStatus(ctx context.Context, provider *goose.Provider) error {
	statuses, err := provider.Status(ctx)
	if err != nil {
		return fmt.Errorf("goose status: %w", err)
	}
	for _, s := range statuses {
		fmt.Printf("%-8s %s\n", s.State, s.Source.Path)
	}
	return nil
}
