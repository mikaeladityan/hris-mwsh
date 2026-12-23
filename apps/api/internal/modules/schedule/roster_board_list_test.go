package schedule_test

import (
	"testing"
)

// AC77 and AC80 (list side, T21): the board list holds the ACTIVE employees that are placed at the location during the
// period. An employee of another location, an employee that is not ACTIVE and has no entry, and an employee that has
// no placement are not on it. An INACTIVE employee that holds an entry stays on it, so the entry stays visible.
func TestBoardListHoldsTheEmployeesOfTheLocationOnly(t *testing.T) {
	e, roster, onBoard := rosterEnv(t)
	other := e.employee(e.company, e.secondLocation(), "ACTIVE")
	inactive := e.employee(e.company, e.location, "ACTIVE")
	e.exec(`UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, inactive)
	unplaced := e.employee(e.company, "", "ACTIVE")
	kept := e.employee(e.company, e.location, "ACTIVE")
	e.mustSave(roster, 1, ent(kept, "2027-03-09", ptr("I")))
	e.exec(`UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, kept)

	board, err := e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil {
		t.Fatalf("board: %v", err)
	}
	got := map[string]bool{}
	for _, emp := range board.Employees {
		got[emp.Id] = true
	}
	if !got[onBoard] || !got[kept] {
		t.Fatalf("board = %v, want the placed employee and the one with an entry", got)
	}
	for name, id := range map[string]string{"other location": other, "inactive without entry": inactive, "no placement": unplaced} {
		if got[id] {
			t.Errorf("the employee with %s is on the board", name)
		}
	}
}
