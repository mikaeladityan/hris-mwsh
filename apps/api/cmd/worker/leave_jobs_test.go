package main

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"
	"unsafe"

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
	// The input is in UTC: a schedule that follows the zone of its input, not the business zone, answers 01:00 UTC
	// (08:00 Jakarta) here and fails (s0-F2).
	from := time.Date(2027, 1, 5, 0, 10, 0, 0, zone).UTC()

	if got, want := grant.Next(from), time.Date(2027, 1, 5, 1, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("grant next = %s, want %s", got, want)
	}
	if got, want := expiry.Next(from), time.Date(2027, 1, 5, 1, 30, 0, 0, zone); !got.Equal(want) {
		t.Errorf("expiry next = %s, want %s", got, want)
	}
	afterRun := time.Date(2027, 1, 5, 1, 0, 0, 0, zone).UTC()
	if got, want := grant.Next(afterRun), time.Date(2027, 1, 6, 1, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("grant next after a run = %s, want %s", got, want)
	}
}

// periodicParts reads the three private fields of a River periodic job: the ID, the schedule, and the job that its
// constructor inserts. River has no accessor for them, and the binding of a schedule to its job is the rule (s0-F1).
func periodicParts(t *testing.T, pj *river.PeriodicJob) (string, river.PeriodicSchedule, river.JobArgs) {
	t.Helper()
	v := reflect.ValueOf(pj).Elem()
	field := func(name string) reflect.Value {
		fv := v.FieldByName(name)
		if !fv.IsValid() {
			t.Fatalf("river.PeriodicJob has no field %q: update this helper", name)
		}
		return reflect.NewAt(fv.Type(), unsafe.Pointer(fv.UnsafeAddr())).Elem()
	}
	opts, _ := field("opts").Interface().(*river.PeriodicJobOpts)
	schedule, _ := field("scheduleFunc").Interface().(river.PeriodicSchedule)
	construct, _ := field("constructorFunc").Interface().(river.PeriodicJobConstructor)
	if opts == nil || schedule == nil || construct == nil {
		t.Fatal("a periodic job has no ID, schedule, or constructor")
	}
	args, _ := construct()
	return opts.ID, schedule, args
}

// J09, s0-F1: the periodic job with the grant ID runs at 01:00 and inserts the grant job. The one with the expiry ID
// runs at 01:30 and inserts the expiry job. A swap of the two schedules or of the two jobs fails here.
func TestLeaveBuiltPeriodicJobsBindTheScheduleToTheJob(t *testing.T) {
	pool := dbtest.Pool(t)
	_, periodic, err := buildJobs(config.Config{RefreshTokenRetentionDays: 30, BusinessTimeZone: "Asia/Jakarta"}, pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, noStorage{})
	if err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2027, 1, 5, 0, 10, 0, 0, zone).UTC()
	want := map[string]struct {
		kind string
		next time.Time
	}{
		"leave-annual-grant": {"leave_annual_grant", time.Date(2027, 1, 5, 1, 0, 0, 0, zone)},
		"leave-lot-expiry":   {"leave_lot_expiry", time.Date(2027, 1, 5, 1, 30, 0, 0, zone)},
	}
	// One registration per ID and per kind (tofinal r2 s0-F3): two grant registrations and no expiry must fail.
	seen := map[string]int{}
	kinds := map[string]int{}
	for _, pj := range periodic {
		id, schedule, args := periodicParts(t, pj)
		// Every registration counts by kind before the ID filter (tofinal r3 s0-F1): a third registration with a new ID
		// and a leave kind must fail.
		kinds[args.Kind()]++
		w, ok := want[id]
		if !ok {
			continue
		}
		seen[id]++
		if args.Kind() != w.kind {
			t.Errorf("periodic job %q inserts kind %q, want %q", id, args.Kind(), w.kind)
		}
		if got := schedule.Next(from); !got.Equal(w.next) {
			t.Errorf("periodic job %q next = %s, want %s", id, got, w.next)
		}
	}
	for id, w := range want {
		if seen[id] != 1 {
			t.Errorf("periodic job %q is registered %d times, want once", id, seen[id])
		}
		if kinds[w.kind] != 1 {
			t.Errorf("kind %q has %d periodic registrations, want one", w.kind, kinds[w.kind])
		}
	}
}
