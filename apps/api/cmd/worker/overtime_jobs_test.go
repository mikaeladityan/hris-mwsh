package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// W2 (plan T67, top1-s1-F3): the worker registers the four overtime jobs under their stored kinds, the escalation job
// included. River refuses an insert of a kind with no worker, so an insert proves the registration (J01, J07).
func TestOvertimeWorkerJobsRegistered(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	workers, periodic, err := buildJobs(config.Config{RefreshTokenRetentionDays: 30}, pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, noStorage{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewWorkerClient(pool, workers, periodic)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, tc := range []struct {
		kind string
		args river.JobArgs
	}{
		{"overtime_order_expire", overtime.ExpireArgs{}},
		{"overtime_order_escalate", overtime.EscalateArgs{}},
		{"overtime_realization", overtime.RealizationArgs{}},
		{"overtime_holiday_propose", overtime.ProposeHolidayArgs{}},
	} {
		if tc.args.Kind() != tc.kind {
			t.Errorf("kind = %q, want the stored kind %q", tc.args.Kind(), tc.kind)
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.InsertTx(ctx, sp, tc.args, nil)
		_ = sp.Rollback(ctx)
		if err != nil {
			t.Errorf("%s: insert error = %v, want a registered worker", tc.kind, err)
		}
	}
}
