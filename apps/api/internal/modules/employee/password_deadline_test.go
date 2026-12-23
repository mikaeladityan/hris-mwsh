package employee_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the password deadline job (plan T20; AC76, AC77 job part, AC78, AC82 auto-disable line, AB24; BR37,
// BR38). The clock is fixed. default_password_since is set by SQL because the database clock writes it.

// flagged makes an ACTIVE employee whose account has the flag and a period that began at the WIB time.
func (e *env) flagged(sinceWIB string) contract.ResponseEmployee {
	e.t.Helper()
	e.ensureImportSettings()
	out := e.created(e.body())
	if out.Status != contract.EmployeeStatus("ACTIVE") {
		e.t.Fatalf("status = %s, want ACTIVE", out.Status)
	}
	e.setSince(out.Id, sinceWIB)
	return out
}

func (e *env) setSince(employeeID, sinceWIB string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE accounts SET default_password_since = $2::timestamptz
		WHERE id = (SELECT account_id FROM employees WHERE id = $1)`, employeeID, sinceWIB)
}

func (e *env) accountIDOf(employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employeeID)
}

func (e *env) liveSessions(account string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, account)
}

func (e *env) giveSession(account string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at)
		VALUES ('rt-dl-'||$1::text, 'rt-dl-'||$1::text, left(replace($1::text, '-', ''), 32), $1::text, (now() AT TIME ZONE 'UTC') + interval '1 hour')`, account)
}

// deadlineHolder makes an ACTIVE account with a Jabatan that holds the keys and the company access list.
func (e *env) deadlineHolder(id, status string, perms []string, companies ...string) {
	e.t.Helper()
	dbtest.SeedPosition(e.t, e.pool, "pos-"+id, nil, false)
	dbtest.SeedRole(e.t, e.pool, "role-"+id, "div", "pos-"+id, perms)
	dbtest.SeedAccount(e.t, e.pool, id, status, "role-"+id)
	for _, c := range companies {
		mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, c)
	}
}

func (e *env) runDeadline(now func() time.Time) (employee.PasswordDeadlineResult, error) {
	e.t.Helper()
	return e.startService(now, &bytes.Buffer{}).DisablePastDeadline(context.Background())
}

func (e *env) notificationsOf(account string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1`, account)
}

// atWIB is a fixed clock at a WIB time on a day.
func atWIB(y int, m time.Month, d, hh, mm int) func() time.Time {
	return func() time.Time { return time.Date(y, m, d, hh, mm, 0, 0, jakarta) }
}

// AC76: since 2026-12-22 10:00 WIB with 30 days gives the deadline 2027-01-21 10:00 WIB. The run of 2027-01-21 00:30
// leaves the account ACTIVE. The run of 2027-01-22 00:30, the first on or after the deadline, disables it. A second
// run changes nothing.
func TestAC76_TheJobDisablesTheAccountAtTheFirstRunOnOrAfterTheDeadline(t *testing.T) {
	e := newEnv(t)
	out := e.flagged("2026-12-22T10:00:00+07:00")
	account := e.accountIDOf(out.Id)
	e.giveSession(account)

	res, err := e.runDeadline(atWIB(2027, 1, 21, 0, 30))
	if err != nil || res.Disabled != 0 {
		t.Fatalf("run on 2027-01-21 = %+v, %v, want nothing disabled", res, err)
	}
	if got := e.accountStatusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("account status on 2027-01-21 = %s, want ACTIVE", got)
	}

	res, err = e.runDeadline(atWIB(2027, 1, 22, 0, 30))
	if err != nil || res.Disabled != 1 {
		t.Fatalf("run on 2027-01-22 = %+v, %v, want 1 disabled", res, err)
	}
	since, locked := e.periodOf(out.Id)
	if got := e.accountStatusOf(out.Id); got != "SUSPENDED" || !locked || since != nil {
		t.Fatalf("account = %s locked %v period %v, want SUSPENDED, marked, no period", got, locked, since)
	}
	if got := e.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("employee status = %s, want ACTIVE (BR37: the employee stays in its state)", got)
	}
	if got := e.liveSessions(account); got != 0 {
		t.Fatalf("%d live sessions remain, want 0", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); got != 1 {
		t.Fatal("the revocation time of the account is not stamped")
	}

	activity := e.rows().activity
	res, err = e.runDeadline(atWIB(2027, 1, 23, 0, 30))
	if err != nil || res.Disabled != 0 || res.Skipped != 0 {
		t.Fatalf("second run = %+v, %v, want nothing", res, err)
	}
	if got := e.rows().activity; got != activity {
		t.Fatalf("activity rows after a second run = %d, want %d", got, activity)
	}
}

// AC77 (job part): an account that changed its password stays ACTIVE. A PENDING account is not counted. A started
// account is disabled at the first run on or after its own deadline, 2027-03-03 00:05 WIB + 0 days of delay.
func TestAC77_AChangedPasswordAndAPendingAccountAreNeverDisabledAndTheStartedAccountHasItsOwnDeadline(t *testing.T) {
	e := newEnv(t)
	changed := e.flagged("2026-12-22T10:00:00+07:00")
	changedAccount := e.accountIDOf(changed.Id)
	mustExec(t, e.pool, `UPDATE accounts SET default_password_since = NULL, must_change_password = false WHERE id = $1`, changedAccount)
	pending := e.waiting("2027-02-01")

	res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30))
	if err != nil || res.Disabled != 0 || res.Skipped != 0 {
		t.Fatalf("run on 2027-01-22 = %+v, %v, want nothing", res, err)
	}
	if got := e.accountStatusOf(changed.Id); got != "ACTIVE" {
		t.Fatalf("changed account = %s, want ACTIVE", got)
	}
	if res, err := e.runDeadline(atWIB(2027, 1, 15, 0, 30)); err != nil || res.Disabled != 0 {
		t.Fatalf("run on 2027-01-15 = %+v, %v", res, err)
	}
	if got := e.accountStatusOf(pending.Id); got != "PENDING" {
		t.Fatalf("pending account = %s, want PENDING", got)
	}

	// The start job makes it ACTIVE at 2027-02-01 00:05 WIB; the period starts then (set by SQL for a fixed value).
	if res, err := e.startService(atUTC(2027, 1, 31, 17, 5), &bytes.Buffer{}).StartDue(context.Background()); err != nil || res.Started != 1 {
		t.Fatalf("start run = %+v, %v, want 1 started", res, err)
	}
	e.setSince(pending.Id, "2027-02-01T00:05:00+07:00")

	if res, err := e.runDeadline(atWIB(2027, 3, 2, 0, 30)); err != nil || res.Disabled != 0 {
		t.Fatalf("run on 2027-03-02 = %+v, %v, want nothing (the deadline is 2027-03-03 00:05)", res, err)
	}
	if got := e.accountStatusOf(pending.Id); got != "ACTIVE" {
		t.Fatalf("account on 2027-03-02 = %s, want ACTIVE", got)
	}
	if res, err := e.runDeadline(atWIB(2027, 3, 3, 0, 30)); err != nil || res.Disabled != 1 {
		t.Fatalf("run on 2027-03-03 = %+v, %v, want 1 disabled", res, err)
	}
	if got := e.accountStatusOf(pending.Id); got != "SUSPENDED" {
		t.Fatalf("account on 2027-03-03 = %s, want SUSPENDED", got)
	}
}

// A resign account (SUSPENDED, flag, no period) is never selected.
func TestAC77_AResignAccountWithoutAPeriodIsNeverSelected(t *testing.T) {
	e := newEnv(t)
	out := e.flagged("2026-12-22T10:00:00+07:00")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED', default_password_since = NULL WHERE id = $1`, e.accountIDOf(out.Id))

	res, err := e.runDeadline(atWIB(2027, 6, 1, 0, 30))
	if err != nil || res.Disabled != 0 || res.Skipped != 0 || res.Failed != 0 {
		t.Fatalf("run = %+v, %v, want nothing selected", res, err)
	}
	if _, locked := e.periodOf(out.Id); locked {
		t.Fatal("a resign account got the mark of the deadline")
	}
}

// AC78 and AC82 (auto-disable line): one notification for each holder of employee:manage whose list or key covers
// the company, none for the others, and one activity line with the number and the id but no personal value.
func TestAC78_TheNotificationGoesToTheHoldersOfTheCompanyAndTheActivityLineHoldsNoPersonalValue(t *testing.T) {
	e := newEnv(t)
	manage := []string{rbac.EmployeeManage}
	e.deadlineHolder("hold-mdl", "ACTIVE", manage, e.companyMDL)
	e.deadlineHolder("hold-flb", "ACTIVE", manage, e.companyFLB)
	e.deadlineHolder("hold-all", "ACTIVE", []string{rbac.EmployeeManage, rbac.CompanyAccessAll})
	e.deadlineHolder("nokey-mdl", "ACTIVE", []string{"employee:read"}, e.companyMDL)
	e.deadlineHolder("susp-mdl", "SUSPENDED", manage, e.companyMDL)
	in := e.body()
	out := e.created(in)
	e.setSince(out.Id, "2026-12-22T10:00:00+07:00")
	activityBefore := e.rows().activity

	res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30))
	if err != nil || res.Disabled != 1 {
		t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
	}
	for id, want := range map[string]int{"hold-mdl": 1, "hold-all": 1, "hold-flb": 0, "nokey-mdl": 0, "susp-mdl": 0} {
		if got := e.notificationsOf(id); got != want {
			t.Fatalf("notifications of %s = %d, want %d", id, got, want)
		}
	}
	var title, message, link string
	if err := e.pool.QueryRow(context.Background(), `SELECT title, message, COALESCE(link, '') FROM notifications WHERE account_id = 'hold-mdl'`).Scan(&title, &message, &link); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, out.EmployeeNumber) || link != "/employee/"+out.Id {
		t.Fatalf("notification = %q %q link %q, want the number and the detail link", title, message, link)
	}
	account := e.accountIDOf(out.Id)
	email := queryString(t, e.pool, `SELECT email FROM accounts WHERE id = $1`, account)

	if got := e.rows().activity - activityBefore; got != 1 {
		t.Fatalf("activity lines = %d, want 1", got)
	}
	line := queryString(t, e.pool, `SELECT activity::text || ' ' || description || ' ' || email FROM logging_activities ORDER BY id DESC LIMIT 1`)
	if !strings.Contains(line, out.EmployeeNumber) || !strings.Contains(line, out.Id) || !strings.Contains(line, "system@system.local") {
		t.Fatalf("activity line %q lacks the number, the id, or the system actor", line)
	}
	for _, secret := range []string{email, in.FullName, string(*in.PersonalEmail), *in.Phone, defaultPassword} {
		if strings.Contains(line, secret) || strings.Contains(message, secret) || strings.Contains(e.logs.String(), secret) {
			t.Fatalf("a personal value %q reached the activity line, the notification, or the log", secret)
		}
	}
}

// AB24: another company is never notified, and the account of a company without holders is still disabled.
func TestAB24_AnAccountIsDisabledEvenWhenNoHolderExists(t *testing.T) {
	e := newEnv(t)
	e.deadlineHolder("hold-flb", "ACTIVE", []string{rbac.EmployeeManage}, e.companyFLB)
	out := e.flagged("2026-12-22T10:00:00+07:00")

	if res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30)); err != nil || res.Disabled != 1 {
		t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
	}
	if got := e.accountStatusOf(out.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}
	if got := e.notificationsOf("hold-flb"); got != 0 {
		t.Fatalf("a holder of another company got %d notifications, want 0", got)
	}
}

// One account that fails does not stop the others. The run returns an error at the end, and the rerun finishes.
func TestE_OneFailedAccountDoesNotStopTheOthers(t *testing.T) {
	e := newEnv(t)
	bad := e.flagged("2026-12-22T10:00:00+07:00")
	good := e.flagged("2026-12-22T10:00:00+07:00")
	badAccount := e.accountIDOf(bad.Id)
	mustExec(t, e.pool, `CREATE FUNCTION t20_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 't20 forced failure'; END $$`)
	mustExec(t, e.pool, `CREATE TRIGGER t20_fail BEFORE UPDATE ON accounts FOR EACH ROW
		WHEN (NEW.id = '`+badAccount+`' AND NEW.locked_for_default_password_at IS NOT NULL) EXECUTE FUNCTION t20_fail()`)
	removed := false
	drop := func() {
		if !removed {
			removed = true
			mustExec(t, e.pool, `DROP TRIGGER t20_fail ON accounts`)
			mustExec(t, e.pool, `DROP FUNCTION t20_fail()`)
		}
	}
	t.Cleanup(drop)

	res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30))
	if err == nil || res.Failed != 1 || res.Disabled != 1 {
		t.Fatalf("run = %+v, %v, want 1 failed, 1 disabled, and an error", res, err)
	}
	if got := e.accountStatusOf(good.Id); got != "SUSPENDED" {
		t.Fatalf("good account = %s, want SUSPENDED", got)
	}
	if got := e.accountStatusOf(bad.Id); got != "ACTIVE" {
		t.Fatalf("failed account = %s, want ACTIVE (its transaction rolled back)", got)
	}

	drop()
	res, err = e.runDeadline(atWIB(2027, 1, 23, 0, 30))
	if err != nil || res.Disabled != 1 {
		t.Fatalf("rerun = %+v, %v, want the failed account disabled", res, err)
	}
	if got := e.accountStatusOf(bad.Id); got != "SUSPENDED" {
		t.Fatalf("failed account after the rerun = %s, want SUSPENDED", got)
	}
}

// L381: an account that changes its password one second before the update is skipped. The job read the account
// as due, waits for the held employee row, and its conditional update then matches no row.
func TestL381_AnAccountThatChangesItsPasswordBeforeTheUpdateIsSkipped(t *testing.T) {
	h := newHTTPEnv(t)
	out := h.flagged("2026-12-22T10:00:00+07:00")
	account := h.accountIDOf(out.Id)
	h.giveSession(account)
	release := h.holdTx(func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM employees WHERE id = $1 FOR UPDATE`, out.Id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE accounts SET default_password_since = NULL, must_change_password = false WHERE id = $1`, account)
		return err
	})

	type outcome struct {
		res employee.PasswordDeadlineResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := h.runDeadline(atWIB(2027, 1, 22, 0, 30))
		done <- outcome{res, err}
	}()
	h.waitForBlocked(1)
	time.Sleep(200 * time.Millisecond)
	release()
	got := <-done
	if got.err != nil || got.res.Disabled != 0 || got.res.Skipped != 1 {
		t.Fatalf("run = %+v, %v, want the account skipped", got.res, got.err)
	}
	if status := h.accountStatusOf(out.Id); status != "ACTIVE" {
		t.Fatalf("account = %s, want ACTIVE", status)
	}
	if n := h.liveSessions(account); n != 1 {
		t.Fatalf("live sessions = %d, want 1 (a skipped account keeps its sessions)", n)
	}
	if n := h.notificationsOf("acc"); n != 0 {
		t.Fatalf("notifications = %d, want 0", n)
	}
}

// J: the worker runs the job and a failed run makes River retry.
func TestJ_TheDeadlineWorkerDisablesAndTheScheduleIsDailyAt0030WIB(t *testing.T) {
	e := newEnv(t)
	out := e.flagged("2026-12-22T10:00:00+07:00")
	worker := employee.NewPasswordDeadlineWorker(e.startService(atWIB(2027, 1, 22, 0, 30), &bytes.Buffer{}))
	if err := worker.Work(context.Background(), &river.Job[employee.PasswordDeadlineArgs]{JobRow: &rivertype.JobRow{ID: 1}}); err != nil {
		t.Fatal(err)
	}
	if got := e.accountStatusOf(out.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}
	next := employee.PasswordDeadlineSchedule().Next(time.Date(2027, 1, 22, 0, 31, 0, 0, jakarta))
	if want := time.Date(2027, 1, 23, 0, 30, 0, 0, jakarta); !next.Equal(want) {
		t.Fatalf("next run = %v, want %v", next, want)
	}
}
