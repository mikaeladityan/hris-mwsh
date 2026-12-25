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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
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
	laterApproved := f.request(t, f.q, f.emp1, store.PermohonanKindTIMEOFF, "")
	pending := f.request(t, f.q, f.emp1, store.PermohonanKindTIMEOFF, "")
	for _, req := range []store.PermohonanRequest{approved, laterApproved, pending} {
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
	if _, err := f.claim(t, f.q, laterApproved, 30, store.PermohonanDayPartFULL); err != nil {
		t.Fatal(err)
	}
	// The pending request has one claim before the first approved date and one after the last (tobp2-r3-r3-s3-F1).
	for _, d := range []int{27, 31} {
		if _, err := f.claim(t, f.q, pending, d, store.PermohonanDayPartFULL); err != nil {
			t.Fatal(err)
		}
	}
	for _, req := range []store.PermohonanRequest{approved, laterApproved} {
		if _, err := f.q.FinishRequest(context.Background(), store.FinishRequestParams{ID: req.ID, Status: store.PermohonanStatusAPPROVED}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	got, err := newReads(f).ApprovedDates(context.Background(), f.emp1, readsLeaveType, from, to)
	if err != nil || len(got) != 2 || !got[0].Equal(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)) || !got[1].Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("approved dates %v, %v, want 2026-12-28 and 2026-12-30 (a pending request does not count)", got, err)
	}
	none, err := newReads(f).ApprovedDates(context.Background(), f.emp1, "other-type", from, to)
	if err != nil || len(none) != 0 {
		t.Fatalf("another type: %v, %v, want none", none, err)
	}
	// tobp2-r2-r2-s14-F1, tobp2-r3-r3-s3-F1: the bounds are the first and the last approved date, checked one by one.
	// A pending claim before the first and after the last is no bound.
	first, last, found, err := newReads(f).ApprovedBounds(context.Background(), f.emp1, readsLeaveType)
	wantFirst, wantLast := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	if err != nil || !found || !first.Equal(wantFirst) || !last.Equal(wantLast) {
		t.Fatalf("bounds %v %v found %v, %v, want 2026-12-28 and 2026-12-30", first, last, found, err)
	}
	if _, _, found, err := newReads(f).ApprovedBounds(context.Background(), f.emp1, "other-type"); err != nil || found {
		t.Fatalf("another type: found %v, %v, want none", found, err)
	}
}

// settingsReads is the production reader on a fixture: a real settings.Reader and no placement, so the global value
// answers.
func settingsReads(f *fixture) *sqlReads {
	return newSQLReads(f.pool, noPlacement{}, settings.NewReader())
}

// writeExpireWindow replaces the global versions of permohonan.expire_after_days with one value (nil removes them all).
func writeExpireWindow(t *testing.T, f *fixture, value *string) {
	t.Helper()
	execSQL(t, f.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'permohonan.expire_after_days'`)
	if value != nil {
		execSQL(t, f.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ('permohonan.expire_after_days', 'global', $1::jsonb, '2026-01-01', now())`, *value)
	}
}

// BR18, AC18 (tobp2-r1 s47-F1): the review window comes from Settings through the production reader, never a code value.
func TestExpireAfterDaysReadsSettings_AC18(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	on := time.Date(2027, 1, 13, 0, 0, 0, 0, time.UTC)

	// A value that differs from the first value 7 proves that the read does not use a default of the code.
	eleven := "11"
	writeExpireWindow(t, f, &eleven)
	got, err := settingsReads(f).ExpireAfterDays(ctx, f.emp1, on)
	if err != nil || got != 11 {
		t.Fatalf("window %d, %v, want 11 from Settings", got, err)
	}

	// No value in force is an error: the expire job fails closed and River retries (BR23).
	writeExpireWindow(t, f, nil)
	if got, err := settingsReads(f).ExpireAfterDays(ctx, f.emp1, on); err == nil {
		t.Fatalf("window %d without a Settings value, want an error", got)
	}
}
