package schedule_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// lockCtx is an actor that holds schedule:roster:lock (BR18, BR25).
func lockCtx() context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.CompanyAccessAll, rbac.ScheduleRosterLock, rbac.ScheduleRead}})
}

// lockedRoster creates the roster of the period start, saves the entries, and moves it to LOCKED (revision 1).
func (e *env) lockedRoster(start string, entries ...contract.ScheduleEntryInput) string {
	e.t.Helper()
	roster := ""
	if e.count(`SELECT count(*) FROM schedule_rosters WHERE location_id = $1 AND period_start = $2`, e.location, start) == 0 {
		roster = e.mustRoster(e.location, start)
	} else {
		roster = e.str(`SELECT id FROM schedule_rosters WHERE location_id = $1 AND period_start = $2`, e.location, start)
	}
	e.mustSave(roster, 1, entries...)
	e.approveAndLock(roster)
	return roster
}

// approveAndLock moves a saved DRAFT to APPROVED by SQL (the submit rules are tested elsewhere; a work-mode entry has
// no hours in this fixture) and locks it through the service.
func (e *env) approveAndLock(roster string) {
	e.t.Helper()
	e.exec(`UPDATE schedule_rosters SET status = 'APPROVED' WHERE id = $1 AND status IN ('DRAFT', 'SUBMITTED')`, roster)
	if _, err := e.svc.LockRoster(e.ctx, roster); err != nil {
		e.t.Fatalf("lock: %v", err)
	}
}

func (e *env) revise(ctx context.Context, roster string) (contract.ResponseScheduleRosterState, error) {
	return e.svc.StartRevision(ctx, roster, contract.RequestScheduleRosterRevision{IdempotencyKey: key()})
}

func (e *env) correct(ctx context.Context, roster, employee, day, reason string, value contract.ScheduleCellValue) (contract.ResponseScheduleRosterState, error) {
	return e.svc.CorrectEntry(ctx, roster, contract.RequestScheduleRosterCorrection{
		IdempotencyKey: key(), EmployeeId: employee, WorkDate: date(day), Reason: reason, Value: value,
	})
}

func shiftValue(code string) contract.ScheduleCellValue {
	return contract.ScheduleCellValue{Kind: contract.ScheduleCellKindSHIFT, ShiftCode: &code}
}

func (e *env) currentOf(start string) string {
	e.t.Helper()
	return e.str(`SELECT id FROM schedule_rosters WHERE location_id = $1 AND period_start = $2 AND is_current`, e.location, start)
}

func (e *env) shiftOn(roster, employee, day string) string {
	e.t.Helper()
	return e.str(`SELECT COALESCE(s.code, 'OFF') FROM schedule_roster_entries x LEFT JOIN schedule_shifts s ON s.id = x.shift_id
		WHERE x.roster_id = $1 AND x.employee_id = $2 AND x.work_date = $3 ORDER BY x.period_no LIMIT 1`, roster, employee, day)
}

// countingAttendance answers attendance for the cells in the set and counts the calls (AC70: one call for all pairs).
type countingAttendance struct {
	have  map[plannedwork.EmployeeDate]bool
	calls atomic.Int32
}

func (c *countingAttendance) WithAttendance(_ context.Context, _ plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	c.calls.Add(1)
	out := map[plannedwork.EmployeeDate]bool{}
	for _, p := range pairs {
		if c.have[p] {
			out[p] = true
		}
	}
	return out, nil
}

func cellOf(employee, day string) plannedwork.EmployeeDate {
	return plannedwork.EmployeeDate{EmployeeID: employee, Date: date(day).Time}
}

// AC25: a revision of a LOCKED roster is a DRAFT with revision number +1 and the copied entries. Revision 1 stays
// current. A second start answers 409 REVISION_OPEN; a retry with the same key answers the same revision.
func TestAC25_ARevisionCopiesTheCurrentRevision(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-15", ent(emp, "2027-03-16", ptr("I")), ent(emp, "2027-03-17", nil))
	k := key()
	out, err := e.svc.StartRevision(lockCtx(), r1, contract.RequestScheduleRosterRevision{IdempotencyKey: k})
	if err != nil {
		t.Fatalf("start revision: %v", err)
	}
	if out.RevisionNo != 2 || out.Status != contract.ScheduleRosterStatusDRAFT || out.IsCurrent {
		t.Fatalf("revision = %+v, want DRAFT, number 2, not current", out)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = $1`, out.Id); n != 2 {
		t.Fatalf("copied entries = %d, want 2", n)
	}
	if got := e.currentOf("2027-03-15"); got != r1 {
		t.Fatalf("current = %s, want revision 1", got)
	}
	again, err := e.svc.StartRevision(lockCtx(), r1, contract.RequestScheduleRosterRevision{IdempotencyKey: k})
	if err != nil || again.Id != out.Id {
		t.Fatalf("retry = %+v, %v; want the same revision", again, err)
	}
	_, err = e.revise(lockCtx(), r1)
	wantErr(t, err, 409, "REVISION_OPEN")
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE location_id = $1 AND period_start = '2027-03-15'`, e.location); n != 2 {
		t.Fatalf("revisions = %d, want 2", n)
	}
}

// AC68: a correction with an open revision answers 409 REVISION_OPEN. A revision of a chain with no current LOCKED
// revision answers 409 INVALID_STATE.
func TestAC68_OpenRevisionAndNoCurrentRevision(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	_, err := e.revise(lockCtx(), roster)
	wantErr(t, err, 409, "INVALID_STATE")
	_, err = e.correct(lockCtx(), roster, emp, "2027-03-11", "salah input", shiftValue("I"))
	wantErr(t, err, 409, "INVALID_STATE")

	locked := e.lockedRoster("2027-03-01", ent(emp, "2027-03-02", ptr("I")))
	if _, err := e.revise(lockCtx(), locked); err != nil {
		t.Fatalf("start revision: %v", err)
	}
	_, err = e.correct(lockCtx(), locked, emp, "2027-03-05", "salah input", shiftValue("X"))
	wantErr(t, err, 409, "REVISION_OPEN")
}

// AC38: an actor that holds schedule:roster:manage but not schedule:roster:lock answers 403 for a revision and a correction.
func TestAC38_RosterManageCannotCorrectOrRevise(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	locked := e.lockedRoster("2027-03-01", ent(emp, "2027-03-02", ptr("I")))
	ctx := managerCtx("acc-manager")
	_, err := e.correct(ctx, locked, emp, "2027-03-05", "salah input", shiftValue("X"))
	wantErr(t, err, 403, "FORBIDDEN")
	_, err = e.revise(ctx, locked)
	wantErr(t, err, 403, "FORBIDDEN")
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE period_start = '2027-03-01'`); n != 1 {
		t.Fatalf("revisions = %d, want 1", n)
	}
}

// AC35, AC65, AB9: a correction of the date 7 days back creates a LOCKED correction revision with the reason; revision 1
// stays; revision 2 is the only current row.
func TestAC35_ACorrectionCreatesTheNextCurrentRevision(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-01", ent(emp, "2027-03-03", ptr("I")), ent(emp, "2027-03-04", ptr("I")))
	out, err := e.correct(lockCtx(), r1, emp, "2027-03-03", "salah input shift", shiftValue("X"))
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if out.RevisionNo != 2 || out.Status != contract.ScheduleRosterStatusLOCKED || !out.IsCurrent {
		t.Fatalf("revision = %+v, want LOCKED, number 2, current", out)
	}
	if kind := e.str(`SELECT revision_kind::text || ':' || correction_reason FROM schedule_rosters WHERE id = $1`, out.Id); kind != "CORRECTION:salah input shift" {
		t.Fatalf("kind and reason = %q", kind)
	}
	if got := e.shiftOn(out.Id, emp, "2027-03-03"); got != "X" {
		t.Fatalf("corrected shift = %s, want X", got)
	}
	if got := e.shiftOn(out.Id, emp, "2027-03-04"); got != "I" {
		t.Fatalf("other entry = %s, want I (copied)", got)
	}
	if got := e.shiftOn(r1, emp, "2027-03-03"); got != "I" {
		t.Fatalf("revision 1 entry = %s, want I (unchanged)", got)
	}
	if got := e.currentOf("2027-03-01"); got != out.Id {
		t.Fatalf("current = %s, want the correction", got)
	}
	// AC65: the database refuses a second current row.
	_, err = e.pool.Exec(context.Background(), `UPDATE schedule_rosters SET is_current = true WHERE id = $1`, r1)
	if err == nil || db.ErrorCode(err) != "23505" {
		t.Fatalf("second current row: err = %v, want 23505", err)
	}
	// A new revision keeps the corrected value (BR16 copies the current revision).
	rev, err := e.revise(lockCtx(), out.Id)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	if got := e.shiftOn(rev.Id, emp, "2027-03-03"); got != "X" {
		t.Fatalf("revision 3 entry = %s, want X", got)
	}
}

// AC36, AB9: 8 days back, and no reason, answer 422 CORRECTION_WINDOW and write nothing.
func TestAC36_AnOldDateOrNoReasonIsRefused(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-01", ent(emp, "2027-03-02", ptr("I")))
	_, err := e.correct(lockCtx(), r1, emp, "2027-03-02", "salah input", shiftValue("X"))
	wantErr(t, err, 422, "CORRECTION_WINDOW")
	_, err = e.correct(lockCtx(), r1, emp, "2027-03-03", "   ", shiftValue("X"))
	wantErr(t, err, 422, "CORRECTION_WINDOW")
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE period_start = '2027-03-01'`); n != 1 {
		t.Fatalf("revisions = %d, want 1", n)
	}
}

// AC37, AC120, AB9: a date of the period that has not begun is accepted; a date outside the period is refused. A WFO to
// WFA change with an area works.
func TestAC37_ADateThatHasNotBegunIsAccepted(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	area := e.areaItem("NEAR_O1", true)
	wfo := contract.WFO
	wfa := contract.WFA
	r1 := e.lockedRoster("2027-03-08", entMode(emp, "2027-03-12", wfo, nil, 1), ent(emp, "2027-03-09", ptr("I")))
	_ = roster
	out, err := e.correct(lockCtx(), r1, emp, "2027-03-12", "pindah ke WFA", contract.ScheduleCellValue{
		Kind: contract.ScheduleCellKindWORKMODE, WorkMode: &wfa, WfaAreaId: &area})
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if got := e.str(`SELECT work_mode::text || ':' || wfa_area_id FROM schedule_roster_entries WHERE roster_id = $1 AND work_date = '2027-03-12'`, out.Id); got != "WFA:"+area {
		t.Fatalf("entry = %q, want WFA with the area", got)
	}
	_, err = e.correct(lockCtx(), out.Id, emp, "2027-03-15", "di luar periode", shiftValue("I"))
	wantErr(t, err, 422, "CORRECTION_WINDOW")
	_, err = e.correct(lockCtx(), out.Id, emp, "2027-03-02", "di luar periode", shiftValue("I"))
	wantErr(t, err, 422, "CORRECTION_WINDOW")
	// A value of another kind than the mode with an area is invalid.
	_, err = e.correct(lockCtx(), out.Id, emp, "2027-03-12", "nilai salah", contract.ScheduleCellValue{
		Kind: contract.ScheduleCellKindWORKMODE, WorkMode: &wfo, WfaAreaId: &area})
	wantErr(t, err, 422, "VALIDATION_ERROR")
	// FOLLOW_PATTERN removes the entry; DAY_OFF writes a day off.
	out2, err := e.correct(lockCtx(), out.Id, emp, "2027-03-12", "ikut pola", contract.ScheduleCellValue{Kind: contract.ScheduleCellKindFOLLOWPATTERN})
	if err != nil {
		t.Fatalf("follow pattern: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = $1 AND work_date = '2027-03-12'`, out2.Id); n != 0 {
		t.Fatalf("entries after FOLLOW_PATTERN = %d, want 0", n)
	}
	out3, err := e.correct(lockCtx(), out2.Id, emp, "2027-03-11", "libur", contract.ScheduleCellValue{Kind: contract.ScheduleCellKindDAYOFF})
	if err != nil {
		t.Fatalf("day off: %v", err)
	}
	if got := e.shiftOn(out3.Id, emp, "2027-03-11"); got != "OFF" {
		t.Fatalf("day off = %s, want OFF", got)
	}
}

// AC66: two corrections at the same time run one after the other under the chain lock: numbers 2 and 3, no gap, and
// the last revision holds both changes.
func TestAC66_ParallelCorrectionsRunUnderTheChainLock(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")), ent(emp, "2027-03-12", ptr("I")))
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, day := range []string{"2027-03-11", "2027-03-12"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.correct(lockCtx(), r1, emp, day, "koreksi paralel", shiftValue("X"))
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("correction %d: %v", i, err)
		}
	}
	if got := e.str(`SELECT string_agg(revision_no::text, ',' ORDER BY revision_no) FROM schedule_rosters WHERE period_start = '2027-03-08'`); got != "1,2,3" {
		t.Fatalf("revision numbers = %s, want 1,2,3", got)
	}
	current := e.currentOf("2027-03-08")
	if e.shiftOn(current, emp, "2027-03-11") != "X" || e.shiftOn(current, emp, "2027-03-12") != "X" {
		t.Fatal("the current revision lacks one of the two corrections")
	}
}

// AC67 (service side): an APPROVED revision 2 does not replace the current LOCKED revision 1; its lock does, and
// revision 1 is no longer current.
func TestAC67_ARevisionReplacesTheCurrentOneAtItsLock(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")))
	r2, err := e.revise(lockCtx(), r1)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	saved := e.mustSave(r2.Id, r2.RowVersion, ent(emp, "2027-03-11", ptr("X")))
	if _, err := e.submit(r2.Id, saved.RowVersion); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := e.svc.ApproveRoster(e.ctx, r2.Id); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if got := e.currentOf("2027-03-08"); got != r1 {
		t.Fatalf("current while APPROVED = %s, want revision 1", got)
	}
	if _, err := e.svc.LockRoster(e.ctx, r2.Id); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if got := e.currentOf("2027-03-08"); got != r2.Id {
		t.Fatalf("current after lock = %s, want revision 2", got)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE id = $1 AND NOT is_current`, r1); n != 1 {
		t.Fatal("revision 1 is still current")
	}
}

// AC70, AC69: a correction and the lock of a revision answer 422 ATTENDANCE_EXISTS for a changed date that has
// attendance, and each calls the port once. The default port refuses nothing.
func TestAC70_AttendanceRefusesACorrectionAndARevisionLock(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")), ent(emp, "2027-03-12", ptr("I")))
	port := &countingAttendance{have: map[plannedwork.EmployeeDate]bool{cellOf(emp, "2027-03-11"): true}}
	e.svc.WithAttendance(port)

	_, err := e.correct(lockCtx(), r1, emp, "2027-03-11", "salah input", shiftValue("X"))
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	if got := port.calls.Load(); got != 1 {
		t.Fatalf("port calls = %d, want 1", got)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE period_start = '2027-03-08'`); n != 1 {
		t.Fatalf("revisions = %d, want 1 (the failed correction rolled back)", n)
	}
	// A date without attendance passes.
	if _, err := e.correct(lockCtx(), r1, emp, "2027-03-12", "salah input", shiftValue("X")); err != nil {
		t.Fatalf("correct a free date: %v", err)
	}

	// The lock of a revision that changes the date with attendance is refused; a retry after the attendance goes passes.
	current := e.currentOf("2027-03-08")
	r3, err := e.revise(lockCtx(), current)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	// The draft save also asks the port (BR34), so the attendance appears after the save, before the lock.
	e.svc.WithAttendance(fakeAttendance{})
	e.mustSave(r3.Id, r3.RowVersion, ent(emp, "2027-03-11", ptr("III")), ent(emp, "2027-03-12", ptr("I")))
	e.exec(`UPDATE schedule_rosters SET status = 'APPROVED' WHERE id = $1`, r3.Id)
	e.svc.WithAttendance(port)
	port.calls.Store(0)
	_, err = e.svc.LockRoster(e.ctx, r3.Id)
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	if got := port.calls.Load(); got != 1 {
		t.Fatalf("port calls at the lock = %d, want 1", got)
	}
	if got := e.status(r3.Id); got != "APPROVED" {
		t.Fatalf("status after the refused lock = %s, want APPROVED", got)
	}
	e.svc.WithAttendance(fakeAttendance{})
	if _, err := e.svc.LockRoster(e.ctx, r3.Id); err != nil {
		t.Fatalf("lock after the attendance goes: %v", err)
	}
}

// T80: a held shared employee lock makes a correction wait; the port answer after the commit refuses it.
func TestCorrectionWaitsForAHeldEmployeeLock(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")))
	port := &switchAttendance{}
	e.svc.WithAttendance(port)
	clockIn, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clockIn.Rollback(context.Background()) }()
	if err := plannedwork.LockEmployeeShared(context.Background(), clockIn, emp); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.correct(lockCtx(), r1, emp, "2027-03-11", "salah input", shiftValue("X"))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the correction finished while the clock-in held the shared lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	port.on.Store(true)
	if err := clockIn.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	case <-time.After(5 * time.Second):
		t.Fatal("the correction did not finish after the clock-in committed")
	}
}

// L381: a correction waits for the company lock (7_309_002) and for the chain lock (7_309_003).
func TestCorrectionWaitsForTheCompanyAndChainLocks(t *testing.T) {
	cases := map[string]func(e *env) (string, []any){
		"company": func(e *env) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309002::int, hashtext($1::text))`, []any{e.company}
		},
		"chain": func(e *env) (string, []any) {
			return `SELECT pg_advisory_xact_lock(7309003::int, hashtext($1::text || ':' || $2::date::text))`, []any{e.location, "2027-03-08"}
		},
	}
	for name, lock := range cases {
		t.Run(name, func(t *testing.T) {
			e, _, emp := rosterEnv(t)
			e.quietAll()
			r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")))
			tx, err := e.pool.Begin(context.Background())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			sql, args := lock(e)
			if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
				t.Fatalf("hold lock: %v", err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := e.correct(lockCtx(), r1, emp, "2027-03-11", "salah input", shiftValue("X"))
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("the correction finished while the lock was held: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			if err := tx.Rollback(context.Background()); err != nil {
				t.Fatalf("release: %v", err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("correction after release: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the correction did not finish after the release")
			}
		})
	}
}

// notices returns the number of notifications of the account whose title is the lock title.
func (e *env) noticeCount(employee string) int {
	return e.count(`SELECT count(*) FROM notifications WHERE account_id = $1`, e.accountOf(employee))
}

// AC42: revision 2 changes only E1; when it is LOCKED, E1 gets one notification and E2 none.
func TestAC42_OnlyTheChangedEmployeeIsNotifiedAtTheRevisionLock(t *testing.T) {
	e, _, e1 := rosterEnv(t)
	e.quietAll()
	e2 := e.employee(e.company, e.location, "ACTIVE")
	r1 := e.lockedRoster("2027-03-08", ent(e1, "2027-03-11", ptr("I")), ent(e2, "2027-03-11", ptr("III")))
	b1, b2 := e.noticeCount(e1), e.noticeCount(e2)
	r2, err := e.revise(lockCtx(), r1)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	saved := e.mustSave(r2.Id, r2.RowVersion, ent(e1, "2027-03-11", ptr("X")), ent(e2, "2027-03-11", ptr("III")))
	if _, err := e.submit(r2.Id, saved.RowVersion); err != nil {
		t.Fatalf("submit: %v", err)
	}
	e.approveAndLock(r2.Id)
	if got := e.noticeCount(e1) - b1; got != 1 {
		t.Fatalf("E1 notifications = %d, want 1", got)
	}
	if got := e.noticeCount(e2) - b2; got != 0 {
		t.Fatalf("E2 notifications = %d, want 0", got)
	}
}

// AC121: a revision that changes only the Tempat Kerja notifies the changed employee once and the other none.
func TestAC121_AModeOnlyChangeNotifiesOnce(t *testing.T) {
	e, _, ragel := rosterEnv(t)
	e.quietAll()
	mikael := e.employee(e.company, e.location, "ACTIVE")
	area := e.areaItem("NEAR_O1", true)
	wfo, wfa := contract.WFO, contract.WFA
	r1 := e.lockedRoster("2027-03-08", entMode(ragel, "2027-03-12", wfo, nil, 1), entMode(mikael, "2027-03-12", wfo, nil, 1))
	b1, b2 := e.noticeCount(ragel), e.noticeCount(mikael)
	r2, err := e.revise(lockCtx(), r1)
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	e.mustSave(r2.Id, r2.RowVersion, entMode(ragel, "2027-03-12", wfa, &area, 1), entMode(mikael, "2027-03-12", wfo, nil, 1))
	e.approveAndLock(r2.Id)
	if got := e.noticeCount(ragel) - b1; got != 1 {
		t.Fatalf("Ragel notifications = %d, want 1", got)
	}
	if got := e.noticeCount(mikael) - b2; got != 0 {
		t.Fatalf("Mikael notifications = %d, want 0", got)
	}
}

// AC71: a correction notifies the changed employee once; the text names the date and links to /me/schedule. A retry
// with the same key sends none. An employee that the correction does not touch gets none.
func TestAC71_ACorrectionNotifiesTheChangedEmployee(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.quietAll()
	other := e.employee(e.company, e.location, "ACTIVE")
	r1 := e.lockedRoster("2027-03-08", ent(emp, "2027-03-11", ptr("I")), ent(other, "2027-03-11", ptr("I")))
	before, beforeOther := e.noticeCount(emp), e.noticeCount(other)
	k := key()
	in := contract.RequestScheduleRosterCorrection{IdempotencyKey: k, EmployeeId: emp, WorkDate: date("2027-03-11"), Reason: "salah input", Value: shiftValue("X")}
	if _, err := e.svc.CorrectEntry(lockCtx(), r1, in); err != nil {
		t.Fatalf("correct: %v", err)
	}
	if _, err := e.svc.CorrectEntry(lockCtx(), r1, in); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := e.noticeCount(emp) - before; got != 1 {
		t.Fatalf("notifications = %d, want 1", got)
	}
	if got := e.noticeCount(other) - beforeOther; got != 0 {
		t.Fatalf("other notifications = %d, want 0", got)
	}
	body := e.str(`SELECT message || ' ' || link FROM notifications WHERE account_id = $1 ORDER BY created_at DESC LIMIT 1`, e.accountOf(emp))
	if !strings.Contains(body, "2027-03-11") || !strings.Contains(body, "/me/schedule") {
		t.Fatalf("notification = %q, want the date and the link", body)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE period_start = '2027-03-08'`); n != 2 {
		t.Fatalf("revisions after a retry = %d, want 2", n)
	}
}
