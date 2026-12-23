package schedule_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// switchAttendance answers attendance for every cell once on is set. A clock-in sets it before it commits.
type switchAttendance struct{ on atomic.Bool }

func (s *switchAttendance) WithAttendance(_ context.Context, _ plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	out := map[plannedwork.EmployeeDate]bool{}
	if s.on.Load() {
		for _, p := range pairs {
			out[p] = true
		}
	}
	return out, nil
}

// AC144 (S2, BR34): a clock-in that holds the shared employee lock makes the save wait; after it commits and the port
// answers attendance, the save answers 422 ATTENDANCE_EXISTS and saves nothing.
func TestAC144_AHeldSharedEmployeeLockMakesTheSaveWait(t *testing.T) {
	e, roster, emp := rosterEnv(t)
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
		_, err := e.svc.SaveEntries(e.ctx, roster, contract.RequestScheduleEntriesSave{
			IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{ent(emp, "2027-03-09", ptr("I"))},
		})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the save finished while the clock-in held the shared lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	port.on.Store(true) // the clock-in wrote attendance
	if err := clockIn.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	case <-time.After(5 * time.Second):
		t.Fatal("the save did not finish after the clock-in committed")
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}

// AC144: two saves for two employees in opposite order of the id list both finish (ascending lock order).
func TestAC144_OppositeOrderOfEmployeesDoesNotDeadlock(t *testing.T) {
	e, roster, a := rosterEnv(t)
	b := e.employee(e.company, e.location, "ACTIVE")
	otherRoster := e.mustRoster(e.location, "2027-03-15")
	errs := make(chan error, 2)
	go func() {
		_, err := e.save(roster, 1, ent(a, "2027-03-09", ptr("I")), ent(b, "2027-03-09", ptr("I")))
		errs <- err
	}()
	go func() {
		_, err := e.save(otherRoster, 1, ent(b, "2027-03-16", ptr("I")), ent(a, "2027-03-16", ptr("I")))
		errs <- err
	}()
	for i := 0; i < 2; i++ {
		select {
		case err := <-errs:
			if err != nil {
				t.Fatalf("save %d: %v", i, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("two saves did not finish: possible deadlock")
		}
	}
}
