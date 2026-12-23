package employee_test

import (
	"bytes"
	"context"
	"testing"
	"time"
)

// periodOf reads the period columns of the account of an employee.
func (e *env) periodOf(id string) (since *time.Time, locked bool) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `SELECT a.default_password_since, a.locked_for_default_password_at IS NOT NULL
		FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.id = $1`, id).Scan(&since, &locked); err != nil {
		e.t.Fatal(err)
	}
	return since, locked
}

// AC77 (start part): a PENDING account has no period; the start job moves it to ACTIVE and starts the period
// through accountadmin (BR37). The period start is the database clock at the start run.
func TestE_AC77_TheStartJobStartsThePasswordPeriodOfAPendingAccount(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")
	if since, _ := e.periodOf(out.Id); since != nil {
		t.Fatalf("period of a PENDING account = %v, want none", since)
	}
	if got := e.accountStatusOf(out.Id); got != "PENDING" {
		t.Fatalf("account status = %s, want PENDING", got)
	}

	// 2027-02-01 00:05 in Jakarta (17:05 UTC on 01-31).
	before := time.Now()
	res, err := e.startService(atUTC(2027, 1, 31, 17, 5), &bytes.Buffer{}).StartDue(context.Background())
	if err != nil || res.Started != 1 {
		t.Fatalf("start run = %+v, %v, want 1 started", res, err)
	}
	since, locked := e.periodOf(out.Id)
	if since == nil || since.Before(before.Add(-time.Minute)) || since.After(time.Now().Add(time.Minute)) || locked {
		t.Fatalf("period = %v locked %v, want a period that starts at the start run and no mark", since, locked)
	}
	if got := e.accountStatusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("account status = %s, want ACTIVE", got)
	}

	// A second run keeps the period it has.
	first := *since
	if res, err := e.startService(atUTC(2027, 1, 31, 17, 6), &bytes.Buffer{}).StartDue(context.Background()); err != nil || res.Started != 0 {
		t.Fatalf("second run = %+v, %v, want nothing", res, err)
	}
	if again, _ := e.periodOf(out.Id); again == nil || !again.Equal(first) {
		t.Fatalf("period after a second run = %v, want %v", again, first)
	}
}

// AC80 (start part): an account that BR37 marked stays SUSPENDED when the start job moves its employee to ACTIVE.
func TestE_AC80_TheStartJobKeepsAMarkedAccountSuspended(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL
		WHERE id = (SELECT account_id FROM employees WHERE id = $1)`, out.Id)

	res, err := e.startService(atUTC(2027, 1, 31, 17, 5), &bytes.Buffer{}).StartDue(context.Background())
	if err != nil || res.Started != 1 {
		t.Fatalf("start run = %+v, %v, want 1 started", res, err)
	}
	if got := e.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("employee status = %s, want ACTIVE", got)
	}
	since, locked := e.periodOf(out.Id)
	if got := e.accountStatusOf(out.Id); got != "SUSPENDED" || !locked || since != nil {
		t.Fatalf("account = %s locked %v period %v, want SUSPENDED, marked, no period", got, locked, since)
	}
}

// L381: the start job waits for the held employee row (step 3), then finishes the start.
func TestL381_TheStartJobWaitsForAHeldEmployeeRowAndThenStarts(t *testing.T) {
	h := newHTTPEnv(t)
	out := h.waiting("2027-02-01")
	release := h.holdEmployeeRow(out.Id)

	done := make(chan error, 1)
	go func() {
		_, err := h.startService(atUTC(2027, 1, 31, 17, 5), &bytes.Buffer{}).StartDue(context.Background())
		done <- err
	}()
	h.waitForBlocked(1)
	time.Sleep(200 * time.Millisecond)
	if got := h.statusOf(out.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status = %s while the row is held, want PRE_ONBOARDING", got)
	}
	release()
	if err := <-done; err != nil {
		t.Fatalf("start run: %v", err)
	}
	if got := h.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("status = %s after the release, want ACTIVE", got)
	}
	if since, _ := h.periodOf(out.Id); since == nil {
		t.Fatal("the period did not start")
	}
}
