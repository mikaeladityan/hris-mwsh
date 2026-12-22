package calendar_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func fakeJob[T river.JobArgs](args T) *river.Job[T] {
	return &river.Job[T]{JobRow: &rivertype.JobRow{ID: 1}, Args: args}
}

// testClock is the clock of the service and the workers. A test moves it between the steps.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// notifyEnv is a fixture whose service has the real notifier, with templates seeded and a clock that moves.
type notifyEnv struct {
	*fixture
	clock *testClock
	deps  deps.Deps
}

var (
	day20 = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	day23 = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
)

// newNotifyEnv seeds the three templates of the module (the same texts as the catalog) and clears the notification
// rows and the River jobs of the earlier tests. withJobs gives the notifier an insert-only River client.
func newNotifyEnv(t *testing.T, start time.Time, withJobs bool) *notifyEnv {
	t.Helper()
	f := newFixtureAt(t, start)
	clock := &testClock{t: start}
	e := &notifyEnv{fixture: f, clock: clock}
	e.seedTemplates()
	mustExec(t, f.pool, `DELETE FROM notifications`)
	e.deps = deps.Deps{
		Pool: f.pool, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: clock.now,
		Config: config.Config{BusinessTimeZone: "Asia/Jakarta"},
	}
	if withJobs {
		ctx := context.Background()
		if err := jobs.Migrate(ctx, f.pool); err != nil {
			t.Fatal(err)
		}
		mustExec(t, f.pool, `DELETE FROM river_job WHERE kind LIKE 'calendar_%'`)
		client, err := jobs.NewInsertOnlyClient(f.pool)
		if err != nil {
			t.Fatal(err)
		}
		e.deps.Jobs = client
		t.Cleanup(func() { mustExec(t, f.pool, `DELETE FROM river_job WHERE kind LIKE 'calendar_%'`) })
	}
	f.svc = calendar.NewNotifyingService(e.deps)
	return e
}

func (e *notifyEnv) seedTemplates() {
	e.t.Helper()
	for _, tpl := range []struct{ key, name, title, body string }{
		{"calendar.change_submitted", "Perubahan kalender menunggu persetujuan", "Persetujuan kalender menunggu: {subject}",
			"{maker_name} mengajukan perubahan kalender {subject}. Langkah {step_order} menunggu keputusan Anda."},
		{"calendar.change_decided", "Perubahan kalender sudah diputuskan", "Perubahan kalender {decision}: {subject}",
			"{checker_name} memutuskan perubahan kalender {subject}. Hasil: {decision}."},
		{"calendar.step_escalated", "Langkah persetujuan kalender melewati batas waktu", "Persetujuan kalender terlambat: {subject}",
			"Langkah {step_order} perubahan kalender {subject} dari {maker_name} melewati batas waktu. Anda dapat memutuskannya."},
	} {
		mustExec(e.t, e.pool, `INSERT INTO templates (key, name, kind, allowed_placeholders, updated_at)
			VALUES ($1, $2, 'notification', '{}', now()) ON CONFLICT (key) DO NOTHING`, tpl.key, tpl.name)
		mustExec(e.t, e.pool, `DELETE FROM template_versions WHERE template_key = $1`, tpl.key)
		mustExec(e.t, e.pool, `INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
			VALUES ($1, $2, $3, '2026-01-01', now())`, tpl.key, tpl.title, tpl.body)
	}
	e.t.Cleanup(func() {
		mustExec(e.t, e.pool, `DELETE FROM template_versions WHERE template_key LIKE 'calendar.%'`)
	})
}

// holder is an active account of company A whose role holds the key in the database. The notifier reads the
// holders from the database, not from a token.
func (e *notifyEnv) holder(id, key string) auth.User {
	e.t.Helper()
	role := seedRoleOf(e.t, e.pool, id, []string{key})
	accountID := seedAccount(e.t, e.pool, id, "ACTIVE", role)
	mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, e.companyA)
	return auth.User{ID: accountID, Email: id + "@example.test", Perms: []string{rbac.CalendarRead, key}}
}

// notified counts the notifications of an account whose title or message holds the text.
func (e *notifyEnv) notified(account, text string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1 AND (title || ' ' || message) LIKE '%' || $2 || '%'`, acctID(account), text)
}

func (e *notifyEnv) notifiedAll(account string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1`, acctID(account))
}

// systemLines counts the activity lines of the system: a job has no request user, so its lines name `system` (BR20).
func (e *notifyEnv) systemLines() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'system'`)
}

func (e *notifyEnv) runExpiry() error {
	e.t.Helper()
	return calendar.NewExpireChangesWorker(e.deps).Work(context.Background(), fakeJob(calendar.ExpireChangesArgs{}))
}

func (e *notifyEnv) runEscalation(changeID string, step int32) error {
	e.t.Helper()
	return calendar.NewStepEscalationWorker(e.deps).Work(context.Background(), fakeJob(calendar.StepEscalationArgs{ChangeID: changeID, StepOrder: step}))
}

func (e *notifyEnv) jobCount(kind string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = $1`, kind)
}

// J07: the kind names are stored in river_job. The schedule is hourly.
func TestJobKindsAndTheScheduleAreTheStoredNames(t *testing.T) {
	if got := (calendar.StepEscalationArgs{}).Kind(); got != "calendar_step_escalation" {
		t.Fatalf("escalation kind = %q", got)
	}
	if got := (calendar.ExpireChangesArgs{}).Kind(); got != "calendar_expire_changes" {
		t.Fatalf("expiry kind = %q", got)
	}
	if calendar.KindStepEscalation != "calendar_step_escalation" || calendar.KindExpireChanges != "calendar_expire_changes" {
		t.Fatal("a kind constant changed")
	}
	from := time.Date(2026, 12, 23, 10, 20, 0, 0, time.UTC)
	if next := calendar.ExpireSchedule().Next(from); !next.Equal(time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("next run = %v, want 11:00 UTC: the schedule is hourly", next)
	}
	periodic, err := calendar.RegisterJobs(river.NewWorkers(), deps.Deps{})
	if err != nil || len(periodic) != 2 {
		t.Fatalf("periodic jobs = %d, err = %v, want 2: expiry and source sync (J09)", len(periodic), err)
	}
}

// J06: a payload that no retry fixes is cancelled, not retried.
func TestTheEscalationJobCancelsAPayloadThatIsNotValid(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	for name, args := range map[string]calendar.StepEscalationArgs{
		"no change id":    {ChangeID: "", StepOrder: 1},
		"step zero":       {ChangeID: "c1", StepOrder: 0},
		"step over limit": {ChangeID: "c1", StepOrder: 11},
	} {
		err := calendar.NewStepEscalationWorker(e.deps).Work(context.Background(), fakeJob(args))
		var cancelled *river.JobCancelError
		if !errors.As(err, &cancelled) {
			t.Errorf("%s: err = %v, want a JobCancelError", name, err)
		}
	}
}

// C-AC28, J02: a new request tells the holders of the step 1 key once and nobody else, the maker included. The
// escalation job of step 1 is queued in the submit transaction for the due time. A replay adds nothing.
func TestSubmitNotifiesTheHoldersOfStepOneAndQueuesTheEscalationAtTheDueTime(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	key := e.key()

	change, err := e.submitAs(e.as(e.hr), key, e.add("2027-03-11"))
	if err != nil {
		t.Fatal(err)
	}

	if e.notified(h1.ID, "Kalender Kantor") != 1 || e.notified(h1.ID, "hr@example.test") != 1 || e.notified(h1.ID, "Langkah 1") != 1 {
		t.Fatalf("holder of step 1: rows = %d, want 1 with the calendar, the maker, and the step", e.notifiedAll(h1.ID))
	}
	if e.notifiedAll(h2.ID) != 0 || e.notifiedAll("hr") != 0 {
		t.Fatalf("step 2 holder = %d, maker = %d, want none", e.notifiedAll(h2.ID), e.notifiedAll("hr"))
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1 AND link = $2`, h1.ID, "/calendar/changes/"+change.ID); n != 1 {
		t.Fatalf("rows with the link of the request = %d, want 1", n)
	}
	due := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_step_escalation' AND (args->>'step_order')::int = 1
		AND args->>'change_id' = $1 AND scheduled_at = $2`, change.ID, due); n != 1 {
		t.Fatalf("escalation jobs at the due time = %d, want 1", n)
	}
	if _, err := e.submitAs(e.as(e.hr), key, e.add("2027-03-11")); err != nil {
		t.Fatal(err)
	}
	if e.jobCount("calendar_step_escalation") != 1 || e.notifiedAll(h1.ID) != 1 {
		t.Fatalf("after the replay: jobs = %d, rows = %d, want 1 and 1", e.jobCount("calendar_step_escalation"), e.notifiedAll(h1.ID))
	}
}

// C-AC28: the approval of a step tells the holders of the next step and queues its escalation. The final approval
// tells the maker.
func TestAStepApprovalNotifiesTheNextHoldersAndTheFinalApprovalNotifiesTheMaker(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	change := e.mustSubmit(e.add("2027-03-11"))

	e.mustApprove(h1, change.ID)

	if e.notified(h2.ID, "Langkah 2") != 1 || e.notifiedAll(h2.ID) != 1 {
		t.Fatalf("step 2 holder: rows = %d, want 1 for step 2", e.notifiedAll(h2.ID))
	}
	if e.jobCount("calendar_step_escalation") != 2 {
		t.Fatalf("escalation jobs = %d, want 2 (step 1 and step 2)", e.jobCount("calendar_step_escalation"))
	}
	if e.notifiedAll("hr") != 0 {
		t.Fatalf("maker rows = %d before the final decision", e.notifiedAll("hr"))
	}

	e.mustApprove(h2, change.ID)

	if e.notified("hr", "disetujui") != 1 || e.notified("hr", "h-2@example.test") != 1 || e.notifiedAll("hr") != 1 {
		t.Fatalf("maker rows = %d, want 1 that names the decision and the checker", e.notifiedAll("hr"))
	}
}

// BR17: a reject tells the maker.
func TestARejectNotifiesTheMaker(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	change := e.mustSubmit(e.add("2027-03-11"))

	if _, err := e.svc.RejectChange(e.as(h1), change.ID, "tidak sesuai"); err != nil {
		t.Fatal(err)
	}

	if e.notified("hr", "ditolak") != 1 || e.notifiedAll("hr") != 1 {
		t.Fatalf("maker rows = %d, want 1 with the decision", e.notifiedAll("hr"))
	}
}

// BR17: a cancel tells the maker and the holders of the step that waited. The holders read the decision, not a
// request that waits for them.
func TestACancelNotifiesTheMakerAndTheHoldersOfTheStepThatWaited(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	change := e.mustSubmit(e.add("2027-03-11"))
	e.mustApprove(h1, change.ID)

	if _, err := e.svc.CancelChange(e.as(e.hr), change.ID); err != nil {
		t.Fatal(err)
	}

	if e.notified("hr", "dibatalkan") != 1 {
		t.Fatalf("maker cancel rows = %d, want 1", e.notified("hr", "dibatalkan"))
	}
	if e.notified(h2.ID, "dibatalkan") != 1 || e.notified(h2.ID, "Langkah") != 1 {
		t.Fatalf("holder of the waiting step: cancel rows = %d, step rows = %d, want 1 and 1 (the opening)", e.notified(h2.ID, "dibatalkan"), e.notified(h2.ID, "Langkah"))
	}
	if e.notifiedAll(h1.ID) != 1 {
		t.Fatalf("holder of the closed step 1 = %d rows, want only the submit row", e.notifiedAll(h1.ID))
	}
}

// BR17: a notification failure never rolls the decision back. Without a template version nothing is written, and the
// request, its steps, and the applied entry stay.
func TestAMissingTemplateDoesNotRollBackTheSubmitOrTheDecision(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	mustExec(t, e.pool, `DELETE FROM template_versions WHERE template_key LIKE 'calendar.%'`)

	change, err := e.submit(e.add("2027-03-11"))
	if err != nil {
		t.Fatal(err)
	}
	e.mustApprove(h1, change.ID)
	e.mustApprove(h2, change.ID)

	if e.status(change.ID) != "APPROVED" || e.entryCount() != 1 {
		t.Fatalf("status = %s, entries = %d, want APPROVED and 1", e.status(change.ID), e.entryCount())
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM notifications`); n != 0 {
		t.Fatalf("notifications = %d, want none", n)
	}
}

// C-AC29, BR18: the escalation job notifies the escalation target once when the step passes its due time. Before the
// due time it changes nothing. A rerun sends nothing. The holders of the step key hear nothing more.
func TestTheEscalationJobNotifiesTheEscalationTargetOnceAtTheDueTime(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	target := e.holder("esc", rbac.CompanyAccessAll)
	change := e.mustSubmit(e.add("2027-03-11"))

	e.clock.set(time.Date(2026, 12, 26, 9, 59, 0, 0, time.UTC))
	if err := e.runEscalation(change.ID, 1); err != nil {
		t.Fatal(err)
	}
	if e.notifiedAll(target.ID) != 0 {
		t.Fatalf("target rows before the due time = %d, want 0", e.notifiedAll(target.ID))
	}

	e.clock.set(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	if err := e.runEscalation(change.ID, 1); err != nil {
		t.Fatal(err)
	}
	if e.notified(target.ID, "Langkah 1") != 1 || e.notified(target.ID, "Kalender Kantor") != 1 || e.notifiedAll(target.ID) != 1 {
		t.Fatalf("target rows = %d, want 1 for step 1", e.notifiedAll(target.ID))
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE change_id = $1 AND step_order = 1 AND escalated_at IS NOT NULL`, change.ID); n != 1 {
		t.Fatalf("escalated steps = %d, want 1", n)
	}

	if err := e.runEscalation(change.ID, 1); err != nil {
		t.Fatal(err)
	}
	if e.notifiedAll(target.ID) != 1 || e.notifiedAll(h1.ID) != 1 {
		t.Fatalf("after a rerun: target rows = %d, step 1 holder rows = %d, want 1 and 1 (the submit row)", e.notifiedAll(target.ID), e.notifiedAll(h1.ID))
	}
	if e.status(change.ID) != "PENDING" || e.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("status = %s, steps = %s: an escalation decides nothing", e.status(change.ID), e.steps(change.ID))
	}
}

// BR18: a step that is decided, or a request that ended, is not escalated.
func TestTheEscalationJobChangesNothingForADecidedStepOrAnEndedRequest(t *testing.T) {
	e := newNotifyEnv(t, day23, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	target := e.holder("esc", rbac.CompanyAccessAll)
	decided := e.mustSubmit(e.add("2027-03-11"))
	e.mustApprove(h1, decided.ID)
	ended := e.mustSubmit(e.add("2027-03-12"))
	if _, err := e.svc.CancelChange(e.as(e.hr), ended.ID); err != nil {
		t.Fatal(err)
	}

	// Step 2 of the decided request opened at 2026-12-23 10:00 with 48 hours, so it is due at 2026-12-25 10:00.
	e.clock.set(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC))
	if err := e.runEscalation(decided.ID, 2); err != nil {
		t.Fatal(err)
	}
	e.clock.set(time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		id   string
		step int32
	}{{decided.ID, 1}, {ended.ID, 1}, {ended.ID, 2}} {
		if err := e.runEscalation(tc.id, tc.step); err != nil {
			t.Fatal(err)
		}
	}

	if e.notifiedAll(target.ID) != 0 {
		t.Fatalf("target rows = %d, want 0", e.notifiedAll(target.ID))
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_change_steps WHERE escalated_at IS NOT NULL`); n != 0 {
		t.Fatalf("escalated steps = %d, want 0", n)
	}
}

// C-AC65, BR8, BR39: the expiry job expires a request whose date has begun at one location of the company. The open
// steps are EXPIRED, nothing applies, the maker hears once, and a rerun changes nothing.
func TestTheExpiryJobExpiresTheWholeRequestWhoseDateHasBegun(t *testing.T) {
	e := newNotifyEnv(t, day20, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	change := e.mustSubmit(e.add("2026-12-30"))
	e.mustApprove(h1, change.ID)
	lines := e.systemLines()

	e.clock.set(time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)) // 2026-12-30 01:00 in Jayapura, still the 29th in Jakarta
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}

	if e.status(change.ID) != "EXPIRED" || e.steps(change.ID) != "1:APPROVED:h-1,2:EXPIRED:-" || e.entryCount() != 0 {
		t.Fatalf("status = %s, steps = %s, entries = %d", e.status(change.ID), e.steps(change.ID), e.entryCount())
	}
	if e.notified("hr", "kedaluwarsa") != 1 || e.notifiedAll("hr") != 1 {
		t.Fatalf("maker rows = %d, want 1 that says the request expired", e.notifiedAll("hr"))
	}
	if e.systemLines()-lines != 1 {
		t.Fatalf("activity lines of the system = %d, want 1 for the expiry", e.systemLines()-lines)
	}

	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}
	if e.notifiedAll("hr") != 1 || e.systemLines()-lines != 1 || e.status(change.ID) != "EXPIRED" {
		t.Fatalf("after a rerun: maker rows = %d, lines = %d, status = %s, want nothing more", e.notifiedAll("hr"), e.systemLines()-lines, e.status(change.ID))
	}
}

// C-AC65: a request whose dates have not begun at any location stays PENDING and untouched, and so does a request
// with a later date. A request that has begun beside them expires.
func TestTheExpiryJobLeavesARequestWhoseDateHasNotBegunUntouched(t *testing.T) {
	e := newNotifyEnv(t, day20, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	early := e.mustSubmit(e.add("2026-12-29")) // begun before the run
	e.mustApprove(h1, early.ID)
	notYet := e.mustSubmit(e.add("2026-12-30")) // 23:00 of the 29th in Jayapura: not begun anywhere
	later := e.mustSubmit(e.add("2027-03-11"))
	before := e.steps(notYet.ID)
	rows := e.notifiedAll("hr")

	e.clock.set(time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}

	if e.status(early.ID) != "EXPIRED" {
		t.Fatalf("early status = %s, want EXPIRED", e.status(early.ID))
	}
	if e.status(notYet.ID) != "PENDING" || e.steps(notYet.ID) != before || e.status(later.ID) != "PENDING" || e.steps(later.ID) != before {
		t.Fatalf("not begun: status = %s, steps = %s; later: status = %s, steps = %s; want PENDING and untouched", e.status(notYet.ID), e.steps(notYet.ID), e.status(later.ID), e.steps(later.ID))
	}
	if e.notifiedAll("hr")-rows != 1 {
		t.Fatalf("maker rows added = %d, want 1 (the expired request only)", e.notifiedAll("hr")-rows)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_changes WHERE id IN ($1, $2) AND decided_at IS NOT NULL`, notYet.ID, later.ID); n != 0 {
		t.Fatalf("decided requests among the untouched = %d, want 0", n)
	}
}

// C-AC60, BR36, C-AC65: a SYNC request has no maker. When it expires, the holders of the key of its first step hear it.
func TestTheExpiryOfASyncRequestNotifiesTheHoldersOfItsFirstStep(t *testing.T) {
	e := newNotifyEnv(t, day20, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	entryID := e.liveEntry("2026-12-30", "OFF", "Libur Nasional", "*")
	id := e.seedSync(syncItem{action: "REMOVE", entryID: entryID})

	e.clock.set(time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC))
	if err := e.runExpiry(); err != nil {
		t.Fatal(err)
	}

	if e.status(id) != "EXPIRED" {
		t.Fatalf("status = %s, want EXPIRED", e.status(id))
	}
	if e.notified(h1.ID, "kedaluwarsa") != 1 || e.notified(h1.ID, "Sistem") != 1 || e.notifiedAll(h2.ID) != 0 {
		t.Fatalf("first step holder rows = %d, second step holder rows = %d, want 1 and 0", e.notifiedAll(h1.ID), e.notifiedAll(h2.ID))
	}
	if queryString(t, e.pool, `SELECT status::text FROM calendar_entries WHERE id = $1`, entryID) != "LIVE" {
		t.Fatal("the entry changed although the request expired")
	}
}

// C-AC66, BR39, D12: the final approval and the expiry job run at once on a request whose date has begun. One
// expiry is stored, the maker hears once, and both callers end without an error that is not CHANGE_EXPIRED.
func TestTheFinalApprovalAndTheExpiryJobInParallelExpireTheRequestOnce(t *testing.T) {
	e := newNotifyEnv(t, day20, false)
	h1 := e.holder("h-1", rbac.CalendarApprove)
	h2 := e.holder("h-2", rbac.CalendarManage)
	for round, day := range []string{"2026-12-26", "2026-12-27", "2026-12-28", "2026-12-29"} {
		e.clock.set(day20)
		change := e.mustSubmit(e.add(day))
		e.mustApprove(h1, change.ID)
		before := e.notified("hr", "kedaluwarsa")
		e.clock.set(time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC))

		start := make(chan struct{})
		var approveErr, jobErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, approveErr = e.approve(h2, change.ID)
		}()
		go func() {
			defer wg.Done()
			<-start
			jobErr = e.runExpiry()
		}()
		close(start)
		wg.Wait()

		if jobErr != nil {
			t.Fatalf("round %d: job error = %v", round, jobErr)
		}
		wantApp(t, approveErr, 409, "CHANGE_EXPIRED")
		if e.status(change.ID) != "EXPIRED" || e.steps(change.ID) != "1:APPROVED:h-1,2:EXPIRED:-" || e.entryCount() != 0 {
			t.Fatalf("round %d: status = %s, steps = %s, entries = %d", round, e.status(change.ID), e.steps(change.ID), e.entryCount())
		}
		if got := e.notified("hr", "kedaluwarsa") - before; got != 1 {
			t.Fatalf("round %d: expiry notifications = %d, want exactly 1", round, got)
		}
	}
}
