package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// wiringBindings builds the real handler through buildHandler and returns the platform bindings of it (plan T64).
func wiringBindings(t *testing.T) (platformBindings, ProcessDeps) {
	t.Helper()
	pool := dbtest.Pool(t)
	jobClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	p := ProcessDeps{
		Config: config.Config{
			Env: "test", BFFSecret: testSecret, PasetoLocalKey: testKeyHex,
			AccessTokenTTLSec: 900, RefreshTokenTTLSec: 2592000, RefreshCookieName: "REFRESH-TOKEN",
			RefreshTokenRetentionDays: 30, S3PresignedTTLSec: 3600,
		},
		Pool: pool, Redis: dbtest.Redis(t, redisSlot), Jobs: jobClient, Storage: dbtest.NopStorage{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Started: time.Now(),
	}
	_, bindings, err := buildHandler(p)
	if err != nil {
		t.Fatal(err)
	}
	return bindings, p
}

// W1 (N10): only the bindings that exist after T64. The all-port check is TestAppWiringPorts (T67).
func TestAppWiringPlatformBindings(t *testing.T) {
	bindings, _ := wiringBindings(t)

	if bindings.Inbox == nil {
		t.Fatal("the approvalinbox registry is not built")
	}
	// T67 registers the one source of overtime; permohonan lists its own rows (TestAppWiringOvertimeSourceRegistered).
	if n := len(bindings.Inbox.Sources()); n != 1 {
		t.Fatalf("the registry has %d sources, want 1", n)
	}

	if _, isDefault := bindings.DayChange.(timeoffports.UnwiredDayChangeApplier); isDefault || bindings.DayChange == nil {
		t.Fatalf("DayChangeApplier is %T, want the schedule implementation", bindings.DayChange)
	}
	// An empty input fails the validation of the schedule implementation, never with ErrNotWired.
	_, err := bindings.DayChange.Apply(context.Background(), nil, timeoffports.DayChangeInput{})
	if err == nil || errors.Is(err, timeoffports.ErrNotWired) {
		t.Fatalf("Apply with an empty input = %v, want a validation error of schedule", err)
	}

	if _, ok := bindings.EffectivePunches.(*attendance.EffectivePunchReader); !ok {
		t.Fatalf("EffectivePunchReader is %T, want *attendance.EffectivePunchReader", bindings.EffectivePunches)
	}
	if _, ok := bindings.Rejudge.(*attendance.RejudgeScheduler); !ok {
		t.Fatalf("RejudgeScheduler is %T, want *attendance.RejudgeScheduler", bindings.Rejudge)
	}
}

// The bound scheduler inserts the rejudge job inside the caller's transaction, and the job exists only after commit (J02).
func TestAppWiringRejudgeNotUnwired(t *testing.T) {
	bindings, p := wiringBindings(t)
	ctx := context.Background()

	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	pair := attendanceports.NewEmployeeDate("00000000-0000-0000-0000-000000000001", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err := bindings.Rejudge.Schedule(ctx, tx, []attendanceports.EmployeeDate{pair}); err != nil {
		if errors.Is(err, attendanceports.ErrNotWired) {
			t.Fatal("the rejudge scheduler is still the unwired default")
		}
		t.Fatalf("Schedule: %v", err)
	}
	// The same filter (kind, employee, and date of the pair) serves both reads, so a job for another pair cannot satisfy it.
	const countPair = `SELECT count(*) FROM river_job WHERE kind = $1 AND args->'pairs'->0->>'employee_id' = $2 AND args->'pairs'->0->>'date' = $3`
	const date = "2026-12-01" // the day of the pair above
	var n int
	if err := tx.QueryRow(ctx, countPair, jobs.KindAttendanceRejudge, pair.EmployeeID, date).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("river_job holds %d rejudge jobs of the pair inside the transaction, want 1", n)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.Pool.QueryRow(ctx, countPair, jobs.KindAttendanceRejudge, pair.EmployeeID, date).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("a rolled-back approval left %d rejudge jobs, want 0", n)
	}
}
