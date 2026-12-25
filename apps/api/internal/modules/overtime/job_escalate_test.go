package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// flow.md section 8: the kind is overtime_order_escalate, three attempts, one run at a time.
func TestOrderEscalateJobKindAndSchedule(t *testing.T) {
	if (EscalateArgs{}).Kind() != jobs.KindOvertimeOrderEscalate || jobs.KindOvertimeOrderEscalate != "overtime_order_escalate" {
		t.Fatalf("escalate kind = %q", (EscalateArgs{}).Kind())
	}
	if n := (EscalateArgs{}).InsertOpts().MaxAttempts; n != 3 {
		t.Fatalf("max attempts = %d, want 3", n)
	}
	if jobEvery != 15*time.Minute {
		t.Fatalf("period = %s, want 15m", jobEvery)
	}
}

// markDue moves the due time of the current step of the order into the past.
func (e *jobEnv) markDue(orderID string, due time.Time) {
	e.t.Helper()
	e.exec(`UPDATE overtime_order_steps SET due_at = $2 WHERE order_id = $1 AND status = 'PENDING'`, orderID, due)
}

func (e *jobEnv) escalationNotices() int {
	e.t.Helper()
	total := 0
	for _, acc := range e.hr {
		total += e.notices(acc, titleStepEscalated)
	}
	return total
}

// flow.md section 4: a PENDING step past its due time goes to the holders of its escalation key, once.
func TestOrderEscalateDueStep(t *testing.T) {
	e := newJobEnv(t)
	order := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	e.markDue(order.ID, jakartaTime("2027-03-08", "10:00"))

	svc := e.jobsAt(jakartaTime("2027-03-08", "11:00"))
	got, err := svc.escalateSteps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Escalated != 1 {
		t.Fatalf("escalated = %d, want 1", got.Escalated)
	}
	// Both HR accounts hold company:access:all, so each gets one notice.
	if n := e.escalationNotices(); n != len(e.hr) {
		t.Fatalf("notices = %d, want %d", n, len(e.hr))
	}
}

// A decided or expired step is skipped: a step that is not PENDING has no due escalation.
func TestOrderEscalateClosedStepSkipped(t *testing.T) {
	e := newJobEnv(t)
	order := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	e.markDue(order.ID, jakartaTime("2027-03-08", "10:00"))
	e.approve(e.dimasCaller(), order.ID, 1)

	got, err := e.jobsAt(jakartaTime("2027-03-08", "11:00")).escalateSteps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Escalated != 0 || e.escalationNotices() != 0 {
		t.Fatalf("escalated = %d, notices = %d, want 0 and 0", got.Escalated, e.escalationNotices())
	}
}

// A step whose due time has not passed stays. A second run and a retry add no second notice.
func TestOrderEscalateRerunNoExtraNotice(t *testing.T) {
	e := newJobEnv(t)
	due := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	notDue := e.mustCreate(e.request("2027-03-10", "18:00", "20:00", "")).Order
	e.markDue(due.ID, jakartaTime("2027-03-08", "10:00"))
	e.markDue(notDue.ID, jakartaTime("2027-03-09", "10:00"))

	svc := e.jobsAt(jakartaTime("2027-03-08", "11:00"))
	for run := 1; run <= 2; run++ {
		if _, err := svc.escalateSteps(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := e.escalationNotices(); n != len(e.hr) {
			t.Fatalf("after run %d notices = %d, want %d", run, n, len(e.hr))
		}
	}
}
