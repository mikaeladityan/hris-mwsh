package permohonan

// DB tests of the escalation job (plan T49, CI probe C5; README BR21, AC21; flow.md → Jobs). The first workflow step
// has a 72-hour limit. A request filed on "today" (2027-01-13, 10:00 UTC) gets due_at 2027-01-16 10:00 UTC. The
// escalation key of the test workflows is the HR step key (escalationKey); its holders are acc-hr and acc-hr2 (the Atasan
// and the requester do not hold it).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

var (
	// due1 is the due time of step 1 of a request that was filed on "today".
	due1 = today.Add(10*time.Hour + stepLimitHr*time.Hour)
)

func (e *decideEnv) runEscalate(t *testing.T) runResult {
	t.Helper()
	res, err := e.svc.escalateRun(context.Background())
	if err != nil {
		t.Fatalf("escalate run: %v", err)
	}
	return res
}

func (e *decideEnv) escalated(t *testing.T, id string, order int) bool {
	t.Helper()
	for _, s := range e.steps(t, id) {
		if int(s.StepOrder) == order {
			return s.EscalatedAt.Valid
		}
	}
	t.Fatalf("request %s has no step %d", id, order)
	return false
}

func (e *decideEnv) escalationNotices(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, a := range []string{"acc-emp1", "acc-mgr", "acc-hr", "acc-hr2"} {
		out[a] = e.count(t, `SELECT count(*) FROM notifications WHERE account_id = $1 AND title = $2`, a, escalationTitle)
	}
	return out
}

func wantNotices(t *testing.T, got map[string]int, hr, hr2, others int, when string) {
	t.Helper()
	if got["acc-hr"] != hr || got["acc-hr2"] != hr2 || got["acc-emp1"] != others || got["acc-mgr"] != others {
		t.Fatalf("%s: escalation notices %v, want acc-hr %d, acc-hr2 %d, the requester and the Atasan %d", when, got, hr, hr2, others)
	}
}

// AC21: a step with a 72-hour limit and no decision after 72 hours escalates. Before due_at nothing happens.
func TestEscalationAtDueAt_AC21(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-esc", jan18)

	e.atTime(due1.Add(-time.Minute))
	if res := e.runEscalate(t); res.Done != 0 {
		t.Fatalf("run %+v one minute before due_at, want nothing", res)
	}
	if e.escalated(t, req.ID, 1) {
		t.Fatal("the step escalated before its due_at")
	}
	wantNotices(t, e.escalationNotices(t), 0, 0, 0, "before due_at")

	e.atTime(due1)
	if res := e.runEscalate(t); res.Done != 1 {
		t.Fatalf("run %+v at due_at, want one step escalated", res)
	}
	if !e.escalated(t, req.ID, 1) {
		t.Fatal("the step did not get escalated_at at its due_at")
	}
	if got := e.request(t, req.ID).Status; got != store.PermohonanStatusPENDING {
		t.Fatalf("status %s after an escalation, want PENDING (an escalation never decides)", got)
	}
	// An escalation does not move the request (tobp2-r1-r1-s5-F1): step 1 stays current and WAITING, and no later step
	// is activated without a decision of the Atasan.
	if cur := e.request(t, req.ID).CurrentStepOrder; !cur.Valid || cur.Int32 != 1 {
		t.Fatalf("current step %+v after an escalation, want 1", cur)
	}
	for _, s := range e.steps(t, req.ID) {
		switch {
		case s.StepOrder == 1 && s.Status != store.PermohonanStepStatusWAITING:
			t.Fatalf("step 1 is %s after an escalation, want WAITING", s.Status)
		case s.StepOrder > 1 && s.ActivatedAt.Valid:
			t.Fatalf("step %d was activated by an escalation", s.StepOrder)
		}
	}
}

// BR21, top2-s1-F4: the holders of the escalation key get one notice each. The requester and the Atasan get none.
func TestEscalateNotifiesKeyHoldersOnce_AC21(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-holders", jan18)
	e.atTime(due1)

	e.runEscalate(t)
	wantNotices(t, e.escalationNotices(t), 1, 1, 0, "after the first run")

	var link string
	if err := e.pool.QueryRow(context.Background(), `SELECT link FROM notifications WHERE account_id = 'acc-hr' AND title = $1`, escalationTitle).Scan(&link); err != nil || link != "/permohonan/persetujuan/"+req.ID {
		t.Fatalf("notice link %q, %v, want the approver screen of the request", link, err)
	}

	e.atTime(due1.Add(24 * time.Hour))
	e.runEscalate(t)
	wantNotices(t, e.escalationNotices(t), 1, 1, 0, "after a later run")
}

// BR21: each step escalates once. A second run, a parallel run, a decided step, a closed request, and a later step
// that is not current add no notice.
func TestEscalateOncePerStep(t *testing.T) {
	e := newDecideEnv(t)
	waiting := e.submit(t, "k-once", jan18)
	e.atTime(due1)

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.escalateRun(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("parallel run: %v", err)
		}
	}
	e.runEscalate(t)
	wantNotices(t, e.escalationNotices(t), 1, 1, 0, "after four parallel runs and one more")
	if !e.escalated(t, waiting.ID, 1) {
		t.Fatal("step 1 has no escalated_at")
	}
}

func TestEscalateClosedOrLaterStepNeverEscalates(t *testing.T) {
	e := newDecideEnv(t)
	rejected := e.submit(t, "k-rejected", jan18)
	if _, err := e.decideAs(e.mgr, rejected.ID, 1, approval.DecisionReject, "k-rej"); err != nil {
		t.Fatal(err)
	}
	moved := e.submit(t, "k-moved", day(2027, time.January, 19))
	e.at(day(2027, time.January, 14))
	if _, err := e.decideAs(e.mgr, moved.ID, 1, approval.DecisionApprove, "k-moved-d1"); err != nil {
		t.Fatal(err)
	}

	// Step 1 of both requests is past its original due time here. Step 2 of "moved" opened on 01-14 10:00, so its
	// own due time is 01-17 10:00.
	e.atTime(due1.Add(time.Hour))
	if res := e.runEscalate(t); res.Done != 0 {
		t.Fatalf("run %+v, want nothing: one step is decided, one request is closed, one step is not yet due", res)
	}
	wantNotices(t, e.escalationNotices(t), 0, 0, 0, "before step 2 is due")
	for _, s := range e.steps(t, moved.ID) {
		if s.EscalatedAt.Valid {
			t.Fatalf("step %d of an advanced request escalated", s.StepOrder)
		}
	}

	e.atTime(due1.Add(24 * time.Hour))
	if res := e.runEscalate(t); res.Done != 1 {
		t.Fatalf("run %+v, want only the current HR step escalated", res)
	}
	wantNotices(t, e.escalationNotices(t), 1, 1, 0, "after step 2 is due")
	if !e.escalated(t, moved.ID, 2) || e.escalated(t, moved.ID, 1) || e.escalated(t, rejected.ID, 1) {
		t.Fatal("only step 2 of the advanced request may have escalated_at")
	}
}
