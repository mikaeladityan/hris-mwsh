package calendar_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// calendarLock is the namespace of the calendar entries lock (registry 7_308_001).
const calendarLock = 7_308_001

// actor is an active account with the company A in its access list and the given keys. The step 1 key of the test
// flow is calendar:approve and the step 2 key is calendar:manage (seedWorkflow); both escalate to company:access:all.
func (f *fixture) actor(id string, perms ...string) auth.User {
	f.t.Helper()
	accountID := seedAccount(f.t, f.pool, id, "ACTIVE", "cal-role")
	mustExec(f.t, f.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, f.companyA)
	return auth.User{ID: accountID, Email: id + "@example.test", Perms: append([]string{rbac.CalendarRead}, perms...)}
}

// approvers are the holder of the step 1 key and the holder of the step 2 key.
func (f *fixture) approvers() (step1, step2 auth.User) {
	f.t.Helper()
	return f.actor("appr-1", rbac.CalendarApprove), f.actor("appr-2", rbac.CalendarManage)
}

// svcAt is the same service on the same database with another clock.
func (f *fixture) svcAt(now time.Time) *calendar.Service {
	return calendar.NewService(f.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return now }, "Asia/Jakarta")
}

func (f *fixture) approve(user auth.User, id string) (calendar.Change, error) {
	return f.svc.ApproveChange(f.as(user), id)
}

func (f *fixture) mustApprove(user auth.User, id string) calendar.Change {
	f.t.Helper()
	change, err := f.approve(user, id)
	if err != nil {
		f.t.Fatalf("approve as %s: %v", user.ID, err)
	}
	return change
}

// approved submits the items and approves both steps.
func (f *fixture) approved(items ...calendar.ChangeItemInput) calendar.Change {
	f.t.Helper()
	step1, step2 := f.approvers()
	change := f.mustSubmit(items...)
	f.mustApprove(step1, change.ID)
	return f.mustApprove(step2, change.ID)
}

func (f *fixture) status(changeID string) string {
	f.t.Helper()
	return queryString(f.t, f.pool, `SELECT status::text FROM calendar_changes WHERE id = $1`, changeID)
}

// steps is "order:status:decider" of every step, with "-" for no decider.
func (f *fixture) steps(changeID string) string {
	f.t.Helper()
	return relabel(queryString(f.t, f.pool, `SELECT string_agg(step_order::text || ':' || status::text || ':' || COALESCE(decided_by, '-'), ',' ORDER BY step_order)
		FROM calendar_change_steps WHERE change_id = $1`, changeID))
}

func (f *fixture) entryCount() int {
	f.t.Helper()
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM calendar_entries`)
}

func (f *fixture) linesOf(user auth.User) int {
	f.t.Helper()
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, user.Email)
}

// syncItem is one item of a seeded SYNC request. Only the fields that the action needs are set.
type syncItem struct{ action, entryID, day, effect, name string }

// seedSync inserts a PENDING SYNC request (no maker, a source run) with the two steps of the test flow, as the
// reconcile of T20 would write it. The submit time is the clock of the fixture.
func (f *fixture) seedSync(items ...syncItem) string {
	f.t.Helper()
	runID := queryString(f.t, f.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, finished_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'SUCCEEDED', now(), now()) RETURNING id`)
	id := queryString(f.t, f.pool, `INSERT INTO calendar_changes (calendar_id, status, origin, source_run_id, reason, workflow_version_id, submitted_at, updated_at)
		VALUES ($1, 'PENDING', 'SYNC', $2, 'sync', $3, $4, now()) RETURNING id`, f.cal.ID, runID, f.versionID, time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
	for i, it := range items {
		mustExec(f.t, f.pool, `INSERT INTO calendar_change_items (change_id, seq, action, entry_id, entry_date, effect, day_type_id, name)
			VALUES ($1, $2, $3::text::calendar_change_action, NULLIF($4::text, ''), NULLIF($5::text, '')::date, NULLIF($6::text, '')::text::calendar_effect,
			        CASE WHEN $3::text = 'ADD' THEN $7::text END, NULLIF($8::text, ''))`,
			id, i+1, it.action, it.entryID, it.day, it.effect, f.dayType, it.name)
	}
	mustExec(f.t, f.pool, `INSERT INTO calendar_change_steps (change_id, step_order, approver_permission, escalation_permission, time_limit_hours, status, due_at, updated_at) VALUES
		($1, 1, 'calendar:approve', 'company:access:all', 72, 'WAITING', $2, now()),
		($1, 2, 'calendar:manage', 'company:access:all', 48, 'WAITING', NULL, now())`, id, time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	return id
}

// assertBlocks fails when the call returns inside the wait: it should wait for a lock.
func assertBlocks(t *testing.T, done <-chan error, what string) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("%s returned (%v) while the lock was held; it should wait", what, err)
	case <-time.After(400 * time.Millisecond):
	}
}

// holdTx opens a transaction that the test ends itself, with a cleanup in case it fails first.
func (f *fixture) holdTx() pgx.Tx {
	f.t.Helper()
	tx, err := f.pool.Begin(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

type recordingDecisions struct {
	mu     sync.Mutex
	events []calendar.ChangeAdvancedEvent
	err    error
}

func (n *recordingDecisions) ChangeAdvanced(_ context.Context, _ pgx.Tx, event calendar.ChangeAdvancedEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, event)
	return n.err
}

// C-AC6, BR6, BR7: an approval at an earlier step closes only that step, opens the next one with its due time, and
// applies nothing. The decider and the time are stored, and one activity line is written for the decider.
func TestApproveAtAnEarlierStepOpensTheNextStepAndAppliesNothing(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	entryID := f.liveEntry("2027-05-01", "OFF", "Hari Buruh", "*")
	change := f.mustSubmit(move(entryID, "2027-05-02"))
	entries, lines := f.entryCount(), f.linesOf(step1)

	got := f.mustApprove(step1, change.ID)

	if got.Status != "PENDING" || len(got.Steps) != 2 || got.Steps[0].Status != "APPROVED" || got.Steps[1].Status != "WAITING" {
		t.Fatalf("change = %+v, want PENDING with step 1 approved and step 2 waiting", got)
	}
	if due := got.Steps[1].DueAt; due == nil || !due.Equal(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("step 2 due = %v, want 48 hours after the approval", due)
	}
	if f.steps(change.ID) != "1:APPROVED:appr-1,2:WAITING:-" {
		t.Fatalf("steps = %s", f.steps(change.ID))
	}
	if f.entryCount() != entries {
		t.Fatalf("C-AC6: entries = %d, want %d: nothing applies before the final approval", f.entryCount(), entries)
	}
	if f.linesOf(step1)-lines != 1 {
		t.Fatalf("activity lines = %d, want 1", f.linesOf(step1)-lines)
	}
}

// C-AC10, BR7: the maker holds the step key and approves or rejects its own request. 403, and the step stays waiting.
func TestTheMakerCannotDecideItsOwnRequestAndTheStepStaysWaiting(t *testing.T) {
	f := newFixture(t)
	change := f.mustSubmit(f.add("2027-03-11"))
	maker := f.hr
	maker.Perms = append([]string{rbac.CalendarApprove}, maker.Perms...)

	_, err := f.approve(maker, change.ID)
	wantApp(t, err, 403, "")
	_, err = f.svc.RejectChange(f.as(maker), change.ID, "tidak jadi")
	wantApp(t, err, 403, "")

	if f.status(change.ID) != "PENDING" || f.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("status = %s, steps = %s, want PENDING and both waiting", f.status(change.ID), f.steps(change.ID))
	}
}

// BR7: only a holder of the step key decides. The escalation key decides only after the due time of the step.
func TestAnAccountWithoutTheStepKeyIsRefusedAndAnEscalationHolderMayDecideAfterTheDueTime(t *testing.T) {
	f := newFixture(t)
	change := f.mustSubmit(f.add("2027-03-11"))
	other := f.actor("other", rbac.CalendarManage) // holds the step 2 key, not the step 1 key
	escalator := f.actor("escalator", rbac.CompanyAccessAll)

	_, err := f.approve(other, change.ID)
	wantApp(t, err, 403, "")
	_, err = f.approve(escalator, change.ID)
	wantApp(t, err, 403, "")
	_, err = f.svc.RejectChange(f.as(other), change.ID, "")
	wantApp(t, err, 403, "")
	if f.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
		t.Fatalf("steps = %s, want both waiting", f.steps(change.ID))
	}

	later := f.svcAt(time.Date(2026, 12, 26, 10, 0, 1, 0, time.UTC)) // 72 hours and one second after the submit
	if _, err := later.ApproveChange(f.as(escalator), change.ID); err != nil {
		t.Fatalf("escalation holder after the due time: %v", err)
	}
	if f.steps(change.ID) != "1:APPROVED:escalator,2:WAITING:-" {
		t.Fatalf("steps = %s", f.steps(change.ID))
	}
}

// S05, ADR 0035: a request of a company out of the access list, and an unknown id, answer 404 for all three actions.
func TestARequestOutOfTheCompanyScopeOrUnknownAnswers404(t *testing.T) {
	f := newFixture(t)
	change := f.mustSubmit(f.add("2027-03-11"))
	outsider := auth.User{ID: seedAccount(t, f.pool, "outsider", "ACTIVE", "cal-role"), Email: "outsider@example.test", Perms: []string{rbac.CalendarRead, rbac.CalendarApprove, rbac.CalendarManage}}

	for _, id := range []string{change.ID, "00000000-0000-4000-8000-0000000000ff"} {
		_, err := f.approve(outsider, id)
		wantApp(t, err, 404, "")
		_, err = f.svc.RejectChange(f.as(outsider), id, "")
		wantApp(t, err, 404, "")
		_, err = f.svc.CancelChange(f.as(outsider), id)
		wantApp(t, err, 404, "")
	}
	if f.status(change.ID) != "PENDING" {
		t.Fatalf("status = %s, want PENDING", f.status(change.ID))
	}
}

// C-AC12, BR7: a reject at step 1 of 2 ends the request. The later step is skipped with no decider, the reason is
// stored on the step, and no entry changes. A later decision answers 409 NOT_PENDING.
func TestRejectAtStepOneEndsTheRequestAndAppliesNothing(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	entryID := f.liveEntry("2027-05-01", "OFF", "Hari Buruh", "*")
	change := f.mustSubmit(move(entryID, "2027-05-02"))
	entries := f.entryCount()

	got, err := f.svc.RejectChange(f.as(step1), change.ID, "  Tidak sesuai kebijakan  ")
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "REJECTED" || f.steps(change.ID) != "1:REJECTED:appr-1,2:SKIPPED:-" {
		t.Fatalf("status = %s, steps = %s", got.Status, f.steps(change.ID))
	}
	if reason := queryString(t, f.pool, `SELECT reason FROM calendar_change_steps WHERE change_id = $1 AND step_order = 1`, change.ID); reason != "Tidak sesuai kebijakan" {
		t.Fatalf("step reason = %q, want the trimmed reason", reason)
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE id = $1 AND decided_at IS NOT NULL`, change.ID); n != 1 {
		t.Fatal("decided_at is not set")
	}
	if f.entryCount() != entries || queryString(t, f.pool, `SELECT status::text FROM calendar_entries WHERE id = $1`, entryID) != "LIVE" {
		t.Fatal("C-AC12: an entry changed after the reject")
	}
	_, err = f.approve(step1, change.ID)
	wantApp(t, err, 409, "NOT_PENDING")
	_, err = f.svc.RejectChange(f.as(step2), change.ID, "")
	wantApp(t, err, 409, "NOT_PENDING")
}

// A reason longer than 500 characters is refused before any read (api.md endpoint 12).
func TestRejectRefusesAReasonOverTheLimit(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))
	long := make([]rune, 501)
	for i := range long {
		long[i] = 'a'
	}

	_, err := f.svc.RejectChange(f.as(step1), change.ID, string(long))

	wantIssue(t, err, -1, "reason")
	if f.status(change.ID) != "PENDING" {
		t.Fatalf("status = %s, want PENDING", f.status(change.ID))
	}
}

// BR34, BR39: a decision on a request that is not PENDING changes nothing and answers by the status: EXPIRED,
// SUPERSEDED, or NOT_PENDING for the others.
func TestADecisionOnARequestThatIsNotPendingAnswersByItsStatus(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	for _, tc := range []struct{ status, code string }{
		{"EXPIRED", "CHANGE_EXPIRED"}, {"SUPERSEDED", "CHANGE_SUPERSEDED"}, {"APPROVED", "NOT_PENDING"}, {"REJECTED", "NOT_PENDING"}, {"CANCELLED", "NOT_PENDING"},
	} {
		change := f.mustSubmit(f.add("2027-03-11"))
		mustExec(t, f.pool, `UPDATE calendar_changes SET status = $2::text::calendar_change_status, decided_at = now() WHERE id = $1`, change.ID, tc.status)

		_, err := f.approve(step1, change.ID)
		wantApp(t, err, 409, tc.code)
		_, err = f.svc.RejectChange(f.as(step1), change.ID, "")
		wantApp(t, err, 409, tc.code)

		if f.status(change.ID) != tc.status || f.steps(change.ID) != "1:WAITING:-,2:WAITING:-" {
			t.Fatalf("%s: status = %s, steps = %s, want nothing changed", tc.status, f.status(change.ID), f.steps(change.ID))
		}
	}
}

// BR36, C-AC3: only the maker cancels. The status becomes CANCELLED and the open steps SKIPPED. A second cancel and
// a decision answer 409 NOT_PENDING. Another account answers 403.
func TestCancelByTheMakerEndsThePendingRequestAndSkipsItsSteps(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))
	f.mustApprove(step1, change.ID)
	stranger := f.actor("stranger", rbac.CalendarManage)

	_, err := f.svc.CancelChange(f.as(stranger), change.ID)
	wantApp(t, err, 403, "")
	if f.status(change.ID) != "PENDING" {
		t.Fatalf("status = %s after a cancel by another account", f.status(change.ID))
	}
	lines := f.activityLines()

	got, err := f.svc.CancelChange(f.as(f.hr), change.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "CANCELLED" || f.steps(change.ID) != "1:APPROVED:appr-1,2:SKIPPED:-" {
		t.Fatalf("status = %s, steps = %s", got.Status, f.steps(change.ID))
	}
	if f.activityLines()-lines != 1 {
		t.Fatalf("activity lines = %d, want 1", f.activityLines()-lines)
	}
	_, err = f.svc.CancelChange(f.as(f.hr), change.ID)
	wantApp(t, err, 409, "NOT_PENDING")
	_, err = f.approve(f.actor("appr-9", rbac.CalendarManage), change.ID)
	wantApp(t, err, 409, "NOT_PENDING")
}

// C-AC60, BR36: a SYNC request has no maker, so any holder of a step key decides it, and a cancel by any account,
// the HR user included, answers 409 NOT_CANCELLABLE.
func TestASyncRequestHasNoMakerAnyStepKeyHolderDecidesItAndItCannotBeCancelled(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	entryID := f.liveEntry("2027-03-11", "OFF", "Libur Nasional", "*")
	id := f.seedSync(syncItem{action: "REMOVE", entryID: entryID})

	_, err := f.svc.CancelChange(f.as(f.hr), id)
	wantApp(t, err, 409, "NOT_CANCELLABLE")
	_, err = f.svc.CancelChange(f.as(step1), id)
	wantApp(t, err, 409, "NOT_CANCELLABLE")
	if f.status(id) != "PENDING" {
		t.Fatalf("status = %s after a refused cancel", f.status(id))
	}

	f.mustApprove(step1, id)
	got := f.mustApprove(step2, id)

	if got.Status != "APPROVED" || f.steps(id) != "1:APPROVED:appr-1,2:APPROVED:appr-2" {
		t.Fatalf("status = %s, steps = %s", got.Status, f.steps(id))
	}
	if queryString(t, f.pool, `SELECT status::text FROM calendar_entries WHERE id = $1`, entryID) != "CANCELLED" {
		t.Fatal("the entry of the SYNC REMOVE is still live")
	}
}

// C-AC14, C-AC68, BR8, BR39: the final approval finds a date that has begun at one location of the company. The
// request is EXPIRED with its open step EXPIRED and no decider, nothing applies, the answer is 409 CHANGE_EXPIRED,
// and the expiry is committed. 2026-12-30 has begun in Jayapura (UTC+9) and not yet in Jakarta (UTC+7).
func TestTheFinalApprovalExpiresARequestWhoseDateHasBegunAndCommitsTheExpiry(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2026-12-30"))
	f.mustApprove(step1, change.ID)
	entries, lines := f.entryCount(), f.linesOf(step2)

	jayapuraNewDay := f.svcAt(time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)) // 2026-12-30 01:00 in Jayapura, 23:00 of the 29th in Jakarta
	_, err := jayapuraNewDay.ApproveChange(f.as(step2), change.ID)

	wantApp(t, err, 409, "CHANGE_EXPIRED")
	if f.status(change.ID) != "EXPIRED" || f.steps(change.ID) != "1:APPROVED:appr-1,2:EXPIRED:-" {
		t.Fatalf("status = %s, steps = %s, want the committed expiry", f.status(change.ID), f.steps(change.ID))
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_changes WHERE id = $1 AND decided_at IS NOT NULL`, change.ID); n != 1 {
		t.Fatal("decided_at is not set on the expired request")
	}
	if f.entryCount() != entries {
		t.Fatalf("entries = %d, want %d: nothing applies", f.entryCount(), entries)
	}
	if f.linesOf(step2)-lines != 1 {
		t.Fatalf("activity lines = %d, want 1 for the expiry", f.linesOf(step2)-lines)
	}
	// A second approval finds the committed expiry.
	_, err = f.approve(step2, change.ID)
	wantApp(t, err, 409, "CHANGE_EXPIRED")
}

// C-AC14: a date that has not begun in any zone still applies at the final approval.
func TestTheFinalApprovalAppliesWhenNoDateHasBegunAtAnyLocation(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2026-12-30"))
	f.mustApprove(step1, change.ID)

	beforeJayapura := f.svcAt(time.Date(2026, 12, 29, 14, 59, 0, 0, time.UTC)) // 23:59 of the 29th in Jayapura
	if _, err := beforeJayapura.ApproveChange(f.as(step2), change.ID); err != nil {
		t.Fatal(err)
	}
	if f.status(change.ID) != "APPROVED" || f.entryCount() != 1 {
		t.Fatalf("status = %s, entries = %d, want APPROVED and 1", f.status(change.ID), f.entryCount())
	}
}

// C-AC68 (SYNC case), C-AC65, BR39: a SYNC request whose item date has begun expires at the final approval as a
// manual one does. The holders of the step keys are the deciders; the maker is empty.
func TestTheFinalApprovalExpiresASyncRequestWhoseDateHasBegun(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	step1, step2 := f.approvers()
	entryID := f.liveEntry("2026-12-30", "OFF", "Libur Nasional", "*")
	id := f.seedSync(syncItem{action: "REMOVE", entryID: entryID})
	f.mustApprove(step1, id)

	late := f.svcAt(time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC))
	_, err := late.ApproveChange(f.as(step2), id)

	wantApp(t, err, 409, "CHANGE_EXPIRED")
	if f.status(id) != "EXPIRED" || f.steps(id) != "1:APPROVED:appr-1,2:EXPIRED:-" {
		t.Fatalf("status = %s, steps = %s", f.status(id), f.steps(id))
	}
	if queryString(t, f.pool, `SELECT status::text FROM calendar_entries WHERE id = $1`, entryID) != "LIVE" {
		t.Fatal("the entry changed although the request expired")
	}
}

// C-AC11, D12: an approve and a reject of the same last step run in parallel. One wins and the other answers 409;
// the stored state is the one of the winner, and an approve that wins applies its item exactly once.
func TestApproveAndRejectInParallelHaveOneWinner(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	rejecter := f.actor("appr-3", rbac.CalendarManage)
	for round := 1; round <= 6; round++ {
		day := fmt.Sprintf("2027-03-%02d", round)
		change := f.mustSubmit(f.add(day))
		f.mustApprove(step1, change.ID)

		start := make(chan struct{})
		results := make([]error, 2)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, results[0] = f.approve(step2, change.ID)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, results[1] = f.svc.RejectChange(f.as(rejecter), change.ID, "tidak")
		}()
		close(start)
		wg.Wait()

		wins := 0
		for _, err := range results {
			if err == nil {
				wins++
				continue
			}
			wantApp(t, err, 409, "")
		}
		if wins != 1 {
			t.Fatalf("round %d: winners = %d (%v), want exactly 1", round, wins, results)
		}
		live := queryInt(t, f.pool, `SELECT count(*)::int FROM calendar_entries WHERE entry_date = $1::date AND status = 'LIVE'`, day)
		switch f.status(change.ID) {
		case "APPROVED":
			if results[0] != nil || live != 1 {
				t.Fatalf("round %d: APPROVED but approve error = %v, live entries = %d", round, results[0], live)
			}
		case "REJECTED":
			if results[1] != nil || live != 0 {
				t.Fatalf("round %d: REJECTED but reject error = %v, live entries = %d", round, results[1], live)
			}
		default:
			t.Fatalf("round %d: status = %s", round, f.status(change.ID))
		}
	}
}

// C-AC66, BR39 (the job wins): the expiry job holds the calendar lock and the request row. The approval of the last
// step waits for the calendar lock, then finds the request EXPIRED, changes nothing, and answers 409 CHANGE_EXPIRED.
// It never reads the status before the lock (L381).
func TestTheFinalApprovalWaitsForTheCalendarLockAndFindsTheExpiryOfTheJob(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))
	f.mustApprove(step1, change.ID)

	job := f.holdTx()
	ctx := context.Background()
	if _, err := job.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2))`, calendarLock, f.cal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := job.Exec(ctx, `SELECT 1 FROM calendar_changes WHERE id = $1 FOR UPDATE`, change.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.approve(step2, change.ID)
		done <- err
	}()
	assertBlocks(t, done, "the final approval")

	if _, err := job.Exec(ctx, `UPDATE calendar_change_steps SET status = 'EXPIRED', updated_at = now() WHERE change_id = $1 AND status = 'WAITING'`, change.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := job.Exec(ctx, `UPDATE calendar_changes SET status = 'EXPIRED', decided_at = now(), updated_at = now() WHERE id = $1 AND status = 'PENDING'`, change.ID); err != nil {
		t.Fatal(err)
	}
	if err := job.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	wantApp(t, <-done, 409, "CHANGE_EXPIRED")
	if f.status(change.ID) != "EXPIRED" || f.steps(change.ID) != "1:APPROVED:appr-1,2:EXPIRED:-" || f.entryCount() != 0 {
		t.Fatalf("status = %s, steps = %s, entries = %d, want the expiry of the job and no entry", f.status(change.ID), f.steps(change.ID), f.entryCount())
	}
}

// C-AC66 (the approval wins): the job that runs after the approval finds the request no longer PENDING. Its
// conditional update changes 0 rows, and the request stays APPROVED.
func TestTheExpiryJobFindsTheRequestNoLongerPendingAfterTheApproval(t *testing.T) {
	f := newFixture(t)
	change := f.approved(f.add("2027-03-11"))

	tag, err := f.pool.Exec(context.Background(), `UPDATE calendar_changes SET status = 'EXPIRED', decided_at = now(), updated_at = now() WHERE id = $1 AND status = 'PENDING'`, change.ID)

	if err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("job update: rows = %d, err = %v, want 0 rows", tag.RowsAffected(), err)
	}
	if f.status(change.ID) != "APPROVED" || f.entryCount() != 1 {
		t.Fatalf("status = %s, entries = %d, want APPROVED and 1", f.status(change.ID), f.entryCount())
	}
}

// D12, L475: another approver decides step 1 while this approval waits for the request row. The conditional update
// of the step then changes 0 rows and the answer is 409 STEP_NOT_CURRENT. The step keeps the other decider, and
// step 2 does not open.
func TestAStepDecidedByAnotherApproverWhileTheRequestRowIsLockedAnswers409(t *testing.T) {
	f := newFixture(t)
	step1, _ := f.approvers()
	change := f.mustSubmit(f.add("2027-03-11"))

	holder := f.holdTx()
	ctx := context.Background()
	if _, err := holder.Exec(ctx, `SELECT 1 FROM calendar_changes WHERE id = $1 FOR UPDATE`, change.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.approve(step1, change.ID)
		done <- err
	}()
	assertBlocks(t, done, "the approval at step 1")

	if _, err := holder.Exec(ctx, `UPDATE calendar_change_steps SET status = 'APPROVED', decided_by = 'someone-else', decided_at = now(), updated_at = now()
		WHERE change_id = $1 AND step_order = 1`, change.ID); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	wantApp(t, <-done, 409, "STEP_NOT_CURRENT")
	if f.steps(change.ID) != "1:APPROVED:someone-else,2:WAITING:-" {
		t.Fatalf("steps = %s, want the first decider kept and step 2 still waiting", f.steps(change.ID))
	}
}

// D14, BR39: a cancel takes the step rows after the request row, as the decisions do. Another writer holds the step
// rows and approves step 1. The cancel waits for them and then reads the fresh steps, so the step that it tells the
// notifier about is step 2, not the stale step 1.
func TestACancelWaitsForTheStepRowsAndReadsTheFreshSteps(t *testing.T) {
	f := newFixture(t)
	notifier := &recordingDecisions{}
	f.svc.WithDecisionNotifier(notifier)
	change := f.mustSubmit(f.add("2027-03-11"))

	holder := f.holdTx()
	ctx := context.Background()
	if _, err := holder.Exec(ctx, `SELECT 1 FROM calendar_change_steps WHERE change_id = $1 FOR UPDATE`, change.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.svc.CancelChange(f.as(f.hr), change.ID)
		done <- err
	}()
	assertBlocks(t, done, "the cancel")
	if _, err := holder.Exec(ctx, `UPDATE calendar_change_steps SET status = 'APPROVED', decided_by = 'someone-else', decided_at = now(), updated_at = now()
		WHERE change_id = $1 AND step_order = 1`, change.ID); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var cancelled *calendar.ChangeAdvancedEvent
	for i := range notifier.events {
		if notifier.events[i].Outcome == calendar.OutcomeCancelled {
			cancelled = &notifier.events[i]
		}
	}
	if cancelled == nil || cancelled.WaitingStep == nil || cancelled.WaitingStep.Order != 2 {
		t.Fatalf("cancel event = %+v, want the waiting step 2", cancelled)
	}
}

// J02, BR17: the decision notifications are queued in the transaction of the decision. A step approval tells the
// notifier which step opened and its due time. The final approval, the reject, and the expiry each queue one
// event. A failing notifier rolls the whole decision back.
func TestTheDecisionNotificationsAreQueuedInTheTransactionOfTheDecision(t *testing.T) {
	f := newFixture(t)
	step1, step2 := f.approvers()
	notifier := &recordingDecisions{}
	f.svc.WithDecisionNotifier(notifier)
	change := f.mustSubmit(f.add("2027-03-11"))

	f.mustApprove(step1, change.ID)
	notifier.err = errors.New("queue is down")
	_, err := f.approve(step2, change.ID)
	if err == nil {
		t.Fatal("approve succeeded although the notifier failed")
	}
	if f.status(change.ID) != "PENDING" || f.steps(change.ID) != "1:APPROVED:appr-1,2:WAITING:-" || f.entryCount() != 0 {
		t.Fatalf("status = %s, steps = %s, entries = %d, want the whole decision rolled back", f.status(change.ID), f.steps(change.ID), f.entryCount())
	}
	notifier.err = nil
	f.mustApprove(step2, change.ID)

	other := f.mustSubmit(f.add("2027-03-12"))
	if _, err := f.svc.RejectChange(f.as(step1), other.ID, ""); err != nil {
		t.Fatal(err)
	}

	var outcomes []string
	for _, e := range notifier.events {
		outcomes = append(outcomes, e.Outcome)
	}
	// The failed approve called the notifier too (its job rolled back with the decision), so APPROVED shows twice.
	if fmt.Sprint(outcomes) != "[STEP_OPENED APPROVED APPROVED REJECTED]" {
		t.Fatalf("outcomes = %v", outcomes)
	}
	opened := notifier.events[0]
	if opened.ChangeID != change.ID || opened.CompanyID != f.companyA || opened.MakerID != f.hr.ID || opened.ActorID != acct("appr-1") ||
		opened.NextStep == nil || opened.NextStep.Order != 2 || opened.NextStep.DueAt == nil || !opened.NextStep.DueAt.Equal(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("step opened event = %+v", opened)
	}
}

// BR17, BR36: the expiry event has no actor, and a SYNC request has no maker in its events.
func TestTheExpiryEventHasNoActorAndASyncEventHasNoMaker(t *testing.T) {
	f := newFixtureAt(t, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	step1, step2 := f.approvers()
	notifier := &recordingDecisions{}
	f.svc.WithDecisionNotifier(notifier)
	entryID := f.liveEntry("2026-12-30", "OFF", "Libur Nasional", "*")
	id := f.seedSync(syncItem{action: "REMOVE", entryID: entryID})
	f.mustApprove(step1, id)

	late := f.svcAt(time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)).WithDecisionNotifier(notifier)
	_, err := late.ApproveChange(f.as(step2), id)
	wantApp(t, err, 409, "CHANGE_EXPIRED")

	last := notifier.events[len(notifier.events)-1]
	if last.Outcome != "EXPIRED" || last.ActorID != "" || last.MakerID != "" || last.ChangeID != id {
		t.Fatalf("expiry event = %+v", last)
	}
}
