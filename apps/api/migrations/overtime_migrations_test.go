package migrations_test

// Tests of the migration 00048 (overtime tables; docs/plans/2026-12-24-time-off.md T9, probe C1).
// The catalog test reads the clone of this package (dbtest), which is already at the head, and compares the
// constraints and the standalone indexes with exact lists, so a renamed, added, or missing object fails (L148).
// The rule tests run in one transaction on the real tables and roll it back (L021). They write no committed row.
// A refused statement aborts a transaction, so each probe runs behind a savepoint (leaveRefused).
// PostgreSQL reports the first failing CHECK in name order, so each probe breaks exactly one rule.
// Any TRUNCATE that can reach employees or accounts goes through dbtest.TruncateCascade (00047, 00048).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

const overtimeFile = "00048_overtime.sql"

// SQLSTATE of an exclusion constraint violation.
const sqlstateExclusion = "23P01"

var overtimeTables = []leaveTable{
	{
		name: "overtime_orders",
		constraints: []string{
			"overtime_orders_pkey",
			"overtime_orders_employee_id_fkey",
			"overtime_orders_company_id_fkey",
			"overtime_orders_created_by_employee_id_fkey",
			"overtime_orders_created_by_account_id_fkey",
			"overtime_orders_accepted_by_account_id_fkey",
			"overtime_orders_workflow_version_id_fkey",
			"overtime_orders_id_employee_id_work_date_key",
			"overtime_orders_reference_check",
			"overtime_orders_status_check",
			"overtime_orders_day_type_check",
			"overtime_orders_compensation_check",
			"overtime_orders_workday_pay_check",
			"overtime_orders_window_order_check",
			"overtime_orders_window_length_check",
			"overtime_orders_window_whole_minutes_check",
			"overtime_orders_reason_length_check",
			"overtime_orders_not_self_check",
			"overtime_orders_current_step_order_check",
			"overtime_orders_pending_current_step_check",
			"overtime_orders_row_version_check",
			"overtime_orders_idempotency_key_length_check",
			"overtime_orders_request_hash_length_check",
			"overtime_orders_accepted_pair_check",
			"overtime_orders_accepted_after_decision_check",
			"overtime_orders_status_timestamps_check",
			"overtime_orders_decline_note_check",
			"overtime_orders_no_overlap",
		},
		indexes: []string{
			"overtime_orders_reference_key",
			"overtime_orders_created_by_account_id_idempotency_key_key",
			"overtime_orders_employee_id_work_date_idx",
			"overtime_orders_company_id_status_work_date_idx",
			"overtime_orders_status_window_start_idx",
			"overtime_orders_created_by_employee_id_idx",
			"overtime_orders_workflow_version_id_idx",
			"overtime_orders_accepted_by_account_id_idx",
		},
	},
	{
		name: "overtime_order_steps",
		constraints: []string{
			"overtime_order_steps_pkey",
			"overtime_order_steps_order_id_fkey",
			"overtime_order_steps_approver_employee_id_fkey",
			"overtime_order_steps_decided_by_account_id_fkey",
			"overtime_order_steps_order_id_step_order_key",
			"overtime_order_steps_step_order_check",
			"overtime_order_steps_status_check",
			"overtime_order_steps_approver_kind_check",
			"overtime_order_steps_kind_columns_check",
			"overtime_order_steps_decidable_approver_check",
			"overtime_order_steps_note_length_check",
			"overtime_order_steps_status_columns_check",
			"overtime_order_steps_due_after_activated_check",
		},
		indexes: []string{
			"overtime_order_steps_approver_employee_id_status_idx",
			"overtime_order_steps_permission_key_status_idx",
			"overtime_order_steps_status_due_at_idx",
			"overtime_order_steps_decided_by_account_id_idx",
		},
	},
	{
		name: "overtime_realizations",
		constraints: []string{
			"overtime_realizations_pkey",
			"overtime_realizations_order_id_fkey",
			"overtime_realizations_order_id_key",
			"overtime_realizations_proposed_minutes_check",
			"overtime_realizations_worked_intervals_check",
			"overtime_realizations_status_check",
		},
		indexes: []string{"overtime_realizations_status_created_at_idx"},
	},
	{
		name: "overtime_verifications",
		constraints: []string{
			"overtime_verifications_pkey",
			"overtime_verifications_realization_id_fkey",
			"overtime_verifications_verified_by_account_id_fkey",
			"overtime_verifications_revision_no_check",
			"overtime_verifications_verified_minutes_check",
			"overtime_verifications_reason_length_check",
			"overtime_verifications_idempotency_key_length_check",
			"overtime_verifications_request_hash_length_check",
		},
		indexes: []string{
			"overtime_verifications_realization_id_revision_no_key",
			"overtime_verifications_verified_by_idempotency_key_key",
		},
	},
	{
		name: "overtime_commands",
		constraints: []string{
			"overtime_commands_pkey",
			"overtime_commands_actor_account_id_fkey",
			"overtime_commands_actor_operation_idempotency_key_key",
			"overtime_commands_operation_check",
			"overtime_commands_idempotency_key_length_check",
			"overtime_commands_request_hash_length_check",
		},
		indexes: []string{"overtime_commands_target_id_idx"},
	},
	{
		name: "overtime_holiday_work",
		constraints: []string{
			"overtime_holiday_work_pkey",
			"overtime_holiday_work_employee_id_fkey",
			"overtime_holiday_work_decided_by_account_id_fkey",
			"overtime_holiday_work_employee_id_work_date_key",
			"overtime_holiday_work_id_employee_id_work_date_source_key",
			"overtime_holiday_work_source_check",
			"overtime_holiday_work_status_check",
			"overtime_holiday_work_minutes_check",
			"overtime_holiday_work_proposed_units_check",
			"overtime_holiday_work_proposal_revision_check",
			"overtime_holiday_work_decision_columns_check",
			"overtime_holiday_work_refused_note_check",
			"overtime_holiday_work_note_length_check",
		},
		indexes: []string{
			"overtime_holiday_work_status_work_date_idx",
			"overtime_holiday_work_decided_by_account_id_idx",
		},
	},
	{
		name: "overtime_holiday_work_orders",
		constraints: []string{
			"overtime_holiday_work_orders_pkey",
			"overtime_holiday_work_orders_source_check",
			"overtime_holiday_work_orders_holiday_work_fkey",
			"overtime_holiday_work_orders_order_fkey",
		},
		indexes: []string{
			"overtime_holiday_work_orders_order_id_key",
			"overtime_holiday_work_orders_order_id_employee_id_work_date_idx",
			"overtime_holiday_work_orders_holiday_work_employee_date_idx",
		},
	},
}

// TestMigrationsOvertimeConstraints: every table of 00048 holds exactly the named constraints and indexes of data.md,
// every FK is RESTRICT, the keys that carry a rule have the designed shape, and Down removes what Up created (T9).
func TestMigrationsOvertimeConstraints(t *testing.T) {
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

	for _, tbl := range overtimeTables {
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

	// Delete strategy (D11, S13): every FK of the overtime tables is RESTRICT.
	var notRestrict int
	if err := pool.QueryRow(ctx, `
SELECT count(*) FROM pg_constraint
WHERE contype = 'f' AND conrelid::regclass::text LIKE 'overtime\_%' AND confdeltype <> 'r'`).Scan(&notRestrict); err != nil {
		t.Fatal(err)
	}
	if notRestrict != 0 {
		t.Errorf("%d FKs of the overtime tables are not ON DELETE RESTRICT, want 0", notRestrict)
	}

	// Keys and checks that carry a rule (D13, BR7, BR11).
	mustContain := map[string][]string{
		"overtime_orders_no_overlap":                                {"EXCLUDE USING gist", "employee_id WITH =", "tstzrange(window_start, window_end) WITH &&", "PENDING", "APPROVED", "ACTIVE"},
		"overtime_orders_id_employee_id_work_date_key":              {"UNIQUE (id, employee_id, work_date)"},
		"overtime_orders_pending_current_step_check":                {"PENDING", "current_step_order IS NOT NULL"},
		"overtime_orders_accepted_after_decision_check":             {"accepted_at IS NULL", "decided_at IS NOT NULL"},
		"overtime_orders_not_self_check":                            {"created_by_employee_id <> employee_id"},
		"overtime_orders_workday_pay_check":                         {"WORKDAY", "PAY"},
		"overtime_orders_window_length_check":                       {"24:00:00"},
		"overtime_realizations_worked_intervals_check":              {"overtime_valid_worked_intervals(worked_intervals)"},
		"overtime_commands_actor_operation_idempotency_key_key":     {"UNIQUE (actor_account_id, operation, idempotency_key)"},
		"overtime_holiday_work_employee_id_work_date_key":           {"UNIQUE (employee_id, work_date)"},
		"overtime_holiday_work_id_employee_id_work_date_source_key": {"UNIQUE (id, employee_id, work_date, source)"},
		"overtime_holiday_work_minutes_check":                       {"reference_minutes > 0", "worked_minutes >= 0", "worked_minutes <= 1440"},
		"overtime_holiday_work_refused_note_check":                  {"REFUSED", "decision_note IS NOT NULL", "char_length(", "decision_note"},
		"overtime_holiday_work_orders_source_check":                 {"source", "ORDER"},
		"overtime_holiday_work_orders_holiday_work_fkey":            {"FOREIGN KEY (holiday_work_id, employee_id, work_date, source) REFERENCES overtime_holiday_work(id, employee_id, work_date, source)"},
		"overtime_holiday_work_orders_order_fkey":                   {"FOREIGN KEY (order_id, employee_id, work_date) REFERENCES overtime_orders(id, employee_id, work_date)"},
		"overtime_order_steps_decidable_approver_check":             {"SKIPPED", "approver_employee_id IS NOT NULL", "permission_key IS NOT NULL"},
		"overtime_order_steps_status_columns_check":                 {"WAITING", "PENDING", "APPROVED", "REJECTED", "SKIPPED", "decided_by_account_id IS NOT NULL"},
		"overtime_verifications_verified_minutes_check":             {"verified_minutes >= 0", "verified_minutes <= 1440"},
		"overtime_commands_operation_check":                         {"DECISION", "ACCEPT", "DECLINE", "CANCEL", "HOLIDAY_WORK_DECISION"},
		"overtime_realizations_status_check":                        {"PROPOSED", "VERIFIED"},
		"overtime_orders_status_check":                              {"PENDING", "APPROVED", "ACTIVE", "REJECTED", "DECLINED", "CANCELLED", "EXPIRED"},
		"overtime_orders_day_type_check":                            {"WORKDAY", "WEEKLY_REST", "PUBLIC_HOLIDAY"},
		"overtime_orders_compensation_check":                        {"PAY", "COMP_LEAVE"},
		"overtime_holiday_work_status_check":                        {"PROPOSED", "APPROVED", "REFUSED"},
		"overtime_holiday_work_source_check":                        {"ROSTER", "ORDER"},
		"overtime_holiday_work_proposed_units_check":                {"0", "1", "2"},
		"overtime_order_steps_approver_kind_check":                  {"ATASAN", "PERMISSION"},
		"overtime_order_steps_status_check":                         {"WAITING", "PENDING", "APPROVED", "REJECTED", "SKIPPED"},
		"overtime_orders_status_timestamps_check":                   {"decided_at", "accepted_at", "cancelled_at", "expired_at"},
		"overtime_orders_accepted_pair_check":                       {"accepted_at IS NULL", "accepted_by_account_id IS NULL"},
		"overtime_orders_decline_note_check":                        {"decline_note IS NULL", "DECLINED", "char_length(", "500"},
		"overtime_holiday_work_decision_columns_check":              {"decided_at", "decided_by_account_id", "decision_note"},
		"overtime_order_steps_due_after_activated_check":            {"due_at > activated_at"},
		"overtime_verifications_reason_length_check":                {"char_length(", "reason", "10", "1000"},
		"overtime_orders_window_whole_minutes_check":                {"window_start", "window_end"},
		"overtime_realizations_proposed_minutes_check":              {"proposed_minutes >= 0", "proposed_minutes <= 1440"},
		"overtime_orders_reference_check":                           {"LMB-"},
		"overtime_commands_request_hash_length_check":               {"octet_length(request_hash)"},
		"overtime_order_steps_order_id_step_order_key":              {"UNIQUE (order_id, step_order)"},
		"overtime_realizations_order_id_key":                        {"UNIQUE (order_id)"},
		"overtime_orders_row_version_check":                         {"row_version >= 1"},
		"overtime_orders_window_order_check":                        {"window_end > window_start"},
		"overtime_holiday_work_proposal_revision_check":             {"proposal_revision >= 1"},
		"overtime_verifications_revision_no_check":                  {"revision_no >= 1"},
		"overtime_order_steps_kind_columns_check":                   {"ATASAN", "permission_key IS NULL", "PERMISSION", "approver_employee_id IS NULL"},
		"overtime_orders_reason_length_check":                       {"char_length(", "reason", "10", "1000"},
		"overtime_holiday_work_note_length_check":                   {"char_length(", "decision_note", "500"},
		"overtime_order_steps_step_order_check":                     {"step_order >= 1", "step_order <= 11"},
		"overtime_orders_current_step_order_check":                  {"current_step_order IS NULL", "current_step_order >= 1"},
		"overtime_order_steps_note_length_check":                    {"char_length(", "note", "500"},
		"overtime_orders_idempotency_key_length_check":              {"char_length(", "idempotency_key", "64"},
		"overtime_orders_request_hash_length_check":                 {"char_length(", "request_hash", "128"},
		"overtime_verifications_idempotency_key_length_check":       {"char_length(", "idempotency_key", "64"},
		"overtime_verifications_request_hash_length_check":          {"char_length(", "request_hash", "128"},
		"overtime_commands_idempotency_key_length_check":            {"char_length(", "idempotency_key", "64"},
		"overtime_holiday_work_orders_pkey":                         {"PRIMARY KEY (holiday_work_id, order_id)"},
	}
	for name, parts := range mustContain {
		def := constraintDef(ctx, t, pool, name)
		for _, part := range parts {
			if !strings.Contains(def, part) {
				t.Errorf("%s: definition lacks %q:\n%s", name, part, def)
			}
		}
	}
	// The exclusion covers the three live statuses only (BR7). A final status frees the window.
	overlap := constraintDef(ctx, t, pool, "overtime_orders_no_overlap")
	for _, final := range []string{"REJECTED", "DECLINED", "CANCELLED", "EXPIRED"} {
		if strings.Contains(overlap, final) {
			t.Errorf("overtime_orders_no_overlap covers %s, want the live statuses only:\n%s", final, overlap)
		}
	}

	// Indexes that carry a rule.
	assertIndexDef(ctx, t, pool, "overtime_orders_reference_key", "UNIQUE", "(reference)")
	assertIndexDef(ctx, t, pool, "overtime_orders_created_by_account_id_idempotency_key_key", "UNIQUE", "(created_by_account_id, idempotency_key)")
	assertIndexDef(ctx, t, pool, "overtime_orders_employee_id_work_date_idx", "(employee_id, work_date DESC)")
	assertIndexDef(ctx, t, pool, "overtime_orders_status_window_start_idx", "(status, window_start)")
	assertIndexDef(ctx, t, pool, "overtime_order_steps_status_due_at_idx", "(status, due_at)", "PENDING", "escalated_at IS NULL")
	assertIndexDef(ctx, t, pool, "overtime_verifications_realization_id_revision_no_key", "UNIQUE", "(realization_id, revision_no DESC)")
	assertIndexDef(ctx, t, pool, "overtime_verifications_verified_by_idempotency_key_key", "UNIQUE", "(verified_by_account_id, idempotency_key)")
	assertIndexDef(ctx, t, pool, "overtime_holiday_work_orders_order_id_key", "UNIQUE", "(order_id)")
	assertIndexDef(ctx, t, pool, "overtime_holiday_work_status_work_date_idx", "(status, work_date)")

	// The validator: IMMUTABLE (the CHECK of a table may call it; its timestamps carry an explicit offset).
	var volatility string
	if err := pool.QueryRow(ctx, `SELECT provolatile::text FROM pg_proc WHERE proname = 'overtime_valid_worked_intervals'`).Scan(&volatility); err != nil {
		t.Fatal(err)
	}
	if volatility != "i" {
		t.Errorf("overtime_valid_worked_intervals volatility %q, want i (IMMUTABLE)", volatility)
	}

	// The two triggers of the verifications and the shared truncate guard of 00047 (one function, no second copy).
	var guards int
	if err := pool.QueryRow(ctx, `
SELECT count(*) FROM pg_trigger t JOIN pg_proc p ON p.oid = t.tgfoid
WHERE t.tgrelid = 'overtime_verifications'::regclass AND NOT t.tgisinternal
  AND ((t.tgname = 'overtime_verifications_append_only' AND p.proname = 'overtime_verifications_append_only')
    OR (t.tgname = 'overtime_verifications_truncate_guard' AND p.proname = 'leave_truncate_guard'))`).Scan(&guards); err != nil {
		t.Fatal(err)
	}
	if guards != 2 {
		t.Errorf("overtime_verifications has %d of its 2 guard triggers", guards)
	}
	var truncateFunctions int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_proc WHERE proname LIKE '%truncate\_guard'`).Scan(&truncateFunctions); err != nil {
		t.Fatal(err)
	}
	if truncateFunctions != 1 {
		t.Errorf("%d truncate guard functions exist, want only leave_truncate_guard", truncateFunctions)
	}

	// All enums are TEXT with a CHECK (data.md "Enums"): 00048 creates no type.
	var enums int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_type WHERE typtype = 'e' AND typname LIKE 'overtime\_%'`).Scan(&enums); err != nil {
		t.Fatal(err)
	}
	if enums != 0 {
		t.Errorf("%d overtime enum types exist, want 0", enums)
	}

	// The file: no enum, no business date from the clock, and a Down that removes every object that Up created.
	up, down := fileSections(t, overtimeFile)
	upCode := stripSQLComments(up)
	if strings.Contains(upCode, "CREATE TYPE") {
		t.Error("00048 must not create an enum type")
	}
	for _, clock := range []string{"CURRENT_DATE", "now()::date", "current_date"} {
		if strings.Contains(upCode, clock) {
			t.Errorf("00048 reads the clock for a date (%s): a business date comes from the service", clock)
		}
	}
	for _, tbl := range overtimeTables {
		if !strings.Contains(down, `DROP TABLE "`+tbl.name+`";`) {
			t.Errorf("the Down of 00048 does not drop %s", tbl.name)
		}
	}
	for _, stmt := range []string{
		`DROP TRIGGER "overtime_verifications_truncate_guard" ON "overtime_verifications";`,
		`DROP TRIGGER "overtime_verifications_append_only" ON "overtime_verifications";`,
		`DROP FUNCTION "overtime_verifications_append_only"();`,
		`DROP FUNCTION "overtime_valid_worked_intervals"(jsonb);`,
	} {
		if !strings.Contains(down, stmt) {
			t.Errorf("the Down of 00048 lacks %s", stmt)
		}
	}
	if strings.Contains(down, "leave_truncate_guard\"()") {
		t.Error("the Down of 00048 drops leave_truncate_guard, which belongs to 00047")
	}
	// Order: a child before its parent, the function after the table whose CHECK calls it.
	for _, pair := range [][2]string{
		{`DROP TABLE "overtime_holiday_work_orders"`, `DROP TABLE "overtime_holiday_work"`},
		{`DROP TABLE "overtime_holiday_work_orders"`, `DROP TABLE "overtime_orders"`},
		{`DROP TABLE "overtime_verifications"`, `DROP TABLE "overtime_realizations"`},
		{`DROP TABLE "overtime_realizations"`, `DROP TABLE "overtime_orders"`},
		{`DROP TABLE "overtime_order_steps"`, `DROP TABLE "overtime_orders"`},
		{`DROP TABLE "overtime_realizations"`, `DROP FUNCTION "overtime_valid_worked_intervals"`},
		{`DROP TRIGGER "overtime_verifications_append_only"`, `DROP FUNCTION "overtime_verifications_append_only"`},
	} {
		if strings.Index(down, pair[0]) > strings.Index(down, pair[1]) {
			t.Errorf("the Down of 00048 runs %q after %q", pair[0], pair[1])
		}
	}
}

// stripSQLComments removes the "--" comment lines of a migration section.
func stripSQLComments(section string) string {
	var out []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// otFx holds the ids of one overtime fixture: a company, three employees, two accounts, and a workflow version.
type otFx struct {
	company           string
	empA, empB, empC  string // A is ordered, B is the creator (the Atasan), C is another employee
	acc1, acc2        string
	workflowVersionID string
}

var otSeq int

func otNext() int {
	otSeq++
	return otSeq
}

// otFixture inserts the parents that the overtime tables point at, inside the test transaction.
func otFixture(ctx context.Context, t *testing.T, tx pgx.Tx) otFx {
	t.Helper()
	var f otFx
	n := otNext()
	f.company = leaveScan(ctx, t, tx, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('OTT', 'Overtime Test Co', now()) RETURNING id`)
	const emp = `INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, 'CANCELLED', $1, '2020-01-01', now()) RETURNING id`
	f.empA = leaveScan(ctx, t, tx, emp, fmt.Sprintf("OTT20261225%04d", n*10+1), f.company)
	f.empB = leaveScan(ctx, t, tx, emp, fmt.Sprintf("OTT20261225%04d", n*10+2), f.company)
	f.empC = leaveScan(ctx, t, tx, emp, fmt.Sprintf("OTT20261225%04d", n*10+3), f.company)
	division := fmt.Sprintf("otdiv%d", n)
	position := fmt.Sprintf("otpos%d", n)
	role := fmt.Sprintf("otrole%d", n)
	for _, stmt := range []string{
		fmt.Sprintf(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ('%s', '%s', '%s', now())`, division, division, division),
		fmt.Sprintf(`INSERT INTO positions (id, name, slug, updated_at) VALUES ('%s', '%s', '%s', now())`, position, position, position),
		fmt.Sprintf(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ('%s', '%s', '%s', '%s', '{}', now())`, role, role, division, position),
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatalf("fixture: %v\n%s", err, stmt)
		}
	}
	f.acc1 = fmt.Sprintf("otacc%da", n)
	f.acc2 = fmt.Sprintf("otacc%db", n)
	for _, id := range []string{f.acc1, f.acc2} {
		if _, err := tx.Exec(ctx, `INSERT INTO accounts (id, email, password, role_id, updated_at) VALUES ($1, $1 || '@example.test', 'x', $2, now())`, id, role); err != nil {
			t.Fatalf("fixture account: %v", err)
		}
	}
	process := fmt.Sprintf("overtime.t9_probe_%d", n)
	if _, err := tx.Exec(ctx, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at) VALUES ($1, 'T9 probe', '{}', now())`, process); err != nil {
		t.Fatalf("fixture process: %v", err)
	}
	f.workflowVersionID = leaveScan(ctx, t, tx, `INSERT INTO workflow_versions (process_key, effective_from, updated_at) VALUES ($1, '2020-01-01', now()) RETURNING id`, process)
	return f
}

// otOrder is one row of overtime_orders. A zero value of an optional column is nil in the statement.
type otOrder struct {
	reference, employee, creatorEmployee, creatorAccount string
	workDate, start, end, dayType, compensation          string
	reason, status, key                                  string
	step, decidedAt, acceptedAt, acceptedBy              any
	cancelledAt, expiredAt                               any
}

const otInsertOrder = `INSERT INTO overtime_orders
	(reference, employee_id, company_id, created_by_employee_id, created_by_account_id, work_date, window_start, window_end,
	 day_type, compensation, reason, status, current_step_order, workflow_version_id, idempotency_key, request_hash,
	 decided_at, accepted_at, accepted_by_account_id, cancelled_at, expired_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6::date, $7::timestamptz, $8::timestamptz, $9, $10, $11, $12, $13::int, $14, $15, 'hash',
	 $16::timestamptz, $17::timestamptz, $18, $19::timestamptz, $20::timestamptz, now())
	RETURNING id`

// order returns a valid PENDING workday order of employee A on the given local date, 18:00 to 22:00 UTC.
func (f otFx) order(date string) otOrder {
	ref := fmt.Sprintf("LMB-%08X", otNext())
	return otOrder{
		reference: ref, employee: f.empA, creatorEmployee: f.empB, creatorAccount: f.acc1,
		workDate: date, start: date + "T18:00:00Z", end: date + "T22:00:00Z",
		dayType: "WORKDAY", compensation: "PAY", reason: "Pekerjaan mendesak akhir bulan",
		status: "PENDING", key: ref, step: 1,
	}
}

func (f otFx) args(o otOrder) []any {
	return []any{
		o.reference, o.employee, f.company, o.creatorEmployee, o.creatorAccount, o.workDate, o.start, o.end,
		o.dayType, o.compensation, o.reason, o.status, o.step, f.workflowVersionID, o.key,
		o.decidedAt, o.acceptedAt, o.acceptedBy, o.cancelledAt, o.expiredAt,
	}
}

// insertOrder inserts an order that must pass and returns its id.
func (f otFx) insertOrder(ctx context.Context, t *testing.T, tx pgx.Tx, o otOrder) string {
	t.Helper()
	return leaveScan(ctx, t, tx, otInsertOrder, f.args(o)...)
}

const (
	stamp1 = "2027-01-01T00:00:00Z"
	stamp2 = "2027-01-02T00:00:00Z"
)

// TestMigrationsOvertimeOrderRules: the CHECKs of an order and the exclusion constraint of BR7 (AC9) refuse what
// data.md refuses and accept what it allows.
func TestMigrationsOvertimeOrderRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)

	// A valid order passes, and the generated column holds the window length in minutes.
	first := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))
	var minutes int
	if err := tx.QueryRow(ctx, `SELECT window_minutes FROM overtime_orders WHERE id = $1`, first).Scan(&minutes); err != nil {
		t.Fatal(err)
	}
	if minutes != 240 {
		t.Errorf("window_minutes %d, want 240", minutes)
	}

	refuse := func(label, code, constraint string, mutate func(o *otOrder)) {
		t.Helper()
		o := f.order("2027-01-11")
		mutate(&o)
		leaveRefused(ctx, t, tx, label, code, constraint, otInsertOrder, f.args(o)...)
	}
	accept := func(label, date string, mutate func(o *otOrder)) {
		t.Helper()
		o := f.order(date)
		mutate(&o)
		leaveAccepted(ctx, t, tx, label, otInsertOrder, f.args(o)...)
	}

	// Value lists.
	refuse("reference format", sqlstateCheck, "overtime_orders_reference_check", func(o *otOrder) { o.reference = "LMB-xyz" })
	refuse("status outside the list", sqlstateCheck, "overtime_orders_status_check", func(o *otOrder) { o.status = "DONE"; o.step = nil })
	refuse("day type outside the list", sqlstateCheck, "overtime_orders_day_type_check", func(o *otOrder) { o.dayType = "HOLIDAY" })
	refuse("compensation outside the list", sqlstateCheck, "overtime_orders_compensation_check", func(o *otOrder) { o.compensation = "MONEY" })
	// BR1: a workday order is paid.
	refuse("workday with comp leave", sqlstateCheck, "overtime_orders_workday_pay_check", func(o *otOrder) { o.compensation = "COMP_LEAVE" })
	accept("rest day with comp leave", "2027-01-12", func(o *otOrder) { o.dayType = "WEEKLY_REST"; o.compensation = "COMP_LEAVE" })
	accept("public holiday with pay", "2027-01-13", func(o *otOrder) { o.dayType = "PUBLIC_HOLIDAY" })

	// The window (BR6, data rule 2).
	refuse("window end before start", sqlstateCheck, "overtime_orders_window_order_check", func(o *otOrder) { o.end = "2027-01-11T17:00:00Z" })
	refuse("window end equal to start", sqlstateCheck, "overtime_orders_window_order_check", func(o *otOrder) { o.end = o.start })
	refuse("window of 25 hours", sqlstateCheck, "overtime_orders_window_length_check", func(o *otOrder) { o.end = "2027-01-12T19:00:00Z" })
	refuse("window with seconds", sqlstateCheck, "overtime_orders_window_whole_minutes_check", func(o *otOrder) { o.start = "2027-01-11T18:00:30Z" })
	accept("window of exactly 24 hours", "2027-01-25", func(o *otOrder) { o.start = "2027-01-25T00:00:00Z"; o.end = "2027-01-26T00:00:00Z" })
	// A window is half-open: the next one may start where the 24 hours end.
	accept("window that touches the end of another", "2027-01-26", func(o *otOrder) { o.start = "2027-01-26T00:00:00Z"; o.end = "2027-01-26T02:00:00Z" })

	// The reason, the actor, and the idempotency key.
	refuse("reason shorter than 10", sqlstateCheck, "overtime_orders_reason_length_check", func(o *otOrder) { o.reason = "pendek" })
	refuse("order for the creator", sqlstateCheck, "overtime_orders_not_self_check", func(o *otOrder) { o.creatorEmployee = o.employee })
	refuse("empty idempotency key", sqlstateCheck, "overtime_orders_idempotency_key_length_check", func(o *otOrder) { o.key = "" })
	refuse("step order 0", sqlstateCheck, "overtime_orders_current_step_order_check", func(o *otOrder) { o.step = 0 })

	// F5 of review r1: a PENDING order has a current step, and no other status has one.
	refuse("PENDING without a current step", sqlstateCheck, "overtime_orders_pending_current_step_check", func(o *otOrder) { o.step = nil })
	refuse("APPROVED with a current step", sqlstateCheck, "overtime_orders_pending_current_step_check", func(o *otOrder) {
		o.status = "APPROVED"
		o.decidedAt = stamp1
	})
	refuse("REJECTED with a current step", sqlstateCheck, "overtime_orders_pending_current_step_check", func(o *otOrder) {
		o.status = "REJECTED"
		o.decidedAt = stamp1
	})

	// The timestamps of each status (data.md line 65), and the actor of an acceptance.
	refuse("PENDING with decided_at", sqlstateCheck, "overtime_orders_status_timestamps_check", func(o *otOrder) { o.decidedAt = stamp1 })
	refuse("APPROVED without decided_at", sqlstateCheck, "overtime_orders_status_timestamps_check", func(o *otOrder) { o.status = "APPROVED"; o.step = nil })
	refuse("ACTIVE without accepted_at", sqlstateCheck, "overtime_orders_status_timestamps_check", func(o *otOrder) {
		o.status = "ACTIVE"
		o.step = nil
		o.decidedAt = stamp1
	})
	refuse("EXPIRED with cancelled_at", sqlstateCheck, "overtime_orders_status_timestamps_check", func(o *otOrder) {
		o.status = "EXPIRED"
		o.step = nil
		o.expiredAt = stamp1
		o.cancelledAt = stamp2
	})
	refuse("acceptance without an account", sqlstateCheck, "overtime_orders_accepted_pair_check", func(o *otOrder) {
		o.status = "ACTIVE"
		o.step = nil
		o.decidedAt = stamp1
		o.acceptedAt = stamp2
	})
	// F4 of review r1: an acceptance follows an approval.
	refuse("cancelled order that was accepted but never decided", sqlstateCheck, "overtime_orders_accepted_after_decision_check", func(o *otOrder) {
		o.status = "CANCELLED"
		o.step = nil
		o.cancelledAt = stamp2
		o.acceptedAt = stamp1
		o.acceptedBy = f.acc2
	})
	accept("APPROVED", "2027-02-01", func(o *otOrder) { o.status = "APPROVED"; o.step = nil; o.decidedAt = stamp1 })
	accept("ACTIVE", "2027-02-02", func(o *otOrder) {
		o.status = "ACTIVE"
		o.step = nil
		o.decidedAt = stamp1
		o.acceptedAt = stamp2
		o.acceptedBy = f.acc2
	})
	accept("DECLINED", "2027-02-03", func(o *otOrder) { o.status = "DECLINED"; o.step = nil; o.decidedAt = stamp1 })
	accept("REJECTED", "2027-02-04", func(o *otOrder) { o.status = "REJECTED"; o.step = nil; o.decidedAt = stamp1 })
	accept("CANCELLED from PENDING", "2027-02-05", func(o *otOrder) { o.status = "CANCELLED"; o.step = nil; o.cancelledAt = stamp1 })
	accept("CANCELLED from ACTIVE", "2027-02-06", func(o *otOrder) {
		o.status = "CANCELLED"
		o.step = nil
		o.decidedAt = stamp1
		o.acceptedAt = stamp1
		o.acceptedBy = f.acc2
		o.cancelledAt = stamp2
	})
	accept("EXPIRED from APPROVED", "2027-02-07", func(o *otOrder) {
		o.status = "EXPIRED"
		o.step = nil
		o.decidedAt = stamp1
		o.expiredAt = stamp2
	})

	// The row version starts at 1 and never drops below it.
	leaveRefused(ctx, t, tx, "row version 0", sqlstateCheck, "overtime_orders_row_version_check",
		`UPDATE overtime_orders SET row_version = 0 WHERE id = $1`, first)

	// Keys: one reference, and one create key per account.
	dup := f.order("2027-03-01")
	dup.reference = "LMB-FFFFFFFF"
	f.insertOrder(ctx, t, tx, dup)
	again := f.order("2027-03-02")
	again.reference = "LMB-FFFFFFFF"
	leaveRefused(ctx, t, tx, "second order with one reference", sqlstateUnique, "overtime_orders_reference_key", otInsertOrder, f.args(again)...)
	sameKey := f.order("2027-03-03")
	sameKey.key = dup.key
	leaveRefused(ctx, t, tx, "second create key of one account", sqlstateUnique, "overtime_orders_created_by_account_id_idempotency_key_key", otInsertOrder, f.args(sameKey)...)
	otherAccount := f.order("2027-03-04")
	otherAccount.key = dup.key
	otherAccount.creatorAccount = f.acc2
	leaveAccepted(ctx, t, tx, "same create key of another account", otInsertOrder, f.args(otherAccount)...)
}

// TestMigrationsOvertimeDeclineNote_A8: migration 00051 adds a nullable VARCHAR(500) "decline_note". The CHECK allows
// a note only on a DECLINED order, with 1 to 500 characters. NULL passes on every status.
func TestMigrationsOvertimeDeclineNote_A8(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)

	var nullable, dataType string
	var maxLen int
	if err := tx.QueryRow(ctx, `
SELECT is_nullable, data_type, character_maximum_length
FROM information_schema.columns
WHERE table_name = 'overtime_orders' AND column_name = 'decline_note'`).Scan(&nullable, &dataType, &maxLen); err != nil {
		t.Fatalf("decline_note column: %v", err)
	}
	if nullable != "YES" || dataType != "character varying" || maxLen != 500 {
		t.Errorf("decline_note is %s %s(%d), want nullable character varying(500)", nullable, dataType, maxLen)
	}

	const setNote = `UPDATE overtime_orders SET decline_note = $2 WHERE id = $1`
	pending := f.insertOrder(ctx, t, tx, f.order("2027-04-01"))
	approvedOrder := f.order("2027-04-02")
	approvedOrder.status, approvedOrder.step, approvedOrder.decidedAt = "APPROVED", nil, stamp1
	approved := f.insertOrder(ctx, t, tx, approvedOrder)
	declinedOrder := f.order("2027-04-03")
	declinedOrder.status, declinedOrder.step, declinedOrder.decidedAt = "DECLINED", nil, stamp1
	declined := f.insertOrder(ctx, t, tx, declinedOrder)

	// A row without a note keeps NULL on every status, and a DECLINED row accepts NULL (the note is optional).
	for _, id := range []string{pending, approved, declined} {
		var isNull bool
		if err := tx.QueryRow(ctx, `SELECT decline_note IS NULL FROM overtime_orders WHERE id = $1`, id).Scan(&isNull); err != nil {
			t.Fatal(err)
		}
		if !isNull {
			t.Errorf("order %s has a decline_note after insert, want NULL", id)
		}
	}

	const name = "overtime_orders_decline_note_check"
	leaveRefused(ctx, t, tx, "note on a PENDING order", sqlstateCheck, name, setNote, pending, "Tidak bisa hadir")
	leaveRefused(ctx, t, tx, "note on an APPROVED order", sqlstateCheck, name, setNote, approved, "Tidak bisa hadir")
	leaveRefused(ctx, t, tx, "empty note on a DECLINED order", sqlstateCheck, name, setNote, declined, "")
	// The column type refuses it first: SQLSTATE 22001 (string data, right truncation).
	leaveRefused(ctx, t, tx, "note of 501 characters", "22001", "", setNote, declined, strings.Repeat("a", 501))
	leaveAccepted(ctx, t, tx, "note of 1 character", setNote, declined, "a")
	leaveAccepted(ctx, t, tx, "note of 500 characters", setNote, declined, strings.Repeat("a", 500))
	leaveAccepted(ctx, t, tx, "note removed again", setNote, declined, nil)
}

// TestMigrationsOvertimeOverlap_AC9: two live orders of one employee never overlap (BR7). A final status frees the
// window. A window of another employee, or one that only touches, passes.
func TestMigrationsOvertimeOverlap_AC9(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)

	pending := f.insertOrder(ctx, t, tx, f.order("2027-01-10")) // 18:00 to 22:00

	overlapping := func(date string) otOrder {
		o := f.order(date)
		o.workDate = "2027-01-10"
		o.start = "2027-01-10T20:00:00Z"
		o.end = "2027-01-10T23:00:00Z"
		return o
	}
	args := func(o otOrder) []any { return f.args(o) }

	o := overlapping("2027-01-10")
	leaveRefused(ctx, t, tx, "overlap with a PENDING order", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(o)...)

	// A window inside another and one that contains another overlap too.
	inside := overlapping("2027-01-10")
	inside.start, inside.end = "2027-01-10T19:00:00Z", "2027-01-10T20:00:00Z"
	leaveRefused(ctx, t, tx, "window inside another", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(inside)...)
	around := overlapping("2027-01-10")
	around.start, around.end = "2027-01-10T10:00:00Z", "2027-01-11T10:00:00Z"
	leaveRefused(ctx, t, tx, "window around another", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(around)...)

	// Touching windows pass, and so does another employee at the same time.
	touching := overlapping("2027-01-10")
	touching.start, touching.end = "2027-01-10T22:00:00Z", "2027-01-10T23:00:00Z"
	leaveAccepted(ctx, t, tx, "window that starts where another ends", otInsertOrder, args(touching)...)
	other := overlapping("2027-01-10")
	other.employee = f.empC
	leaveAccepted(ctx, t, tx, "same window of another employee", otInsertOrder, args(other)...)

	// APPROVED and ACTIVE hold the window as well.
	approved := f.order("2027-01-12")
	approved.status, approved.step, approved.decidedAt = "APPROVED", nil, stamp1
	f.insertOrder(ctx, t, tx, approved)
	clash := f.order("2027-01-12")
	leaveRefused(ctx, t, tx, "overlap with an APPROVED order", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(clash)...)
	active := f.order("2027-01-13")
	active.status, active.step, active.decidedAt, active.acceptedAt, active.acceptedBy = "ACTIVE", nil, stamp1, stamp2, f.acc2
	f.insertOrder(ctx, t, tx, active)
	clashActive := f.order("2027-01-13")
	leaveRefused(ctx, t, tx, "overlap with an ACTIVE order", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(clashActive)...)

	// A final status never holds the window: the same window passes behind each of them.
	for i, final := range []string{"REJECTED", "DECLINED", "CANCELLED", "EXPIRED"} {
		date := fmt.Sprintf("2027-01-%02d", 14+i)
		done := f.order(date)
		done.status, done.step, done.decidedAt = final, nil, stamp1
		switch final {
		case "CANCELLED":
			done.decidedAt, done.cancelledAt = nil, stamp1
		case "EXPIRED":
			done.expiredAt = stamp2
		}
		f.insertOrder(ctx, t, tx, done)
		live := f.order(date)
		leaveAccepted(ctx, t, tx, "live order over a "+final+" window", otInsertOrder, args(live)...)
		// The live order now holds the window again, so a third live order is refused.
		third := f.order(date)
		leaveRefused(ctx, t, tx, "third order over a "+final+" window", sqlstateExclusion, "overtime_orders_no_overlap", otInsertOrder, args(third)...)
	}

	// A status change frees the window: cancel the PENDING order and the refused window passes.
	if _, err := tx.Exec(ctx, `UPDATE overtime_orders SET status = 'CANCELLED', current_step_order = NULL, cancelled_at = $2::timestamptz, updated_at = now() WHERE id = $1`, pending, stamp1); err != nil {
		t.Fatal(err)
	}
	freed := f.order("2027-01-10")
	freed.start, freed.end = "2027-01-10T19:00:00Z", "2027-01-10T20:00:00Z"
	leaveAccepted(ctx, t, tx, "window of the cancelled PENDING order", otInsertOrder, args(freed)...)
}

const otInsertStep = `INSERT INTO overtime_order_steps
	(order_id, step_order, approver_kind, approver_employee_id, permission_key, status, decided_by_account_id, decided_at, due_at, activated_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8::timestamptz, $9::timestamptz, $10::timestamptz, now())`

type otStep struct {
	order              string
	n                  int
	kind               string
	employee, key      any
	status             string
	by, decidedAt      any
	dueAt, activatedAt any
}

func (s otStep) args() []any {
	return []any{s.order, s.n, s.kind, s.employee, s.key, s.status, s.by, s.decidedAt, s.dueAt, s.activatedAt}
}

// TestMigrationsOvertimeStepRules: the approver columns follow the kind, and the columns of a step follow its status (BR2).
func TestMigrationsOvertimeStepRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)
	order := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))

	atasanWaiting := otStep{order: order, n: 1, kind: "ATASAN", employee: f.empC, status: "WAITING"}
	leaveAccepted(ctx, t, tx, "ATASAN step WAITING", otInsertStep, atasanWaiting.args()...)
	pendingKey := otStep{order: order, n: 2, kind: "PERMISSION", key: "overtime:hr-step:approve", status: "PENDING", dueAt: stamp2, activatedAt: stamp1}
	leaveAccepted(ctx, t, tx, "PERMISSION step PENDING", otInsertStep, pendingKey.args()...)
	skipped := otStep{order: order, n: 3, kind: "ATASAN", status: "SKIPPED", decidedAt: stamp1}
	leaveAccepted(ctx, t, tx, "ATASAN step SKIPPED with no Atasan", otInsertStep, skipped.args()...)
	approved := otStep{order: order, n: 4, kind: "ATASAN", employee: f.empC, status: "APPROVED", by: f.acc1, decidedAt: stamp2, activatedAt: stamp1}
	leaveAccepted(ctx, t, tx, "ATASAN step APPROVED", otInsertStep, approved.args()...)
	rejected := otStep{order: order, n: 5, kind: "PERMISSION", key: "overtime:order:approve", status: "REJECTED", by: f.acc1, decidedAt: stamp2, activatedAt: stamp1}
	leaveAccepted(ctx, t, tx, "PERMISSION step REJECTED", otInsertStep, rejected.args()...)

	refuse := func(label, constraint string, s otStep) {
		t.Helper()
		leaveRefused(ctx, t, tx, label, sqlstateCheck, constraint, otInsertStep, s.args()...)
	}
	next := func(mutate func(s *otStep)) otStep {
		s := otStep{order: order, n: 6, kind: "ATASAN", employee: f.empC, status: "WAITING"}
		mutate(&s)
		return s
	}

	// The kind owns its own column (data.md line 66).
	refuse("ATASAN with a permission key", "overtime_order_steps_kind_columns_check", next(func(s *otStep) { s.key = "overtime:hr-step:approve" }))
	refuse("PERMISSION with an employee", "overtime_order_steps_kind_columns_check", next(func(s *otStep) {
		s.kind, s.key = "PERMISSION", "overtime:hr-step:approve"
	}))
	// A step that can be decided has its approver. Only SKIPPED may have neither.
	refuse("WAITING ATASAN with no employee", "overtime_order_steps_decidable_approver_check", next(func(s *otStep) { s.employee = nil }))
	refuse("WAITING PERMISSION with no key", "overtime_order_steps_decidable_approver_check", next(func(s *otStep) { s.kind, s.employee = "PERMISSION", nil }))

	// The columns per status. A user action has an account, and a system action has none.
	refuse("PENDING without due_at", "overtime_order_steps_status_columns_check", next(func(s *otStep) { s.status, s.activatedAt = "PENDING", stamp1 }))
	refuse("PENDING without activated_at", "overtime_order_steps_status_columns_check", next(func(s *otStep) { s.status, s.dueAt = "PENDING", stamp2 }))
	refuse("WAITING with due_at", "overtime_order_steps_status_columns_check", next(func(s *otStep) { s.dueAt = stamp2 }))
	refuse("APPROVED without an account", "overtime_order_steps_status_columns_check", next(func(s *otStep) {
		s.status, s.decidedAt, s.activatedAt = "APPROVED", stamp2, stamp1
	}))
	refuse("APPROVED without decided_at", "overtime_order_steps_status_columns_check", next(func(s *otStep) {
		s.status, s.by, s.activatedAt = "APPROVED", f.acc1, stamp1
	}))
	refuse("SKIPPED with an account", "overtime_order_steps_status_columns_check", next(func(s *otStep) {
		s.status, s.by, s.decidedAt = "SKIPPED", f.acc1, stamp1
	}))
	refuse("SKIPPED without decided_at", "overtime_order_steps_status_columns_check", next(func(s *otStep) { s.status = "SKIPPED" }))
	refuse("due_at not after activated_at", "overtime_order_steps_due_after_activated_check", next(func(s *otStep) {
		s.status, s.dueAt, s.activatedAt = "PENDING", stamp1, stamp1
	}))

	// Lists and bounds.
	refuse("status outside the list", "overtime_order_steps_status_check", next(func(s *otStep) { s.status = "DONE" }))
	refuse("kind outside the list", "overtime_order_steps_approver_kind_check", next(func(s *otStep) { s.kind = "HR" }))
	refuse("step order 12", "overtime_order_steps_step_order_check", next(func(s *otStep) { s.n = 12 }))
	refuse("step order 0", "overtime_order_steps_step_order_check", next(func(s *otStep) { s.n = 0 }))
	dupStep := next(func(s *otStep) { s.n = 1 })
	leaveRefused(ctx, t, tx, "second step with one order number", sqlstateUnique, "overtime_order_steps_order_id_step_order_key", otInsertStep, dupStep.args()...)
}

const otInsertRealization = `INSERT INTO overtime_realizations (order_id, proposed_minutes, worked_intervals, status, updated_at)
	VALUES ($1, $2, $3::jsonb, $4, now()) RETURNING id`

// workedIntervalCases holds the snapshots that the validator (F3 of review r1) accepts and refuses.
var workedIntervalCases = []struct {
	name, json string
	valid      bool
}{
	{"empty list", `[]`, true},
	{"one pair in UTC", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T11:00:00Z"}]`, true},
	{"two pairs", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T11:00:00Z"},{"in":"2026-12-24T12:00:00Z","out":"2026-12-24T13:30:00Z"}]`, true},
	{"offset instead of Z", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T18:00:00+07:00"}]`, true},
	{"fraction of a second", `[{"in":"2026-12-24T10:00:00.250Z","out":"2026-12-24T11:00:00.500Z"}]`, true},
	{"last hour of the day", `[{"in":"2026-12-24T23:00:00Z","out":"2026-12-24T23:59:59Z"}]`, true},
	{"extra key", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T11:00:00Z","note":"x"}]`, true},

	{"object instead of a list", `{}`, false},
	{"json null", `null`, false},
	{"a string", `"2026-12-24T10:00:00Z"`, false},
	{"null element", `[null]`, false},
	{"number element", `[1]`, false},
	{"string element", `["x"]`, false},
	{"empty object", `[{}]`, false},
	{"in as a number", `[{"in":1}]`, false},
	{"no out", `[{"in":"2026-12-24T10:00:00Z"}]`, false},
	{"no in", `[{"out":"2026-12-24T10:00:00Z"}]`, false},
	{"out as a number", `[{"in":"2026-12-24T10:00:00Z","out":1}]`, false},
	{"hour 24 in out", `[{"in":"2026-12-24T23:30:00Z","out":"2026-12-24T24:00:00Z"}]`, false},
	{"hour 24 in in", `[{"in":"2026-12-24T24:00:00Z","out":"2026-12-25T01:00:00Z"}]`, false},
	{"minute 60", `[{"in":"2026-12-24T10:60:00Z","out":"2026-12-24T11:00:00Z"}]`, false},
	{"second 60", `[{"in":"2026-12-24T10:00:60Z","out":"2026-12-24T11:00:00Z"}]`, false},
	{"month 13", `[{"in":"2026-13-01T10:00:00Z","out":"2026-13-01T11:00:00Z"}]`, false},
	{"day 31 of a short month", `[{"in":"2026-11-31T10:00:00Z","out":"2026-12-01T11:00:00Z"}]`, false},
	{"out equal to in", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T10:00:00Z"}]`, false},
	{"out before in", `[{"in":"2026-12-24T11:00:00Z","out":"2026-12-24T10:00:00Z"}]`, false},
	{"out before in across offsets", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T11:00:00+07:00"}]`, false},
	{"no zone", `[{"in":"2026-12-24T10:00:00","out":"2026-12-24T11:00:00"}]`, false},
	{"space instead of T", `[{"in":"2026-12-24 10:00:00Z","out":"2026-12-24 11:00:00Z"}]`, false},
	{"valid pair then an invalid pair", `[{"in":"2026-12-24T10:00:00Z","out":"2026-12-24T11:00:00Z"},{"in":"2026-12-24T12:00:00Z"}]`, false},
}

// TestMigrationsOvertimeWorkedIntervals: the validator and the CHECK of the realization accept a list of complete,
// ordered pairs with a zone and refuse the rest, hour 24 included (review r1 F3, r2 F1).
func TestMigrationsOvertimeWorkedIntervals(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)

	for _, c := range workedIntervalCases {
		var got bool
		if err := tx.QueryRow(ctx, `SELECT overtime_valid_worked_intervals($1::jsonb)`, c.json).Scan(&got); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.valid {
			t.Errorf("%s: %s valid = %v, want %v", c.name, c.json, got, c.valid)
		}
	}

	f := otFixture(ctx, t, tx)
	order := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))
	const hour24 = `[{"in":"2026-12-24T23:30:00Z","out":"2026-12-24T24:00:00Z"}]`
	leaveRefused(ctx, t, tx, "realization with hour 24", sqlstateCheck, "overtime_realizations_worked_intervals_check", otInsertRealization, order, 30, hour24, "PROPOSED")
	leaveRefused(ctx, t, tx, "realization with [null]", sqlstateCheck, "overtime_realizations_worked_intervals_check", otInsertRealization, order, 30, `[null]`, "PROPOSED")
	leaveRefused(ctx, t, tx, "realization with {}", sqlstateCheck, "overtime_realizations_worked_intervals_check", otInsertRealization, order, 30, `{}`, "PROPOSED")
	// The empty list is a proposal with no complete pair (flow.md).
	leaveAccepted(ctx, t, tx, "realization with an empty list", otInsertRealization, order, 0, `[]`, "PROPOSED")
}

// TestMigrationsOvertimeRealizationRules: one realization per order, and the bounds of the proposal (data rule 4).
func TestMigrationsOvertimeRealizationRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)
	order := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))
	const pair = `[{"in":"2027-01-10T18:00:00Z","out":"2027-01-10T20:00:00Z"}]`

	leaveRefused(ctx, t, tx, "proposal above 1440", sqlstateCheck, "overtime_realizations_proposed_minutes_check", otInsertRealization, order, 1441, pair, "PROPOSED")
	leaveRefused(ctx, t, tx, "negative proposal", sqlstateCheck, "overtime_realizations_proposed_minutes_check", otInsertRealization, order, -1, pair, "PROPOSED")
	leaveRefused(ctx, t, tx, "status outside the list", sqlstateCheck, "overtime_realizations_status_check", otInsertRealization, order, 120, pair, "DONE")
	leaveAccepted(ctx, t, tx, "proposal of 1440", otInsertRealization, order, 1440, pair, "PROPOSED")
	leaveRefused(ctx, t, tx, "second realization of one order", sqlstateUnique, "overtime_realizations_order_id_key", otInsertRealization, order, 120, pair, "PROPOSED")
}

const otInsertVerification = `INSERT INTO overtime_verifications
	(realization_id, revision_no, verified_minutes, reason, verified_by_account_id, idempotency_key, request_hash)
	VALUES ($1, $2, $3, $4, $5, $6, 'hash') RETURNING id`

// TestMigrationsOvertimeVerificationAppendOnly: the bounds of a verification, and an UPDATE, a DELETE, and a
// TRUNCATE are refused. The TRUNCATE passes only in a transaction that sets "hris.ledger_maintenance" to 'on' (S13).
func TestMigrationsOvertimeVerificationAppendOnly(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)
	order := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))
	realization := leaveScan(ctx, t, tx, otInsertRealization, order, 120, `[{"in":"2027-01-10T18:00:00Z","out":"2027-01-10T20:00:00Z"}]`, "PROPOSED")

	first := leaveScan(ctx, t, tx, otInsertVerification, realization, 1, 120, "Sesuai usulan", f.acc1, "ver-1")
	leaveAccepted(ctx, t, tx, "revision 2", otInsertVerification, realization, 2, 90, "Presensi keluar lebih awal", f.acc1, "ver-2")

	leaveRefused(ctx, t, tx, "revision 0", sqlstateCheck, "overtime_verifications_revision_no_check", otInsertVerification, realization, 0, 90, "Presensi keluar lebih awal", f.acc1, "ver-3")
	leaveRefused(ctx, t, tx, "verified minutes above 1440", sqlstateCheck, "overtime_verifications_verified_minutes_check", otInsertVerification, realization, 3, 1441, "Presensi keluar lebih awal", f.acc1, "ver-3")
	leaveRefused(ctx, t, tx, "negative verified minutes", sqlstateCheck, "overtime_verifications_verified_minutes_check", otInsertVerification, realization, 3, -1, "Presensi keluar lebih awal", f.acc1, "ver-3")
	leaveRefused(ctx, t, tx, "reason shorter than 10", sqlstateCheck, "overtime_verifications_reason_length_check", otInsertVerification, realization, 3, 60, "pendek", f.acc1, "ver-3")
	leaveRefused(ctx, t, tx, "second row of one revision", sqlstateUnique, "overtime_verifications_realization_id_revision_no_key", otInsertVerification, realization, 2, 60, "Presensi keluar lebih awal", f.acc1, "ver-3")
	leaveRefused(ctx, t, tx, "second use of one key by one account", sqlstateUnique, "overtime_verifications_verified_by_idempotency_key_key", otInsertVerification, realization, 3, 60, "Presensi keluar lebih awal", f.acc1, "ver-1")
	leaveAccepted(ctx, t, tx, "same key of another account", otInsertVerification, realization, 3, 60, "Presensi keluar lebih awal", f.acc2, "ver-1")

	// Append-only.
	leaveRefused(ctx, t, tx, "UPDATE", sqlstateRestrictViolation, "", `UPDATE overtime_verifications SET verified_minutes = 0 WHERE id = $1`, first)
	leaveRefused(ctx, t, tx, "DELETE", sqlstateRestrictViolation, "", `DELETE FROM overtime_verifications WHERE id = $1`, first)
	leaveRefused(ctx, t, tx, "TRUNCATE", sqlstateRestrictViolation, "", `TRUNCATE overtime_verifications`)
	if _, err := tx.Exec(ctx, `SET LOCAL hris.ledger_maintenance = 'off'`); err != nil {
		t.Fatal(err)
	}
	leaveRefused(ctx, t, tx, "TRUNCATE with the setting off", sqlstateRestrictViolation, "", `TRUNCATE overtime_verifications`)
	if _, err := tx.Exec(ctx, `RESET hris.ledger_maintenance`); err != nil {
		t.Fatal(err)
	}

	// The REVOKE leaves PUBLIC no UPDATE, DELETE, or TRUNCATE privilege.
	var publicGrants int
	if err := tx.QueryRow(ctx, `
SELECT count(*) FROM information_schema.role_table_grants
WHERE grantee = 'PUBLIC' AND table_name = 'overtime_verifications' AND privilege_type IN ('UPDATE', 'DELETE', 'TRUNCATE')`).Scan(&publicGrants); err != nil {
		t.Fatal(err)
	}
	if publicGrants != 0 {
		t.Errorf("PUBLIC holds %d UPDATE, DELETE, or TRUNCATE grants on overtime_verifications", publicGrants)
	}

	var rows int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM overtime_verifications WHERE realization_id = $1`, realization).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 3 {
		t.Errorf("after the refused statements: %d rows, want 3", rows)
	}

	// With the maintenance setting a TRUNCATE passes (the cleanup of dbtest.TruncateCascade). UPDATE stays refused.
	if _, err := tx.Exec(ctx, `SET LOCAL hris.ledger_maintenance = 'on'`); err != nil {
		t.Fatal(err)
	}
	leaveRefused(ctx, t, tx, "maintenance on: UPDATE", sqlstateRestrictViolation, "", `UPDATE overtime_verifications SET verified_minutes = 0 WHERE id = $1`, first)
	leaveRefused(ctx, t, tx, "maintenance on: DELETE", sqlstateRestrictViolation, "", `DELETE FROM overtime_verifications WHERE id = $1`, first)
	leaveAccepted(ctx, t, tx, "maintenance on: TRUNCATE", `TRUNCATE overtime_verifications`)
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM overtime_verifications`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("after the maintenance TRUNCATE: %d rows, want 0", rows)
	}
}

// TestMigrationsOvertimeTruncateReachesVerifications: a plain TRUNCATE of a parent table with CASCADE reaches the
// verifications and is refused. A test cleanup must use dbtest.TruncateCascade. The probe rolls back.
func TestMigrationsOvertimeTruncateReachesVerifications(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)
	order := f.insertOrder(ctx, t, tx, f.order("2027-01-10"))
	realization := leaveScan(ctx, t, tx, otInsertRealization, order, 120, `[]`, "PROPOSED")
	leaveScan(ctx, t, tx, otInsertVerification, realization, 1, 120, "Sesuai usulan", f.acc1, "ver-1")
	leaveRefused(ctx, t, tx, "TRUNCATE orders CASCADE", sqlstateRestrictViolation, "", `TRUNCATE overtime_orders CASCADE`)
}

const otInsertCommand = `INSERT INTO overtime_commands (actor_account_id, operation, idempotency_key, request_hash, target_id, result_ref)
	VALUES ($1, $2, $3, $4::bytea, $5, $6)`

// TestMigrationsOvertimeCommandRules: the idempotency record keeps its key unique per account and operation, and its
// target is polymorphic: an order id or a holiday work id, checked by the service (data.md gap note).
func TestMigrationsOvertimeCommandRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)
	hash := []byte{1, 2, 3, 4}

	leaveAccepted(ctx, t, tx, "DECISION", otInsertCommand, f.acc1, "DECISION", "key-1", hash, "order-id", nil)
	leaveAccepted(ctx, t, tx, "ACCEPT", otInsertCommand, f.acc1, "ACCEPT", "key-1", hash, "order-id", "ACTIVE")
	leaveAccepted(ctx, t, tx, "DECLINE", otInsertCommand, f.acc1, "DECLINE", "key-1", hash, "order-id", nil)
	leaveAccepted(ctx, t, tx, "CANCEL", otInsertCommand, f.acc1, "CANCEL", "key-1", hash, "order-id", nil)
	// The target holds the id of a holiday work record as well: no FK to one table.
	leaveAccepted(ctx, t, tx, "HOLIDAY_WORK_DECISION", otInsertCommand, f.acc1, "HOLIDAY_WORK_DECISION", "key-1", hash, "holiday-work-id", nil)
	leaveAccepted(ctx, t, tx, "same key of another account", otInsertCommand, f.acc2, "DECISION", "key-1", hash, "order-id", nil)

	leaveRefused(ctx, t, tx, "same key, account, and operation", sqlstateUnique, "overtime_commands_actor_operation_idempotency_key_key", otInsertCommand, f.acc1, "DECISION", "key-1", hash, "order-2", nil)
	leaveRefused(ctx, t, tx, "operation outside the list", sqlstateCheck, "overtime_commands_operation_check", otInsertCommand, f.acc1, "VERIFY", "key-2", hash, "order-id", nil)
	leaveRefused(ctx, t, tx, "empty key", sqlstateCheck, "overtime_commands_idempotency_key_length_check", otInsertCommand, f.acc1, "DECISION", "", hash, "order-id", nil)
	leaveRefused(ctx, t, tx, "empty hash", sqlstateCheck, "overtime_commands_request_hash_length_check", otInsertCommand, f.acc1, "DECISION", "key-2", []byte{}, "order-id", nil)
	leaveRefused(ctx, t, tx, "hash above 64 bytes", sqlstateCheck, "overtime_commands_request_hash_length_check", otInsertCommand, f.acc1, "DECISION", "key-2", make([]byte, 65), "order-id", nil)
}

const otInsertHoliday = `INSERT INTO overtime_holiday_work
	(employee_id, work_date, source, reference_minutes, worked_minutes, proposed_units, proposal_revision, status,
	 decided_by_account_id, decided_at, decision_note, updated_at)
	VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, $9, $10::timestamptz, $11, now()) RETURNING id`

type otHoliday struct {
	employee, date, source, status string
	reference, worked, units, rev  int
	by, decidedAt, note            any
}

func (f otFx) holiday(date string) otHoliday {
	return otHoliday{employee: f.empA, date: date, source: "ORDER", status: "PROPOSED", reference: 240, worked: 240, units: 2, rev: 1}
}

func (h otHoliday) args() []any {
	return []any{h.employee, h.date, h.source, h.reference, h.worked, h.units, h.rev, h.status, h.by, h.decidedAt, h.note}
}

// TestMigrationsOvertimeHolidayWorkRules: the bounds of a record, the decision columns, and the reason of a refusal
// (review r1 F2, F6; r2 F6 decision: worked minutes may exceed the reference).
func TestMigrationsOvertimeHolidayWorkRules(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)

	accept := func(label string, h otHoliday) {
		t.Helper()
		leaveAccepted(ctx, t, tx, label, otInsertHoliday, h.args()...)
	}
	refuse := func(label, code, constraint string, h otHoliday) {
		t.Helper()
		leaveRefused(ctx, t, tx, label, code, constraint, otInsertHoliday, h.args()...)
	}

	accept("ROSTER record", func() otHoliday { h := f.holiday("2027-02-01"); h.source = "ROSTER"; return h }())
	// F6: worked minutes may exceed the reference. The formula of BR12 handles it.
	accept("worked above reference", func() otHoliday { h := f.holiday("2027-02-02"); h.worked = 300; return h }())
	accept("zero worked minutes", func() otHoliday { h := f.holiday("2027-02-03"); h.worked, h.units = 0, 0; return h }())
	accept("APPROVED without a note", func() otHoliday {
		h := f.holiday("2027-02-04")
		h.status, h.by, h.decidedAt = "APPROVED", f.acc1, stamp1
		return h
	}())
	accept("REFUSED with a reason", func() otHoliday {
		h := f.holiday("2027-02-05")
		h.status, h.by, h.decidedAt, h.note = "REFUSED", f.acc1, stamp1, "Bukan hari kerja libur"
		return h
	}())

	mutate := func(date string, fn func(h *otHoliday)) otHoliday {
		h := f.holiday(date)
		fn(&h)
		return h
	}
	refuse("reference 0", sqlstateCheck, "overtime_holiday_work_minutes_check", mutate("2027-03-01", func(h *otHoliday) { h.reference = 0 }))
	refuse("worked above 1440", sqlstateCheck, "overtime_holiday_work_minutes_check", mutate("2027-03-01", func(h *otHoliday) { h.worked = 1441 }))
	refuse("negative worked", sqlstateCheck, "overtime_holiday_work_minutes_check", mutate("2027-03-01", func(h *otHoliday) { h.worked = -1 }))
	refuse("3 units", sqlstateCheck, "overtime_holiday_work_proposed_units_check", mutate("2027-03-01", func(h *otHoliday) { h.units = 3 }))
	refuse("revision 0", sqlstateCheck, "overtime_holiday_work_proposal_revision_check", mutate("2027-03-01", func(h *otHoliday) { h.rev = 0 }))
	refuse("source outside the list", sqlstateCheck, "overtime_holiday_work_source_check", mutate("2027-03-01", func(h *otHoliday) { h.source = "MANUAL" }))
	// A status outside the list also breaks the decision columns CHECK, which names the same three values. No row can
	// fail only the status CHECK, and PostgreSQL reports the first failed CHECK by name order. So the probe expects the
	// decision columns CHECK, and the definition of the status CHECK is asserted directly.
	refuse("status outside the list", sqlstateCheck, "overtime_holiday_work_decision_columns_check", mutate("2027-03-01", func(h *otHoliday) { h.status = "DONE" }))
	statusDef := constraintDef(ctx, t, pool, "overtime_holiday_work_status_check")
	for _, value := range []string{"'PROPOSED'", "'APPROVED'", "'REFUSED'"} {
		if !strings.Contains(statusDef, value) {
			t.Errorf("overtime_holiday_work_status_check lacks %s: %s", value, statusDef)
		}
	}
	if got := strings.Count(statusDef, "'"); got != 6 {
		t.Errorf("overtime_holiday_work_status_check must list exactly 3 values, definition: %s", statusDef)
	}

	// The decision columns are set exactly when the status is not PROPOSED, and a decision has an account.
	refuse("PROPOSED with decided_at", sqlstateCheck, "overtime_holiday_work_decision_columns_check", mutate("2027-03-01", func(h *otHoliday) { h.decidedAt = stamp1 }))
	refuse("PROPOSED with a note", sqlstateCheck, "overtime_holiday_work_decision_columns_check", mutate("2027-03-01", func(h *otHoliday) { h.note = "Catatan keputusan" }))
	refuse("APPROVED without an account", sqlstateCheck, "overtime_holiday_work_decision_columns_check", mutate("2027-03-01", func(h *otHoliday) {
		h.status, h.decidedAt = "APPROVED", stamp1
	}))
	refuse("APPROVED without decided_at", sqlstateCheck, "overtime_holiday_work_decision_columns_check", mutate("2027-03-01", func(h *otHoliday) {
		h.status, h.by = "APPROVED", f.acc1
	}))

	// F2 of review r1: a refusal has a reason of 10 to 500 characters. A NULL note passes a bare length test.
	refuse("REFUSED without a note", sqlstateCheck, "overtime_holiday_work_refused_note_check", mutate("2027-03-01", func(h *otHoliday) {
		h.status, h.by, h.decidedAt = "REFUSED", f.acc1, stamp1
	}))
	refuse("REFUSED with a short note", sqlstateCheck, "overtime_holiday_work_refused_note_check", mutate("2027-03-01", func(h *otHoliday) {
		h.status, h.by, h.decidedAt, h.note = "REFUSED", f.acc1, stamp1, "pendek"
	}))
	refuse("APPROVED with an empty note", sqlstateCheck, "overtime_holiday_work_note_length_check", mutate("2027-03-01", func(h *otHoliday) {
		h.status, h.by, h.decidedAt, h.note = "APPROVED", f.acc1, stamp1, ""
	}))

	// AB5, AC15: one record per employee and date.
	refuse("second record of one employee and date", sqlstateUnique, "overtime_holiday_work_employee_id_work_date_key", f.holiday("2027-02-02"))
	other := f.holiday("2027-02-02")
	other.employee = f.empC
	accept("same date of another employee", other)
}

const otInsertLink = `INSERT INTO overtime_holiday_work_orders (holiday_work_id, order_id, employee_id, work_date, source) VALUES ($1, $2, $3, $4::date, $5)`

// TestMigrationsOvertimeHolidayWorkOrders: a link names the employee and the date of its record and of its order,
// and only an ORDER record has links (D13, data.md line 70).
func TestMigrationsOvertimeHolidayWorkOrders(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, tx := leaveTx(t, pool)
	f := otFixture(ctx, t, tx)

	restOrder := func(employee, date string) string {
		o := f.order(date)
		o.employee = employee
		o.dayType, o.compensation = "WEEKLY_REST", "COMP_LEAVE"
		o.start, o.end = date+"T08:00:00Z", date+"T12:00:00Z"
		o.status, o.step, o.decidedAt, o.acceptedAt, o.acceptedBy = "ACTIVE", nil, stamp1, stamp2, f.acc2
		return f.insertOrder(ctx, t, tx, o)
	}
	holiday := func(employee, date, source string) string {
		h := f.holiday(date)
		h.employee, h.source = employee, source
		return leaveScan(ctx, t, tx, otInsertHoliday, h.args()...)
	}

	orderA := restOrder(f.empA, "2027-02-02")
	orderAOtherDate := restOrder(f.empA, "2027-02-03")
	orderC := restOrder(f.empC, "2027-02-02")
	recordA := holiday(f.empA, "2027-02-02", "ORDER")

	leaveAccepted(ctx, t, tx, "link of the order of the same employee and date", otInsertLink, recordA, orderA, f.empA, "2027-02-02", "ORDER")
	// The primary key and the unique key of the order both refuse it, so the test checks the code only.
	leaveRefused(ctx, t, tx, "the same order twice in one record", sqlstateUnique, "", otInsertLink, recordA, orderA, f.empA, "2027-02-02", "ORDER")

	// An order of another employee, or of another date, never joins the record.
	leaveRefused(ctx, t, tx, "order of another employee", sqlstateForeignKey, "overtime_holiday_work_orders_order_fkey", otInsertLink, recordA, orderC, f.empA, "2027-02-02", "ORDER")
	leaveRefused(ctx, t, tx, "order of another date", sqlstateForeignKey, "overtime_holiday_work_orders_order_fkey", otInsertLink, recordA, orderAOtherDate, f.empA, "2027-02-02", "ORDER")
	// A link that names another employee than its record fails on the record key.
	leaveRefused(ctx, t, tx, "link of another employee than the record", sqlstateForeignKey, "overtime_holiday_work_orders_holiday_work_fkey", otInsertLink, recordA, orderC, f.empC, "2027-02-02", "ORDER")

	// A ROSTER record has no link: the link source is fixed to ORDER and the key of the record carries its source.
	rosterOrder := restOrder(f.empA, "2027-02-10")
	rosterRecord := holiday(f.empA, "2027-02-10", "ROSTER")
	leaveRefused(ctx, t, tx, "link to a ROSTER record", sqlstateForeignKey, "overtime_holiday_work_orders_holiday_work_fkey", otInsertLink, rosterRecord, rosterOrder, f.empA, "2027-02-10", "ORDER")
	leaveRefused(ctx, t, tx, "link with the source ROSTER", sqlstateCheck, "overtime_holiday_work_orders_source_check", otInsertLink, rosterRecord, rosterOrder, f.empA, "2027-02-10", "ROSTER")
}
