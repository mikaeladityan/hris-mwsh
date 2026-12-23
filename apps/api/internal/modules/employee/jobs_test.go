package employee_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// atUTC is a fixed clock in UTC, so the zone of the clock never equals the business zone.
func atUTC(y int, m time.Month, d, hh, mm int) func() time.Time {
	return func() time.Time { return time.Date(y, m, d, hh, mm, 0, 0, time.UTC) }
}

// startService is the module service of the job: the clock is fixed and the log goes to buf.
func (e *env) startService(now func() time.Time, buf *bytes.Buffer) *employee.Service {
	e.t.Helper()
	return employee.NewService(e.pool, slog.New(slog.NewTextHandler(buf, nil)), now, "Asia/Jakarta", defaultPassword,
		hrsettings.NewPolicy(settings.NewReader()))
}

// waiting creates an employee that starts on joinDate (in the future of the env clock, so PRE_ONBOARDING).
func (e *env) waiting(joinDate string) contract.ResponseEmployee {
	e.t.Helper()
	in := e.body()
	in.JoinDate = date(joinDate)
	out := e.created(in)
	if out.Status != contract.EmployeeStatus("PRE_ONBOARDING") {
		e.t.Fatalf("status = %s, want PRE_ONBOARDING", out.Status)
	}
	return out
}

func (e *env) statusOf(id string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT status::text FROM employees WHERE id = $1`, id)
}

func (e *env) accountStatusOf(id string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT a.status::text FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.id = $1`, id)
}

func (e *env) historyOf(id string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1`, id)
}

func TestE_AC40_TheDailyJobStartsAnEmployeeOnTheJoinDateInTheBusinessZoneAndASecondRunChangesNothing(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")
	buf := &bytes.Buffer{}

	// 2027-01-31 23:59 in Jakarta (16:59 UTC): the day has not come.
	res, err := e.startService(atUTC(2027, 1, 31, 16, 59), buf).StartDue(context.Background())
	if err != nil || res.Started != 0 {
		t.Fatalf("run on 2027-01-31 = %+v, %v, want nothing started", res, err)
	}
	if got := e.statusOf(out.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status on 2027-01-31 = %s, want PRE_ONBOARDING", got)
	}

	// 2027-02-01 00:01 in Jakarta (17:01 UTC on 01-31): the join date came.
	svc := e.startService(atUTC(2027, 1, 31, 17, 1), buf)
	res, err = svc.StartDue(context.Background())
	if err != nil || res.Started != 1 {
		t.Fatalf("run on 2027-02-01 = %+v, %v, want 1 started", res, err)
	}
	if got := e.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("status on 2027-02-01 = %s, want ACTIVE", got)
	}
	if got := e.accountStatusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("account status = %s, want ACTIVE", got)
	}
	if got := e.historyOf(out.Id); got != 2 {
		t.Fatalf("history rows = %d, want 2 (create and start)", got)
	}
	var reason, actor, actorID string
	if err := e.pool.QueryRow(context.Background(), `SELECT r.code, h.actor_name, COALESCE(h.actor_account_id, '')
		FROM employee_status_history h JOIN reference_list_items r ON r.kind = h.reason_kind AND r.id = h.reason_id
		WHERE h.employee_id = $1 ORDER BY h.created_at DESC, h.id DESC LIMIT 1`, out.Id).Scan(&reason, &actor, &actorID); err != nil {
		t.Fatal(err)
	}
	if reason != "START_DATE" || actor != "system" || actorID != "" {
		t.Fatalf("start row = reason %q actor %q account %q, want START_DATE, system, none", reason, actor, actorID)
	}
	line := queryString(t, e.pool, `SELECT activity::text || ' ' || description || ' ' || email FROM logging_activities ORDER BY id DESC LIMIT 1`)
	if !strings.Contains(line, out.EmployeeNumber) || !strings.Contains(line, out.Id) || !strings.Contains(line, "system@system.local") {
		t.Fatalf("activity line %q lacks the number, the id, or the system actor", line)
	}

	// A second run changes nothing.
	activity, updated := e.rows().activity, queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, out.Id)
	res, err = svc.StartDue(context.Background())
	if err != nil || res.Started != 0 || res.Skipped != 0 {
		t.Fatalf("second run = %+v, %v, want nothing", res, err)
	}
	if got := e.historyOf(out.Id); got != 2 {
		t.Fatalf("history rows after a second run = %d, want 2", got)
	}
	if got := e.rows().activity; got != activity {
		t.Fatalf("activity rows after a second run = %d, want %d", got, activity)
	}
	if got := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, out.Id); got != updated {
		t.Fatal("a second run touched the employee row")
	}
}

func TestE_AC40_AMissedTickIsCaughtUpAndOnlyDueEmployeesStart(t *testing.T) {
	e := newEnv(t)
	late := e.waiting("2027-01-05")  // due since a few days
	later := e.waiting("2027-03-01") // not due
	cancelled := e.waiting("2027-01-06")
	mustExec(t, e.pool, `UPDATE employees SET status = 'CANCELLED', account_id = NULL WHERE id = $1`, cancelled.Id)

	res, err := e.startService(atUTC(2027, 2, 1, 3, 0), &bytes.Buffer{}).StartDue(context.Background())
	if err != nil || res.Started != 1 {
		t.Fatalf("run = %+v, %v, want 1 started", res, err)
	}
	if got := e.statusOf(late.Id); got != "ACTIVE" {
		t.Fatalf("late status = %s, want ACTIVE", got)
	}
	if got := e.statusOf(later.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("not-due status = %s, want PRE_ONBOARDING", got)
	}
	if got := e.statusOf(cancelled.Id); got != "CANCELLED" {
		t.Fatalf("cancelled status = %s, want CANCELLED", got)
	}
}

func TestE_AC9_ARowThatFailsTheRequiredFieldCheckStaysAndLogsWhileTheOthersStart(t *testing.T) {
	e := newEnv(t)
	e.setSetting("employee.required_fields", `{"fields":[]}`)
	bad := e.body()
	bad.JoinDate, bad.Phone = date("2027-02-01"), nil
	missingPhone := e.created(bad)
	good := e.waiting("2027-02-01")
	e.setSetting("employee.required_fields", `{"fields":["phone"]}`)

	buf := &bytes.Buffer{}
	svc := e.startService(atUTC(2027, 2, 1, 3, 0), buf)
	res, err := svc.StartDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Started != 1 || res.Skipped != 1 || res.Failed != 0 {
		t.Fatalf("run = %+v, want 1 started and 1 skipped", res)
	}
	if got := e.statusOf(missingPhone.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status of the incomplete row = %s, want PRE_ONBOARDING", got)
	}
	if got := e.accountStatusOf(missingPhone.Id); got != "PENDING" {
		t.Fatalf("account of the incomplete row = %s, want PENDING", got)
	}
	if got := e.historyOf(missingPhone.Id); got != 1 {
		t.Fatalf("history of the incomplete row = %d, want 1 (the create row)", got)
	}
	if got := e.statusOf(good.Id); got != "ACTIVE" {
		t.Fatalf("status of the complete row = %s, want ACTIVE", got)
	}
	log := buf.String()
	if !strings.Contains(log, missingPhone.EmployeeNumber) || !strings.Contains(log, "phone") {
		t.Fatalf("log %q lacks the number and the missing field", log)
	}
	if strings.Contains(log, "081234567890") || strings.Contains(log, "@test.local") {
		t.Fatalf("log %q holds a personal value", log)
	}

	// Once HR adds the phone, the next run starts it.
	mustExec(t, e.pool, `UPDATE employees SET phone = '081200000000' WHERE id = $1`, missingPhone.Id)
	res, err = svc.StartDue(context.Background())
	if err != nil || res.Started != 1 {
		t.Fatalf("next run = %+v, %v, want 1 started", res, err)
	}
	if got := e.statusOf(missingPhone.Id); got != "ACTIVE" {
		t.Fatalf("status after the fix = %s, want ACTIVE", got)
	}
}

// D12: two runs at the same time (a restart near a tick) start an employee once.
func TestE_AC40_TwoRunsAtTheSameTimeStartTheEmployeeOnce(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")
	svc := e.startService(atUTC(2027, 2, 1, 3, 0), &bytes.Buffer{})

	var wg sync.WaitGroup
	results := make([]employee.StartResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = svc.StartDue(context.Background())
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if total := results[0].Started + results[1].Started; total != 1 {
		t.Fatalf("started = %+v, want exactly 1 in total", results)
	}
	if got := e.historyOf(out.Id); got != 2 {
		t.Fatalf("history rows = %d, want 2", got)
	}
	if got := e.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", got)
	}
}

func TestE_AC40_TheWorkerRunsTheStartAndAStoppedContextStopsTheRun(t *testing.T) {
	e := newEnv(t)
	out := e.waiting("2027-02-01")
	worker := employee.NewStartWorker(e.startService(atUTC(2027, 2, 1, 3, 0), &bytes.Buffer{}))
	job := &river.Job[employee.StartArgs]{JobRow: &rivertype.JobRow{ID: 1}}

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if err := worker.Work(stopped, job); err == nil {
		t.Fatal("a cancelled context finished the run without an error, want an error so River retries")
	}
	if got := e.statusOf(out.Id); got != "PRE_ONBOARDING" {
		t.Fatalf("status after a cancelled run = %s, want PRE_ONBOARDING", got)
	}

	if err := worker.Work(context.Background(), job); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if got := e.statusOf(out.Id); got != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", got)
	}
}

func TestE_AC40_TheScheduleFiresEveryDayJustAfterMidnightInTheBusinessZone(t *testing.T) {
	next := employee.StartSchedule().Next
	for _, tc := range []struct{ from, want string }{
		{"2027-01-31T10:00:00Z", "2027-01-31T17:05:00Z"}, // 00:05 WIB of 02-01
		{"2027-01-31T17:05:00Z", "2027-02-01T17:05:00Z"}, // the tick itself: the next day
		{"2027-01-31T17:04:59Z", "2027-01-31T17:05:00Z"},
		{"2027-02-01T00:00:00Z", "2027-02-01T17:05:00Z"},
	} {
		from, _ := time.Parse(time.RFC3339, tc.from)
		want, _ := time.Parse(time.RFC3339, tc.want)
		if got := next(from); !got.Equal(want) {
			t.Fatalf("Next(%s) = %s, want %s", tc.from, got.UTC().Format(time.RFC3339), tc.want)
		}
	}
}

func TestJ07_TheStartJobIsRegisteredWithAFixedPeriodicJobAndTheKindIsStable(t *testing.T) {
	e := newEnv(t)
	if (employee.StartArgs{}).Kind() != jobs.KindEmployeeStart || jobs.KindEmployeeStart != "employee_start" {
		t.Fatalf("kind = %q, want employee_start", employee.StartArgs{}.Kind())
	}
	workers := river.NewWorkers()
	periodic, err := employee.RegisterJobs(workers, deps.Deps{
		Pool: e.pool, Config: config.Config{NewAccountDefaultPassword: defaultPassword, BusinessTimeZone: "Asia/Jakarta"},
		Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), Now: clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The start job, the import cleanup job (plan T17), and the password deadline job (plan T20) each have one fixed
	// periodic entry.
	if len(periodic) != 3 {
		t.Fatalf("periodic jobs = %d, want 3", len(periodic))
	}
	if (employee.PasswordDeadlineArgs{}).Kind() != jobs.KindEmployeePasswordDeadline || jobs.KindEmployeePasswordDeadline != "employee_password_deadline" {
		t.Fatalf("deadline kind = %q, want employee_password_deadline", employee.PasswordDeadlineArgs{}.Kind())
	}
	if (employee.ImportCleanupArgs{}).Kind() != jobs.KindEmployeeImportCleanup || jobs.KindEmployeeImportCleanup != "employee_import_cleanup" {
		t.Fatalf("cleanup kind = %q, want employee_import_cleanup", employee.ImportCleanupArgs{}.Kind())
	}
	if _, err := jobs.NewWorkerClient(e.pool, workers, periodic); err != nil {
		t.Fatalf("worker client with the start job: %v", err)
	}
	// A second registration on the same workers is a programming error that River reports.
	if _, err := employee.RegisterJobs(workers, deps.Deps{Pool: e.pool, Logger: slog.Default(), Now: clock}); err == nil {
		t.Fatal("a second registration of the worker succeeded, want an error")
	}
}
