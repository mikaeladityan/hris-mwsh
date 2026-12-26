package migrations_test

// Tests of the time off migrations 00042 (settings deltas) and 00043 (employee_assignments manager index)
// (docs/plans/2026-12-24-time-off.md T6 and T90, probe C1). Both run on the clone of this package (dbtest), which is
// already at the head. TestMigrationsSettingsScopeKeyStable rolls the 00042 Down and Up back and forth in one
// transaction that is rolled back, with rows seeded in the old shape (L021, L483).

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/migrations"
)

const settingsDeltaFile = "00042_time_off_settings_deltas.sql"

// fileSections returns the Up and the Down section of a migration file, without the goose markers.
func fileSections(t *testing.T, name string) (up, down string) {
	t.Helper()
	raw, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	before, after, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatalf("%s has no Down section", name)
	}
	return strings.TrimPrefix(before, "-- +goose Up"), after
}

// withoutSQLComments removes the "--" comments of a migration section. A "must not create" assertion reads the
// statements only: a comment may name the object that the file does not create.
func withoutSQLComments(section string) string {
	lines := strings.Split(section, "\n")
	for i, line := range lines {
		if before, _, found := strings.Cut(line, "--"); found {
			lines[i] = before
		}
	}
	return strings.Join(lines, "\n")
}

// oldScopeRow is one settings_parameter_versions row in the shape before 00042.
type oldScopeRow struct {
	id     string
	level  string
	column string // the scope column that the level sets; empty for global
	value  string
	want   string // the scope_key that 00008 computes for the row
}

var oldScopeRows = []oldScopeRow{
	{id: "tosk-global", level: "global", want: "global"},
	{id: "tosk-company", level: "company", column: "company_id", value: "c1", want: "company:c1"},
	{id: "tosk-location", level: "location", column: "location_id", value: "l1", want: "location:l1"},
	{id: "tosk-division", level: "division", column: "division_id", value: "d1", want: "division:d1"},
	{id: "tosk-position", level: "position", column: "position_id", value: "p1", want: "position:p1"},
	{id: "tosk-emptype", level: "employee_type", column: "employee_type_id", value: "t1", want: "employee_type:t1"},
	{id: "tosk-employee", level: "employee", column: "employee_id", value: "e1", want: "employee:e1"},
}

func scopeKeys(ctx context.Context, t *testing.T, tx pgx.Tx) map[string]string {
	t.Helper()
	rows, err := tx.Query(ctx, `SELECT "id", "scope_key" FROM "settings_parameter_versions" WHERE "id" LIKE 'tosk-%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			t.Fatal(err)
		}
		got[id] = key
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestMigrationsSettingsScopeKeyStable: the generated scope_key of every old parameter version row is equal before
// and after 00042 (top1-s0-F11), the old rows still pass the new scope CHECK, and the new level works.
func TestMigrationsSettingsScopeKeyStable(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	up, down := fileSections(t, settingsDeltaFile)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // never commits: the clone stays at the head

	// 1. Back to the shape of 00008.
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down of %s: %v", settingsDeltaFile, err)
	}

	// 2. Old-shape rows, one per old level. The rows hold made-up scope ids, so the foreign keys of the table go
	// for this transaction only (a rollback restores them).
	if _, err := tx.Exec(ctx, `
DO $$
DECLARE c record;
BEGIN
  FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'settings_parameter_versions'::regclass AND contype = 'f' LOOP
    EXECUTE format('ALTER TABLE settings_parameter_versions DROP CONSTRAINT %I', c.conname);
  END LOOP;
END $$`); err != nil {
		t.Fatal(err)
	}
	for _, r := range oldScopeRows {
		// The level is a test constant and goes in as a literal: the enum literal takes the type of the column.
		cols, vals := `"id", "parameter_key", "scope_level", "value", "effective_from", "updated_at"`, `$1, 'tosk.key', '`+r.level+`', '1'::jsonb, DATE '2026-01-01', now()`
		args := []any{r.id}
		if r.column != "" {
			cols += `, "` + r.column + `"`
			vals += `, $2`
			args = append(args, r.value)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO "settings_parameter_versions" (`+cols+`) VALUES (`+vals+`)`, args...); err != nil {
			t.Fatalf("seed %s: %v", r.id, err)
		}
	}
	before := scopeKeys(ctx, t, tx)
	for _, r := range oldScopeRows {
		if before[r.id] != r.want {
			t.Fatalf("old shape: scope_key of %s = %q, want %q", r.id, before[r.id], r.want)
		}
	}

	// 3. Up again: every old row passes the new CHECKs and keeps its scope_key.
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up of %s over old rows: %v", settingsDeltaFile, err)
	}
	after := scopeKeys(ctx, t, tx)
	for _, r := range oldScopeRows {
		if after[r.id] != before[r.id] {
			t.Errorf("scope_key of %s changed: %q -> %q", r.id, before[r.id], after[r.id])
		}
	}
	if len(after) != len(oldScopeRows) {
		t.Errorf("rows after Up = %d, want %d", len(after), len(oldScopeRows))
	}

	// 4. The new level: the scope key has the leave_type branch, and the CHECK needs leave_type_id.
	if _, err := tx.Exec(ctx, `ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_leave_type_fkey"`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO "settings_parameter_versions" ("id", "parameter_key", "scope_level", "leave_type_id", "value", "effective_from", "updated_at")
		VALUES ('tosk-leave-type', 'tosk.key', 'leave_type', 'lt1', '1'::jsonb, DATE '2026-01-01', now())`); err != nil {
		t.Fatalf("insert a leave_type version: %v", err)
	}
	var key string
	if err := tx.QueryRow(ctx, `SELECT "scope_key" FROM "settings_parameter_versions" WHERE "id" = 'tosk-leave-type'`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if key != "leave_type:lt1" {
		t.Errorf("scope_key of a leave_type version = %q, want %q", key, "leave_type:lt1")
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT bad_scope`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO "settings_parameter_versions" ("id", "parameter_key", "scope_level", "value", "effective_from", "updated_at")
		VALUES ('tosk-leave-type-bad', 'tosk.key', 'leave_type', '1'::jsonb, DATE '2026-02-01', now())`)
	if err == nil || !strings.Contains(err.Error(), "settings_parameter_versions_scope_check") {
		t.Errorf("a leave_type version without leave_type_id: want a scope_check error, got %v", err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT bad_scope`); err != nil {
		t.Fatal(err)
	}

	// 5. The defaults keep every old row valid and keep its meaning.
	var kinds, atasan, managed int
	if err := tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM "workflow_steps" WHERE "approver_kind" <> 'PERMISSION'),
		(SELECT count(*) FROM "workflow_processes" WHERE "allows_atasan"),
		(SELECT count(*) FROM "reference_list_kinds" WHERE "managed_by_module")`).Scan(&kinds, &atasan, &managed); err != nil {
		t.Fatal(err)
	}
	if kinds != 0 || atasan != 0 || managed != 0 {
		t.Errorf("defaults: non-PERMISSION steps=%d, allows_atasan=%d, managed_by_module=%d, want 0 0 0", kinds, atasan, managed)
	}
}

// TestMigrationsAssignmentsIndexExists: 00043 built the partial index on employee_assignments (manager_id, employee_id)
// WHERE cancelled_at IS NULL, the index is valid and ready, and the old index (manager_id) stays (T90).
func TestMigrationsAssignmentsIndexExists(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var valid, ready bool
	var def string
	err := pool.QueryRow(ctx, `
SELECT i.indisvalid, i.indisready, pg_get_indexdef(i.indexrelid)
FROM pg_index i
JOIN pg_class c ON c.oid = i.indexrelid
WHERE c.relname = 'employee_assignments_manager_employee_live_idx'
  AND i.indrelid = 'employee_assignments'::regclass`).Scan(&valid, &ready, &def)
	if err != nil {
		t.Fatalf("index employee_assignments_manager_employee_live_idx: %v", err)
	}
	if !valid || !ready {
		t.Errorf("index is invalid or not ready: indisvalid=%v indisready=%v", valid, ready)
	}
	if !strings.Contains(def, "(manager_id, employee_id)") {
		t.Errorf("index columns: %s", def)
	}
	if !strings.Contains(def, "WHERE (cancelled_at IS NULL)") {
		t.Errorf("index predicate: %s", def)
	}
	if strings.Contains(def, "UNIQUE") {
		t.Errorf("index must not be unique: %s", def)
	}

	var old int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE tablename = 'employee_assignments' AND indexname = 'employee_assignments_manager_id_idx'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old != 1 {
		t.Errorf("the index employee_assignments_manager_id_idx of 00007 must stay, found %d", old)
	}
}
