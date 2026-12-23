package rbac_test

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// assignmentSQL is the statement that adds one assignment row of an employee. The placeholders are: $1 employee,
// $2 division, $3 position, $4 location, $5 employee type, $6 assignment type, $7 work arrangement.
const assignmentSQL = `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
		employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
	VALUES ($1, $6, $2, $3, $4, $5, $7, 1, daterange('2026-01-01', NULL, '[)'), 'test', 'test', now())`

var guardSeq atomic.Int64

// assignmentRefs holds the rows that an assignment row points to, with no division or position of its own.
type assignmentRefs struct{ employee, location, employeeType, assignmentType, workArrangement string }

// assignmentRefs seeds a company, a location, an employee, and the reference list items of an assignment. Each call
// makes a new employee, so the rows of one test do not meet an overlap rule.
func (e *env) assignmentRefs(key string) assignmentRefs {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	item := func(kind, code string) string {
		mustExec(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
			VALUES ($1, $2, $2, true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`, kind, code)
		return queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}
	n := guardSeq.Add(1) // the codes are upper case and unique in the clone; env.seq restarts in each test
	company := queryString(e.t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ($1, $1, now()) RETURNING id`, fmt.Sprintf("GC%d", n))
	location := queryString(e.t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, company, fmt.Sprintf("GL%d", n), item("location_type", "G_LT"))
	roleFix := e.fixture("emp-"+key, fixtureOptions{})
	account := e.account("emp-"+key+"@test.local", "ACTIVE", roleFix.RoleID, "Emp")
	employee := queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE'::employee_status, 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMPG%010d", n), company, account)
	return assignmentRefs{
		employee: employee, location: location, employeeType: item("employee_type", "G_ET"),
		assignmentType:  queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`),
		workArrangement: queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`),
	}
}

// assignment adds an assignment row that uses the division and the position. A cancelled row is still a row.
func (e *env) assignment(key, divisionID, positionID string, cancelled bool) {
	e.t.Helper()
	r := e.assignmentRefs(key)
	mustExec(e.t, e.pool, assignmentSQL, r.employee, divisionID, positionID, r.location, r.employeeType, r.assignmentType, r.workArrangement)
	if cancelled {
		mustExec(e.t, e.pool, `UPDATE employee_assignments SET cancelled_at = now(), cancel_reason = 'Salah', cancelled_by_account_id = 'test'
			WHERE employee_id = $1`, r.employee)
	}
}

// T30 (D13, orgnization README → Codebase findings): a Division that an assignment row uses is not deleted. The
// answer is 409 with the count of rows in the message, and the Division stays. A cancelled row still blocks,
// because the foreign key keeps the history. The pair of an unused Division deletes (positive control).
func TestDivisionHardDeleteRefusesWhenAnAssignmentUsesIt(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	free := e.fixture("asg-free", fixtureOptions{})

	live := e.division("Asg Live", "asg-live", "", false)
	e.assignment("div1", live, free.PositionID, false)
	body := wantError(t, e.do("DELETE", divBase+"/"+live+"/hard", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "1 penugasan")

	cancelledOnly := e.division("Asg Cancelled", "asg-cancelled", "", false)
	e.assignment("div2", cancelledOnly, free.PositionID, true)
	body = wantError(t, e.do("DELETE", divBase+"/"+cancelledOnly+"/hard", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "penugasan")

	for _, id := range []string{live, cancelledOnly} {
		if got := queryInt(t, e.pool, `SELECT count(*)::int FROM divisions WHERE id = $1`, id); got != 1 {
			t.Fatalf("division %s was deleted", id)
		}
	}

	unused := e.division("Asg Unused", "asg-unused", "", false)
	wantStatus(t, e.do("DELETE", divBase+"/"+unused+"/hard", manager, nil), 200)
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM divisions WHERE id = $1`, unused); got != 0 {
		t.Fatal("the unused division is still there")
	}
}

// T30 (D13): a Position that an assignment row uses is not deleted. There is no Role on it, so only the assignment
// guard stops the delete. The ranks do not change after the refusal.
func TestPositionDeleteRefusesWhenAnAssignmentUsesIt(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	free := e.fixture("asgp-free", fixtureOptions{})
	rank := 20_001
	used := e.position("Asg Pos", "asg-pos", &rank, false)
	e.assignment("pos1", free.DivisionID, used, false)
	before := queryString(t, e.pool, `SELECT string_agg(slug || ':' || coalesce(rank::text, '-'), ',' ORDER BY slug) FROM positions`)

	body := wantError(t, e.do("DELETE", posBase+"/"+used, manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "1 penugasan")
	if got := queryString(t, e.pool, `SELECT string_agg(slug || ':' || coalesce(rank::text, '-'), ',' ORDER BY slug) FROM positions`); got != before {
		t.Fatalf("positions changed: %q -> %q", before, got)
	}

	rank2 := 20_002
	unused := e.position("Asg Pos Free", "asg-pos-free", &rank2, false)
	wantStatus(t, e.do("DELETE", posBase+"/"+unused, manager, nil), 200)
}

// The count in the message is the count of rows that use the Division, not a fixed text.
func TestDivisionDeleteMessageCountsEveryAssignmentRow(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	free := e.fixture("asgc-free", fixtureOptions{})
	division := e.division("Asg Count", "asg-count", "", false)
	for i := range 3 {
		e.assignment(fmt.Sprintf("cnt%d", i), division, free.PositionID, false)
	}

	body := wantError(t, e.do("DELETE", divBase+"/"+division+"/hard", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "3 penugasan")
}
