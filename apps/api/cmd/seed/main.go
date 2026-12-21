// Command seed fills a new database: the generic RBAC base and the first Super Admin account.
// `seed` does both. `seed --rbac-only` seeds the RBAC base and touches no account.
//
// Environment: DATABASE_URL, and SEED_TARGET_DB naming the same database (the operator confirms the
// target on every run). SEED_SUPERADMIN_EMAIL defaults to superadmin@hris.local. SEED_SUPERADMIN_PASSWORD
// must pass the password rule of the API. It defaults to a development value only when NODE_ENV is exactly
// development or test; any other value, and an empty NODE_ENV, refuses the run before any write.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	rbacOnly := flags.Bool("rbac-only", false, "seed the RBAC base only and touch no account")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("unexpected argument " + flags.Arg(0))
	}

	databaseURL := os.Getenv("DATABASE_URL")
	target, err := seed.AssertTarget(databaseURL, os.Getenv("SEED_TARGET_DB"))
	if err != nil {
		return err
	}

	opts := seed.Options{Target: target, RBACOnly: *rbacOnly}
	if !*rbacOnly {
		opts.Email = os.Getenv("SEED_SUPERADMIN_EMAIL")
		if opts.Email == "" {
			opts.Email = seed.DefaultSuperadminEmail
		}
		if opts.Password, err = seed.SuperadminPassword(os.Getenv("NODE_ENV"), os.Getenv("SEED_SUPERADMIN_PASSWORD")); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.NewPool(ctx, databaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()

	return seed.Run(ctx, pool, os.Stdout, opts)
}
