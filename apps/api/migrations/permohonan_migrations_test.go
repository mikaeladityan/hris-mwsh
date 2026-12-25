package migrations_test

// Test of the migration 00046 (permohonan tables; docs/plans/2026-12-24-time-off.md T7, probe C1).
// It reads the catalog of the clone of this package (dbtest), which is already at the head. It lists the
// constraints and the standalone indexes of every table and compares them with the exact lists below, so a
// renamed, added, or missing object fails the test (L148). It writes no row.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

const permohonanFile = "00046_permohonan.sql"

// permohonanTable is the exact list of the constraints and of the standalone indexes of one table. A standalone
// index is an index that no primary key, unique key, or exclusion constraint owns.
type permohonanTable struct {
	name        string
	constraints []string
	indexes     []string
}

var permohonanTables = []permohonanTable{
	{
		name: "permohonan_requests",
		constraints: []string{
			"permohonan_requests_pkey",
			"permohonan_requests_employee_id_fkey",
			"permohonan_requests_company_id_fkey",
			"permohonan_requests_workflow_version_id_fkey",
			"permohonan_requests_previous_request_id_fkey",
			"permohonan_requests_cancels_request_id_fkey",
			"permohonan_requests_created_by_account_id_fkey",
			"permohonan_requests_created_on_behalf_by_fkey",
			"permohonan_requests_id_cancels_request_id_key",
			"permohonan_requests_id_employee_id_key",
			"permohonan_requests_reference_check",
			"permohonan_requests_current_step_order_check",
			"permohonan_requests_approved_no_current_step_check",
			"permohonan_requests_status_timestamps_check",
			"permohonan_requests_on_behalf_pair_check",
			"permohonan_requests_on_behalf_reason_length_check",
			"permohonan_requests_reason_length_check",
			"permohonan_requests_cancels_kind_check",
			"permohonan_requests_no_self_link_check",
			"permohonan_requests_idempotency_key_length_check",
			"permohonan_requests_request_hash_length_check",
		},
		indexes: []string{
			"permohonan_requests_reference_key",
			"permohonan_requests_created_by_account_id_idempotency_key_key",
			"permohonan_requests_previous_request_id_key",
			"permohonan_requests_employee_id_submitted_at_idx",
			"permohonan_requests_company_id_status_submitted_at_idx",
			"permohonan_requests_status_current_step_order_idx",
			"permohonan_requests_workflow_version_id_idx",
			"permohonan_requests_cancels_request_id_idx",
			"permohonan_requests_created_by_account_id_idx",
			"permohonan_requests_created_on_behalf_by_idx",
		},
	},
	{
		name: "permohonan_time_off",
		constraints: []string{
			"permohonan_time_off_pkey",
			"permohonan_time_off_request_id_fkey",
			"permohonan_time_off_leave_type_fkey",
			// Added by 00047 (T8, carry-over of the T7 review): the FK to the leave type attributes.
			"permohonan_time_off_leave_type_id_fkey",
			"permohonan_time_off_leave_type_kind_check",
			"permohonan_time_off_units_check",
			"permohonan_time_off_dates_check",
			"permohonan_time_off_day_part_check",
		},
		indexes: []string{"permohonan_time_off_leave_type_idx", "permohonan_time_off_leave_type_id_idx"},
	},
	{
		name: "permohonan_day_change",
		constraints: []string{
			"permohonan_day_change_pkey",
			"permohonan_day_change_request_id_fkey",
			"permohonan_day_change_change_kind_check",
			"permohonan_day_change_hours_check",
		},
	},
	{
		name: "permohonan_attendance",
		constraints: []string{
			"permohonan_attendance_pkey",
			"permohonan_attendance_request_id_fkey",
			"permohonan_attendance_employee_id_fkey",
			"permohonan_attendance_request_employee_fkey",
			"permohonan_attendance_occurrence_no_check",
			"permohonan_attendance_proposed_order_check",
		},
		indexes: []string{
			"permohonan_attendance_one_open_key",
			"permohonan_attendance_punch_id_open_idx",
			"permohonan_attendance_employee_id_work_date_idx",
			"permohonan_attendance_request_id_employee_id_idx",
		},
	},
	{
		name: "permohonan_steps",
		constraints: []string{
			"permohonan_steps_pkey",
			"permohonan_steps_request_id_fkey",
			"permohonan_steps_resolved_approver_employee_id_fkey",
			"permohonan_steps_decided_by_account_id_fkey",
			"permohonan_steps_request_id_step_order_key",
			"permohonan_steps_step_order_check",
			"permohonan_steps_approver_kind_permission_check",
			"permohonan_steps_note_length_check",
			"permohonan_steps_status_columns_check",
			"permohonan_steps_atasan_waiting_approver_check",
		},
		indexes: []string{
			"permohonan_steps_resolved_approver_waiting_idx",
			"permohonan_steps_resolved_approver_employee_id_idx",
			"permohonan_steps_due_at_waiting_idx",
			"permohonan_steps_decided_by_account_id_idx",
		},
	},
	{
		name: "permohonan_day_claims",
		constraints: []string{
			"permohonan_day_claims_pkey",
			"permohonan_day_claims_request_id_fkey",
			"permohonan_day_claims_employee_id_fkey",
			"permohonan_day_claims_request_employee_fkey",
			"permohonan_day_claims_id_request_id_key",
			"permohonan_day_claims_slot_check",
			"permohonan_day_claims_no_overlap",
		},
		indexes: []string{
			"permohonan_day_claims_employee_id_work_date_idx",
			"permohonan_day_claims_request_id_idx",
			"permohonan_day_claims_request_id_employee_id_idx",
		},
	},
	{
		name: "permohonan_cancellation_days",
		constraints: []string{
			"permohonan_cancellation_days_pkey",
			"permohonan_cancellation_days_request_id_fkey",
			"permohonan_cancellation_days_claim_fkey",
			"permohonan_cancellation_days_cancels_fkey",
		},
		indexes: []string{
			"permohonan_cancellation_days_claim_id_target_request_id_idx",
			"permohonan_cancellation_days_request_id_target_request_id_idx",
		},
	},
	{
		name: "permohonan_attachments",
		constraints: []string{
			"permohonan_attachments_pkey",
			"permohonan_attachments_request_id_fkey",
			"permohonan_attachments_request_id_position_key",
			"permohonan_attachments_storage_key_key",
			"permohonan_attachments_position_check",
			"permohonan_attachments_name_length_check",
			"permohonan_attachments_mime_check",
			"permohonan_attachments_size_bytes_check",
		},
	},
	{
		name: "permohonan_commands",
		constraints: []string{
			"permohonan_commands_pkey",
			"permohonan_commands_account_id_fkey",
			"permohonan_commands_request_id_fkey",
			"permohonan_commands_account_id_scope_idempotency_key_key",
			"permohonan_commands_scope_check",
			"permohonan_commands_idempotency_key_length_check",
			"permohonan_commands_request_hash_length_check",
		},
		indexes: []string{"permohonan_commands_request_id_idx"},
	},
}

func queryNames(ctx context.Context, t *testing.T, pool *pgxpool.Pool, sql, table string) []string {
	t.Helper()
	rows, err := pool.Query(ctx, sql, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// constraintDef returns pg_get_constraintdef of a named constraint.
func constraintDef(ctx context.Context, t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()
	var def string
	err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, name).Scan(&def)
	if err != nil {
		t.Fatalf("constraint %s: %v", name, err)
	}
	return def
}

// TestMigrationsPermohonanConstraints: the tables of 00046 hold exactly the named constraints and indexes of
// data.md, the enums hold the spec values, every FK is RESTRICT, and the key definitions are as designed (T7).
func TestMigrationsPermohonanConstraints(t *testing.T) {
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

	for _, tbl := range permohonanTables {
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

	// The unique indexes behind the unique constraints keep their names (the pgx error mapping reads them).
	for _, name := range []string{
		"permohonan_requests_reference_key",
		"permohonan_requests_created_by_account_id_idempotency_key_key",
		"permohonan_requests_previous_request_id_key",
		"permohonan_attendance_one_open_key",
	} {
		var unique bool
		if err := pool.QueryRow(ctx, `SELECT indisunique FROM pg_index WHERE indexrelid = $1::regclass`, name).Scan(&unique); err != nil {
			t.Fatalf("index %s: %v", name, err)
		}
		if !unique {
			t.Errorf("index %s must be unique", name)
		}
	}

	// Delete strategy (D11): every FK of the permohonan tables is RESTRICT, none cascades.
	var notRestrict int
	if err := pool.QueryRow(ctx, `
SELECT count(*) FROM pg_constraint
WHERE contype = 'f' AND conrelid::regclass::text LIKE 'permohonan\_%' AND confdeltype <> 'r'`).Scan(&notRestrict); err != nil {
		t.Fatal(err)
	}
	if notRestrict != 0 {
		t.Errorf("%d foreign keys of the permohonan tables are not ON DELETE RESTRICT", notRestrict)
	}

	// Definitions that carry a rule.
	mustContain := map[string][]string{
		// D13: a detail row and a claim name the employee of their header.
		"permohonan_attendance_request_employee_fkey":   {"FOREIGN KEY (request_id, employee_id) REFERENCES permohonan_requests(id, employee_id)"},
		"permohonan_day_claims_request_employee_fkey":   {"FOREIGN KEY (request_id, employee_id) REFERENCES permohonan_requests(id, employee_id)"},
		"permohonan_requests_id_employee_id_key":        {"UNIQUE (id, employee_id)"},
		"permohonan_requests_id_cancels_request_id_key": {"UNIQUE (id, cancels_request_id)"},
		// BR17: a chosen claim belongs to the target request, and the target is the request the header cancels.
		"permohonan_cancellation_days_claim_fkey":   {"FOREIGN KEY (claim_id, target_request_id) REFERENCES permohonan_day_claims(id, request_id)"},
		"permohonan_cancellation_days_cancels_fkey": {"FOREIGN KEY (request_id, target_request_id) REFERENCES permohonan_requests(id, cancels_request_id)"},
		"permohonan_day_claims_id_request_id_key":   {"UNIQUE (id, request_id)"},
		// BR15: two live claims never overlap.
		"permohonan_day_claims_no_overlap": {"EXCLUDE USING gist", "employee_id WITH =", "work_date WITH =", "slot WITH &&", "released_at IS NULL"},
	}
	for name, parts := range mustContain {
		def := constraintDef(ctx, t, pool, name)
		for _, part := range parts {
			if !strings.Contains(def, part) {
				t.Errorf("%s: definition lacks %q:\n%s", name, part, def)
			}
		}
	}

	mustContainIndex := map[string][]string{
		// BR9: one re-submit per request. BR10: one open attendance request per employee, date, and sub-kind.
		"permohonan_requests_previous_request_id_key":        {"UNIQUE", "previous_request_id IS NOT NULL"},
		"permohonan_attendance_one_open_key":                 {"UNIQUE", "(employee_id, work_date, attendance_kind)", "WHERE open"},
		"permohonan_attendance_punch_id_open_idx":            {"(punch_id)", "punch_id IS NOT NULL"},
		"permohonan_steps_resolved_approver_waiting_idx":     {"(resolved_approver_employee_id)", "WAITING"},
		"permohonan_steps_resolved_approver_employee_id_idx": {"(resolved_approver_employee_id)", "resolved_approver_employee_id IS NOT NULL"},
	}
	for name, parts := range mustContainIndex {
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

	// F1 (review r1): a SKIPPED step may keep the stored Atasan, so its CHECK never reads the resolved approver.
	if def := constraintDef(ctx, t, pool, "permohonan_steps_status_columns_check"); strings.Contains(def, "resolved_approver_employee_id") {
		t.Errorf("permohonan_steps_status_columns_check must not read resolved_approver_employee_id:\n%s", def)
	}
	// BR4: an ATASAN step with no Atasan is never WAITING.
	if def := constraintDef(ctx, t, pool, "permohonan_steps_atasan_waiting_approver_check"); !strings.Contains(def, "resolved_approver_employee_id IS NOT NULL") {
		t.Errorf("permohonan_steps_atasan_waiting_approver_check:\n%s", def)
	}
}

// TestMigrationsPermohonanEnums: the five new enums hold the values of the spec, in order, and the enum
// attendance_request_kind of 00039 stays the only owner of its six values (T7, enum parity).
func TestMigrationsPermohonanEnums(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	want := map[string][]string{
		"permohonan_kind":          {"TIME_OFF", "DAY_CHANGE", "ATTENDANCE", "CANCELLATION"},
		"permohonan_status":        {"PENDING", "APPROVED", "REJECTED", "CANCELLED", "EXPIRED"},
		"permohonan_step_status":   {"WAITING", "APPROVED", "REJECTED", "SKIPPED", "EXPIRED", "CANCELLED"},
		"permohonan_approver_kind": {"ATASAN", "KEY"},
		"permohonan_day_part":      {"FULL", "MORNING", "AFTERNOON"},
	}
	for name, values := range want {
		rows, err := pool.Query(ctx, `SELECT e.enumlabel FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid WHERE t.typname = $1 ORDER BY e.enumsortorder`, name)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for rows.Next() {
			var l string
			if err := rows.Scan(&l); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			got = append(got, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, values) {
			t.Errorf("enum %s: got %v, want %v", name, got, values)
		}
	}

	up, down := fileSections(t, permohonanFile)
	if strings.Contains(up, `CREATE TYPE "attendance_request_kind"`) {
		t.Error("00046 must not create attendance_request_kind: 00039 owns it")
	}
	if downStatements := withoutSQLComments(down); strings.Contains(downStatements, "attendance_request_kind") || strings.Contains(downStatements, "btree_gist") {
		t.Error("the Down of 00046 must not drop attendance_request_kind or btree_gist")
	}
	for _, tbl := range permohonanTables {
		if !strings.Contains(down, `DROP TABLE "`+tbl.name+`";`) {
			t.Errorf("the Down of 00046 does not drop %s", tbl.name)
		}
	}
	for name := range want {
		if !strings.Contains(down, `DROP TYPE "`+name+`";`) {
			t.Errorf("the Down of 00046 does not drop the enum %s", name)
		}
	}
}
