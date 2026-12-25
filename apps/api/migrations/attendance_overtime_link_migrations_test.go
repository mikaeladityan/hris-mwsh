package migrations_test

// Test of the migration 00050 (attendance_records.overtime_order_id; docs/plans/2026-12-24-time-off.md amendment A7).
// It reads the catalog of the clone of this package (dbtest), which is already at the head.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// TestMigrationsAttendanceOvertimeOrderLink: the column is nullable TEXT, it has no foreign key (the overtime module
// owns the order table, A04), and the partial index is valid, not unique, and holds the predicate.
func TestMigrationsAttendanceOvertimeOrderLink(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var dataType, nullable string
	err := pool.QueryRow(ctx, `
SELECT data_type, is_nullable
FROM information_schema.columns
WHERE table_name = 'attendance_records' AND column_name = 'overtime_order_id'`).Scan(&dataType, &nullable)
	if err != nil {
		t.Fatalf("column attendance_records.overtime_order_id: %v", err)
	}
	if dataType != "text" || nullable != "YES" {
		t.Errorf("column type = %s, nullable = %s; want text, YES", dataType, nullable)
	}

	var fks int
	if err := pool.QueryRow(ctx, `
SELECT count(*)
FROM pg_constraint c
JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
WHERE c.conrelid = 'attendance_records'::regclass AND c.contype = 'f' AND a.attname = 'overtime_order_id'`).Scan(&fks); err != nil {
		t.Fatal(err)
	}
	if fks != 0 {
		t.Errorf("overtime_order_id must have no foreign key, found %d", fks)
	}

	var valid, ready bool
	var def string
	err = pool.QueryRow(ctx, `
SELECT i.indisvalid, i.indisready, pg_get_indexdef(i.indexrelid)
FROM pg_index i
JOIN pg_class c ON c.oid = i.indexrelid
WHERE c.relname = 'attendance_records_overtime_order_idx'
  AND i.indrelid = 'attendance_records'::regclass`).Scan(&valid, &ready, &def)
	if err != nil {
		t.Fatalf("index attendance_records_overtime_order_idx: %v", err)
	}
	if !valid || !ready {
		t.Errorf("index is invalid or not ready: indisvalid=%v indisready=%v", valid, ready)
	}
	if !strings.Contains(def, "(employee_id, work_date, overtime_order_id)") {
		t.Errorf("index columns: %s", def)
	}
	if !strings.Contains(def, "WHERE (overtime_order_id IS NOT NULL)") {
		t.Errorf("index predicate: %s", def)
	}
	if strings.Contains(def, "UNIQUE") {
		t.Errorf("index must not be unique: %s", def)
	}
}
