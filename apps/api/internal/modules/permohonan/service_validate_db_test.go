package permohonan

// DB tests of the SQL reads of the validation (plan T44, CI probe C5). The rules have pure tests in
// service_validate_test.go; these tests prove that the reads answer the same shape from the real tables.

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

const readsLeaveType = "lt-reads-test"

// seedLeaveType gives the time off detail its reference item. The leave module owns the real list; the table
// permohonan_time_off only needs the item (data.md). The cleanup runs before the cleanup of newFixture.
func seedLeaveType(t *testing.T, f *fixture) {
	t.Helper()
	execSQL(t, f.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT DO NOTHING`)
	execSQL(t, f.pool, `INSERT INTO reference_list_items (id, kind, code, name, updated_at) VALUES ($1, 'leave_type', 'READS', 'Reads', now())`, readsLeaveType)
	// permohonan_time_off has a second foreign key to the attributes row (leave_types.item_id).
	execSQL(t, f.pool, `INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance, updated_at)
		VALUES ($1, 'NONE', true, 'NEVER', 'WORK_DAYS', true, false, now())`, readsLeaveType)
	t.Cleanup(func() {
		dbtest.TruncateCascade(t, f.pool, `TRUNCATE employees, companies CASCADE`)
		execSQL(t, f.pool, `DELETE FROM reference_list_items WHERE id = $1`, readsLeaveType)
	})
}

func newReads(f *fixture) *sqlReads { return newSQLReads(f.pool, nil, nil) }

func TestValidationReadsEmployeeFacts(t *testing.T) {
	f := newFixture(t)
	execSQL(t, f.pool, `UPDATE employees SET gender = 'FEMALE' WHERE id = $1`, f.emp1)
	got, err := newReads(f).Employee(context.Background(), f.emp1)
	if err != nil || !got.Active || got.Gender != "FEMALE" || got.CompanyID != f.company {
		t.Fatalf("facts %+v, %v, want an active female employee of the company", got, err)
	}
	none, err := newReads(f).Employee(context.Background(), f.emp2)
	if err != nil || none.Gender != "" {
		t.Fatalf("facts %+v, %v, want an empty gender for a null column", none, err)
	}
	execSQL(t, f.pool, `UPDATE employees SET status = 'SUSPENDED' WHERE id = $1`, f.emp2)
	off, err := newReads(f).Employee(context.Background(), f.emp2)
	if err != nil || off.Active {
		t.Fatalf("facts %+v, %v, want inactive", off, err)
	}
}

func TestValidationReadsLiveClaims(t *testing.T) {
	f := newFixture(t)
	a := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	b := f.request(t, f.q, f.emp1, store.PermohonanKindDAYCHANGE, "")
	if _, err := f.claim(t, f.q, a, 28, store.PermohonanDayPartMORNING); err != nil {
		t.Fatal(err)
	}
	if _, err := f.claim(t, f.q, b, 29, store.PermohonanDayPartFULL); err != nil {
		t.Fatal(err)
	}
	other := f.request(t, f.q, f.emp2, store.PermohonanKindDAYCHANGE, "")
	if _, err := f.claim(t, f.q, other, 28, store.PermohonanDayPartFULL); err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	got, err := newReads(f).LiveClaims(context.Background(), f.emp1, from, to)
	if err != nil || len(got) != 2 {
		t.Fatalf("claims %+v, %v, want 2 of the employee", got, err)
	}
	if got[0].From != 0 || got[0].To != 1 || got[1].From != 0 || got[1].To != 2 {
		t.Fatalf("slots %+v, want the morning [0,1) and the full day [0,2)", got)
	}
	if _, err := f.q.ReleaseDayClaims(context.Background(), a.ID); err != nil {
		t.Fatal(err)
	}
	got, err = newReads(f).LiveClaims(context.Background(), f.emp1, from, to)
	if err != nil || len(got) != 1 {
		t.Fatalf("after the release: %+v, %v, want 1", got, err)
	}
}

func TestValidationReadsOpenAttendance(t *testing.T) {
	f := newFixture(t)
	req := f.request(t, f.q, f.emp1, store.PermohonanKindATTENDANCE, "")
	if _, err := f.q.InsertAttendance(context.Background(), store.InsertAttendanceParams{
		RequestID: req.ID, EmployeeID: f.emp1, WorkDate: date(2026, 12, 28), OccurrenceNo: 1,
		AttendanceKind: store.AttendanceRequestKindFORGOTCLOCKOUT,
	}); err != nil {
		t.Fatal(err)
	}
	work := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	r := newReads(f)
	open, err := r.OpenAttendance(context.Background(), f.emp1, work, attendanceports.RequestForgotClockOut)
	if err != nil || !open {
		t.Fatalf("open %v, %v, want true", open, err)
	}
	other, err := r.OpenAttendance(context.Background(), f.emp1, work, attendanceports.RequestForgotClockIn)
	if err != nil || other {
		t.Fatalf("another sub-kind: %v, %v, want false (AC9)", other, err)
	}
	if _, err := f.q.FinishRequest(context.Background(), store.FinishRequestParams{ID: req.ID, Status: store.PermohonanStatusREJECTED}); err != nil {
		t.Fatal(err)
	}
	closed, err := r.OpenAttendance(context.Background(), f.emp1, work, attendanceports.RequestForgotClockOut)
	if err != nil || closed {
		t.Fatalf("after the decision: %v, %v, want false", closed, err)
	}
}

func TestValidationReadsApprovedDates(t *testing.T) {
	f := newFixture(t)
	seedLeaveType(t, f)
	approved := f.request(t, f.q, f.emp1, store.PermohonanKindTIMEOFF, "")
	pending := f.request(t, f.q, f.emp1, store.PermohonanKindTIMEOFF, "")
	for _, req := range []store.PermohonanRequest{approved, pending} {
		if _, err := f.q.InsertTimeOff(context.Background(), store.InsertTimeOffParams{
			RequestID: req.ID, LeaveTypeID: readsLeaveType, TypeSnapshot: []byte(`{}`),
			StartDate: date(2026, 12, 28), EndDate: date(2026, 12, 28), DayPart: store.PermohonanDayPartFULL, Units: 2,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.claim(t, f.q, approved, 28, store.PermohonanDayPartFULL); err != nil {
		t.Fatal(err)
	}
	if _, err := f.claim(t, f.q, pending, 29, store.PermohonanDayPartFULL); err != nil {
		t.Fatal(err)
	}
	if _, err := f.q.FinishRequest(context.Background(), store.FinishRequestParams{ID: approved.ID, Status: store.PermohonanStatusAPPROVED}); err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	got, err := newReads(f).ApprovedDates(context.Background(), f.emp1, readsLeaveType, from, to)
	if err != nil || len(got) != 1 || !got[0].Equal(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("approved dates %v, %v, want only 2026-12-28 (a pending request does not count)", got, err)
	}
	none, err := newReads(f).ApprovedDates(context.Background(), f.emp1, "other-type", from, to)
	if err != nil || len(none) != 0 {
		t.Fatalf("another type: %v, %v, want none", none, err)
	}
}
