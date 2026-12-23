package attendance_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ── seeds ────────────────────────────────────────────────────────────────────

// sqlRecord inserts a record of the employee on the date, with the Clock In at the planned start.
func (e *env) sqlRecord(emp, location, date string, occurrence int) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, daily_status, effective_in_at, late_minutes, updated_at)
		SELECT $1, $3::date, $4, $2, 'WFO', l.time_zone, ($3::date + time '09:00') AT TIME ZONE l.time_zone, ($3::date + time '17:00') AT TIME ZONE l.time_zone,
		       'IN_PROGRESS', ($3::date + time '09:05') AT TIME ZONE l.time_zone, 5, now()
		FROM locations l WHERE l.id = $2 RETURNING id`, emp, location, date, occurrence)
}

// sqlPunch inserts a punch of the record, with an evidence row for a Clock In or a Clock Out.
func (e *env) sqlPunch(record, emp, kind, flags string) string {
	e.t.Helper()
	e.seq++
	id := queryString(e.t, e.pool, `INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, zone_result, flags, idempotency_key, request_hash)
		VALUES ($1, $2, $3::attendance_punch_kind, '2027-01-05T02:05:00Z', CASE WHEN $3 IN ('CLOCK_IN', 'CLOCK_OUT') THEN 'IN_ZONE' ELSE 'NOT_CHECKED' END::attendance_zone_result, COALESCE(string_to_array(NULLIF($4, ''), ','), '{}'), $5::uuid, decode(repeat('cd', 32), 'hex')) RETURNING id`,
		record, emp, kind, flags, newKey(5000+e.seq))
	if kind == "CLOCK_IN" || kind == "CLOCK_OUT" {
		mustExec(e.t, e.pool, `INSERT INTO attendance_punch_evidence (punch_id, selfie_key, latitude, longitude, position_at)
			VALUES ($1, $2, -6.2, 106.816666, '2027-01-05T02:05:00Z')`, id, fmt.Sprintf("attendance/selfies/test-%d.jpg", e.seq))
	}
	return id
}

func (e *env) sqlAnomaly(record, kind string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO attendance_anomalies (record_id, kind, since, updated_at) VALUES ($1, $2::attendance_anomaly_kind, '2027-01-05T03:01:00Z', now()) RETURNING id`, record, kind)
}

// division and manager data: an assignment of the employee under a division with a manager, valid from 2026-01-01.
func (e *env) assign(emp, division string, manager *string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type') ON CONFLICT DO NOTHING`)
	typ := queryString(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('employee_type', 'ATT_ET', 'ATT_ET', true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
	assignType := queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	arrangement := queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)
	mustExec(e.t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id, employee_type_id,
			work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, $3, 'pos', $4, $5, $6, $7, 1, daterange('2026-01-01', NULL), 'acc', 'HR Tester', now())`,
		emp, assignType, division, e.location, typ, arrangement, manager)
}

// asEmployee makes the seeded account "acc" an employee of the company, so a token of "acc" has a team.
func (e *env) asEmployee() string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('ATT202601019999', $1, 'acc', 'ACTIVE', 'Atasan Uji', '2026-01-01', now()) RETURNING id`, e.company)
}

func (e *env) readToken() string { return e.token(rbac.AttendanceRead, rbac.CompanyAccessAll) }
func (e *env) evidenceToken() string {
	return e.token(rbac.AttendanceRead, rbac.AttendanceEvidenceRead, rbac.CompanyAccessAll)
}

const records = "/records"

func (e *env) list(path, token string) (contract.ResponseAttendanceRecordList, int) {
	e.t.Helper()
	rec := e.do(http.MethodGet, apiBase+path, token, nil)
	var out contract.ResponseAttendanceRecordList
	if rec.Code == http.StatusOK {
		data(e.t, rec, &out)
	}
	return out, rec.Code
}

// ── tests ────────────────────────────────────────────────────────────────────

// S01: every HR read route answers 401 with no token and 403 without its key. Evidence needs its own key (AC61).
func TestRecordRoutesAnswer401And403(t *testing.T) {
	e := newEnv(t)
	routes := []struct{ path, key string }{
		{records, rbac.AttendanceRead}, {records + "/" + unknownID, rbac.AttendanceRead}, {records + "/" + unknownID + "/evidence", rbac.AttendanceEvidenceRead},
		{"/anomalies", rbac.AttendanceRead}, {"/lookups/employees", rbac.AttendanceRead},
	}
	other := e.token(rbac.AttendanceGeofenceManage, rbac.CompanyAccessAll) // a real key, but not the one of the route
	correctOnly := e.token(rbac.AttendanceCorrect, rbac.AttendanceRead, rbac.CompanyAccessAll)
	for _, r := range routes {
		wantStatus(t, e.do(http.MethodGet, apiBase+r.path, "", nil), http.StatusUnauthorized, "")
		wantStatus(t, e.do(http.MethodGet, apiBase+r.path, other, nil), http.StatusForbidden, "")
	}
	// AC61: HR with `attendance:correct` and `attendance:read` but not `attendance:evidence:read` gets 403 on evidence.
	wantStatus(t, e.do(http.MethodGet, apiBase+records+"/"+unknownID+"/evidence", correctOnly, nil), http.StatusForbidden, "")
}

// BR28, BR35: the list shows the rows in scope with the time zone of the work location, paged, filtered, and sorted.
func TestRecordListScopeFiltersAndPaging(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.other)
	ra := e.sqlRecord(a, e.location, "2027-01-05", 1)
	e.sqlRecord(a, e.location, "2027-01-06", 1)
	rb := e.sqlRecord(b, e.otherSite, "2027-01-05", 1)
	e.sqlAnomaly(ra, "LATE")
	e.sqlAnomaly(ra, "BREAK_OVER")
	e.setNow(local(t, "2027-01-10 10:00:00"))

	hr := e.readToken()
	out, code := e.list(records+"?month=2027-01", hr)
	if code != http.StatusOK || out.Total != 3 || len(out.Items) != 3 {
		t.Fatalf("all-company list = %d rows, code %d", out.Total, code)
	}
	if first := out.Items[0]; first.WorkDate.Format("2006-01-02") != "2027-01-06" {
		t.Fatalf("default sort is work_date desc, first = %v", first.WorkDate)
	}
	for _, it := range out.Items {
		want := map[string]string{ra: "Asia/Jakarta", rb: "Asia/Makassar"}[it.Id]
		if want != "" && (it.TimeZone == nil || *it.TimeZone != want) {
			t.Fatalf("row %s time zone = %v, want %s", it.Id, it.TimeZone, want)
		}
		if it.Id == ra && len(it.Anomalies) != 2 {
			t.Fatalf("anomalies of %s = %v", it.Id, it.Anomalies)
		}
	}
	if len(out.Query) == 0 {
		t.Fatal("the answer must echo the query")
	}

	scoped := e.token(rbac.AttendanceRead) // no access list and no team: nothing
	if out, _ := e.list(records+"?month=2027-01", scoped); out.Total != 0 {
		t.Fatalf("an empty scope saw %d rows", out.Total)
	}
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	if out, _ := e.list(records+"?month=2027-01", scoped); out.Total != 2 {
		t.Fatalf("the access list of company A saw %d rows, want 2", out.Total)
	}

	q := func(s string) int { o, _ := e.list(records+"?month=2027-01&"+s, hr); return o.Total }
	if n := q("employee_id=" + a); n != 2 {
		t.Fatalf("employee filter = %d", n)
	}
	if n := q("location_id=" + e.otherSite); n != 1 {
		t.Fatalf("location filter = %d", n)
	}
	if n := q("work_mode=WFA"); n != 0 {
		t.Fatalf("work mode filter = %d", n)
	}
	if o, _ := e.list(records+"?month=2027-01&take=1&page=2&sortBy=employee_number&sortOrder=asc", hr); len(o.Items) != 1 || o.Total != 3 || o.Page != 2 {
		t.Fatalf("paging = %+v", o)
	}
	if o, _ := e.list(records+"?month=2026-12", hr); o.Total != 0 {
		t.Fatalf("december = %d", o.Total)
	}
	const assign = "00000000-0000-4000-8000-0000000000d1" // the division id is a GUID in the query
	dbtest.SeedDivision(t, e.pool, assign, "")
	e.assign(a, assign, nil)
	if n := q("division_id=" + assign); n != 2 {
		t.Fatalf("division filter = %d, want 2 (the rows of the employee with that division)", n)
	}
	if _, code := e.list(records+"?month=2027-13", hr); code != http.StatusUnprocessableEntity {
		t.Fatalf("a bad month answers %d", code)
	}
}

// AC39, BR28: 2,000 matching rows show, 2,001 give 422 FILTER_TOO_BROAD.
func TestRecordListCapAC39(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
		SELECT 'ATT20260101' || lpad(g::text, 4, '0'), $1, 'CANCELLED', 'Bulk ' || g, '2026-01-01', now() FROM generate_series(1, 30) g`, e.company)
	mustExec(t, e.pool, `INSERT INTO attendance_records (employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		SELECT e.id, d::date, o, $1, 'WFO', 'Asia/Jakarta', d + time '02:00', d + time '10:00', now()
		FROM employees e, generate_series('2027-01-01'::date, '2027-01-31', '1 day') d, generate_series(1, 3) o
		WHERE e.full_name LIKE 'Bulk %' ORDER BY e.id, d, o LIMIT 2001`, e.location)
	e.setNow(local(t, "2027-01-31 10:00:00"))
	hr := e.readToken()
	rec := e.do(http.MethodGet, apiBase+records+"?month=2027-01", hr, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "FILTER_TOO_BROAD")
	mustExec(t, e.pool, `DELETE FROM attendance_records WHERE id = (SELECT id FROM attendance_records ORDER BY id LIMIT 1)`)
	out, code := e.list(records+"?month=2027-01", hr)
	if code != http.StatusOK || out.Total != 2000 {
		t.Fatalf("code = %d, total = %d, want 200 with 2000", code, out.Total)
	}
}

// BR27, BR35, AC62, AB4: the Atasan scope is the manager chain. A foreign record and a missing record give one 404 body.
func TestManagerScopeAC37AndAC62(t *testing.T) {
	e := newEnv(t)
	boss := e.asEmployee()
	e.assign(boss, "div", nil)
	mid, _ := e.employee(e.company)
	leaf, _ := e.employee(e.company)
	ragel, _ := e.employee(e.company)
	e.assign(mid, "div", &boss)
	e.assign(leaf, "div", &mid) // a report of a report is in the chain
	e.assign(ragel, "div", nil)
	rMid := e.sqlRecord(mid, e.location, "2027-01-05", 1)
	rLeaf := e.sqlRecord(leaf, e.location, "2027-01-05", 1)
	rRagel := e.sqlRecord(ragel, e.location, "2027-01-05", 1)
	e.sqlPunch(rRagel, ragel, "CLOCK_IN", "")
	e.setNow(local(t, "2027-01-10 10:00:00"))

	atasan := e.token(rbac.AttendanceRead, rbac.AttendanceEvidenceRead) // no company access list
	out, _ := e.list(records+"?month=2027-01", atasan)
	ids := map[string]bool{}
	for _, it := range out.Items {
		ids[it.Id] = true
	}
	if len(out.Items) != 2 || !ids[rMid] || !ids[rLeaf] || ids[rRagel] {
		t.Fatalf("the Atasan saw %v, want the two records of the team", ids)
	}
	wantStatus(t, e.do(http.MethodGet, apiBase+records+"/"+rLeaf, atasan, nil), http.StatusOK, "")

	foreign := e.do(http.MethodGet, apiBase+records+"/"+rRagel, atasan, nil)
	missing := e.do(http.MethodGet, apiBase+records+"/"+unknownID, atasan, nil)
	wantStatus(t, foreign, http.StatusNotFound, "NOT_FOUND")
	wantStatus(t, missing, http.StatusNotFound, "NOT_FOUND")
	if stripRequestID(foreign.Body.String()) != stripRequestID(missing.Body.String()) {
		t.Fatalf("AC62: the 404 bodies differ: %s | %s", foreign.Body.String(), missing.Body.String())
	}
	// AC37: the evidence of Ragel is a 404 for the Atasan, and no activity line is written.
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`)
	wantStatus(t, e.do(http.MethodGet, apiBase+records+"/"+rRagel+"/evidence", atasan, nil), http.StatusNotFound, "NOT_FOUND")
	if queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`) != before {
		t.Fatal("a refused evidence opening wrote an activity line")
	}
	// The lookup and the anomaly list follow the same scope.
	e.sqlAnomaly(rLeaf, "LATE")
	e.sqlAnomaly(rRagel, "LATE")
	rec := e.do(http.MethodGet, apiBase+"/anomalies", atasan, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var an contract.ResponseAttendanceAnomalyList
	data(t, rec, &an)
	if an.Total != 1 || an.Items[0].RecordId != rLeaf {
		t.Fatalf("the Atasan anomalies = %+v", an)
	}
	rec = e.do(http.MethodGet, apiBase+"/lookups/employees", atasan, nil)
	var lk contract.ResponseAttendanceEmployeeLookup
	data(t, rec, &lk)
	if len(lk.Items) != 2 {
		t.Fatalf("the Atasan lookup saw %d employees, want the 2 of the team", len(lk.Items))
	}
}

// BR27, AC37: HR with the evidence key reads the selfie URLs with a 60 s life and writes one activity line with the
// actor and the record id. A removed selfie gives removed true.
func TestRecordEvidenceAC37(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, "2027-01-05", 1)
	in := e.sqlPunch(rec, emp, "CLOCK_IN", "")
	e.sqlPunch(rec, emp, "BREAK_START", "")
	e.setNow(local(t, "2027-01-05 10:00:00"))
	tok := e.evidenceToken()

	res := e.do(http.MethodGet, apiBase+records+"/"+rec+"/evidence", tok, nil)
	wantStatus(t, res, http.StatusOK, "")
	var ev contract.ResponseAttendanceEvidence
	data(t, res, &ev)
	if len(ev.Items) != 1 || ev.Removed || ev.Items[0].PunchId != in || !strings.HasPrefix(ev.Items[0].SelfieUrl, "https://") {
		t.Fatalf("evidence = %+v", ev)
	}
	e.storage.mu.Lock()
	ttl := e.storage.ttls[len(e.storage.ttls)-1]
	e.storage.mu.Unlock()
	if ttl != 60*time.Second {
		t.Fatalf("presigned life = %v, want 60 s", ttl)
	}
	var email, description string
	if err := e.pool.QueryRow(t.Context(), `SELECT email, description FROM logging_activities WHERE description LIKE 'Attendance evidence opened%'`).Scan(&email, &description); err != nil {
		t.Fatalf("activity line: %v", err)
	}
	if email != "acc@example.test" || !strings.Contains(description, rec) {
		t.Fatalf("activity line = %q %q, want the actor and the record id", email, description)
	}

	mustExec(t, e.pool, `DELETE FROM attendance_punch_evidence`)
	mustExec(t, e.pool, `UPDATE attendance_punches SET evidence_removed_at = now() WHERE kind = 'CLOCK_IN'`)
	res = e.do(http.MethodGet, apiBase+records+"/"+rec+"/evidence", tok, nil)
	data(t, res, &ev)
	if !ev.Removed || len(ev.Items) != 0 {
		t.Fatalf("removed evidence = %+v", ev)
	}
	// Another company, with only an access list of the first: 404.
	other, _ := e.employee(e.other)
	rOther := e.sqlRecord(other, e.otherSite, "2027-01-05", 1)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	scoped := e.token(rbac.AttendanceRead, rbac.AttendanceEvidenceRead)
	wantStatus(t, e.do(http.MethodGet, apiBase+records+"/"+rOther+"/evidence", scoped, nil), http.StatusNotFound, "NOT_FOUND")
	wantStatus(t, e.do(http.MethodGet, apiBase+records+"/"+rOther, scoped, nil), http.StatusNotFound, "NOT_FOUND")
}

// QA Q3, BR41: a refusal before local midnight for an early shift (work date: the next day) counts for the record of that
// work date. The attempt row keeps the work date of the occurrence that the punch targeted.
func TestRefusedAttemptCountFollowsTheWorkDateQ3(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.clock_in.window_before_minutes", "180")
	e.plan("2027-01-06", "WFO", [2]string{"2027-01-06 00:30:00", "2027-01-06 08:30:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 23:00:00"))
	low := e.newPunch(w)
	low.accuracy = 51
	wantStatus(t, e.clockIn(low), http.StatusUnprocessableEntity, "LOW_ACCURACY")
	e.setNow(local(t, "2027-01-06 00:40:00"))
	in := e.mustIn(withNote(e.newPunch(w)))

	res := e.do(http.MethodGet, apiBase+records+"/"+in.RecordID, e.readToken(), nil)
	wantStatus(t, res, http.StatusOK, "")
	var d contract.ResponseAttendanceRecordDetail
	data(t, res, &d)
	if d.RefusedAttempts != 1 {
		t.Fatalf("refused attempts = %d, want 1 (the refusal of 23:00 the day before)", d.RefusedAttempts)
	}
}

// BR20, BR22, BR41: the detail holds punches with flags, breaks, corrections, anomalies, the row version, the refused
// attempts of the day, and own_record.
func TestRecordDetail(t *testing.T) {
	e := newEnv(t)
	emp, acc := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, "2027-01-05", 1)
	in := e.sqlPunch(rec, emp, "CLOCK_IN", "NEW_DEVICE,OUT_OF_ZONE")
	bs := e.sqlPunch(rec, emp, "BREAK_START", "")
	be := e.sqlPunch(rec, emp, "BREAK_END", "")
	mustExec(t, e.pool, `INSERT INTO attendance_breaks (record_id, start_punch_id, end_punch_id, effective_start_at, effective_end_at, updated_at)
		VALUES ($1, $2, $3, '2027-01-05T05:00:00Z', '2027-01-05T05:30:00Z', now())`, rec, bs, be)
	mustExec(t, e.pool, `INSERT INTO attendance_corrections (record_id, target, value_before, value_after, reason, actor_account_id, source, idempotency_key, request_hash, row_version_before)
		VALUES ($1, 'IN', '2027-01-05T02:05:00Z', '2027-01-05T02:00:00Z', 'Lupa absen, terbukti dari CCTV', 'acc', 'HR', $2::uuid, decode(repeat('ef', 32), 'hex'), 1)`, rec, newKey(7001))
	e.sqlAnomaly(rec, "OUT_OF_ZONE")
	for i := 0; i < 4; i++ {
		mustExec(t, e.pool, `INSERT INTO attendance_attempts (employee_id, reason, created_at) VALUES ($1, 'LOW_ACCURACY', '2027-01-05T03:00:00Z')`, emp)
	}
	mustExec(t, e.pool, `INSERT INTO attendance_attempts (employee_id, reason, created_at) VALUES ($1, 'LOW_ACCURACY', '2027-01-06T03:00:00Z')`, emp) // another day
	e.setNow(local(t, "2027-01-10 10:00:00"))

	res := e.do(http.MethodGet, apiBase+records+"/"+rec, e.readToken(), nil)
	wantStatus(t, res, http.StatusOK, "")
	var d contract.ResponseAttendanceRecordDetail
	data(t, res, &d)
	if d.Id != rec || d.EmployeeId != emp || d.TimeZone != "Asia/Jakarta" || d.RowVersion < 1 || d.OwnRecord || d.RefusedAttempts != 4 {
		t.Fatalf("detail = %+v", d)
	}
	if len(d.Punches) != 3 || len(d.Breaks) != 1 || len(d.Corrections) != 1 || len(d.Anomalies) != 1 {
		t.Fatalf("detail lists = %d punches, %d breaks, %d corrections, %d anomalies", len(d.Punches), len(d.Breaks), len(d.Corrections), len(d.Anomalies))
	}
	for _, p := range d.Punches {
		if p.Id == in && (len(p.Flags) != 2 || !p.EvidenceAvailable) {
			t.Fatalf("clock in punch = %+v", p)
		}
	}
	if d.Corrections[0].Reason != "Lupa absen, terbukti dari CCTV" {
		t.Fatalf("correction = %+v", d.Corrections[0])
	}
	// own_record is true for the employee of the account that reads (HR cannot correct own attendance, BR22).
	res = e.do(http.MethodGet, apiBase+records+"/"+rec, e.tokenOf(acc, rbac.AttendanceRead, rbac.CompanyAccessAll), nil)
	wantStatus(t, res, http.StatusOK, "")
	data(t, res, &d)
	if !d.OwnRecord {
		t.Fatal("own_record must be true for the employee of the record")
	}
}

var deductionWords = regexp.MustCompile(`(?i)potongan|denda|sanksi|deduct|penalty|sanction|\bfine\b`)

// AC23, AC24, AC52, BR20, BR41: the queue shows the unresolved anomalies in scope with the time zone, the minutes, and the
// count of refused attempts of the day. It holds no deduction, fine, or sanction.
func TestAnomalyListAC23AndAC24(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	foreign, _ := e.employee(e.other)
	r1 := e.sqlRecord(emp, e.location, "2027-01-05", 1)
	r2 := e.sqlRecord(emp, e.location, "2027-01-06", 1)
	r3 := e.sqlRecord(foreign, e.otherSite, "2027-01-05", 1)
	e.sqlAnomaly(r1, "LATE")
	e.sqlAnomaly(r1, "NOT_CLOCKED_IN")
	resolved := e.sqlAnomaly(r2, "LATE")
	mustExec(t, e.pool, `UPDATE attendance_anomalies SET resolved_at = now() WHERE id = $1`, resolved)
	e.sqlAnomaly(r3, "LATE")
	for i := 0; i < 4; i++ {
		mustExec(t, e.pool, `INSERT INTO attendance_attempts (employee_id, reason, created_at) VALUES ($1, 'LOW_ACCURACY', '2027-01-05T03:00:00Z')`, emp)
	}
	e.setNow(local(t, "2027-01-10 10:00:00"))
	scoped := e.token(rbac.AttendanceRead)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)

	res := e.do(http.MethodGet, apiBase+"/anomalies", scoped, nil)
	wantStatus(t, res, http.StatusOK, "")
	var an contract.ResponseAttendanceAnomalyList
	data(t, res, &an)
	if an.Total != 2 || len(an.Items) != 2 {
		t.Fatalf("anomalies = %d, want the 2 unresolved of the own company", an.Total)
	}
	for _, it := range an.Items {
		if it.TimeZone == nil || *it.TimeZone != "Asia/Jakarta" || it.RefusedAttempts != 4 || it.EmployeeId != emp {
			t.Fatalf("row = %+v", it)
		}
		if it.Kind == contract.AttendanceAnomalyKindLATE && (it.Minutes == nil || *it.Minutes != 5) {
			t.Fatalf("late row minutes = %v, want 5", it.Minutes)
		}
		if it.Kind == contract.AttendanceAnomalyKindNOTCLOCKEDIN && it.Minutes != nil {
			t.Fatalf("a kind with no minutes has %v", it.Minutes)
		}
	}
	for _, q := range []struct {
		query string
		want  int
	}{{"?kind=LATE", 1}, {"?from=2027-01-06", 0}, {"?until=2027-01-05", 2}, {"?from=2027-01-05&until=2027-01-06", 2}} {
		var o contract.ResponseAttendanceAnomalyList
		data(t, e.do(http.MethodGet, apiBase+"/anomalies"+q.query, scoped, nil), &o)
		if o.Total != q.want {
			t.Fatalf("%s gives %d, want %d", q.query, o.Total, q.want)
		}
	}
	// AC24: no field and no word of the answer names a deduction, a fine, or a sanction.
	var raw map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &raw)
	if m := deductionWords.FindString(res.Body.String()); m != "" {
		t.Fatalf("the anomaly list contains %q", m)
	}
}

// api.md: the picker holds id, employee_number, and name only, inside the scope, with a search and a cap of 50.
func TestEmployeeLookup(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 3; i++ {
		e.employee(e.company)
	}
	e.employee(e.other)
	tok := e.token(rbac.AttendanceRead)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)

	res := e.do(http.MethodGet, apiBase+"/lookups/employees", tok, nil)
	wantStatus(t, res, http.StatusOK, "")
	var raw struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &raw)
	if len(raw.Data.Items) != 3 {
		t.Fatalf("lookup = %d, want the 3 of the own company", len(raw.Data.Items))
	}
	for _, it := range raw.Data.Items {
		if len(it) != 3 || it["id"] == nil || it["employee_number"] == nil || it["name"] == nil {
			t.Fatalf("a picker row has fields %v, want id, employee_number, name", it)
		}
	}
	var o contract.ResponseAttendanceEmployeeLookup
	data(t, e.do(http.MethodGet, apiBase+"/lookups/employees?search="+url.QueryEscape("Karyawan 2"), tok, nil), &o)
	if len(o.Items) != 1 || o.Items[0].Name != "Karyawan 2" {
		t.Fatalf("search = %+v", o)
	}
	data(t, e.do(http.MethodGet, apiBase+"/lookups/employees?search="+url.QueryEscape("%"), tok, nil), &o)
	if len(o.Items) != 0 {
		t.Fatalf("a percent sign must be a literal, got %d rows", len(o.Items))
	}
	data(t, e.do(http.MethodGet, apiBase+"/lookups/employees?take=2", tok, nil), &o)
	if len(o.Items) != 2 {
		t.Fatalf("take = %d", len(o.Items))
	}
	wantStatus(t, e.do(http.MethodGet, apiBase+"/lookups/employees?take=51", tok, nil), http.StatusUnprocessableEntity, "")
}
