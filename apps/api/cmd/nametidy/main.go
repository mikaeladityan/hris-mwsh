// Command nametidy is the read-only report of the name tidy-up (employee BR80 to BR82). It reads the Settings rules
// `name_tidy.rules`, scans the six name columns of BR70, and reports which stored names the tidy would change and which
// position names would collide. It never writes a row: the whole run is one READ ONLY, REPEATABLE READ transaction.
//
// Usage: nametidy [--out <file name>] [--counts-only] [--batch-size <n>]
// Environment: DATABASE_URL; BUSINESS_TIME_ZONE (default Asia/Jakarta).
// The report holds personal data (BR81): it goes to the terminal, or with --out to a new file in a new private
// directory (mode 0700) that the command makes under /tmp. The file has mode 0600. The command prints its path.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const defaultBatchSize = 500

// readOnlySnapshot is the one transaction of a run (BR80): every read sees the same snapshot, and a write fails.
var readOnlySnapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// observeTx is a test hook. It is nil in production. It gets the transaction that the run scans with, so a test can
// check its mode and its isolation level (AC172).
var observeTx func(tx pgx.Tx)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

type options struct {
	out        string
	countsOnly bool
	batchSize  int
}

// run returns the exit code: 0 when the run ends, whether it found changes or not; 1 on an error (BR80).
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "nametidy:", err)
		return 1
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))

	report, err := openReport(opts, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "nametidy:", err)
		return 1
	}
	counts, err := scan(ctx, opts, getenv, report, log)
	if err != nil {
		// A partial report is not valid: print the error first and write no counts.
		report.discard()
		fmt.Fprintln(stderr, "nametidy:", err)
		return 1
	}
	if err := report.close(); err != nil {
		fmt.Fprintln(stderr, "nametidy:", err)
		return 1
	}
	if err := printCounts(stdout, counts); err != nil {
		fmt.Fprintln(stderr, "nametidy:", err)
		return 1
	}
	if path := report.path(); path != "" {
		if _, err := fmt.Fprintln(stdout, "report file:", path); err != nil {
			fmt.Fprintln(stderr, "nametidy:", err)
			return 1
		}
	}
	return 0
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("nametidy", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var opts options
	flags.StringVar(&opts.out, "out", "", "write the report to a new file with this name (no path) in a new private directory under /tmp (mode 0600)")
	flags.BoolVar(&opts.countsOnly, "counts-only", false, "print the counts only: no value, no id")
	flags.IntVar(&opts.batchSize, "batch-size", defaultBatchSize, "rows per read")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() > 0 {
		return options{}, errors.New("unexpected argument " + flags.Arg(0))
	}
	if opts.batchSize < 1 {
		return options{}, errors.New("--batch-size must be 1 or more")
	}
	return opts, nil
}

// scan runs the whole read: the pool, the one transaction, the rules, the six columns, and the collision passes.
func scan(ctx context.Context, opts options, getenv func(string) string, report *reportOut, log *slog.Logger) (runCounts, error) {
	zone := getenv("BUSINESS_TIME_ZONE")
	if zone == "" {
		zone = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return runCounts{}, errors.New("BUSINESS_TIME_ZONE is not a time zone")
	}
	url := getenv("DATABASE_URL")
	if url == "" {
		return runCounts{}, errors.New("DATABASE_URL is not set")
	}
	pool, err := db.NewPool(ctx, url, 2)
	if err != nil {
		return runCounts{}, fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()
	return scanPool(ctx, pool, opts, loc, report, log)
}

func scanPool(ctx context.Context, pool *pgxpool.Pool, opts options, loc *time.Location, report *reportOut, log *slog.Logger) (runCounts, error) {
	tx, err := pool.BeginTx(ctx, readOnlySnapshot)
	if err != nil {
		return runCounts{}, fmt.Errorf("begin the read-only transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if observeTx != nil {
		observeTx(tx)
	}
	q := store.New(tx)

	// BR79, AC174: no value is one line and exit 1, before any scan.
	businessDate := time.Now().In(loc)
	rules, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(ctx, tx, businessDate)
	if err != nil {
		return runCounts{}, errors.New("cannot read the rules name_tidy.rules (is there a value?)")
	}
	log.Info("name tidy report start", "batch_size", opts.batchSize, "counts_only", opts.countsOnly)

	var counts runCounts
	for _, c := range columns {
		cc, err := scanColumn(ctx, q, c, rules, opts, report)
		if err != nil {
			return runCounts{}, err
		}
		counts.columns = append(counts.columns, cc)
	}
	if counts.groups, err = collisionGroups(ctx, q, rules, opts, report); err != nil {
		return runCounts{}, err
	}
	log.Info("name tidy report end", "batch_size", opts.batchSize, "collision_groups", counts.groups, "columns", len(counts.columns))
	for _, c := range counts.columns {
		log.Info("name tidy report count", "column", c.name, "scanned", c.scanned, "changed", c.changed)
	}
	return counts, nil
}
