package attendance_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (e *env) hrCorrectToken() string {
	return e.token(rbac.AttendanceRead, rbac.AttendanceCorrect, rbac.CompanyAccessAll)
}

// correctBody is the body of a correction. A zero value of a field is left out.
func (e *env) correctBody(target, newTime, reason string, version int) map[string]any {
	return map[string]any{"target": target, "new_time": newTime, "reason": reason, "row_version": version, "idempotency_key": e.key9()}
}

func (e *env) correct(token, record string, body map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, apiBase+"/records/"+record+"/corrections", token, body)
}

func (e *env) versionOf(record string) int {
	return queryInt(e.t, e.pool, `SELECT row_version FROM attendance_records WHERE id = $1`, record)
}

func (e *env) correctionCount(record string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM attendance_corrections WHERE record_id = $1`, record)
}

const reasonText = "Lupa absen, terbukti dari CCTV"

// S01: every write route answers 401 with no token and 403 without `attendance:correct`.
func TestCorrectionRoutesAnswer401And403(t *testing.T) {
	e := newEnv(t)
	routes := []struct {
		method, path string
		body         any
	}{
		{"POST", "/records/" + unknownID + "/corrections", map[string]any{"target": "IN", "new_time": "2027-01-05T02:00:00Z", "reason": reasonText, "row_version": 1, "idempotency_key": newKey(1)}},
		{"POST", "/absences", map[string]any{"employee_id": unknownID, "work_date": workDay, "occurrence_no": 1, "reason": reasonText, "idempotency_key": newKey(2)}},
		{"GET", "/reports/corrections", nil},
	}
	readOnly := e.token(rbac.AttendanceRead, rbac.CompanyAccessAll)
	for _, r := range routes {
		wantStatus(t, e.do(r.method, apiBase+r.path, "", r.body), http.StatusUnauthorized, "")
		wantStatus(t, e.do(r.method, apiBase+r.path, readOnly, r.body), http.StatusForbidden, "")
	}
}

// AC25, AC26, AC27, AC29, AC59, BR21, BR22: a correction changes the effective time only. The original stays.
func TestCorrectionRulesAC25ToAC29(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1) // in at 09:05 local, planned 09:00 to 17:00
	e.sqlPunch(rec, emp, "CLOCK_IN", "")
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()

	// AC26: the reason is 10 to 1,000 characters.
	for _, n := range []int{9, 1001} {
		wantStatus(t, e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:00:00Z", strings.Repeat("x", n), 1)), http.StatusUnprocessableEntity, "")
	}
	// AC59: a field that a correction does not have is refused.
	body := e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)
	body["original_time"] = "2027-01-05T02:00:00Z"
	wantStatus(t, e.correct(tok, rec, body), http.StatusUnprocessableEntity, "")
	// AC27: an out time equal to the in time, and an out in the future, are refused.
	wantStatus(t, e.correct(tok, rec, e.correctBody("OUT", "2027-01-05T02:05:00Z", reasonText, 1)), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.correct(tok, rec, e.correctBody("OUT", "2027-01-11T10:00:00Z", reasonText, 1)), http.StatusUnprocessableEntity, "")
	// A break target without a break id, and a break id on an IN target, are refused.
	wantStatus(t, e.correct(tok, rec, e.correctBody("BREAK_START", "2027-01-05T05:00:00Z", reasonText, 1)), http.StatusUnprocessableEntity, "")
	withBreak := e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)
	withBreak["break_id"] = unknownID
	wantStatus(t, e.correct(tok, rec, withBreak), http.StatusUnprocessableEntity, "")
	if e.correctionCount(rec) != 0 {
		t.Fatal("a refused correction was stored")
	}

	res := e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)) // 09:05 to 09:00
	wantStatus(t, res, http.StatusCreated, "")
	var d contract.ResponseAttendanceRecordDetail
	data(t, res, &d)
	if d.RowVersion != 2 || d.EffectiveInAt == nil || !time.Time(*d.EffectiveInAt).Equal(local(t, "2027-01-05 09:00:00")) || d.LateMinutes != 0 {
		t.Fatalf("detail = %+v, want version 2 and 0 late minutes", d)
	}
	var original *contract.AttendancePunchView
	for i := range d.Punches {
		if d.Punches[i].Kind == contract.AttendancePunchKindCLOCKIN {
			original = &d.Punches[i]
		}
	}
	if original == nil || time.Time(original.OriginalAt).Equal(time.Time(*d.EffectiveInAt)) {
		t.Fatalf("original %v and effective %v must differ (AC25)", original, d.EffectiveInAt)
	}
	if len(d.Corrections) != 1 || d.Corrections[0].Reason != reasonText || d.Corrections[0].Source != contract.AttendanceCorrectionSourceHR {
		t.Fatalf("corrections = %+v", d.Corrections)
	}
	// AC29: one activity line with the value before, the value after, and the reason.
	var email, desc string
	if err := e.pool.QueryRow(context.Background(), `SELECT email, description FROM logging_activities WHERE description LIKE 'Attendance correction%'`).Scan(&email, &desc); err != nil {
		t.Fatalf("activity line: %v", err)
	}
	if email != "acc@example.test" || !strings.Contains(desc, rec) || !strings.Contains(desc, "02:05:00") && !strings.Contains(desc, "09:05") || !strings.Contains(desc, reasonText[:10]) {
		t.Fatalf("activity = %q %q", email, desc)
	}

	// The out time must follow the in time, and then the record is complete.
	wantStatus(t, e.correct(tok, rec, e.correctBody("OUT", "2027-01-05T01:00:00Z", reasonText, 2)), http.StatusUnprocessableEntity, "")
	res = e.correct(tok, rec, e.correctBody("OUT", "2027-01-05T10:00:00Z", reasonText, 2))
	wantStatus(t, res, http.StatusCreated, "")
	data(t, res, &d)
	if d.DailyStatus != contract.AttendanceDailyStatusCOMPLETE || d.RowVersion != 3 {
		t.Fatalf("after the out time: %+v", d)
	}
	// A break must lie between the in and the out time.
	mustExec(t, e.pool, `INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, zone_result, idempotency_key, request_hash)
		VALUES ($1, $2, 'BREAK_START', '2027-01-05T05:00:00Z', 'NOT_CHECKED', $3::uuid, decode(repeat('aa', 32), 'hex'))`, rec, emp, newKey(7100))
	brk := queryString(t, e.pool, `INSERT INTO attendance_breaks (record_id, start_punch_id, effective_start_at, updated_at)
		SELECT $1, id, '2027-01-05T05:00:00Z', now() FROM attendance_punches WHERE idempotency_key = $2::uuid RETURNING id`, rec, newKey(7100))
	closeBreak := e.correctBody("BREAK_END", "2027-01-05T11:00:00Z", reasonText, 3) // after the out time
	closeBreak["break_id"] = brk
	wantStatus(t, e.correct(tok, rec, closeBreak), http.StatusUnprocessableEntity, "")
	closeBreak = e.correctBody("BREAK_END", "2027-01-05T05:30:00Z", reasonText, 3)
	closeBreak["break_id"] = brk
	res = e.correct(tok, rec, closeBreak)
	wantStatus(t, res, http.StatusCreated, "")
	data(t, res, &d)
	if d.BreakMinutes != 30 {
		t.Fatalf("break minutes = %d, want 30", d.BreakMinutes)
	}
}

// BR22, AB7, AB (IDOR): HR cannot correct the own record; another user can. A foreign record and a missing record give one 404.
func TestCorrectionOwnRecordAndScopeAC28(t *testing.T) {
	e := newEnv(t)
	boss := e.asEmployee() // the account "acc" is an employee
	other, _ := e.employee(e.company)
	foreign, _ := e.employee(e.other)
	own := e.sqlRecord(boss, e.location, workDay, 1)
	theirs := e.sqlRecord(other, e.location, workDay, 1)
	rForeign := e.sqlRecord(foreign, e.otherSite, workDay, 1)
	e.setNow(local(t, "2027-01-10 10:00:00"))

	tok := e.hrCorrectToken() // account "acc"
	wantStatus(t, e.correct(tok, own, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)), http.StatusForbidden, "")
	wantStatus(t, e.correct(tok, theirs, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)), http.StatusCreated, "")
	// Admin (another account) corrects the record of that HR.
	dbtest.SeedAccount(t, e.pool, "acc-admin", "ACTIVE", "role")
	admin := e.tokenOf("acc-admin", rbac.AttendanceRead, rbac.AttendanceCorrect, rbac.CompanyAccessAll)
	wantStatus(t, e.correct(admin, own, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)), http.StatusCreated, "")

	scoped := e.token(rbac.AttendanceRead, rbac.AttendanceCorrect) // no list, not a manager
	foreignRes := e.correct(scoped, rForeign, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1))
	missingRes := e.correct(scoped, unknownID, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1))
	wantStatus(t, foreignRes, http.StatusNotFound, "NOT_FOUND")
	wantStatus(t, missingRes, http.StatusNotFound, "NOT_FOUND")
	if stripRequestID(foreignRes.Body.String()) != stripRequestID(missingRes.Body.String()) {
		t.Fatal("the 404 bodies differ")
	}
	if e.correctionCount(rForeign) != 0 {
		t.Fatal("a refused correction was stored")
	}
}

// AC54, AB17, BR42: two parallel corrections with one row version give one winner and one STALE_VERSION.
func TestParallelCorrectionsAC54(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, t0 := range []string{"2027-01-05T02:00:00Z", "2027-01-05T02:01:00Z"} {
		body := e.correctBody("IN", t0, reasonText, 1)
		wg.Add(1)
		go func() { defer wg.Done(); codes <- e.correct(tok, rec, body).Code }()
	}
	wg.Wait()
	close(codes)
	ok, stale := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			ok++
		case http.StatusConflict:
			stale++
		default:
			t.Fatalf("status %d", c)
		}
	}
	if ok != 1 || stale != 1 || e.correctionCount(rec) != 1 || e.versionOf(rec) != 2 {
		t.Fatalf("ok = %d, stale = %d, corrections = %d, version = %d", ok, stale, e.correctionCount(rec), e.versionOf(rec))
	}
	res := e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:02:00Z", reasonText, 1))
	wantStatus(t, res, http.StatusConflict, "STALE_VERSION")
}

// S11: the same key and body returns the record again without a second correction. The same key with another body is 409.
func TestCorrectionIdempotency(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	body := e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)
	wantStatus(t, e.correct(tok, rec, body), http.StatusCreated, "")
	wantStatus(t, e.correct(tok, rec, body), http.StatusCreated, "")
	if e.correctionCount(rec) != 1 {
		t.Fatalf("corrections = %d, want 1", e.correctionCount(rec))
	}
	other := map[string]any{"target": "IN", "new_time": "2027-01-05T02:03:00Z", "reason": reasonText, "row_version": 1, "idempotency_key": body["idempotency_key"]}
	wantStatus(t, e.correct(tok, rec, other), http.StatusConflict, "IDEMPOTENCY_CONFLICT")
}

// AC82, BR15, BR20: a correction of the out time completes a closed record and resolves MISSING_CLOCK_OUT. An open break
// stays open (BREAK_OPEN) until a correction closes it.
func TestCorrectionOfAClosedRecordAC82(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	mustExec(t, e.pool, `UPDATE attendance_records SET close_reason = 'MISSING_CLOCK_OUT', daily_status = 'MISSING_CLOCK_OUT' WHERE id = $1`, rec)
	other := e.sqlRecord(emp, e.location, workDay, 2)
	e.sqlAnomaly(rec, "MISSING_CLOCK_OUT")
	e.sqlAnomaly(rec, "BREAK_OPEN")
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	otherBefore := e.versionOf(other)

	res := e.correct(tok, rec, e.correctBody("OUT", "2027-01-05T04:55:00Z", reasonText, e.versionOf(rec)))
	wantStatus(t, res, http.StatusCreated, "")
	var d contract.ResponseAttendanceRecordDetail
	data(t, res, &d)
	if d.DailyStatus != contract.AttendanceDailyStatusCOMPLETE || d.CloseReason != nil {
		t.Fatalf("record = %+v, want COMPLETE with no close reason", d)
	}
	open := map[string]bool{}
	for _, a := range d.Anomalies {
		open[string(a.Kind)] = a.ResolvedAt == nil
	}
	if open["MISSING_CLOCK_OUT"] || !open["BREAK_OPEN"] {
		t.Fatalf("anomalies = %v, want MISSING_CLOCK_OUT resolved and BREAK_OPEN open", open)
	}
	if e.versionOf(other) != otherBefore {
		t.Fatal("the other occurrence changed")
	}
}

// AC57, BR44: the 21st correction of one actor on one local day saves and notifies the holders of attendance:audit:read
// once. The 22nd sends no second notice.
func TestCorrectionAlertAC57(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-audit", nil, false)
	dbtest.SeedRole(t, e.pool, "role-audit", "div", "pos-audit", []string{rbac.AttendanceAuditRead})
	dbtest.SeedAccount(t, e.pool, "acc-audit", "ACTIVE", "role-audit")
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	notices := func() int {
		return queryInt(t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = 'acc-audit'`)
	}
	for i := 1; i <= 22; i++ {
		minute := 10 + i%40
		wantStatus(t, e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:"+twoDigits(minute)+":00Z", reasonText, e.versionOf(rec))), http.StatusCreated, "")
		switch {
		case i <= 20 && notices() != 0:
			t.Fatalf("correction %d: %d notices, want 0", i, notices())
		case i >= 21 && notices() != 1:
			t.Fatalf("correction %d: %d notices, want 1", i, notices())
		}
	}
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// AC56, BR43: the original time of a punch cannot change, and no route changes or deletes a correction.
func TestCorrectionsAreAppendOnlyAC56(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	punch := e.sqlPunch(rec, emp, "CLOCK_IN", "")
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	wantStatus(t, e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)), http.StatusCreated, "")
	if _, err := e.pool.Exec(context.Background(), `UPDATE attendance_punches SET server_at = now() WHERE id = $1`, punch); err == nil {
		t.Fatal("the original time of a punch was updated")
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE attendance_corrections SET reason = 'changed reason text' WHERE record_id = $1`, rec); err == nil {
		t.Fatal("a correction row was updated")
	}
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM attendance_corrections WHERE record_id = $1`, rec); err == nil {
		t.Fatal("a correction row was deleted")
	}
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		res := e.do(m, apiBase+"/records/"+rec+"/corrections/"+unknownID, tok, nil)
		if res.Code != http.StatusNotFound && res.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s on a correction = %d, want 404 or 405", m, res.Code)
		}
	}
}

// BR20, BR22: HR sets an absence. It creates the record from the planned work, refuses a day with a punch, the own record,
// and a second absence.
func TestAbsenceRules(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.setNow(local(t, "2027-01-10 10:00:00"))
	emp, _ := e.employee(e.company)
	tok := e.hrCorrectToken()
	post := func(employee, date string, occ int, tokn string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, apiBase+"/absences", tokn, map[string]any{
			"employee_id": employee, "work_date": date, "occurrence_no": occ, "reason": reasonText, "idempotency_key": e.key9(),
		})
	}
	res := post(emp, workDay, 1, tok)
	wantStatus(t, res, http.StatusCreated, "")
	var d contract.ResponseAttendanceRecordDetail
	data(t, res, &d)
	if d.DailyStatus != contract.AttendanceDailyStatusABSENT || len(d.Corrections) != 1 || d.Corrections[0].Target != contract.AttendanceCorrectionTargetABSENCE {
		t.Fatalf("detail = %+v", d)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance absence%'`); n != 1 {
		t.Fatalf("absence activity lines = %d, want 1", n)
	}
	wantStatus(t, post(emp, workDay, 1, tok), http.StatusConflict, "")                 // already absent
	wantStatus(t, post(emp, "2027-01-06", 1, tok), http.StatusUnprocessableEntity, "") // no planned work that day
	wantStatus(t, post(emp, workDay, 2, tok), http.StatusUnprocessableEntity, "")      // no such period
	wantStatus(t, post(unknownID, workDay, 1, tok), http.StatusNotFound, "NOT_FOUND")

	other, _ := e.employee(e.company)
	rec := e.sqlRecord(other, e.location, workDay, 1) // a record with a Clock In
	_ = rec
	wantStatus(t, post(other, workDay, 1, tok), http.StatusConflict, "")

	boss := e.asEmployee()
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	wantStatus(t, post(boss, workDay, 1, tok), http.StatusForbidden, "") // the own absence
}

// AC30, AC77, BR23: the applier writes a correction with the source REQUEST inside the approval transaction. After the
// deadline it refuses, and a rollback leaves nothing.
func TestApplierAC30AndAC77(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	e.setNow(local(t, "2027-01-12 10:00:00"))
	// The approval runs for the approver: the request user is in the context, and the activity writer needs it (S02).
	ctx := auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test"})
	applier := attendance.NewApplier(e.deps, e.services)
	out := local(t, "2027-01-05 17:35:00")
	in := attendanceports.ApplyInput{
		EmployeeID: emp, WorkDate: day(workDay), OccurrenceNo: 1, Kind: attendanceports.RequestForgotClockOut, NewOut: &out,
		Reason: "Lupa absen pulang, disetujui Atasan", RequestID: "req-1", ActorAccountID: "acc",
	}

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id, err := applier.ApplyRequest(ctx, tx, in)
	if err != nil || id == "" {
		t.Fatalf("apply = %q, %v", id, err)
	}
	if err := tx.Rollback(ctx); err != nil { // the approval fails after the apply: nothing stays
		t.Fatal(err)
	}
	if e.correctionCount(rec) != 0 {
		t.Fatal("a rolled back approval left a correction")
	}

	tx, _ = e.pool.Begin(ctx)
	if _, err := applier.ApplyRequest(ctx, tx, in); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	row := struct{ source, kind, requestID, out string }{}
	if err := e.pool.QueryRow(ctx, `SELECT c.source::text, c.request_kind::text, c.request_id, to_char(r.effective_out_at AT TIME ZONE 'Asia/Jakarta', 'HH24:MI')
		FROM attendance_corrections c JOIN attendance_records r ON r.id = c.record_id WHERE c.record_id = $1`, rec).Scan(&row.source, &row.kind, &row.requestID, &row.out); err != nil {
		t.Fatal(err)
	}
	if row.source != "REQUEST" || row.kind != "FORGOT_CLOCK_OUT" || row.requestID != "req-1" || row.out != "17:35" {
		t.Fatalf("correction = %+v", row)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punches WHERE record_id = $1 AND kind = 'CLOCK_OUT'`, rec); n != 0 {
		t.Fatal("the original out time must stay empty (AC30)")
	}

	// AC77: 7 days after 2027-01-05 is 2027-01-12 (accepted). 2027-01-13 is refused.
	e.setNow(local(t, "2027-01-13 10:00:00"))
	tx, _ = e.pool.Begin(ctx)
	_, err = applier.ApplyRequest(ctx, tx, in)
	_ = tx.Rollback(ctx)
	wantCode(t, err, "DEADLINE_PASSED")
}

// BR44, A14: the report counts the corrections for each actor and month with the kinds. It needs `attendance:audit:read`.
func TestCorrectionReport(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	e.setNow(local(t, "2027-01-10 10:00:00"))
	tok := e.hrCorrectToken()
	wantStatus(t, e.correct(tok, rec, e.correctBody("IN", "2027-01-05T02:00:00Z", reasonText, 1)), http.StatusCreated, "")
	wantStatus(t, e.correct(tok, rec, e.correctBody("OUT", "2027-01-05T10:00:00Z", reasonText, 2)), http.StatusCreated, "")

	audit := e.token(rbac.AttendanceRead, rbac.AttendanceAuditRead, rbac.CompanyAccessAll)
	res := e.do(http.MethodGet, apiBase+"/reports/corrections?month=2027-01", audit, nil)
	wantStatus(t, res, http.StatusOK, "")
	var rep contract.ResponseAttendanceCorrectionReport
	data(t, res, &rep)
	if rep.Total != 1 || len(rep.Items) != 1 || rep.Items[0].Count != 2 || rep.Items[0].ActorAccountId != "acc" || rep.Items[0].Month != "2027-01" || len(rep.Items[0].Kinds) != 2 {
		t.Fatalf("report = %+v", rep)
	}
	data(t, e.do(http.MethodGet, apiBase+"/reports/corrections?month=2026-12", audit, nil), &rep)
	if rep.Total != 0 {
		t.Fatalf("december = %+v", rep)
	}
}
