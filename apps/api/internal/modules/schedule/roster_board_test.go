package schedule_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// AC118 (BR54): opening a period with no roster answers a blank board and writes nothing; the board holds the shifts
// that apply, the board employees, and the empty version of each row. After a save the board holds the roster.
func TestAC118_OpeningABlankBoardWritesNothing(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	emp := e.employee(e.company, e.location, "ACTIVE")
	before := e.count(`SELECT count(*) FROM schedule_rosters`)

	board, err := e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil {
		t.Fatalf("board: %v", err)
	}
	if after := e.count(`SELECT count(*) FROM schedule_rosters`); after != before {
		t.Fatalf("rosters = %d, want %d: the read must write nothing", after, before)
	}
	if board.Id != nil || board.Status != nil || board.RowVersion != nil || board.PatternVersionId == nil {
		t.Fatalf("blank board = id %v status %v row version %v version %v", board.Id, board.Status, board.RowVersion, board.PatternVersionId)
	}
	if len(board.Shifts) != 1 || board.PeriodEnd.Format("2006-01-02") != "2027-03-14" {
		t.Fatalf("shifts = %d, period end %s", len(board.Shifts), board.PeriodEnd.Format("2006-01-02"))
	}
	if board.EmployeeVersions[emp] != emptyVersion() {
		t.Fatalf("employee version = %q, want the empty version", board.EmployeeVersions[emp])
	}

	roster := e.mustRoster(e.location, "2027-03-08")
	e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	board, err = e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil || board.Id == nil || *board.Id != roster {
		t.Fatalf("board after the save = %+v, %v; want the roster %s", board.Id, err, roster)
	}
	if board.EmployeeVersions[emp] == emptyVersion() || board.EmployeeVersions[emp] != e.versionOf(roster, emp)[emp] {
		t.Fatal("the board must carry the current version of the employee row")
	}
}

// AC119 and AC135 (copy case, BR56, BR60): a scoped copy from another week copies the entries of the scope only, moved
// by the day offset; a stale employee version answers 409 STALE_SCOPE and changes nothing.
func TestAC119_AScopedCopyTakesTheScopeFromAnotherWeek(t *testing.T) {
	e, source, a := rosterEnv(t)
	b := e.employee(e.company, e.location, "ACTIVE")
	e.mustSave(source, 1, ent(a, "2027-03-09", ptr("I")), ent(b, "2027-03-09", ptr("X")))
	target := e.mustRoster(e.location, "2027-03-22")
	read := e.versionOf(target, a, b)

	from := date("2027-03-08")
	ids := []contract.Guid{a}
	copyIn := func(version string) contract.RequestScheduleRosterCopyPrevious {
		return contract.RequestScheduleRosterCopyPrevious{
			RowVersion: 1, SourcePeriodStart: &from, ScopeEmployeeIds: &ids,
			ScopeVersions: &[]contract.ScheduleScopeEmployeeVersion{{EmployeeId: a, Version: version}},
		}
	}
	_, _, err := e.svc.CopyPrevious(e.ctx, target, copyIn("stale"))
	wantErr(t, err, 409, "STALE_SCOPE")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = '` + target + `'`); n != 0 {
		t.Fatalf("a stale copy wrote %d rows", n)
	}
	if _, _, err := e.svc.CopyPrevious(e.ctx, target, copyIn(read[a])); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = '` + target + `' AND employee_id = '` + a + `' AND work_date = '2027-03-23'`); n != 1 {
		t.Fatalf("entries of the scope on 2027-03-23 = %d, want 1 (moved by 14 days)", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = '` + target + `' AND employee_id = '` + b + `'`); n != 0 {
		t.Fatalf("the copy wrote %d rows for an employee outside the scope", n)
	}
}

// T80: the copy asks the attendance port for the cells that it changes and refuses a date with attendance.
func TestACopyRefusesADateWithAttendance(t *testing.T) {
	e, source, a := rosterEnv(t)
	e.mustSave(source, 1, ent(a, "2027-03-09", ptr("I")))
	target := e.mustRoster(e.location, "2027-03-15")
	e.svc.WithAttendance(&switchAttendance{})
	port := &switchAttendance{}
	port.on.Store(true)
	e.svc.WithAttendance(port)
	_, _, err := e.svc.CopyPrevious(e.ctx, target, contract.RequestScheduleRosterCopyPrevious{RowVersion: 1})
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = '` + target + `'`); n != 0 {
		t.Fatalf("the refused copy wrote %d rows", n)
	}
}
