package permohonan

// DB tests of the three ports of permohonan (plan T85, CI probe C5). The tables, the locks, the workflow, the activity
// log, and the notifications are real. The validation reads and the Atasan reader are the fakes of newCreateEnv, except
// that the open-request read runs on the database, so BR10 is tested on real rows.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// seedLeaveTypeAttributes inserts a leave type with its attributes row (the reader joins both). The cleanup empties the
// requests first, then deletes the item (the attributes row follows it), and runs before the cleanup of newFixture.
func seedLeaveTypeAttributes(t *testing.T, e *createEnv, id, code, name string, excuses bool) {
	t.Helper()
	execSQL(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT DO NOTHING`)
	execSQL(t, e.pool, `INSERT INTO reference_list_items (id, kind, code, name, updated_at) VALUES ($1, 'leave_type', $2, $3, now())`, id, code, name)
	execSQL(t, e.pool, `INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance, updated_at)
		VALUES ($1, 'NONE', true, 'NEVER', 'WORK_DAYS', true, $2, now())`, id, excuses)
	t.Cleanup(func() {
		dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees, companies CASCADE`)
		execSQL(t, e.pool, `DELETE FROM reference_list_items WHERE id = $1`, id)
	})
}

// timeOffClaim files a TIME_OFF request of the employee for one day of December 2026 and moves it to the status.
func timeOffClaim(t *testing.T, e *createEnv, typeID string, dayOfMonth int, part store.PermohonanDayPart, status store.PermohonanStatus) store.PermohonanRequest {
	t.Helper()
	return timeOffClaimFor(t, e, e.emp1, typeID, dayOfMonth, part, status)
}

// timeOffClaimFor is timeOffClaim for any employee of the fixture.
func timeOffClaimFor(t *testing.T, e *createEnv, employeeID, typeID string, dayOfMonth int, part store.PermohonanDayPart, status store.PermohonanStatus) store.PermohonanRequest {
	t.Helper()
	req := e.request(t, e.q, employeeID, store.PermohonanKindTIMEOFF, "")
	if _, err := e.q.InsertTimeOff(context.Background(), store.InsertTimeOffParams{
		RequestID: req.ID, LeaveTypeID: typeID, TypeSnapshot: []byte(`{}`),
		StartDate: date(2026, 12, dayOfMonth), EndDate: date(2026, 12, dayOfMonth), DayPart: part, Units: 1,
	}); err != nil {
		t.Fatalf("insert time off: %v", err)
	}
	if _, err := e.claim(t, e.q, req, dayOfMonth, part); err != nil {
		t.Fatalf("insert claim: %v", err)
	}
	if status != store.PermohonanStatusPENDING {
		if _, err := e.q.FinishRequest(context.Background(), store.FinishRequestParams{Status: status, ID: req.ID}); err != nil {
			t.Fatalf("finish request: %v", err)
		}
	}
	return req
}

func pair(employee string, dayOfMonth int) timeoffports.EmployeeDate {
	return timeoffports.EmployeeDate{EmployeeID: employee, Date: day(2026, time.December, dayOfMonth)}
}

// AC14: a PENDING request does not excuse a day. Only the APPROVED request answers.
func TestTimeOffReaderApprovedOnly_AC14(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	timeOffClaim(t, e, "lt-t85-annual", 14, store.PermohonanDayPartFULL, store.PermohonanStatusPENDING)
	timeOffClaim(t, e, "lt-t85-annual", 15, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	timeOffClaim(t, e, "lt-t85-annual", 16, store.PermohonanDayPartFULL, store.PermohonanStatusREJECTED)
	// Another employee, approved, on a date that is asked only for the first employee (day 14) and not for this one. The
	// batch holds (emp2, 15) and (emp1, 14), never (emp2, 14), so a reader of the cross product would answer it (s9-F3).
	timeOffClaimFor(t, e, e.emp2, "lt-t85-annual", 14, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)

	got, err := timeOffReader{}.TimeOffForDates(context.Background(), e.pool, []timeoffports.EmployeeDate{
		pair(e.emp1, 14), pair(e.emp1, 15), pair(e.emp1, 16), pair(e.emp2, 15),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("answers %v, want only the approved day of the employee", got)
	}
	claims := got[pair(e.emp1, 15)]
	if len(claims) != 1 || claims[0].Slot != timeoffports.SlotFull || claims[0].TypeCode != "T85ANNUAL" ||
		claims[0].TypeName != "Cuti Tahunan" || !claims[0].ExcusesAttendance {
		t.Fatalf("claims %+v, want one FULL claim of the type with its name and excuses flag", claims)
	}
}

// BR14 (s12-F1): the code and the name of an approved claim come from the snapshot of the request. A rename of the type
// after the approval does not change the answer.
func TestTimeOffReaderUsesTypeSnapshot(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	req := timeOffClaim(t, e, "lt-t85-annual", 15, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	execSQL(t, e.pool, `UPDATE permohonan_time_off SET type_snapshot = '{"code":"SNAPCODE","name":"Nama Lama"}' WHERE request_id = $1`, req.ID)
	execSQL(t, e.pool, `UPDATE reference_list_items SET code = 'RENAMED', name = 'Nama Baru' WHERE id = 'lt-t85-annual'`)

	got, err := timeOffReader{}.TimeOffForDates(context.Background(), e.pool, []timeoffports.EmployeeDate{pair(e.emp1, 15)})
	if err != nil {
		t.Fatal(err)
	}
	claims := got[pair(e.emp1, 15)]
	if len(claims) != 1 || claims[0].TypeCode != "SNAPCODE" || claims[0].TypeName != "Nama Lama" {
		t.Fatalf("claims %+v, want the code and name of the snapshot", claims)
	}
}

// BR14 (s12-F1): excuses_attendance of an approved claim comes from the snapshot of the request, so a later change of the
// type does not turn an excused day into an absence. A snapshot with no such key falls back to the master.
func TestTimeOffReaderUsesSnapshotExcusesAttendance(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	snapshot := timeOffClaim(t, e, "lt-t85-annual", 15, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	older := timeOffClaim(t, e, "lt-t85-annual", 16, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	execSQL(t, e.pool, `UPDATE permohonan_time_off SET type_snapshot = '{"code":"A","name":"A","excuses_attendance":true}' WHERE request_id = $1`, snapshot.ID)
	execSQL(t, e.pool, `UPDATE permohonan_time_off SET type_snapshot = '{"code":"A","name":"A"}' WHERE request_id = $1`, older.ID)
	execSQL(t, e.pool, `UPDATE leave_types SET excuses_attendance = false WHERE item_id = 'lt-t85-annual'`)

	got, err := timeOffReader{}.TimeOffForDates(context.Background(), e.pool, []timeoffports.EmployeeDate{pair(e.emp1, 15), pair(e.emp1, 16)})
	if err != nil {
		t.Fatal(err)
	}
	if c := got[pair(e.emp1, 15)]; len(c) != 1 || !c[0].ExcusesAttendance {
		t.Fatalf("claims %+v, want the snapshot flag true although the master is false", c)
	}
	if c := got[pair(e.emp1, 16)]; len(c) != 1 || c[0].ExcusesAttendance {
		t.Fatalf("claims %+v, want the master flag false for a snapshot with no key", c)
	}
}

// T51 (s12-F2): the date filter of the HR list uses the day of the cancelled claim, not the submit date. The request is
// submitted on 25 December and cancels 20 December. The filter 20 December finds it in the count.
func TestHRListDateFilterUsesCancellationClaimDate(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	target := timeOffClaim(t, e, "lt-t85-annual", 20, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	claims, err := e.q.ListDayClaims(context.Background(), target.ID)
	if err != nil || len(claims) != 1 {
		t.Fatalf("claims %v, %v", claims, err)
	}
	cancel := e.request(t, e.q, e.emp1, store.PermohonanKindCANCELLATION, target.ID)
	if _, err := e.q.InsertCancellationDay(context.Background(), store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: claims[0].ID, TargetRequestID: target.ID}); err != nil {
		t.Fatal(err)
	}
	kind := store.NullPermohonanKind{PermohonanKind: store.PermohonanKindCANCELLATION, Valid: true}
	on := func(d int) pgtype.Date { return date(2026, 12, d) }

	count := func(from, to pgtype.Date) int {
		n, err := e.q.CountRequestsHR(context.Background(), store.CountRequestsHRParams{AllCompanies: true, Kind: kind, FromDate: from, ToDate: to})
		if err != nil {
			t.Fatal(err)
		}
		return int(n)
	}
	if n := count(on(20), on(20)); n != 1 {
		t.Fatalf("count on the claim date = %d, want 1", n)
	}
	if n := count(on(25), on(25)); n != 0 {
		t.Fatalf("count on the submit date = %d, want 0", n)
	}
	list := func(from, to pgtype.Date) []store.ListRequestsHRRow {
		rows, err := e.q.ListRequestsHR(context.Background(), store.ListRequestsHRParams{
			AllCompanies: true, Kind: kind, FromDate: from, ToDate: to, SortBy: "submitted_at", SortOrder: "desc", RowLimit: 25,
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := list(on(20), on(20)); len(rows) != 1 || rows[0].ID != cancel.ID {
		t.Fatalf("rows %v, want the cancellation", rows)
	}
	// tobp2-r2-r2-s3-F1: the list drops the date filter too when it is wrong, so the submit date must find nothing.
	if rows := list(on(25), on(25)); len(rows) != 0 {
		t.Fatalf("list on the submit date has %d rows, want 0", len(rows))
	}
}

// BR17 (tobp2-r2-r2-s4-F1): a cancellation of 10 and 12 December does not match the filter of 11 December. Nobody chose
// that day. Both bounds test the same claim row. The count and the list agree.
func TestHRListDateFilterSkipsTheGapBetweenCancelledDays_BR17(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	target := timeOffClaim(t, e, "lt-t85-annual", 10, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	if _, err := e.claim(t, e.q, target, 12, store.PermohonanDayPartFULL); err != nil {
		t.Fatalf("second claim: %v", err)
	}
	claims, err := e.q.ListDayClaims(context.Background(), target.ID)
	if err != nil || len(claims) != 2 {
		t.Fatalf("claims %v, %v", claims, err)
	}
	cancel := e.request(t, e.q, e.emp1, store.PermohonanKindCANCELLATION, target.ID)
	for _, c := range claims {
		if _, err := e.q.InsertCancellationDay(context.Background(), store.InsertCancellationDayParams{RequestID: cancel.ID, ClaimID: c.ID, TargetRequestID: target.ID}); err != nil {
			t.Fatal(err)
		}
	}
	kind := store.NullPermohonanKind{PermohonanKind: store.PermohonanKindCANCELLATION, Valid: true}
	check := func(from, to, want int) {
		t.Helper()
		f, u := date(2026, 12, from), date(2026, 12, to)
		n, err := e.q.CountRequestsHR(context.Background(), store.CountRequestsHRParams{AllCompanies: true, Kind: kind, FromDate: f, ToDate: u})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := e.q.ListRequestsHR(context.Background(), store.ListRequestsHRParams{
			AllCompanies: true, Kind: kind, FromDate: f, ToDate: u, SortBy: "submitted_at", SortOrder: "desc", RowLimit: 25,
		})
		if err != nil {
			t.Fatal(err)
		}
		if int(n) != want || len(rows) != want {
			t.Fatalf("filter %d to %d: count %d, list %d rows, want %d", from, to, n, len(rows), want)
		}
	}
	check(11, 11, 0)
	check(10, 11, 1)
	check(12, 13, 1)
	check(9, 13, 1)
}

// A released claim (an approved cancellation) stops answering.
func TestTimeOffReaderReleasedClaimIsGone(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	req := timeOffClaim(t, e, "lt-t85-annual", 17, store.PermohonanDayPartFULL, store.PermohonanStatusAPPROVED)
	if _, err := e.q.ReleaseDayClaims(context.Background(), req.ID); err != nil {
		t.Fatal(err)
	}
	got, err := timeOffReader{}.TimeOffForDates(context.Background(), e.pool, []timeoffports.EmployeeDate{pair(e.emp1, 17)})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v, want an empty map", got, err)
	}
}

// Two half-day claims on one date, of two types, give two list entries (flow.md; attendance delta §3).
func TestTimeOffReaderTwoHalfDayClaims(t *testing.T) {
	e := newCreateEnv(t)
	seedLeaveTypeAttributes(t, e, "lt-t85-annual", "T85ANNUAL", "Cuti Tahunan", true)
	seedLeaveTypeAttributes(t, e, "lt-t85-trip", "T85TRIP", "Tugas Luar", false)
	timeOffClaim(t, e, "lt-t85-annual", 18, store.PermohonanDayPartMORNING, store.PermohonanStatusAPPROVED)
	timeOffClaim(t, e, "lt-t85-trip", 18, store.PermohonanDayPartAFTERNOON, store.PermohonanStatusAPPROVED)

	got, err := timeOffReader{}.TimeOffForDates(context.Background(), e.pool, []timeoffports.EmployeeDate{pair(e.emp1, 18)})
	if err != nil {
		t.Fatal(err)
	}
	claims := got[pair(e.emp1, 18)]
	if len(claims) != 2 {
		t.Fatalf("claims %+v, want two entries for one pair", claims)
	}
	if claims[0].Slot != timeoffports.SlotMorning || claims[0].TypeCode != "T85ANNUAL" || !claims[0].ExcusesAttendance {
		t.Errorf("morning claim %+v", claims[0])
	}
	if claims[1].Slot != timeoffports.SlotAfternoon || claims[1].TypeCode != "T85TRIP" || claims[1].ExcusesAttendance {
		t.Errorf("afternoon claim %+v", claims[1])
	}
}

// rowQuerier is a pool or a transaction: seedPunchIn writes through either.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// seedPunch inserts the minimum record and punch of the employee for a work date and returns the punch id. It writes
// through the pool, so the punch is committed.
func seedPunch(t *testing.T, e *createEnv, employeeID string, workDate string) string {
	t.Helper()
	return seedPunchIn(t, e, e.pool, employeeID, workDate, 1)
}

// seedPunchIn inserts the record (with the occurrence) and the punch through ex. A transaction as ex keeps the punch
// in the transaction of the caller, as the punch of attendance is when the opener runs.
func seedPunchIn(t *testing.T, e *createEnv, ex rowQuerier, employeeID string, workDate string, occurrence int) string {
	t.Helper()
	// A second punch of one test reuses the location of the first.
	var known int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM locations WHERE id = 'loc-t85'`).Scan(&known); err != nil {
		t.Fatal(err)
	}
	if known == 0 {
		execSQL(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
		execSQL(t, e.pool, `INSERT INTO reference_list_items (id, kind, code, name, updated_at) VALUES ('lt-t85-loc', 'location_type', 'T85LOC', 'Kantor', now())`)
		execSQL(t, e.pool, `INSERT INTO locations (id, company_id, code, name, location_type_id, time_zone, updated_at)
			VALUES ('loc-t85', 'co1', 'T85', 'Kantor', 'lt-t85-loc', 'Asia/Jakarta', now())`)
		t.Cleanup(func() {
			dbtest.TruncateCascade(t, e.pool, `TRUNCATE employees, companies CASCADE`)
			execSQL(t, e.pool, `DELETE FROM reference_list_items WHERE id = 'lt-t85-loc'`)
		})
	}
	var recordID, punchID string
	if err := ex.QueryRow(context.Background(), `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		VALUES ($1, $2::date, $3, 'loc-t85', 'WFO', 'Asia/Jakarta', ($2::date + time '01:00')::timestamptz, ($2::date + time '09:00')::timestamptz, now())
		RETURNING id`, employeeID, workDate, occurrence).Scan(&recordID); err != nil {
		t.Fatalf("seed record: %v", err)
	}
	if err := ex.QueryRow(context.Background(), `INSERT INTO attendance_punches
		(record_id, employee_id, kind, server_at, idempotency_key, request_hash, flags)
		VALUES ($1, $2, 'CLOCK_IN', now(), gen_random_uuid(), decode(repeat('ab', 32), 'hex'), '{OUT_OF_ZONE}')
		RETURNING id`, recordID, employeeID).Scan(&punchID); err != nil {
		t.Fatalf("seed punch: %v", err)
	}
	return punchID
}

// openerEnv is a create env whose open-request read runs on the database, so BR10 sees the rows of the test.
func openerEnv(t *testing.T) (*createEnv, requestOpener) {
	t.Helper()
	e := newCreateEnv(t)
	inner := e.svc.readsFor
	e.svc.readsFor = func(d dbtx) validationReads {
		return dbOpenReads{validationReads: inner(d), d: d}
	}
	return e, requestOpener{svc: e.svc}
}

type dbOpenReads struct {
	validationReads
	d dbtx
}

func (r dbOpenReads) OpenAttendance(ctx context.Context, employeeID string, workDate time.Time, kind attendanceports.RequestKind) (bool, error) {
	return newSQLReads(r.d, nil, nil).OpenAttendance(ctx, employeeID, workDate, kind)
}

var errPunchRollback = errors.New("test: the punch rolls back")

// The OUT_OF_ZONE_REVIEW request exists after the punch commits and not after a punch rollback. The creator is the
// account of the employee, and the process is permohonan.attendance (attendance delta §1).
func TestRequestOpenerInPunchTx(t *testing.T) {
	e, opener := openerEnv(t)

	// A rollback of the punch transaction leaves no request and no punch. The punch is written through the same
	// transaction as the opener, so an opener that read the punch through the pool would not find it (s9-F1).
	var rolledPunch string
	err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		rolledPunch = seedPunchIn(t, e, tx, e.emp1, "2027-01-13", 1)
		in := attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: rolledPunch, Kind: attendanceports.RequestOutOfZoneReview}
		id, err := opener.OpenRequest(e.ctx, tx, in)
		if err != nil || id == "" {
			t.Fatalf("open in the transaction: %q, %v", id, err)
		}
		return errPunchRollback
	})
	if !errors.Is(err, errPunchRollback) {
		t.Fatalf("transaction error %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests after a rollback, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_attendance`); n != 0 {
		t.Fatalf("%d attendance details after a rollback, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM attendance_punches WHERE id = $1`, rolledPunch); n != 0 {
		t.Fatalf("%d punches after a rollback, want 0", n)
	}

	// A commit keeps the punch and the request together, with a second punch of its own.
	var id, punchID string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		punchID = seedPunchIn(t, e, tx, e.emp1, "2027-01-13", 1)
		var err error
		id, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || id == "" {
		t.Fatalf("open and commit: %q, %v", id, err)
	}
	if n := e.count(t, `SELECT count(*) FROM attendance_punches WHERE id = $1`, punchID); n != 1 {
		t.Fatalf("%d punches after a commit, want 1", n)
	}
	var kind, status, creator, employee, process, attendanceKind, punch string
	var workDate time.Time
	var onBehalf *string
	if err := e.pool.QueryRow(context.Background(), `SELECT r.kind::text, r.status::text, r.created_by_account_id, r.employee_id, r.created_on_behalf_by,
			v.process_key, a.attendance_kind::text, a.punch_id, a.work_date
		FROM permohonan_requests r
		JOIN workflow_versions v ON v.id = r.workflow_version_id
		JOIN permohonan_attendance a ON a.request_id = r.id
		WHERE r.id = $1`, id).Scan(&kind, &status, &creator, &employee, &onBehalf, &process, &attendanceKind, &punch, &workDate); err != nil {
		t.Fatal(err)
	}
	if kind != "ATTENDANCE" || status != "PENDING" || creator != "acc-emp1" || employee != e.emp1 || onBehalf != nil ||
		process != "permohonan.attendance" || attendanceKind != "OUT_OF_ZONE_REVIEW" || punch != punchID ||
		!workDate.Equal(day(2027, time.January, 13)) {
		t.Fatalf("request = %s %s creator=%s employee=%s onBehalf=%v process=%s kind=%s punch=%s date=%s",
			kind, status, creator, employee, onBehalf, process, attendanceKind, punch, workDate)
	}
	steps := e.steps(t, id)
	if len(steps) != 1 || steps[0].Status != store.PermohonanStepStatusWAITING || steps[0].ResolvedApproverEmployeeID.String != "mgr" {
		t.Fatalf("steps %+v, want one waiting step of the Atasan", steps)
	}
	if got := e.noticeAccounts(t); len(got) != 1 || got[0] != "acc-mgr" {
		t.Fatalf("notices go to %v, want the Atasan only", got)
	}
}

// BR9: a rejected OUT_OF_ZONE_REVIEW request cannot be resubmitted (the form leaves the kind out and the submit rule
// refuses it), so the detail must not offer it. A rejected time off is the control: it can be resubmitted
// (tobp2-r1 s41).
func TestOwnDetailNoResubmitForOutOfZoneReview_BR9(t *testing.T) {
	e, opener := openerEnv(t)
	var id string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		punchID := seedPunchIn(t, e, tx, e.emp1, "2027-01-13", 1)
		var err error
		id, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || id == "" {
		t.Fatalf("open: %q, %v", id, err)
	}
	control, err := e.svc.Create(e.ctx, e.in("key-control", e.fixedForm(annualThreeDays())))
	if err != nil {
		t.Fatal(err)
	}
	for _, reqID := range []string{id, control.Request.ID} {
		if _, err := e.q.FinishRequest(context.Background(), store.FinishRequestParams{ID: reqID, Status: store.PermohonanStatusREJECTED}); err != nil {
			t.Fatal(err)
		}
	}
	zone, err := e.svc.OwnDetail(e.ctx, e.pool, "acc-emp1", id)
	if err != nil {
		t.Fatal(err)
	}
	if zone.CanResubmit {
		t.Fatal("a rejected OUT_OF_ZONE_REVIEW offers a resubmit")
	}
	timeOff, err := e.svc.OwnDetail(e.ctx, e.pool, "acc-emp1", control.Request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !timeOff.CanResubmit {
		t.Fatal("a rejected time off does not offer a resubmit")
	}
}

// BR10: a second out-of-zone punch of the same date while one request is open opens nothing and does not fail.
func TestRequestOpenerSecondOpenRequestOpensNone(t *testing.T) {
	e, opener := openerEnv(t)
	first := seedPunch(t, e, e.emp1, "2027-01-13")
	var firstID string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		firstID, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: first, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || firstID == "" {
		t.Fatalf("first open: %q, %v", firstID, err)
	}
	// The second punch sits in a second record of the same date.
	var secondPunch string
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		VALUES ($1, '2027-01-13', 2, 'loc-t85', 'WFO', 'Asia/Jakarta', '2027-01-13 10:00+00', '2027-01-13 12:00+00', now()) RETURNING id`, e.emp1).Scan(&secondPunch); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, idempotency_key, request_hash, flags)
		VALUES ($1, $2, 'CLOCK_IN', now(), gen_random_uuid(), decode(repeat('cd', 32), 'hex'), '{OUT_OF_ZONE}') RETURNING id`, secondPunch, e.emp1).Scan(&secondPunch); err != nil {
		t.Fatal(err)
	}
	var secondID string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		secondID, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: secondPunch, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || secondID != "" {
		t.Fatalf("second open: %q, %v, want an empty id and no error", secondID, err)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}

// A punch of another employee is not found: the opener never writes a request for a punch that is not the employee's.
func TestRequestOpenerForeignPunchFails(t *testing.T) {
	e, opener := openerEnv(t)
	punchID := seedPunch(t, e, e.emp2, "2027-01-13")
	err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		_, err := opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	})
	if err == nil {
		t.Fatal("want an error for a punch of another employee")
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests, want 0", n)
	}
}

var errBrokenRollback = errors.New("test: the savepoint rollback is broken")

// brokenSavepoint is a savepoint whose statements fail with stmtErr and whose rollback fails with errBrokenRollback, as
// a lost connection does.
type brokenSavepoint struct {
	pgx.Tx
	stmtErr error
}

func (b brokenSavepoint) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, b.stmtErr
}

func (b brokenSavepoint) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, b.stmtErr
}

func (b brokenSavepoint) QueryRow(context.Context, string, ...any) pgx.Row {
	return brokenRow{err: b.stmtErr}
}

func (brokenSavepoint) Rollback(context.Context) error { return errBrokenRollback }

type brokenRow struct{ err error }

func (r brokenRow) Scan(...any) error { return r.err }

// brokenSavepointTx is a transaction that opens a brokenSavepoint with the statement error stmtErr.
type brokenSavepointTx struct {
	pgx.Tx
	stmtErr error
}

func (b brokenSavepointTx) Begin(ctx context.Context) (pgx.Tx, error) {
	sp, err := b.Tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return brokenSavepoint{Tx: sp, stmtErr: b.stmtErr}, nil
}

// D03 (tobp2-r2-r2-s2-F1): a failed rollback of the savepoint is an error of the opener. The opener never reports an
// empty id with no error while the punch transaction cannot go on.
// The statement error is the BR10 unique violation (tobp2-r3-r3-s0-F2), so a later change that returns success for a
// duplicate before it checks the rollback error fails this test. The rollback error is a separate error.
func TestRequestOpenerFailedSavepointRollbackIsAnError(t *testing.T) {
	e, opener := openerEnv(t)
	punchID := seedPunch(t, e, e.emp1, "2027-01-13")
	duplicate := &pgconn.PgError{Code: pgUniqueViolation, ConstraintName: constraintAttendanceOpen}
	err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		id, err := opener.OpenRequest(e.ctx, brokenSavepointTx{Tx: tx, stmtErr: duplicate}, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		if err == nil || id != "" || !errors.Is(err, errBrokenRollback) || !strings.Contains(err.Error(), "roll back savepoint") {
			t.Fatalf("OpenRequest = %q, %v, want the rollback error", id, err)
		}
		return errPunchRollback
	})
	if !errors.Is(err, errPunchRollback) {
		t.Fatalf("transaction error %v", err)
	}
}

// The opener opens only OUT_OF_ZONE_REVIEW.
func TestRequestOpenerRefusesOtherKinds(t *testing.T) {
	e, opener := openerEnv(t)
	// A real punch of the employee, so the refusal can come only from the kind check (s9-F2).
	punchID := seedPunch(t, e, e.emp1, "2027-01-13")
	err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		_, err := opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestLateReason})
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "supports only") {
		t.Fatalf("error %v, want the refusal of a kind other than OUT_OF_ZONE_REVIEW", err)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests, want 0", n)
	}
}

// BR10, T85 (s8-F1): the detail keeps the occurrence of the record of the punch, not always 1.
func TestRequestOpenerKeepsPunchOccurrence(t *testing.T) {
	e, opener := openerEnv(t)
	punchID := seedPunchIn(t, e, e.pool, e.emp1, "2027-01-13", 2)
	var id string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		id, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || id == "" {
		t.Fatalf("open: %q, %v", id, err)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_attendance WHERE request_id = $1 AND occurrence_no = 2 AND punch_id = $2`, id, punchID); n != 1 {
		t.Fatalf("%d details with occurrence 2 for the punch, want 1", n)
	}
}

// The reader answers the punches that an open request names, and only those. A closed request frees its punch (BR25).
func TestOpenRequestReaderPunchIDs(t *testing.T) {
	e, opener := openerEnv(t)
	punchID := seedPunch(t, e, e.emp1, "2027-01-13")
	var requestID string
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		requestID, err = opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: punchID, Kind: attendanceports.RequestOutOfZoneReview})
		return err
	}); err != nil || requestID == "" {
		t.Fatalf("open: %q, %v", requestID, err)
	}

	// A second open request on another date. It is not in the asked list, so the reader must not answer it (s9-F4).
	otherPunch := seedPunch(t, e, e.emp1, "2027-01-14")
	if err := db.InTx(e.ctx, e.pool, func(tx pgx.Tx) error {
		id, err := opener.OpenRequest(e.ctx, tx, attendanceports.OpenRequestInput{EmployeeID: e.emp1, PunchID: otherPunch, Kind: attendanceports.RequestOutOfZoneReview})
		if err == nil && id == "" {
			t.Fatal("the second request was not opened")
		}
		return err
	}); err != nil {
		t.Fatalf("open the second: %v", err)
	}

	reader := openRequestReader{}
	got, err := reader.OpenRequestPunchIDs(context.Background(), e.pool, []string{punchID, "no-such-punch"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[punchID] {
		t.Fatalf("open punches %v, want only %s", got, punchID)
	}

	if _, err := e.q.FinishRequest(context.Background(), store.FinishRequestParams{Status: store.PermohonanStatusREJECTED, ID: requestID}); err != nil {
		t.Fatal(err)
	}
	got, err = reader.OpenRequestPunchIDs(context.Background(), e.pool, []string{punchID})
	if err != nil || len(got) != 0 {
		t.Fatalf("after the decision: %v, %v, want none", got, err)
	}
	if got, err := reader.OpenRequestPunchIDs(context.Background(), e.pool, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty input: %v, %v", got, err)
	}
}
