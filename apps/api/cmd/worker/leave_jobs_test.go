package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// W1 (plan T65, top1-s0-F14): the worker registers the three leave jobs under their stored kinds, the adjustment import
// execute job included. River refuses an insert of a kind with no worker, so an insert proves the registration (J01, J07).
func TestLeaveWorkerJobsRegistered(t *testing.T) {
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
		{"leave_annual_grant", leave.GrantArgs{RunDate: "2027-01-05"}},
		{"leave_lot_expiry", leave.ExpiryArgs{RunDate: "2027-01-05"}},
		{"leave_adjustment_import", leave.AdjustImportArgs{ImportID: "i1", OwnerAccountID: "a1"}},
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

	// The two periodic schedules of leave: the annual grant and the lot expiry. The adjustment import has none (it runs
	// only when an execute request inserts it).
	for _, id := range []string{"leave-annual-grant", "leave-lot-expiry"} {
		if !client.PeriodicJobs().RemoveByID(id) {
			t.Errorf("periodic job %q is not registered", id)
		}
	}
}

// J09: the grant runs at 01:00 and the lot expiry at 01:30, every day, in the business time zone. The expiry runs after
// the grant, so a lot that the grant creates is never expired in the same minute.
func TestLeavePeriodicSchedulesRunAtTheBusinessTime(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	grant, err := leave.GrantSchedule(zone)
	if err != nil {
		t.Fatal(err)
	}
	expiry, err := leave.ExpirySchedule(zone)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2027, 1, 5, 0, 10, 0, 0, zone)

	if got, want := grant.Next(from), time.Date(2027, 1, 5, 1, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("grant next = %s, want %s", got, want)
	}
	if got, want := expiry.Next(from), time.Date(2027, 1, 5, 1, 30, 0, 0, zone); !got.Equal(want) {
		t.Errorf("expiry next = %s, want %s", got, want)
	}
	afterRun := time.Date(2027, 1, 5, 1, 0, 0, 0, zone)
	if got, want := grant.Next(afterRun), time.Date(2027, 1, 6, 1, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("grant next after a run = %s, want %s", got, want)
	}
}
