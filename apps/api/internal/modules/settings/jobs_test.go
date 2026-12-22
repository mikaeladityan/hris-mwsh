package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func fakeJob[T river.JobArgs](args T) *river.Job[T] {
	return &river.Job[T]{JobRow: &rivertype.JobRow{ID: 1}, Args: args}
}

func (e *env) runEscalation(changeID string, step int32) error {
	e.t.Helper()
	w := settings.NewStepEscalationWorker(e.deps)
	return w.Work(context.Background(), fakeJob(settings.StepEscalationArgs{ChangeID: changeID, StepOrder: step}))
}

func (e *env) runExpiry() error {
	e.t.Helper()
	w := settings.NewExpireChangesWorker(e.deps)
	return w.Work(context.Background(), fakeJob(settings.ExpireChangesArgs{}))
}

func TestJobKindsAreTheNamesOfTheFlow(t *testing.T) { // N4
	// The literals are the stored names: a rename would orphan rows of river_job (J07).
	if got := (settings.StepEscalationArgs{}).Kind(); got != "settings_step_escalation" {
		t.Fatalf("escalation kind = %q", got)
	}
	if got := (settings.ExpireChangesArgs{}).Kind(); got != "settings_expire_changes" {
		t.Fatalf("expiry kind = %q", got)
	}
	if jobs.KindSettingsStepEscalation != "settings_step_escalation" || jobs.KindSettingsExpireChanges != "settings_expire_changes" {
		t.Fatal("a kind constant of platform/jobs changed")
	}
}

// ---- BR23: escalation (AC29) -----------------------------------------------------------------------------

// escalationFixture submits one change with a step of 24 hours whose escalation target holds only
// `company:access:all`, so the target never got the first notification of the step.
func escalationFixture(t *testing.T, clock *movingClock) (e *env, changeID string, maker, target actor) {
	t.Helper()
	e = newEnvAt(t, clock.now)
	e.seedApproval()
	e.workflow("", "2020-01-01", "", stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""})
	key := e.rate()
	maker = e.maker()
	target = e.checker(rbac.CompanyAccessAll)
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-06-01", "Naikkan"))
	return e, c.Id, maker, target
}

func TestEscalationNotifiesTheTargetOnceAndASecondRunSendsNone(t *testing.T) { // AC29
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, target := escalationFixture(t, clock)
	if n := e.notificationsOf(target.ID); n != 0 {
		t.Fatalf("target has %d notifications before the limit, want 0", n)
	}

	clock.set(time.Date(2027, 3, 2, 11, 0, 0, 0, jakarta)) // the limit of one day passed
	if err := e.runEscalation(id, 1); err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(target.ID); n != 1 {
		t.Fatalf("target has %d notifications after the first run, want 1", n)
	}
	var title string
	if err := e.pool.QueryRow(context.Background(), `SELECT title FROM notifications WHERE account_id = $1`, target.ID).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Lewat batas: Fixture "+rateKey {
		t.Fatalf("title = %q, want the rendered escalation template", title)
	}

	if err := e.runEscalation(id, 1); err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(target.ID); n != 1 {
		t.Fatalf("target has %d notifications after the second run, want 1", n)
	}
}

func TestEscalationOpensTheStepToTheEscalationTarget(t *testing.T) { // BR23
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, _ := escalationFixture(t, clock)
	if err := e.runEscalation(id, 1); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_change_steps WHERE change_id = $1 AND escalated_at IS NOT NULL`, id); n != 1 {
		t.Fatalf("%d escalated steps, want 1", n)
	}
}

func TestEscalationSendsNothingForAStepThatIsDecided(t *testing.T) {
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, target := escalationFixture(t, clock)
	e.reject(e.approver(), id, "Tidak")

	if err := e.runEscalation(id, 1); err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(target.ID); n != 0 {
		t.Fatalf("target has %d notifications for a decided step, want 0", n)
	}
}

func TestEscalationSendsNothingForAnExpiredChange(t *testing.T) { // D12
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, target := escalationFixture(t, clock)
	clock.set(time.Date(2027, 6, 2, 0, 30, 0, 0, jakarta)) // the start date 2027-06-01 began
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if st := e.changeRowByID(id).Status; st != "expired" {
		t.Fatalf("change status = %s, want expired", st)
	}

	if err := e.runEscalation(id, 1); err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(target.ID); n != 0 {
		t.Fatalf("target has %d notifications for an expired change, want 0", n)
	}
}

// The expiry has written the change but not committed yet. The escalation must wait on the change row
// and, after the commit, see a change that is no longer pending (D12).
func TestEscalationWaitsForAnExpiryInFlightAndSendsNothing(t *testing.T) {
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, target := escalationFixture(t, clock)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `UPDATE settings_changes SET status = 'expired', decided_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- e.runEscalation(id, 1) }()
	time.Sleep(300 * time.Millisecond) // the escalation reaches its UPDATE and waits on the row lock
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(target.ID); n != 0 {
		t.Fatalf("target has %d notifications for a change that expired first, want 0", n)
	}
}

func TestEscalationCancelsAPayloadThatNoRetryCanFix(t *testing.T) { // J06
	e := newEnv(t)
	for name, args := range map[string]settings.StepEscalationArgs{
		"empty change id": {ChangeID: "", StepOrder: 1},
		"step zero":       {ChangeID: missingID, StepOrder: 0},
	} {
		var cancelled *river.JobCancelError
		err := e.runEscalation(args.ChangeID, args.StepOrder)
		if !errors.As(err, &cancelled) {
			t.Errorf("%s: err = %v, want a JobCancelError", name, err)
		}
	}
}

func TestSubmitInsertsOneEscalationJobScheduledAtTheDueDate(t *testing.T) {
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e, id, _, _ := escalationFixture(t, clock)

	var args []byte
	var scheduled, due time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT args, scheduled_at FROM river_job
		WHERE kind = 'settings_step_escalation' AND args->>'change_id' = $1`, id).Scan(&args, &scheduled); err != nil {
		t.Fatalf("no escalation job for the change: %v", err)
	}
	if err := e.pool.QueryRow(context.Background(), `SELECT due_at FROM settings_change_steps WHERE change_id = $1 AND step_order = 1`, id).Scan(&due); err != nil {
		t.Fatal(err)
	}
	if !scheduled.Equal(due) {
		t.Fatalf("job scheduled at %v, want the due date %v", scheduled, due)
	}
	var got struct {
		ChangeID  string `json:"change_id"`
		StepOrder int    `json:"step_order"`
	}
	if err := json.Unmarshal(args, &got); err != nil || got.StepOrder != 1 {
		t.Fatalf("args = %s, err = %v", args, err)
	}
}

func TestApprovingStepOneInsertsTheEscalationJobOfStepTwo(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.seedApproval()
	two := []stepSpec{{rbac.SettingsApprove, rbac.CompanyAccessAll, 24, ""}, {rbac.SettingsApprove, rbac.CompanyAccessAll, 48, ""}}
	e.workflow("", "2020-01-01", "", two...)
	c := e.submitted(e.maker(), e.rate(), e.versionBody("global", nil, 5.5, "2027-06-01", "Naikkan"))
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), 200)

	n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'settings_step_escalation' AND args->>'change_id' = $1`, c.Id)
	if n != 2 {
		t.Fatalf("%d escalation jobs, want 2 (step one and step two)", n)
	}
}

// ---- BR18: expiry (job) ----------------------------------------------------------------------------------

func TestExpiryJobExpiresABegunChangeAndNotifiesTheMakerOnce(t *testing.T) { // BR18
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	maker := e.maker()
	begun := e.submitted(maker, e.rate(), e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	e.parameter("test.rate_two", "decimal", `{"type":"number","minimum":0,"maximum":100}`, `{"minimum":0,"maximum":100}`, true, "global")
	future := e.submitted(maker, "test.rate_two", e.versionBody("global", nil, 5.5, "2027-09-01", "Naikkan"))

	clock.set(time.Date(2027, 4, 2, 0, 30, 0, 0, jakarta))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if st := e.changeRowByID(begun.Id).Status; st != "expired" {
		t.Fatalf("begun change status = %s, want expired", st)
	}
	if st := e.changeRowByID(future.Id).Status; st != "pending" {
		t.Fatalf("future change status = %s, want pending", st)
	}
	if n := e.notificationsOf(maker.ID); n != 1 {
		t.Fatalf("maker has %d notifications, want 1", n)
	}

	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if n := e.notificationsOf(maker.ID); n != 1 {
		t.Fatalf("maker has %d notifications after a second run, want 1", n)
	}
}

func TestExpiryJobAppliesNoVersion(t *testing.T) { // BR18
	clock := newMovingClock(time.Date(2027, 3, 1, 10, 0, 0, 0, jakarta))
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	key := e.rate()
	e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	clock.set(time.Date(2027, 4, 2, 0, 30, 0, 0, jakarta))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("an expired change left %d versions", n)
	}
}

// An hourly schedule does not depend on a zone, so the string holds no hard-coded zone.
func TestExpiryCronNamesNoTimeZone(t *testing.T) {
	if strings.Contains(settings.ExpireCronSpec, "TZ=") {
		t.Fatalf("expire cron %q names a time zone", settings.ExpireCronSpec)
	}
}

func TestExpiryJobHasOneFixedPeriodicJobThatRunsEveryHour(t *testing.T) { // J09
	workers := river.NewWorkers()
	periodic, err := settings.RegisterJobs(workers, newEnv(t).deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(periodic) != 1 {
		t.Fatalf("periodic jobs = %d, want 1", len(periodic))
	}
	at := time.Date(2027, 3, 1, 10, 15, 0, 0, time.UTC)
	next := settings.ExpireSchedule().Next(at)
	if want := time.Date(2027, 3, 1, 11, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Fatalf("next run = %v, want %v", next, want)
	}
}
