package employee_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the deadline job for an account with no employee row (plan T16; A11, AA-BR17, UA-BR1; UA-AC7, EA-AC5,
// AA-AC33 job part). The account is made by the User menu: the flag, a period that began 2026-12-22 10:00 WIB, and no
// employee. The clock is fixed at 2027-01-22 00:30 WIB, 31 days later.

const noEmployeeSince = "2026-12-22T10:00:00+07:00"

// noEmployeeAccount seeds an ACTIVE account with no employee row, the flag, and the period of noEmployeeSince. It holds
// the keys and the company access list that the arguments name.
func (e *env) noEmployeeAccount(id string, perms []string, companies ...string) string {
	e.t.Helper()
	e.ensureImportSettings()
	e.deadlineHolder(id, "ACTIVE", perms, companies...)
	mustExec(e.t, e.pool, `UPDATE accounts SET must_change_password = true, default_password_since = $2::timestamptz WHERE id = $1`, id, noEmployeeSince)
	return id
}

func (e *env) accountStatus(account string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT status::text FROM accounts WHERE id = $1`, account)
}

// UA-AC7, EA-AC5: the job suspends an account with no employee through disableOne, with the session lock taken
// directly. The sessions end, the activity line holds the account id and no email, and the run counts the account.
func TestUAAC7_TheJobSuspendsAnAccountWithNoEmployee(t *testing.T) {
	e := newEnv(t)
	account := e.noEmployeeAccount("user-ne", []string{"employee:read"}, e.companyMDL)
	e.giveSession(account)
	activityBefore := e.rows().activity
	logs := &bytes.Buffer{}

	res, err := e.startService(atWIB(2027, 1, 22, 0, 30), logs).DisablePastDeadline(context.Background())
	if err != nil || res.Disabled != 1 || res.Skipped != 0 || res.Failed != 0 {
		t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
	}
	if got := e.accountStatus(account); got != "SUSPENDED" {
		t.Fatalf("account status = %s, want SUSPENDED", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND locked_for_default_password_at IS NOT NULL AND default_password_since IS NULL`, account); got != 1 {
		t.Fatal("the account has no deadline mark or still has its period")
	}
	if got := e.liveSessions(account); got != 0 {
		t.Fatalf("%d live sessions remain, want 0", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, account); got != 1 {
		t.Fatal("the revocation time of the account is not stamped")
	}

	if got := e.rows().activity - activityBefore; got != 1 {
		t.Fatalf("activity lines = %d, want 1", got)
	}
	line := queryString(t, e.pool, `SELECT activity::text || ' ' || description || ' ' || email FROM logging_activities ORDER BY id DESC LIMIT 1`)
	if !strings.Contains(line, account) || !strings.Contains(line, "30 hari") || !strings.Contains(line, "system@system.local") {
		t.Fatalf("activity line %q lacks the account id, the days, or the system actor", line)
	}
	if strings.Contains(line, account+"@example.test") || strings.Contains(logs.String(), account+"@example.test") {
		t.Fatal("the email of the account reached the activity line or the log (BR41)")
	}

	// A second run changes nothing.
	res, err = e.startService(atWIB(2027, 1, 23, 0, 30), &bytes.Buffer{}).DisablePastDeadline(context.Background())
	if err != nil || res.Disabled != 0 || res.Skipped != 0 || res.Failed != 0 {
		t.Fatalf("second run = %+v, %v, want nothing", res, err)
	}
}

// UA-AC7 (notice): the recipients are the active holders of user:update for whom the account is visible by user BR1.
func TestUAAC7_TheNoticeFollowsTheVisibilityOfUserBR1(t *testing.T) {
	update := []string{rbac.UserUpdate}
	cases := []struct {
		name   string
		target func(e *env) string
		want   map[string]int
	}{
		{
			name: "a target that holds company:access:all and lists A reaches the all-scope holder only",
			target: func(e *env) string {
				return e.noEmployeeAccount("target", []string{rbac.CompanyAccessAll}, e.companyMDL)
			},
			want: map[string]int{"admin-mdl": 0, "admin-flb": 0, "admin-all": 1},
		},
		{
			name: "a target with a list reaches the holders that share a company and the all-scope holder",
			target: func(e *env) string {
				return e.noEmployeeAccount("target", []string{"employee:read"}, e.companyMDL)
			},
			want: map[string]int{"admin-mdl": 1, "admin-flb": 0, "admin-all": 1},
		},
		{
			name: "a target with an empty list reaches the all-scope holder only",
			target: func(e *env) string {
				return e.noEmployeeAccount("target", []string{"employee:read"})
			},
			want: map[string]int{"admin-mdl": 0, "admin-flb": 0, "admin-all": 1},
		},
		{
			name: "a target of a system Position reaches the all-scope holder only",
			target: func(e *env) string {
				e.noEmployeeAccount("target", []string{"employee:read"}, e.companyMDL)
				mustExec(e.t, e.pool, `UPDATE positions SET is_system = true WHERE id = 'pos-target'`)
				return "target"
			},
			want: map[string]int{"admin-mdl": 0, "admin-flb": 0, "admin-all": 1},
		},
		{
			name: "a target of the developer Role reaches the all-scope holder only",
			target: func(e *env) string {
				e.ensureImportSettings()
				dbtest.SeedPosition(e.t, e.pool, "pos-dev", nil, false)
				dbtest.SeedRole(e.t, e.pool, "developer", "div", "pos-dev", []string{"employee:read"})
				dbtest.SeedAccount(e.t, e.pool, "target", "ACTIVE", "developer")
				mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('target', $1)`, e.companyMDL)
				mustExec(e.t, e.pool, `UPDATE accounts SET must_change_password = true, default_password_since = $1::timestamptz WHERE id = 'target'`, noEmployeeSince)
				return "target"
			},
			want: map[string]int{"admin-mdl": 0, "admin-flb": 0, "admin-all": 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.deadlineHolder("admin-mdl", "ACTIVE", update, e.companyMDL)
			e.deadlineHolder("admin-flb", "ACTIVE", update, e.companyFLB)
			e.deadlineHolder("admin-all", "ACTIVE", []string{rbac.UserUpdate, rbac.CompanyAccessAll})
			// Never a recipient: no user:update key, a SUSPENDED account, and the employee:manage key alone (BR38 is for
			// an account with an employee).
			e.deadlineHolder("nokey-mdl", "ACTIVE", []string{"user:read"}, e.companyMDL)
			e.deadlineHolder("susp-mdl", "SUSPENDED", update, e.companyMDL)
			e.deadlineHolder("manage-mdl", "ACTIVE", []string{rbac.EmployeeManage}, e.companyMDL)
			account := tc.target(e)

			res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30))
			if err != nil || res.Disabled != 1 {
				t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
			}
			for id, want := range tc.want {
				if got := e.notificationsOf(id); got != want {
					t.Fatalf("notifications of %s = %d, want %d", id, got, want)
				}
			}
			for _, id := range []string{"nokey-mdl", "susp-mdl", "manage-mdl", account} {
				if got := e.notificationsOf(id); got != 0 {
					t.Fatalf("notifications of %s = %d, want 0", id, got)
				}
			}
			var message string
			if err := e.pool.QueryRow(context.Background(), `SELECT message FROM notifications WHERE account_id = 'admin-all'`).Scan(&message); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(message, account) || strings.Contains(message, account+"@example.test") {
				t.Fatalf("notice %q lacks the account id or holds the email", message)
			}
		})
	}
}

// An account with an employee keeps the notice of BR38: the holders of employee:manage, not the holders of user:update.
func TestUAAC7_AnAccountWithAnEmployeeStillNotifiesTheHoldersOfEmployeeManage(t *testing.T) {
	e := newEnv(t)
	e.deadlineHolder("manage-mdl", "ACTIVE", []string{rbac.EmployeeManage}, e.companyMDL)
	e.deadlineHolder("update-mdl", "ACTIVE", []string{rbac.UserUpdate}, e.companyMDL)
	out := e.flagged("2026-12-22T10:00:00+07:00")

	if res, err := e.runDeadline(atWIB(2027, 1, 22, 0, 30)); err != nil || res.Disabled != 1 {
		t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
	}
	if got := e.accountStatusOf(out.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}
	if got := e.notificationsOf("manage-mdl"); got != 1 {
		t.Fatalf("notifications of the employee:manage holder = %d, want 1", got)
	}
	if got := e.notificationsOf("update-mdl"); got != 0 {
		t.Fatalf("notifications of the user:update holder = %d, want 0", got)
	}
}

// AA-AC33 (job part): the job leaves a live link unvoided. The redeem side is tested in internal/app.
func TestAAAC33_TheJobLeavesALiveLinkUnvoided(t *testing.T) {
	e := newEnv(t)
	account := e.noEmployeeAccount("user-link", []string{"employee:read"}, e.companyMDL)
	// s16-F1: the link is issued on the day before the job time, so it is still live at the job time. With the default
	// clock the 7 days end before 22 January 2027, and a job that voids only a live link would pass this test.
	jobAt := atWIB(2027, 1, 22, 0, 30)
	issued, err := accountlink.NewWithFixedClock(atWIB(2027, 1, 21, 0, 30)()).Issue(context.Background(), e.pool, accountlink.IssueInput{
		AccountID: account, IssuedByName: "HR Admin",
		Lifetimes: accountlink.Lifetimes{Activate: 7 * 24 * time.Hour, Reset: time.Hour},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !issued.ExpiresAt.After(jobAt()) {
		t.Fatalf("link expires %v, not after the job time %v: the premise of a live link is gone", issued.ExpiresAt, jobAt())
	}

	if res, err := e.runDeadline(jobAt); err != nil || res.Disabled != 1 {
		t.Fatalf("run = %+v, %v, want 1 disabled", res, err)
	}
	if got := queryString(t, e.pool, `SELECT status::text FROM accounts WHERE id = $1`, account); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM account_links WHERE id = $1 AND used_at IS NULL AND voided_at IS NULL`, issued.ID); got != 1 {
		t.Fatal("the job used or voided the live link")
	}
}

// The employee row of an account is deleted between the select and the lock: the job skips it and keeps the sessions.
// A null employee_id of the no-employee path is never read this way (the UAAC7 tests above).
func TestUAAC7_AnEmployeeRowDeletedBetweenTheSelectAndTheLockIsSkipped(t *testing.T) {
	h := newHTTPEnv(t)
	account := h.noEmployeeAccount("user-gone", []string{"employee:read"}, h.companyMDL)
	h.giveSession(account)
	// A minimal employee row with no dependent rows, so a plain DELETE passes the restrict keys.
	mustExec(t, h.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('emp-gone', 'DL000000001', $1, $2, 'ACTIVE', 'Gone Person', '2026-01-01', now())`, h.companyMDL, account)
	release := h.holdTx(func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM employees WHERE id = 'emp-gone' FOR UPDATE`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM employees WHERE id = 'emp-gone'`)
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
	if status := h.accountStatusOfAccount(account); status != "ACTIVE" {
		t.Fatalf("account = %s, want ACTIVE", status)
	}
	if n := h.liveSessions(account); n != 1 {
		t.Fatalf("live sessions = %d, want 1", n)
	}
}

// N4 (held lock): a held session lock makes the job wait, and then it runs. Both paths take the same lock: the
// no-employee path directly, the employee path after the employee row.
func TestUAAC7_AHeldSessionLockMakesTheJobWaitAndThenRun(t *testing.T) {
	cases := []struct {
		name    string
		account func(h *httpEnv) string
	}{
		{"no employee", func(h *httpEnv) string {
			return h.noEmployeeAccount("user-held", []string{"employee:read"}, h.companyMDL)
		}},
		{"with an employee", func(h *httpEnv) string {
			return h.accountIDOf(h.flagged("2026-12-22T10:00:00+07:00").Id)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHTTPEnv(t)
			account := tc.account(h)
			h.giveSession(account)
			release := h.holdTx(func(ctx context.Context, tx pgx.Tx) error { return accountadmin.LockSessions(ctx, tx, account) })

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
			select {
			case got := <-done:
				t.Fatalf("the job finished while the session lock was held: %+v, %v", got.res, got.err)
			case <-time.After(200 * time.Millisecond):
			}
			if status := h.accountStatusOfAccount(account); status != "ACTIVE" {
				t.Fatalf("account = %s while the lock is held, want ACTIVE", status)
			}
			release()
			got := <-done
			if got.err != nil || got.res.Disabled != 1 {
				t.Fatalf("run = %+v, %v, want 1 disabled", got.res, got.err)
			}
			if status := h.accountStatusOfAccount(account); status != "SUSPENDED" {
				t.Fatalf("account = %s, want SUSPENDED", status)
			}
			if n := h.liveSessions(account); n != 0 {
				t.Fatalf("live sessions = %d, want 0", n)
			}
		})
	}
}
