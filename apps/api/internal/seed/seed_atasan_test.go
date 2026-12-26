package seed_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

// The five processes of settings/delta-time-off.md §4 (plan T89).
var atasanProcesses = []string{
	"overtime.order", "overtime.order_rest_day", "permohonan.attendance", "permohonan.day_change", "permohonan.time_off",
}

const atasanProcessList = `'overtime.order', 'overtime.order_rest_day', 'permohonan.attendance', 'permohonan.day_change', 'permohonan.time_off'`

// freshAtasanSeed puts the database in the state after the default sync: the catalog is synced, the post-sync seed ran,
// and no process of the five holds a workflow version. The versions are removed again when the test ends.
func freshAtasanSeed(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	clear := func() {
		t.Helper()
		if _, err := pool.Exec(ctx(t), `DELETE FROM workflow_versions WHERE process_key IN (`+atasanProcessList+`)`); err != nil {
			t.Fatal(err)
		}
	}
	// Clear before the sync, so the check after PostSync sees only what the sync and the seed wrote (towire-r1-s16-F2, N5).
	clear()
	t.Cleanup(clear)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(ctx(t), pool, reg, seedDay); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key IN (`+atasanProcessList+`)`); n != 0 {
		t.Fatalf("the default sync and the post-sync seed wrote %d versions of the five processes; want none", n)
	}
	return pool
}

// stepList reads the stored steps of the live version of a process as "kind:permission:escalation:hours".
func stepList(t *testing.T, pool *pgxpool.Pool, process string) []string {
	t.Helper()
	rows, err := pool.Query(ctx(t), `
		SELECT s.approver_kind || ':' || coalesce(s.approver_permission, '') || ':' || s.escalation_permission || ':' || s.time_limit_hours
		FROM workflow_versions v JOIN workflow_steps s ON s.version_id = v.id
		WHERE v.process_key = $1 AND v.cancelled_at IS NULL
		ORDER BY s.step_order`, process)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func atasanCounts(t *testing.T, pool *pgxpool.Pool) [2]int {
	t.Helper()
	return [2]int{
		count(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key IN (`+atasanProcessList+`)`),
		count(t, pool, `SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id WHERE v.process_key IN (`+atasanProcessList+`)`),
	}
}

// The default sync and the post-sync seed never write a version of the five processes: only seed-atasan does.
func TestSeedAtasanNotInDefaultSync(t *testing.T) {
	pool := freshAtasanSeed(t)

	if got := atasanCounts(t, pool); got != [2]int{0, 0} {
		t.Fatalf("versions and steps after the default sync = %v; want none", got)
	}
	for _, key := range atasanProcesses {
		if n := count(t, pool, `SELECT count(*) FROM workflow_processes WHERE key = $1 AND allows_atasan`, key); n != 1 {
			t.Fatalf("process %s with allows_atasan = %d; want 1", key, n)
		}
	}
}

func TestSeedAtasanActivation(t *testing.T) {
	pool := freshAtasanSeed(t)

	first, err := seed.SeedAtasan(ctx(t), pool, seedDay)
	if err != nil {
		t.Fatal(err)
	}
	if first != (seed.AtasanSeedResult{Versions: 5, Steps: 7}) {
		t.Fatalf("first run = %+v; want 5 versions and 7 steps", first)
	}
	afterFirst := atasanCounts(t, pool)
	if afterFirst != [2]int{5, 7} {
		t.Fatalf("row counts after the first run = %v; want [5 7]", afterFirst)
	}

	second, err := seed.SeedAtasan(ctx(t), pool, seedDay.AddDate(0, 0, 3))
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if second.Changed() {
		t.Fatalf("second run wrote %+v; want nothing", second)
	}
	if got := atasanCounts(t, pool); got != afterFirst {
		t.Fatalf("row counts after the second run = %v; want %v", got, afterFirst)
	}
}

// Step 1 is ATASAN for all five. Only time_off and order_rest_day store the HR key as step 2: the HR step of the other
// three is a run-time fallback, so a stored second step would make the Atasan approval wait for HR (top2-s2-F1).
func TestSeedAtasanStepLists(t *testing.T) {
	pool := freshAtasanSeed(t)
	if _, err := seed.SeedAtasan(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"permohonan.time_off":     {"ATASAN::company:access:all:72", "PERMISSION:permohonan:hr-step:approve:company:access:all:72"},
		"permohonan.day_change":   {"ATASAN::company:access:all:72"},
		"permohonan.attendance":   {"ATASAN::company:access:all:72"},
		"overtime.order":          {"ATASAN::company:access:all:24"},
		"overtime.order_rest_day": {"ATASAN::company:access:all:24", "PERMISSION:overtime:hr-step:approve:company:access:all:24"},
	}
	for process, steps := range want {
		if got := stepList(t, pool, process); !slices.Equal(got, steps) {
			t.Errorf("steps of %s = %q; want %q", process, got, steps)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key IN (`+atasanProcessList+`) AND company_id IS NOT NULL`); n != 0 {
		t.Fatalf("%d versions are scoped to a company; want all companies", n)
	}
}

// One version of any process, cancelled or not, stops the command before it writes any row.
func TestSeedAtasanRefusesWhenAVersionExists(t *testing.T) {
	for name, cancelled := range map[string]bool{"live version": false, "cancelled version": true} {
		t.Run(name, func(t *testing.T) {
			pool := freshAtasanSeed(t)
			cancelledAt := "NULL"
			if cancelled {
				cancelledAt = "now()"
			}
			if _, err := pool.Exec(ctx(t), `INSERT INTO workflow_versions (process_key, effective_from, cancelled_at, updated_at)
				VALUES ('overtime.order', '2026-01-01', `+cancelledAt+`, now())`); err != nil {
				t.Fatal(err)
			}
			before := atasanCounts(t, pool)

			_, err := seed.SeedAtasan(ctx(t), pool, seedDay)

			if !errors.Is(err, seed.ErrWorkflowVersionExists) {
				t.Fatalf("err = %v; want ErrWorkflowVersionExists", err)
			}
			if !strings.Contains(err.Error(), "overtime.order") {
				t.Fatalf("err = %v; want the process key in the message", err)
			}
			if got := atasanCounts(t, pool); got != before {
				t.Fatalf("a refused run changed the rows: %v to %v", before, got)
			}
		})
	}
}

// towire-r1-s16-F1 (T89): a version of HR with the same steps as the seed, but effective next month, is not a seeded
// version. The first process would not be active on the launch date, so the whole command is refused and writes nothing.
func TestSeedAtasanRefusesAFutureVersionOfHRWithTheSameSteps(t *testing.T) {
	pool := freshAtasanSeed(t)
	versionID := ""
	if err := pool.QueryRow(ctx(t), `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('permohonan.time_off', $1::date + 30, now()) RETURNING id`, seedDay).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'ATASAN', NULL, 'company:access:all', 72), ($1, 2, 'PERMISSION', 'permohonan:hr-step:approve', 'company:access:all', 72)`, versionID); err != nil {
		t.Fatal(err)
	}
	before := atasanCounts(t, pool)

	_, err := seed.SeedAtasan(ctx(t), pool, seedDay)

	if !errors.Is(err, seed.ErrWorkflowVersionExists) || !strings.Contains(err.Error(), "permohonan.time_off") {
		t.Fatalf("err = %v; want ErrWorkflowVersionExists for permohonan.time_off", err)
	}
	if got := atasanCounts(t, pool); got != before {
		t.Fatalf("a refused run changed the rows: %v to %v", before, got)
	}
}

// After HR cancelled the seeded version, or replaced it, the command refuses: an edit of HR is never overwritten.
func TestSeedAtasanRefusesAfterTheSeededVersionWasCancelled(t *testing.T) {
	pool := freshAtasanSeed(t)
	if _, err := seed.SeedAtasan(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE workflow_versions SET cancelled_at = now() WHERE process_key = 'permohonan.time_off'`); err != nil {
		t.Fatal(err)
	}
	before := atasanCounts(t, pool)

	_, err := seed.SeedAtasan(ctx(t), pool, seedDay.AddDate(0, 0, 1))

	if !errors.Is(err, seed.ErrWorkflowVersionExists) {
		t.Fatalf("err = %v; want ErrWorkflowVersionExists", err)
	}
	if got := atasanCounts(t, pool); got != before {
		t.Fatalf("a refused run changed the rows: %v to %v", before, got)
	}
}

// The command needs the catalog sync first: a process that does not allow ATASAN is an error, not a skipped process.
func TestSeedAtasanFailsWhenAProcessDoesNotAllowAtasan(t *testing.T) {
	pool := freshAtasanSeed(t)
	if _, err := pool.Exec(ctx(t), `UPDATE workflow_processes SET allows_atasan = false WHERE key = 'permohonan.attendance'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx(t), `UPDATE workflow_processes SET allows_atasan = true WHERE key = 'permohonan.attendance'`); err != nil {
			t.Error(err)
		}
	})

	if _, err := seed.SeedAtasan(ctx(t), pool, seedDay); err == nil {
		t.Fatal("SeedAtasan succeeded for a process that does not allow ATASAN; want an error")
	}
	if got := atasanCounts(t, pool); got != [2]int{0, 0} {
		t.Fatalf("a failed run left rows: %v", got)
	}
}
