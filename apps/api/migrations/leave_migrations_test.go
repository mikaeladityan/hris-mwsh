package migrations_test

// Tests of the migration 00047 (leave tables; docs/plans/2026-12-24-time-off.md T8, probe C1).
// The catalog tests read the clone of this package (dbtest), which is already at the head, and compare the
// constraints and the standalone indexes with exact lists, so a renamed, added, or missing object fails (L148).
// The rule tests run in one transaction on the real tables and roll it back (L021). They write no committed row.
// A refused statement aborts a transaction, so each probe runs behind a savepoint.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

const leaveFile = "00047_leave.sql"

// SQLSTATE values that the probes expect.
const (
	sqlstateRestrictViolation = "23001"
	sqlstateForeignKey        = "23503"
	sqlstateUnique            = "23505"
	sqlstateCheck             = "23514"
)

type leaveTable struct {
	name        string
	constraints []string
	indexes     []string
}

var leaveTables = []leaveTable{
	{
		name: "leave_types",
		constraints: []string{
			"leave_types_pkey",
			"leave_types_item_fkey",
			"leave_types_item_kind_check",
			"leave_types_deducts_check",
			"leave_types_document_rule_check",
			"leave_types_count_basis_check",
			"leave_types_eligible_gender_check",
		},
	},
	{
		name: "leave_adjustment_runs",
		constraints: []string{
			"leave_adjustment_runs_pkey",
			"leave_adjustment_runs_actor_account_id_fkey",
			"leave_adjustment_runs_import_id_key",
			"leave_adjustment_runs_state_check",
			"leave_adjustment_runs_reason_length_check",
			"leave_adjustment_runs_rows_check",
			"leave_adjustment_runs_error_code_check",
		},
		indexes: []string{"leave_adjustment_runs_actor_account_id_created_at_idx"},
	},
	{
		name: "leave_lots",
		constraints: []string{
			"leave_lots_pkey",
			"leave_lots_id_employee_id_bucket_key",
			"leave_lots_id_employee_id_period_start_key",
			"leave_lots_employee_id_fkey",
			"leave_lots_bucket_check",
			"leave_lots_source_check",
			"leave_lots_granted_units_check",
			"leave_lots_expires_on_check",
			"leave_lots_period_dates_check",
			"leave_lots_period_no_check",
			"leave_lots_period_no_positive_check",
			"leave_lots_grant_period_check",
		},
		indexes: []string{
			"leave_lots_employee_id_period_start_grant_key",
			"leave_lots_employee_id_bucket_expires_on_idx",
			"leave_lots_expires_on_id_idx",
		},
	},
	{
		name: "leave_operations",
		constraints: []string{
			"leave_operations_pkey",
			"leave_operations_id_employee_id_key",
			"leave_operations_employee_id_fkey",
			"leave_operations_actor_account_id_fkey",
			"leave_operations_adjustment_run_id_fkey",
			"leave_operations_operation_kind_check",
			"leave_operations_reference_type_check",
			"leave_operations_reference_id_length_check",
			"leave_operations_adjust_request_hash_check",
			"leave_operations_user_action_actor_check",
		},
		indexes: []string{
			"leave_operations_reference_type_reference_id_operation_kind_key",
			"leave_operations_employee_id_created_at_idx",
			"leave_operations_adjustment_run_id_idx",
			"leave_operations_actor_account_id_idx",
		},
	},
	{
		name: "leave_ledger_entries",
		constraints: []string{
			"leave_ledger_entries_pkey",
			"leave_ledger_entries_employee_id_fkey",
			"leave_ledger_entries_lot_employee_bucket_fkey",
			"leave_ledger_entries_operation_employee_fkey",
			"leave_ledger_entries_actor_account_id_fkey",
			"leave_ledger_entries_bucket_check",
			"leave_ledger_entries_kind_check",
			"leave_ledger_entries_reference_type_check",
			"leave_ledger_entries_adjust_reason_check",
			"leave_ledger_entries_reason_length_check",
			"leave_ledger_entries_user_action_actor_check",
			"leave_ledger_entries_nonzero_check",
			"leave_ledger_entries_transfer_id_check",
			"leave_ledger_entries_grant_signs_check",
			"leave_ledger_entries_comp_credit_signs_check",
			"leave_ledger_entries_carry_signs_check",
			"leave_ledger_entries_hold_signs_check",
			"leave_ledger_entries_release_signs_check",
			"leave_ledger_entries_use_signs_check",
			"leave_ledger_entries_expire_signs_check",
			"leave_ledger_entries_adjust_signs_check",
			"leave_ledger_entries_reversal_signs_check",
		},
		indexes: []string{
			"leave_ledger_entries_transfer_id_direction_key",
			"leave_ledger_entries_employee_id_occurred_on_id_idx",
			"leave_ledger_entries_lot_id_employee_id_bucket_idx",
			"leave_ledger_entries_operation_id_employee_id_idx",
			"leave_ledger_entries_actor_account_id_occurred_on_idx",
		},
	},
	{
		name: "leave_grant_marks",
		constraints: []string{
			"leave_grant_marks_pkey",
			"leave_grant_marks_employee_id_fkey",
			"leave_grant_marks_lot_employee_period_fkey",
			"leave_grant_marks_period_no_check",
			"leave_grant_marks_period_months_check",
			"leave_grant_marks_next_due_on_check",
			"leave_grant_marks_granted_units_check",
			"leave_grant_marks_lot_granted_check",
		},
		indexes: []string{
			"leave_grant_marks_employee_id_period_start_desc_idx",
			"leave_grant_marks_lot_id_employee_id_period_start_idx",
		},
	},
	{
		name: "leave_balance_heads",
		constraints: []string{
			"leave_balance_heads_pkey",
			"leave_balance_heads_employee_id_fkey",
			"leave_balance_heads_bucket_check",
			"leave_balance_heads_balance_units_check",
			"leave_balance_heads_held_units_check",
			"leave_balance_heads_held_le_balance_check",
		},
	},
	{
		name: "leave_adjust_counters",
		constraints: []string{
			"leave_adjust_counters_pkey",
			"leave_adjust_counters_actor_account_id_fkey",
			"leave_adjust_counters_count_check",
		},
	},
	{
		name: "leave_commands",
		constraints: []string{
			"leave_commands_pkey",
			"leave_commands_actor_account_id_fkey",
			"leave_commands_actor_account_id_operation_idempotency_key_key",
			"leave_commands_operation_check",
			"leave_commands_idempotency_key_length_check",
		},
	},
	{
		name: "leave_cursors",
		constraints: []string{
			"leave_cursors_pkey",
			"leave_cursors_name_check",
		},
	},
}

// TestMigrationsLeaveConstraints: every table of 00047 holds exactly the named constraints and indexes of data.md,
// the delete strategy of the foreign keys is as designed, and the keys that carry a rule have the designed shape (T8).
func TestMigrationsLeaveConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const constraintSQL = `SELECT conname FROM pg_constraint WHERE conrelid = $1::regclass AND contype IN ('p', 'u', 'f', 'c', 'x')`
	const indexSQL = `
SELECT i.relname
FROM pg_index x
JOIN pg_class i ON i.oid = x.indexrelid
WHERE x.indrelid = $1::regclass
  AND NOT EXISTS (SELECT 1 FROM pg_constraint c WHERE c.conindid = x.indexrelid AND c.conrelid = x.indrelid AND c.contype IN ('p', 'u', 'x'))`

	for _, tbl := range leaveTables {
		wantConstraints := slices.Clone(tbl.constraints)
		slices.Sort(wantConstraints)
		if got := queryNames(ctx, t, pool, constraintSQL, tbl.name); !slices.Equal(got, wantConstraints) {
			t.Errorf("%s constraints:\n got  %v\n want %v", tbl.name, got, wantConstraints)
		}
		wantIndexes := slices.Clone(tbl.indexes)
		slices.Sort(wantIndexes)
		if got := queryNames(ctx, t, pool, indexSQL, tbl.name); !slices.Equal(got, wantIndexes) {
			t.Errorf("%s standalone indexes:\n got  %v\n want %v", tbl.name, got, wantIndexes)
		}
	}

	// 00047 adds one FK and one index to a table of 00046 (carry-over of the T7 review).
	if def := constraintDef(ctx, t, pool, "permohonan_time_off_leave_type_id_fkey"); !strings.Contains(def, "FOREIGN KEY (leave_type_id) REFERENCES leave_types(item_id)") || !strings.Contains(def, "ON DELETE RESTRICT") {
		t.Errorf("permohonan_time_off_leave_type_id_fkey:\n%s", def)
	}
	assertIndexDef(ctx, t, pool, "permohonan_time_off_leave_type_id_idx", "(leave_type_id)")

	// Delete strategy (D11, S13): every FK of the leave tables is RESTRICT. The one exception is the 1:1 configuration
	// row of a leave type, which follows its item (L514).
	rows, err := pool.Query(ctx, `
SELECT conname, confdeltype::text FROM pg_constraint
WHERE contype = 'f' AND conrelid::regclass::text LIKE 'leave\_%' AND confdeltype <> 'r'`)
	if err != nil {
		t.Fatal(err)
	}
	notRestrict := map[string]string{}
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		notRestrict[name] = kind
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(notRestrict) != 1 || notRestrict["leave_types_item_fkey"] != "c" {
		t.Errorf("FKs of the leave tables that are not ON DELETE RESTRICT: %v, want only leave_types_item_fkey (CASCADE)", notRestrict)
	}

	// Composite FKs that carry a rule (D13).
	mustContain := map[string][]string{
		"leave_ledger_entries_lot_employee_bucket_fkey":                 {"FOREIGN KEY (lot_id, employee_id, bucket) REFERENCES leave_lots(id, employee_id, bucket)"},
		"leave_ledger_entries_operation_employee_fkey":                  {"FOREIGN KEY (operation_id, employee_id) REFERENCES leave_operations(id, employee_id)"},
		"leave_grant_marks_lot_employee_period_fkey":                    {"FOREIGN KEY (lot_id, employee_id, period_start) REFERENCES leave_lots(id, employee_id, period_start)"},
		"leave_types_item_fkey":                                         {"FOREIGN KEY (item_kind, item_id) REFERENCES reference_list_items(kind, id)"},
		"leave_lots_id_employee_id_bucket_key":                          {"UNIQUE (id, employee_id, bucket)"},
		"leave_lots_id_employee_id_period_start_key":                    {"UNIQUE (id, employee_id, period_start)"},
		"leave_operations_id_employee_id_key":                           {"UNIQUE (id, employee_id)"},
		"leave_balance_heads_held_le_balance_check":                     {"held_units <= balance_units"},
		"leave_ledger_entries_adjust_reason_check":                      {"kind", "ADJUST", "reason IS NOT NULL", "char_length(reason)"},
		"leave_ledger_entries_user_action_actor_check":                  {"HOLD", "USE", "COMP_CREDIT", "ADJUST", "REVERSAL", "actor_account_id IS NOT NULL"},
		"leave_operations_user_action_actor_check":                      {"HOLD", "USE", "REVERSE", "CREDIT", "ADJUST", "actor_account_id IS NOT NULL"},
		"leave_commands_operation_check":                                {"TYPE_CREATE", "TYPE_UPDATE", "TYPE_ACTIVATE", "TYPE_DEACTIVATE"},
		"leave_lots_grant_period_check":                                 {"period_start IS NOT NULL", "period_end IS NOT NULL"},
		"leave_grant_marks_lot_granted_check":                           {"granted_units > 0", "lot_id IS NOT NULL"},
		"leave_adjustment_runs_error_code_check":                        {"state", "FAILED", "error_code IS NOT NULL"},
		"leave_ledger_entries_hold_signs_check":                         {"balance_units = 0", "held_units > 0"},
		"leave_ledger_entries_release_signs_check":                      {"balance_units = 0", "held_units < 0"},
		"leave_ledger_entries_use_signs_check":                          {"balance_units < 0", "held_units <= 0"},
		"leave_ledger_entries_expire_signs_check":                       {"balance_units < 0", "held_units = 0"},
		"leave_ledger_entries_grant_signs_check":                        {"balance_units > 0", "held_units = 0"},
		"leave_ledger_entries_comp_credit_signs_check":                  {"balance_units > 0", "held_units = 0"},
		"leave_ledger_entries_carry_signs_check":                        {"balance_units <> 0", "held_units = 0"},
		"leave_ledger_entries_adjust_signs_check":                       {"balance_units <> 0", "held_units = 0"},
		"leave_ledger_entries_reversal_signs_check":                     {"balance_units <> 0", "held_units = 0"},
		"leave_ledger_entries_nonzero_check":                            {"balance_units <> 0", "held_units <> 0"},
		"leave_ledger_entries_transfer_id_check":                        {"kind", "CARRY", "transfer_id IS NOT NULL"},
		"leave_balance_heads_balance_units_check":                       {"balance_units >= 0"},
		"leave_balance_heads_held_units_check":                          {"held_units >= 0"},
		"leave_lots_granted_units_check":                                {"granted_units > 0"},
		"leave_lots_period_no_check":                                    {"source", "GRANT", "period_no IS NOT NULL"},
		"leave_adjustment_runs_reason_length_check":                     {"char_length(reason)", "10", "1000"},
		"leave_operations_adjust_request_hash_check":                    {"ADJUST", "request_hash IS NOT NULL"},
		"leave_adjust_counters_count_check":                             {"count > 0"},
		"leave_cursors_name_check":                                      {"annual_grant"},
		"leave_types_deducts_check":                                     {"NONE", "ANNUAL", "COMPENSATORY"},
		"leave_types_document_rule_check":                               {"NEVER", "FROM_NTH_DAY", "ALWAYS"},
		"leave_types_count_basis_check":                                 {"WORK_DAYS", "CALENDAR_DAYS"},
		"leave_types_eligible_gender_check":                             {"eligible_gender IS NULL", "FEMALE"},
		"leave_adjustment_runs_state_check":                             {"QUEUED", "ACTIVE", "COMPLETED", "FAILED"},
		"leave_operations_operation_kind_check":                         {"HOLD", "USE", "RELEASE", "REVERSE", "CREDIT", "ADJUST", "EXPIRE", "GRANT", "CARRY"},
		"leave_operations_reference_type_check":                         {"REQUEST", "OVERTIME", "ADJUST_KEY", "SYSTEM"},
		"leave_ledger_entries_kind_check":                               {"GRANT", "HOLD", "USE", "RELEASE", "EXPIRE", "ADJUST", "COMP_CREDIT", "CARRY", "REVERSAL"},
		"leave_ledger_entries_reference_type_check":                     {"REQUEST", "OVERTIME", "ADJUST_KEY", "SYSTEM"},
		"leave_lots_source_check":                                       {"GRANT", "CARRY", "COMP_CREDIT", "ADJUST", "OPENING"},
		"leave_lots_expires_on_check":                                   {"expires_on >= period_start"},
		"leave_grant_marks_next_due_on_check":                           {"next_due_on > period_start"},
		"leave_commands_actor_account_id_operation_idempotency_key_key": {"UNIQUE (actor_account_id, operation, idempotency_key)"},
	}
	for name, parts := range mustContain {
		def := constraintDef(ctx, t, pool, name)
		for _, part := range parts {
			if !strings.Contains(def, part) {
				t.Errorf("%s: definition lacks %q:\n%s", name, part, def)
			}
		}
	}
	for _, name := range []string{"leave_lots_bucket_check", "leave_ledger_entries_bucket_check", "leave_balance_heads_bucket_check"} {
		def := constraintDef(ctx, t, pool, name)
		for _, part := range []string{"ANNUAL", "COMPENSATORY"} {
			if !strings.Contains(def, part) {
				t.Errorf("%s: definition lacks %q:\n%s", name, part, def)
			}
		}
	}

	// Indexes that carry a rule.
	assertIndexDef(ctx, t, pool, "leave_lots_employee_id_period_start_grant_key", "UNIQUE", "(employee_id, period_start)", "source")
	assertIndexDef(ctx, t, pool, "leave_operations_reference_type_reference_id_operation_kind_key", "UNIQUE", "(reference_type, reference_id, operation_kind)")
	assertIndexDef(ctx, t, pool, "leave_ledger_entries_transfer_id_direction_key", "UNIQUE", "transfer_id", "balance_units > 0", "CARRY")
	// BR3: the latest mark of an employee is the first row of this index (DISTINCT ON).
	assertIndexDef(ctx, t, pool, "leave_grant_marks_employee_id_period_start_desc_idx", "(employee_id, period_start DESC)")
	assertIndexDef(ctx, t, pool, "leave_ledger_entries_employee_id_occurred_on_id_idx", "(employee_id, occurred_on DESC, id DESC)")
	assertIndexDef(ctx, t, pool, "leave_lots_employee_id_bucket_expires_on_idx", "(employee_id, bucket, expires_on)")
	assertIndexDef(ctx, t, pool, "leave_lots_expires_on_id_idx", "(expires_on, id)")

	// All enums are TEXT with a CHECK (data.md "Enums"): 00047 creates no type.
	var enums int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_type WHERE typtype = 'e' AND typname LIKE 'leave\_%'`).Scan(&enums); err != nil {
		t.Fatal(err)
	}
	if enums != 0 {
		t.Errorf("%d leave enum types exist, want 0", enums)
	}

	// The cursor row comes from the post-sync seed (T68), never from this migration. The test database runs the full
	// migrate command (test:setup), so it holds the seed row. The file check below proves that the migration inserts none.
	var cursors int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM leave_cursors WHERE name <> 'annual_grant'`).Scan(&cursors); err != nil {
		t.Fatal(err)
	}
	if cursors != 0 {
		t.Errorf("leave_cursors holds %d rows other than annual_grant, want 0", cursors)
	}

	// The file: no seed row, no enum, and a Down that removes every object that Up created.
	up, down := fileSections(t, leaveFile)
	if strings.Contains(up, "INSERT INTO") {
		t.Error("00047 must not insert a row: the cursor seed belongs to T68")
	}
	if strings.Contains(withoutSQLComments(up), "CREATE TYPE") {
		t.Error("00047 must not create an enum type")
	}
	for _, tbl := range leaveTables {
		if !strings.Contains(down, `DROP TABLE "`+tbl.name+`";`) {
			t.Errorf("the Down of 00047 does not drop %s", tbl.name)
		}
	}
	for _, stmt := range []string{
		`ALTER TABLE "permohonan_time_off" DROP CONSTRAINT "permohonan_time_off_leave_type_id_fkey";`,
		`DROP INDEX "permohonan_time_off_leave_type_id_idx";`,
		`DROP TRIGGER "leave_lots_truncate_guard" ON "leave_lots";`,
		`DROP TRIGGER "leave_ledger_entries_truncate_guard" ON "leave_ledger_entries";`,
		`DROP TRIGGER "leave_lots_append_only" ON "leave_lots";`,
		`DROP TRIGGER "leave_ledger_entries_append_only" ON "leave_ledger_entries";`,
		`DROP FUNCTION "leave_truncate_guard"();`,
		`DROP FUNCTION "leave_append_only"();`,
	} {
		if !strings.Contains(down, stmt) {
			t.Errorf("the Down of 00047 lacks %s", stmt)
		}
	}
	// The FK on permohonan_time_off goes before DROP TABLE leave_types.
	if strings.Index(down, `DROP CONSTRAINT "permohonan_time_off_leave_type_id_fkey"`) > strings.Index(down, `DROP TABLE "leave_types"`) {
		t.Error("the Down of 00047 drops leave_types before the FK that points at it")
	}
}

func assertIndexDef(ctx context.Context, t *testing.T, pool *pgxpool.Pool, name string, parts ...string) {
	t.Helper()
	var def string
	if err := pool.QueryRow(ctx, `SELECT pg_get_indexdef($1::regclass)`, name).Scan(&def); err != nil {
		t.Fatalf("index %s: %v", name, err)
	}
	for _, part := range parts {
		if !strings.Contains(def, part) {
			t.Errorf("%s: definition lacks %q:\n%s", name, part, def)
		}
	}
}

// leaveFx holds the ids of one fixture: two employees with one lot and one operation each.
type leaveFx struct {
	empA, empB string
	lotA, lotB string
	opA, opB   string
}

// leaveTx opens a transaction that the test always rolls back.
func leaveTx(t *testing.T, pool *pgxpool.Pool) (context.Context, pgx.Tx) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return ctx, tx
}

func leaveScan(ctx context.Context, t *testing.T, tx pgx.Tx, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
	return id
}

// leaveFixture inserts a company, two employees (status CANCELLED needs no account), a GRANT lot, and a GRANT
// operation for each employee. It also checks that the happy path of every insert is accepted.
func leaveFixture(ctx context.Context, t *testing.T, tx pgx.Tx) leaveFx {
	t.Helper()
	var f leaveFx
	company := leaveScan(ctx, t, tx, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('LVT', 'Leave Test Co', now()) RETURNING id`)
	const emp = `INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, 'CANCELLED', $1, '2020-01-01', now()) RETURNING id`
	f.empA = leaveScan(ctx, t, tx, emp, "LVT202612250001", company)
	f.empB = leaveScan(ctx, t, tx, emp, "LVT202612250002", company)
	const lot = `INSERT INTO leave_lots (employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no)
		VALUES ($1, 'ANNUAL', 'GRANT', 24, '2026-01-01', '2026-12-31', '2027-06-30', 1) RETURNING id`
	f.lotA = leaveScan(ctx, t, tx, lot, f.empA)
	f.lotB = leaveScan(ctx, t, tx, lot, f.empB)
	const op = `INSERT INTO leave_operations (operation_kind, employee_id, reference_type, reference_id, as_of)
		VALUES ('GRANT', $1, 'SYSTEM', $2, '2026-01-01') RETURNING id`
	f.opA = leaveScan(ctx, t, tx, op, f.empA, f.empA+":2026-01-01")
	f.opB = leaveScan(ctx, t, tx, op, f.empB, f.empB+":2026-01-01")
	return f
}

// leaveRefused runs one statement behind a savepoint and expects the SQLSTATE and, when given, the constraint name.
func leaveRefused(ctx context.Context, t *testing.T, tx pgx.Tx, label, wantCode, wantConstraint, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx, `SAVEPOINT probe`); err != nil {
		t.Fatal(err)
	}
	_, err := tx.Exec(ctx, sql, args...)
	if _, rbErr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT probe`); rbErr != nil {
		t.Fatal(rbErr)
	}
	if err == nil {
		t.Errorf("%s: the statement was accepted, want SQLSTATE %s", label, wantCode)
		return
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Errorf("%s: not a database error: %v", label, err)
		return
	}
	if pgErr.Code != wantCode {
		t.Errorf("%s: SQLSTATE %s (%s), want %s", label, pgErr.Code, pgErr.Message, wantCode)
	}
	if wantConstraint != "" && pgErr.ConstraintName != wantConstraint {
		t.Errorf("%s: constraint %q, want %q (%s)", label, pgErr.ConstraintName, wantConstraint, pgErr.Message)
	}
}

// leaveAccepted runs one statement behind a savepoint and expects it to succeed.
func leaveAccepted(ctx context.Context, t *testing.T, tx pgx.Tx, label, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Errorf("%s: %v", label, err)
	}
}

const insertEntry = `INSERT INTO leave_ledger_entries
	(employee_id, lot_id, operation_id, bucket, kind, balance_units, held_units, reference_type, reference_id, occurred_on, transfer_id, reason)
	VALUES ($1, $2, $3, $4, $5, $6, $7, 'SYSTEM', 'probe', '2026-01-01', $8, $9)`

// TestMigrationsLeaveRules: the sign CHECK per kind, the actor rule, the reason rule, the composite keys of D13,
// the unique grant per period, the carry direction key, and the head CHECKs refuse what data.md refuses (T8).
func TestMigrationsLeaveRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := leaveFixture(ctx, t, tx)

	// A valid GRANT entry passes. The rest of the test starts from this state.
	leaveAccepted(ctx, t, tx, "valid GRANT entry", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "GRANT", 24, 0, nil, nil)

	// Signs per kind (data rule 1). Each row breaks exactly one sign rule; the actor stays null, so GRANT, RELEASE,
	// EXPIRE, and CARRY are the kinds that reach their sign check first.
	signs := []struct {
		kind       string
		balance    int
		held       int
		constraint string
	}{
		{"GRANT", -2, 0, "leave_ledger_entries_grant_signs_check"},
		{"GRANT", 2, 2, "leave_ledger_entries_grant_signs_check"},
		{"RELEASE", 0, 2, "leave_ledger_entries_release_signs_check"},
		{"RELEASE", 2, -2, "leave_ledger_entries_release_signs_check"},
		{"EXPIRE", 2, 0, "leave_ledger_entries_expire_signs_check"},
		{"EXPIRE", -2, -2, "leave_ledger_entries_expire_signs_check"},
		{"CARRY", 0, 2, "leave_ledger_entries_carry_signs_check"},
		{"CARRY", 2, 2, "leave_ledger_entries_carry_signs_check"},
	}
	for _, s := range signs {
		// A CARRY entry needs a transfer id, so the transfer rule never hides the sign rule.
		var transfer any
		if s.kind == "CARRY" {
			transfer = "tr-sign"
		}
		leaveRefused(ctx, t, tx, "sign "+s.kind, sqlstateCheck, s.constraint, insertEntry,
			f.empA, f.lotA, f.opA, "ANNUAL", s.kind, s.balance, s.held, transfer, nil)
	}
	// The kinds of a user action need an actor, so their sign rules are read from the definitions in the catalog test.
	// An entry that moves nothing is refused for every kind.
	leaveRefused(ctx, t, tx, "zero entry", sqlstateCheck, "leave_ledger_entries_nonzero_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "RELEASE", 0, 0, nil, nil)
	// A valid system entry of each other kind passes.
	leaveAccepted(ctx, t, tx, "valid EXPIRE", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "EXPIRE", -2, 0, nil, nil)
	leaveAccepted(ctx, t, tx, "valid RELEASE (system)", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "RELEASE", 0, -2, nil, nil)

	// A user action has an actor (F3 of review r1). HOLD keeps the signs valid, so only the actor rule fails.
	leaveRefused(ctx, t, tx, "HOLD without actor", sqlstateCheck, "leave_ledger_entries_user_action_actor_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "HOLD", 0, 2, nil, nil)
	leaveRefused(ctx, t, tx, "operation HOLD without actor", sqlstateCheck, "leave_operations_user_action_actor_check",
		`INSERT INTO leave_operations (operation_kind, employee_id, reference_type, reference_id, as_of) VALUES ('HOLD', $1, 'REQUEST', 'req-1', '2026-01-01')`, f.empA)
	// BR1: an ADJUST entry with no reason is refused. The reason check sorts before the actor check, and both fail here.
	leaveRefused(ctx, t, tx, "ADJUST without reason", sqlstateCheck, "leave_ledger_entries_adjust_reason_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "ADJUST", 2, 0, nil, nil)
	leaveRefused(ctx, t, tx, "ADJUST with a short reason", sqlstateCheck, "leave_ledger_entries_adjust_reason_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "ADJUST", 2, 0, nil, "short")
	// The hash check sorts before the actor check, and both fail here.
	leaveRefused(ctx, t, tx, "ADJUST operation without hash", sqlstateCheck, "leave_operations_adjust_request_hash_check",
		`INSERT INTO leave_operations (operation_kind, employee_id, reference_type, reference_id, as_of) VALUES ('ADJUST', $1, 'ADJUST_KEY', 'k:1', '2026-01-01')`, f.empA)

	// The transfer id exists for CARRY only (data rule 1) and one entry per direction (data rule 5a).
	leaveRefused(ctx, t, tx, "transfer id on a GRANT", sqlstateCheck, "leave_ledger_entries_transfer_id_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "GRANT", 2, 0, "tr-1", nil)
	leaveRefused(ctx, t, tx, "CARRY without transfer id", sqlstateCheck, "leave_ledger_entries_transfer_id_check", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "CARRY", 2, 0, nil, nil)
	leaveAccepted(ctx, t, tx, "CARRY in", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "CARRY", 4, 0, "tr-1", nil)
	leaveAccepted(ctx, t, tx, "CARRY out", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "CARRY", -4, 0, "tr-1", nil)
	leaveRefused(ctx, t, tx, "second CARRY in of one transfer", sqlstateUnique, "leave_ledger_entries_transfer_id_direction_key", insertEntry,
		f.empA, f.lotA, f.opA, "ANNUAL", "CARRY", 6, 0, "tr-1", nil)

	// D13: an entry names the employee and the bucket of its lot and the employee of its operation.
	leaveRefused(ctx, t, tx, "entry of B on the lot of A", sqlstateForeignKey, "leave_ledger_entries_lot_employee_bucket_fkey", insertEntry,
		f.empB, f.lotA, f.opB, "ANNUAL", "GRANT", 2, 0, nil, nil)
	leaveRefused(ctx, t, tx, "entry in another bucket than its lot", sqlstateForeignKey, "leave_ledger_entries_lot_employee_bucket_fkey", insertEntry,
		f.empA, f.lotA, f.opA, "COMPENSATORY", "GRANT", 2, 0, nil, nil)
	leaveRefused(ctx, t, tx, "entry of B on the operation of A", sqlstateForeignKey, "leave_ledger_entries_operation_employee_fkey", insertEntry,
		f.empB, f.lotB, f.opA, "ANNUAL", "GRANT", 2, 0, nil, nil)

	// Lots (BR3, AB9): one GRANT lot per employee and period start, and a GRANT lot has both period dates.
	leaveRefused(ctx, t, tx, "second GRANT lot of one period", sqlstateUnique, "leave_lots_employee_id_period_start_grant_key",
		`INSERT INTO leave_lots (employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no)
		 VALUES ($1, 'ANNUAL', 'GRANT', 24, '2026-01-01', '2026-12-31', '2027-06-30', 2)`, f.empA)
	leaveRefused(ctx, t, tx, "GRANT lot without period dates", sqlstateCheck, "leave_lots_grant_period_check",
		`INSERT INTO leave_lots (employee_id, bucket, source, granted_units, expires_on, period_no) VALUES ($1, 'ANNUAL', 'GRANT', 24, '2027-06-30', 3)`, f.empA)
	leaveRefused(ctx, t, tx, "non-GRANT lot with a period number", sqlstateCheck, "leave_lots_period_no_check",
		`INSERT INTO leave_lots (employee_id, bucket, source, granted_units, expires_on, period_no) VALUES ($1, 'ANNUAL', 'ADJUST', 4, '2027-06-30', 1)`, f.empA)
	leaveAccepted(ctx, t, tx, "ADJUST lot with no period dates", `INSERT INTO leave_lots (employee_id, bucket, source, granted_units, expires_on) VALUES ($1, 'ANNUAL', 'ADJUST', 4, '2027-06-30')`, f.empA)
	leaveRefused(ctx, t, tx, "lot that expires before its period", sqlstateCheck, "leave_lots_expires_on_check",
		`INSERT INTO leave_lots (employee_id, bucket, source, granted_units, period_start, period_end, expires_on, period_no)
		 VALUES ($1, 'ANNUAL', 'GRANT', 24, '2027-01-01', '2027-12-31', '2026-12-31', 2)`, f.empA)

	// Grant marks (BR3): a mark names the employee and the period of its lot, and a zero grant has no lot.
	const mark = `INSERT INTO leave_grant_marks (employee_id, period_start, period_no, period_months, next_due_on, granted_units, lot_id)
		VALUES ($1, $2::date, 1, 12, $3::date, $4, $5)`
	leaveAccepted(ctx, t, tx, "mark of A with its own lot", mark, f.empA, "2026-01-01", "2027-01-01", 24, f.lotA)
	leaveRefused(ctx, t, tx, "mark of A with the lot of B", sqlstateForeignKey, "leave_grant_marks_lot_employee_period_fkey",
		mark, f.empA, "2025-01-01", "2026-01-01", 24, f.lotB)
	leaveRefused(ctx, t, tx, "mark of A with another period than its lot", sqlstateForeignKey, "leave_grant_marks_lot_employee_period_fkey",
		mark, f.empA, "2025-01-01", "2026-01-01", 24, f.lotA)
	leaveAccepted(ctx, t, tx, "zero grant mark with no lot", mark, f.empB, "2025-01-01", "2026-01-01", 0, nil)
	leaveRefused(ctx, t, tx, "grant mark with units and no lot", sqlstateCheck, "leave_grant_marks_lot_granted_check",
		mark, f.empB, "2024-01-01", "2025-01-01", 24, nil)
	leaveRefused(ctx, t, tx, "second mark of one period", sqlstateUnique, "leave_grant_marks_pkey",
		mark, f.empB, "2025-01-01", "2026-01-01", 0, nil)

	// Heads (BR7): never overdrawn.
	const head = `INSERT INTO leave_balance_heads (employee_id, bucket, balance_units, held_units) VALUES ($1, 'ANNUAL', $2, $3)`
	leaveRefused(ctx, t, tx, "held above balance", sqlstateCheck, "leave_balance_heads_held_le_balance_check", head, f.empA, 4, 6)
	leaveRefused(ctx, t, tx, "negative balance", sqlstateCheck, "leave_balance_heads_balance_units_check", head, f.empA, -2, 0)
	leaveRefused(ctx, t, tx, "negative held", sqlstateCheck, "leave_balance_heads_held_units_check", head, f.empA, 4, -2)
	leaveAccepted(ctx, t, tx, "head with held equal to balance", head, f.empA, 4, 4)
}

// TestMigrationsLeaveLedgerAppendOnly_AC26: an UPDATE, a DELETE, and a TRUNCATE of a ledger entry or a lot are refused
// for the table owner and for a role that holds every privilege on the table (BR1, AC26, S13). The TRUNCATE passes
// only in a transaction that sets "hris.ledger_maintenance" to 'on', as the test cleanup does.
func TestMigrationsLeaveLedgerAppendOnly_AC26(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := leaveFixture(ctx, t, tx)
	leaveAccepted(ctx, t, tx, "entry", insertEntry, f.empA, f.lotA, f.opA, "ANNUAL", "GRANT", 24, 0, nil, nil)

	// withParents also probes a TRUNCATE of employees. A role with limited grants would meet a permission error on
	// the other tables of that CASCADE first, so only the owner runs it.
	probes := func(who string, withParents bool) {
		t.Helper()
		leaveRefused(ctx, t, tx, who+": UPDATE entry", sqlstateRestrictViolation, "",
			`UPDATE leave_ledger_entries SET balance_units = balance_units + 2 WHERE employee_id = $1`, f.empA)
		leaveRefused(ctx, t, tx, who+": DELETE entry", sqlstateRestrictViolation, "",
			`DELETE FROM leave_ledger_entries WHERE employee_id = $1`, f.empA)
		leaveRefused(ctx, t, tx, who+": UPDATE lot", sqlstateRestrictViolation, "",
			`UPDATE leave_lots SET granted_units = granted_units + 2 WHERE id = $1`, f.lotA)
		leaveRefused(ctx, t, tx, who+": DELETE lot", sqlstateRestrictViolation, "",
			`DELETE FROM leave_lots WHERE id = $1`, f.lotA)
		leaveRefused(ctx, t, tx, who+": TRUNCATE entries", sqlstateRestrictViolation, "", `TRUNCATE leave_ledger_entries CASCADE`)
		leaveRefused(ctx, t, tx, who+": TRUNCATE lots", sqlstateRestrictViolation, "", `TRUNCATE leave_lots CASCADE`)
		// A TRUNCATE that reaches the ledger through a parent table is refused too.
		if withParents {
			leaveRefused(ctx, t, tx, who+": TRUNCATE employees CASCADE", sqlstateRestrictViolation, "", `TRUNCATE employees CASCADE`)
		}
		// The setting 'off' is the same as no setting.
		if _, err := tx.Exec(ctx, `SET LOCAL hris.ledger_maintenance = 'off'`); err != nil {
			t.Fatal(err)
		}
		leaveRefused(ctx, t, tx, who+": TRUNCATE with the setting off", sqlstateRestrictViolation, "", `TRUNCATE leave_ledger_entries CASCADE`)
		if _, err := tx.Exec(ctx, `RESET hris.ledger_maintenance`); err != nil {
			t.Fatal(err)
		}
	}

	probes("owner", true)

	// A role with every privilege on both tables: the trigger still refuses it. CREATE ROLE rolls back with the test.
	if _, err := tx.Exec(ctx, `SAVEPOINT role_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `CREATE ROLE leave_probe_role NOLOGIN`); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42501" {
			t.Skipf("the test database user cannot create a role: %v", err)
		}
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`GRANT ALL ON leave_ledger_entries, leave_lots, leave_grant_marks TO leave_probe_role`,
		`SET LOCAL ROLE leave_probe_role`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	probes("role with every privilege", false)
	if _, err := tx.Exec(ctx, `RESET ROLE`); err != nil {
		t.Fatal(err)
	}

	// The refused statements left the rows in place.
	var entries, lots int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1), (SELECT count(*) FROM leave_lots WHERE id = $2)`, f.empA, f.lotA).Scan(&entries, &lots); err != nil {
		t.Fatal(err)
	}
	if entries != 1 || lots != 1 {
		t.Errorf("after the refused statements: %d entries and %d lots of the fixture, want 1 and 1", entries, lots)
	}

	// The REVOKE leaves PUBLIC no UPDATE, DELETE, or TRUNCATE privilege.
	var publicGrants int
	if err := tx.QueryRow(ctx, `
SELECT count(*) FROM information_schema.role_table_grants
WHERE grantee = 'PUBLIC' AND table_name IN ('leave_ledger_entries', 'leave_lots') AND privilege_type IN ('UPDATE', 'DELETE', 'TRUNCATE')`).Scan(&publicGrants); err != nil {
		t.Fatal(err)
	}
	if publicGrants != 0 {
		t.Errorf("PUBLIC holds %d UPDATE, DELETE, or TRUNCATE grants on the ledger tables", publicGrants)
	}

	// With the maintenance setting a TRUNCATE passes (the cleanup of dbtest). UPDATE and DELETE stay refused.
	if _, err := tx.Exec(ctx, `SET LOCAL hris.ledger_maintenance = 'on'`); err != nil {
		t.Fatal(err)
	}
	leaveRefused(ctx, t, tx, "maintenance on: UPDATE entry", sqlstateRestrictViolation, "",
		`UPDATE leave_ledger_entries SET balance_units = balance_units + 2 WHERE employee_id = $1`, f.empA)
	leaveRefused(ctx, t, tx, "maintenance on: DELETE lot", sqlstateRestrictViolation, "", `DELETE FROM leave_lots WHERE id = $1`, f.lotA)
	leaveAccepted(ctx, t, tx, "maintenance on: TRUNCATE employees CASCADE", `TRUNCATE employees CASCADE`)
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM leave_ledger_entries), (SELECT count(*) FROM leave_lots)`).Scan(&entries, &lots); err != nil {
		t.Fatal(err)
	}
	if entries != 0 || lots != 0 {
		t.Errorf("after the maintenance TRUNCATE: %d entries and %d lots, want 0 and 0", entries, lots)
	}
}
