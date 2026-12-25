package importrun_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

func stateOf(t *testing.T, s *importrun.Store, id string) importrun.Run {
	t.Helper()
	run, err := s.GetStatus(context.Background(), dbtest.Pool(t), scopeA, id)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func isCancel(err error) bool {
	var ce *rivertype.JobCancelError
	return errors.As(err, &ce)
}

func TestHandleWorkErrorNilStaysNil(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 2, 1)
	if err := importrun.HandleWorkError(context.Background(), s, run.ID, 3, 3, nil); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := stateOf(t, s, run.ID); got.State != importrun.StateActive {
		t.Fatalf("state = %s", got.State)
	}
}

// AC13: a cancelled job fails the run with INVALID_PAYLOAD at once, and River never retries it.
func TestHandleWorkErrorCancelFailsAtOnce(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()

	for name, in := range map[string]error{
		"job cancel":        river.JobCancel(errors.New("empty import id")),
		"invalid payload":   fmt.Errorf("decode: %w", importrun.ErrInvalidPayload),
		"cancel and joined": errors.Join(river.JobCancel(errors.New("x")), errors.New("y")),
	} {
		run := activeRun(t, s, 2, 1)
		out := importrun.HandleWorkError(ctx, s, run.ID, 1, 3, in)
		if !isCancel(out) {
			t.Errorf("%s: returned %v, want a JobCancel error", name, out)
		}
		got := stateOf(t, s, run.ID)
		if got.State != importrun.StateFailed || got.FailedCode != importrun.FailedInvalidPayload {
			t.Errorf("%s: run = %+v", name, got)
		}
		full, _ := s.Get(ctx, dbtest.Pool(t), scopeA, run.ID)
		if full.Payload != nil {
			t.Errorf("%s: the payload must be gone", name)
		}
	}
}

func TestHandleWorkErrorQueuedRunFailsToo(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	run := createRun(t, s, scopeA, 2, 1)
	if _, err := s.Enqueue(ctx, dbtest.Pool(t), scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}
	// The worker cancelled before it started the run (an empty actor).
	if out := importrun.HandleWorkError(ctx, s, run.ID, 1, 3, river.JobCancel(errors.New("no actor"))); !isCancel(out) {
		t.Fatalf("out = %v", out)
	}
	if got := stateOf(t, s, run.ID); got.State != importrun.StateFailed {
		t.Fatalf("state = %s", got.State)
	}
}

func TestHandleWorkErrorRetriesBeforeTheLastAttempt(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 2, 1)
	for attempt := 1; attempt < 3; attempt++ {
		out := importrun.HandleWorkError(context.Background(), s, run.ID, attempt, 3, errBoom)
		if !errors.Is(out, errBoom) || isCancel(out) {
			t.Fatalf("attempt %d: out = %v, want the plain error", attempt, out)
		}
		if got := stateOf(t, s, run.ID); got.State != importrun.StateActive || got.FailedCode != "" {
			t.Fatalf("attempt %d: run = %+v, want active", attempt, got)
		}
	}
}

func TestHandleWorkErrorLastAttemptFailsWithInternal(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 2, 1)
	out := importrun.HandleWorkError(context.Background(), s, run.ID, 3, 3, errBoom)
	if !errors.Is(out, errBoom) || isCancel(out) {
		t.Fatalf("out = %v, want the plain error back", out)
	}
	got := stateOf(t, s, run.ID)
	if got.State != importrun.StateFailed || got.FailedCode != importrun.FailedInternal {
		t.Fatalf("run = %+v", got)
	}
	// The raw error never lands in the table.
	var leaked bool
	if err := dbtest.Pool(t).QueryRow(context.Background(),
		`SELECT failed_code LIKE '%boom%' OR coalesce(result::text, '') LIKE '%boom%' FROM import_runs WHERE id = $1::uuid`, run.ID).Scan(&leaked); err != nil || leaked {
		t.Fatalf("raw error leaked: %v %v", leaked, err)
	}
}

// A stopped worker leaves the run active, even on the last attempt: River retries after the restart.
func TestHandleWorkErrorShutdownKeepsTheRunActive(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 2, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := importrun.HandleWorkError(ctx, s, run.ID, 3, 3, context.Canceled)
	if !errors.Is(out, context.Canceled) {
		t.Fatalf("out = %v", out)
	}
	if got := stateOf(t, s, run.ID); got.State != importrun.StateActive {
		t.Fatalf("state = %s", got.State)
	}
}

// s11-F2 (BR14): a worker that ran out of time on the last attempt is a failure. River discards the job, so the
// run must not stay active. Before the last attempt, the same deadline keeps the run active for the retry.
func TestHandleWorkErrorLastAttemptDeadlineFails(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	early := activeRun(t, s, 2, 1)
	if out := importrun.HandleWorkError(ctx, s, early.ID, 2, 3, context.DeadlineExceeded); !errors.Is(out, context.DeadlineExceeded) {
		t.Fatalf("early out = %v", out)
	}
	if got := stateOf(t, s, early.ID); got.State != importrun.StateActive {
		t.Fatalf("attempt 2 of 3: state = %s, want active", got.State)
	}

	last := activeRun(t, s, 2, 1)
	out := importrun.HandleWorkError(ctx, s, last.ID, 3, 3, context.DeadlineExceeded)
	if !errors.Is(out, context.DeadlineExceeded) || isCancel(out) {
		t.Fatalf("out = %v, want the plain deadline error", out)
	}
	if got := stateOf(t, s, last.ID); got.State != importrun.StateFailed || got.FailedCode != importrun.FailedInternal {
		t.Fatalf("attempt 3 of 3: run = %+v, want failed INTERNAL", got)
	}
}

// A cancelled job context still writes the failure: it uses a context that outlives the job.
func TestHandleWorkErrorCancelWritesEvenWithADoneContext(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 2, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := importrun.HandleWorkError(ctx, s, run.ID, 1, 3, river.JobCancel(errBoom))
	if !isCancel(out) {
		t.Fatalf("out = %v", out)
	}
	if got := stateOf(t, s, run.ID); got.State != importrun.StateFailed {
		t.Fatalf("state = %s", got.State)
	}
}
