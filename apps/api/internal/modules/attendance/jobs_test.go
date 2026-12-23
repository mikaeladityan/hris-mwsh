package attendance_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (e *env) recordStatus(record string) string {
	return queryString(e.t, e.pool, `SELECT daily_status::text FROM attendance_records WHERE id = $1`, record)
}

func (e *env) openAnomalies(record string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM attendance_anomalies WHERE record_id = $1 AND resolved_at IS NULL`, record)
}

// AC22, BR19: after the cut-off a record with a Clock In and no Clock Out is MISSING_CLOCK_OUT. A second run gives the same
// result. A complete record stays complete (a rebuild equals the stored status).
func TestStatusRebuildAC22(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	open := e.sqlRecord(emp, e.location, workDay, 1) // planned 09:00 to 17:00, in at 09:05, no out
	other, _ := e.employee(e.company)
	done := e.sqlRecord(other, e.location, workDay, 1)
	mustExec(t, e.pool, `UPDATE attendance_records SET effective_out_at = ('2027-01-05'::date + time '17:01') AT TIME ZONE 'Asia/Jakarta', daily_status = 'COMPLETE' WHERE id = $1`, done)
	svc := e.svc()
	ctx := context.Background()

	e.setNow(local(t, "2027-01-06 04:59:00")) // the cut-off is 17:00 plus 12 hours: 05:00
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(open); got != "IN_PROGRESS" || e.openKind(open, "MISSING_CLOCK_OUT") != 0 {
		t.Fatalf("before the cut-off: status %s, MISSING_CLOCK_OUT rows %d", got, e.openKind(open, "MISSING_CLOCK_OUT"))
	}
	e.setNow(local(t, "2027-01-06 05:00:01"))
	for run := 1; run <= 2; run++ {
		if _, err := svc.RebuildStatus(ctx); err != nil {
			t.Fatal(err)
		}
		if got := e.recordStatus(open); got != "MISSING_CLOCK_OUT" {
			t.Fatalf("run %d: status = %s, want MISSING_CLOCK_OUT", run, got)
		}
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_anomalies WHERE record_id = $1 AND kind = 'MISSING_CLOCK_OUT' AND resolved_at IS NULL`, open); n != 1 {
			t.Fatalf("run %d: MISSING_CLOCK_OUT rows = %d, want 1", run, n)
		}
		if got := e.recordStatus(done); got != "COMPLETE" {
			t.Fatalf("run %d: the complete record became %s", run, got)
		}
	}
	// The job leaves a correction untouched: after HR sets the out time, the anomaly is resolved and a rebuild keeps it so.
	hr := e.hrCorrectToken()
	wantStatus(t, e.correct(hr, open, e.correctBody("OUT", "2027-01-05T10:00:00Z", reasonText, e.versionOf(open))), http.StatusCreated, "")
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(open); got != "COMPLETE" || e.openKind(open, "MISSING_CLOCK_OUT") != 0 || e.openKind(open, "OPEN_PAST_END") != 0 {
		t.Fatalf("after the correction: status %s, MISSING_CLOCK_OUT rows %d, OPEN_PAST_END rows %d", got, e.openKind(open, "MISSING_CLOCK_OUT"), e.openKind(open, "OPEN_PAST_END"))
	}
}

func (e *env) openKind(record, kind string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM attendance_anomalies WHERE record_id = $1 AND kind = $2::attendance_anomaly_kind AND resolved_at IS NULL`, record, kind)
}

// AC23, BR20: a planned day with no Clock In gets a record and the anomaly NOT_CLOCKED_IN after the grace. At the limit it
// does not. The Atasan in scope reads it in the queue.
func TestStatusRebuildMakesNotClockedInAC23(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	w := e.worker()
	svc := e.svc()
	ctx := context.Background()

	e.setNow(local(t, "2027-01-05 10:00:00"))
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_anomalies`); n != 0 {
		t.Fatalf("at 10:00 the queue has %d rows, want 0", n)
	}
	e.setNow(local(t, "2027-01-05 10:01:00"))
	for i := 0; i < 2; i++ { // twice: one record, one anomaly
		if _, err := svc.RebuildStatus(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1`, w.emp); n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}
	rec := queryString(t, e.pool, `SELECT id FROM attendance_records WHERE employee_id = $1`, w.emp)
	if e.recordStatus(rec) != "NOT_CLOCKED_IN" {
		t.Fatalf("status = %s", e.recordStatus(rec))
	}
	res := e.do(http.MethodGet, apiBase+"/anomalies", e.readToken(), nil)
	wantStatus(t, res, http.StatusOK, "")
	var an contract.ResponseAttendanceAnomalyList
	data(t, res, &an)
	if an.Total != 1 || an.Items[0].Kind != contract.AttendanceAnomalyKindNOTCLOCKEDIN || an.Items[0].RecordId != rec {
		t.Fatalf("queue = %+v", an)
	}
	// A Clock In later still works on the record that the job made.
	e.setNow(local(t, "2027-01-05 10:05:00"))
	e.geofence(insideLat, insideLng, 100)
	in := e.mustIn(withNote(e.newPunch(w)))
	if in.RecordID != rec {
		t.Fatalf("the Clock In used record %s, want the record of the job %s", in.RecordID, rec)
	}
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if e.openAnomalies(rec) != 1 { // LATE replaced NOT_CLOCKED_IN
		t.Fatalf("anomalies after the Clock In = %d, want only LATE", e.openAnomalies(rec))
	}
}

// ARC decision on AC23: the grace is the Settings key attendance.anomaly.not_clocked_in_after_minutes, not a constant.
// With 30 minutes, a 09:00 start gives nothing at 09:30:00 and NOT_CLOCKED_IN at 09:31:00.
func TestNotClockedInGraceIsASettingAC23(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.anomaly.not_clocked_in_after_minutes", "30")
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.worker()
	svc := e.svc()
	ctx := context.Background()
	count := func() int {
		return queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_anomalies WHERE kind = 'NOT_CLOCKED_IN'`)
	}

	e.setNow(local(t, "2027-01-05 09:30:00"))
	if _, err := svc.RebuildStatus(ctx); err != nil || count() != 0 {
		t.Fatalf("at start+30 anomalies = %d, err = %v, want 0", count(), err)
	}
	e.setNow(local(t, "2027-01-05 09:31:00"))
	if _, err := svc.RebuildStatus(ctx); err != nil || count() != 1 {
		t.Fatalf("at start+31 anomalies = %d, err = %v, want 1", count(), err)
	}
}

// BR25, AC34, AC35: the selfie object and the GPS go six months after the work date, unless an open request names the punch.
// The times and flags stay.
func TestEvidenceRetentionAC34AndAC35(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, "2026-06-29", 1)
	punch := e.sqlPunch(rec, emp, "CLOCK_IN", "NEW_DEVICE")
	key := queryString(t, e.pool, `SELECT selfie_key FROM attendance_punch_evidence WHERE punch_id = $1`, punch)
	e.storage.objects[key] = []byte("selfie")
	svc := e.svc()
	ctx := context.Background()
	evidence := func() int {
		return queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punch_evidence WHERE punch_id = $1`, punch)
	}

	e.setNow(local(t, "2026-12-29 03:00:00"))
	if _, err := svc.RetainEvidence(ctx); err != nil {
		t.Fatal(err)
	}
	if evidence() != 1 || e.storage.count() != 1 {
		t.Fatal("the evidence went one day early")
	}

	e.openReqs.set(punch, true)
	e.setNow(local(t, "2026-12-30 03:00:00"))
	if _, err := svc.RetainEvidence(ctx); err != nil {
		t.Fatal(err)
	}
	if evidence() != 1 || e.storage.count() != 1 {
		t.Fatal("AC35: the evidence of a punch with an open request was deleted")
	}

	e.openReqs.set(punch, false) // the request is decided
	res, err := svc.RetainEvidence(ctx)
	if err != nil || res.Punches != 1 {
		t.Fatalf("result = %+v, err = %v, want one punch", res, err)
	}
	if evidence() != 0 || e.storage.count() != 0 {
		t.Fatalf("evidence rows = %d, objects = %d, want 0 and 0", evidence(), e.storage.count())
	}
	row := struct {
		removed bool
		flags   string
		in      string
	}{}
	if err := e.pool.QueryRow(ctx, `SELECT p.evidence_removed_at IS NOT NULL, array_to_string(p.flags, ','), to_char(r.effective_in_at AT TIME ZONE 'Asia/Jakarta', 'HH24:MI')
		FROM attendance_punches p JOIN attendance_records r ON r.id = p.record_id WHERE p.id = $1`, punch).Scan(&row.removed, &row.flags, &row.in); err != nil {
		t.Fatal(err)
	}
	if !row.removed || row.flags != "NEW_DEVICE" || row.in != "09:05" {
		t.Fatalf("punch after the run = %+v: the times and the flags must stay", row)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance evidence retention%'`); n != 1 {
		t.Fatalf("retention activity lines = %d, want 1 (BR25)", n)
	}
	// A second run finds nothing.
	if res, err := svc.RetainEvidence(ctx); err != nil || res.Punches != 0 {
		t.Fatalf("second run = %+v, %v", res, err)
	}
}

// AC55, BR42, AB18: a correction and the retention job run in parallel 30 times. No correction fails, and the evidence of a
// punch with an open request stays.
func TestCorrectionAndRetentionInParallelAC55(t *testing.T) {
	e := newEnv(t)
	e.setNow(local(t, "2026-12-30 03:00:00"))
	hr := e.hrCorrectToken()
	svc := e.svc()
	ctx := context.Background()
	for i := 0; i < 30; i++ {
		emp, _ := e.employee(e.company)
		rec := e.sqlRecord(emp, e.location, "2026-06-20", 1)
		punch := e.sqlPunch(rec, emp, "CLOCK_IN", "")
		hasRequest := i%2 == 0
		e.openReqs.set(punch, hasRequest)
		body := e.correctBody("IN", "2026-06-20T02:00:00Z", reasonText, e.versionOf(rec))
		var code int
		var runErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); code = e.correct(hr, rec, body).Code }()
		go func() { defer wg.Done(); _, runErr = svc.RetainEvidence(ctx) }()
		wg.Wait()
		if runErr != nil || code != http.StatusCreated {
			t.Fatalf("run %d: correction = %d, job error = %v", i, code, runErr)
		}
		if _, err := svc.RetainEvidence(ctx); err != nil { // a second run settles what the first one skipped
			t.Fatal(err)
		}
		left := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punch_evidence WHERE punch_id = $1`, punch)
		if hasRequest && left != 1 || !hasRequest && left != 0 {
			t.Fatalf("run %d: evidence rows = %d with open request = %v", i, left, hasRequest)
		}
	}
}

// BR25: the job failed on the last attempt, so the holders of attendance:correct get one notice.
func TestRetentionFailureAlert(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-corr", nil, false)
	dbtest.SeedRole(t, e.pool, "role-corr", "div", "pos-corr", []string{rbac.AttendanceCorrect})
	dbtest.SeedAccount(t, e.pool, "acc-corr", "ACTIVE", "role-corr")
	if err := e.svc().NotifyRetentionFailure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = 'acc-corr'`); n != 1 {
		t.Fatalf("notices = %d, want 1", n)
	}
}

// BR41, AC64: attempt rows older than 90 days go. A row of 89 days stays.
func TestAttemptsCleanupAC64(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	e.setNow(time.Date(2027, 1, 10, 3, 0, 0, 0, time.UTC))
	for _, age := range []time.Duration{91 * 24 * time.Hour, 90*24*time.Hour + time.Hour, 89 * 24 * time.Hour, time.Hour} {
		mustExec(t, e.pool, `INSERT INTO attendance_attempts (employee_id, reason, created_at) VALUES ($1, 'LOW_ACCURACY', $2)`, emp, e.clock().Add(-age))
	}
	n, err := e.svc().CleanupAttempts(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("deleted = %d, err = %v, want 2", n, err)
	}
	if left := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_attempts`); left != 2 {
		t.Fatalf("rows left = %d, want 2", left)
	}
}
