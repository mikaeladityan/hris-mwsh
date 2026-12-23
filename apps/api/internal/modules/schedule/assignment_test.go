package schedule_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

func (e *env) assign(patternID, level string, target *string, from string, until *string) (string, error) {
	in := contract.RequestScheduleAssignmentCreate{
		IdempotencyKey: key(), PatternId: patternID, TargetLevel: contract.ScheduleTargetLevel(level), TargetId: target, ValidFrom: date(from),
	}
	if until != nil {
		d := date(*until)
		in.ValidUntil = &d
	}
	return e.svc.CreateAssignment(e.ctx, in)
}

// period returns the lower and upper date of the assignment row; the upper is "" when open-ended.
func (e *env) period(id string) (string, string) {
	e.t.Helper()
	return e.str(`SELECT lower(period)::text FROM schedule_assignments WHERE id = $1`, id),
		e.str(`SELECT COALESCE(upper(period)::text, '') FROM schedule_assignments WHERE id = $1`, id)
}

// AC4: a second pattern on one target closes the first at the new start date.
func TestAssignmentReplacesOpenRow(t *testing.T) {
	e := newEnv(t)
	p1 := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	p2 := e.createShiftPattern("P2", "2027-04-01", shift("B", "09:00", "17:00"))
	first, err := e.assign(p1, "LOCATION", &e.location, "2027-03-20", nil)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := e.assign(p2, "LOCATION", &e.location, "2027-04-10", nil)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if from, until := e.period(first); from != "2027-03-20" || until != "2027-04-10" {
		t.Fatalf("P1 period = [%s, %s), want [2027-03-20, 2027-04-10)", from, until)
	}
	if from, until := e.period(second); from != "2027-04-10" || until != "" {
		t.Fatalf("P2 period = [%s, %s), want [2027-04-10, open)", from, until)
	}
}

// AC5: an overlap that is not an open-ended row answers 409 and writes nothing.
func TestAssignmentOverlap(t *testing.T) {
	e := newEnv(t)
	p1 := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	until := "2027-06-01"
	if _, err := e.assign(p1, "LOCATION", &e.location, "2027-03-20", &until); err != nil {
		t.Fatalf("first: %v", err)
	}
	_, err := e.assign(p1, "LOCATION", &e.location, "2027-04-10", nil)
	wantErr(t, err, 409, "ASSIGNMENT_OVERLAP")
	if n := e.count(`SELECT count(*) FROM schedule_assignments`); n != 1 {
		t.Fatalf("assignments = %d, want 1", n)
	}
	if _, until := e.period(e.str(`SELECT id FROM schedule_assignments`)); until != "2027-06-01" {
		t.Fatalf("first row changed: until %s", until)
	}
}

// AC34, AB7 (assignment side): a start date that has begun answers 422; the day after today is accepted.
func TestAssignmentStartDate(t *testing.T) {
	e := newEnv(t)
	p := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	for _, from := range []string{"2027-03-10", "2027-03-01"} {
		_, err := e.assign(p, "LOCATION", &e.location, from, nil)
		wantErr(t, err, 422, "START_BEGUN")
	}
	if n := e.count(`SELECT count(*) FROM schedule_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0", n)
	}
	if _, err := e.assign(p, "LOCATION", &e.location, "2027-03-11", nil); err != nil {
		t.Fatalf("tomorrow: %v", err)
	}
}

// BR3: the target belongs to the company of the pattern; a COMPANY target has no id.
func TestAssignmentTarget(t *testing.T) {
	e := newEnv(t)
	p := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	locType := e.str(`SELECT location_type_id FROM locations WHERE id = $1`, e.location)
	foreign := e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'LB', 'LB', $2, 'Asia/Jakarta', now()) RETURNING id`, e.other, locType)
	_, err := e.assign(p, "LOCATION", &foreign, "2027-04-10", nil)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	_, err = e.assign(p, "COMPANY", &e.company, "2027-04-10", nil)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	_, err = e.assign(p, "LOCATION", nil, "2027-04-10", nil)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	if _, err := e.assign(p, "COMPANY", nil, "2027-04-10", nil); err != nil {
		t.Fatalf("company target: %v", err)
	}
}

// AC56: a begun row is not cancelled but can end on a date that has not begun; a row that has not begun is cancelled.
func TestAssignmentEndAndCancel(t *testing.T) {
	e := newEnv(t)
	p := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	begun, err := e.assign(p, "LOCATION", &e.location, "2027-03-20", nil)
	if err != nil {
		t.Fatalf("begun row: %v", err)
	}
	e.exec(`UPDATE schedule_assignments SET period = daterange('2027-03-01', NULL) WHERE id = $1`, begun)

	wantErr(t, e.svc.CancelAssignment(e.ctx, begun, "Salah"), 422, "START_BEGUN")
	wantErr(t, e.svc.EndAssignment(e.ctx, begun, contract.RequestScheduleAssignmentEnd{ValidUntil: date("2027-03-10")}), 422, "START_BEGUN")
	if err := e.svc.EndAssignment(e.ctx, begun, contract.RequestScheduleAssignmentEnd{ValidUntil: date("2027-05-01")}); err != nil {
		t.Fatalf("end: %v", err)
	}
	if from, until := e.period(begun); from != "2027-03-01" || until != "2027-05-01" {
		t.Fatalf("period = [%s, %s), want [2027-03-01, 2027-05-01)", from, until)
	}

	future := e.mustAssign(p, "DIVISION", "div", "2027-06-01")
	wantErr(t, e.svc.CancelAssignment(e.ctx, future, " "), 422, "VALIDATION_ERROR")
	if err := e.svc.CancelAssignment(e.ctx, future, "Salah target"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_assignments WHERE id = $1 AND cancelled_at IS NOT NULL`, future); n != 1 {
		t.Fatalf("row is not cancelled")
	}
}

func (e *env) mustAssign(patternID, level, target, from string) string {
	e.t.Helper()
	id, err := e.assign(patternID, level, &target, from, nil)
	if err != nil {
		e.t.Fatalf("assign: %v", err)
	}
	return id
}

// AC81: an assignment change writes no notification (BR31).
func TestAssignmentWritesNoNotification(t *testing.T) {
	e := newEnv(t)
	p := e.createShiftPattern("P1", "2027-04-01", shift("A", "07:00", "15:00"))
	before := e.count(`SELECT count(*) FROM notifications`)
	id := e.mustAssign(p, "LOCATION", e.location, "2027-04-10")
	if err := e.svc.EndAssignment(e.ctx, id, contract.RequestScheduleAssignmentEnd{ValidUntil: date("2027-05-01")}); err != nil {
		t.Fatalf("end: %v", err)
	}
	if err := e.svc.CancelAssignment(e.ctx, id, "Selesai"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if after := e.count(`SELECT count(*) FROM notifications`); after != before {
		t.Fatalf("notifications grew by %d", after-before)
	}
}
