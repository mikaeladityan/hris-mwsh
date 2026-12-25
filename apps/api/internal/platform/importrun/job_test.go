package importrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

type jobRow struct {
	N int `json:"n"`
}

type jobResult struct {
	Sum      int   `json:"sum"`
	Rejected int   `json:"rejected"`
	Seen     []int `json:"seen"`
}

// queuedRun is a run with the payload [{"n":1},{"n":2}] in two chunks, already enqueued.
func queuedRun(t *testing.T, s *importrun.Store) importrun.Run {
	t.Helper()
	run := createRun(t, s, scopeA, 2, 2)
	if _, err := s.Enqueue(context.Background(), dbtest.Pool(t), scopeA, run.ID, "skip"); err != nil {
		t.Fatal(err)
	}
	return run
}

func jobSpec(id string, finished *bool, failOn int) importrun.JobSpec[jobRow, jobResult] {
	return importrun.JobSpec[jobRow, jobResult]{
		Scope: scopeA, ImportID: id, ChunkSize: 1,
		NewResult: func(run importrun.Run) (jobResult, error) {
			rejected, err := importrun.PreviewErrorRows(run)
			return jobResult{Rejected: rejected, Seen: []int{}}, err
		},
		Normalize: func(r *jobResult) {
			if r.Seen == nil {
				r.Seen = []int{}
			}
		},
		Write: func(_ context.Context, _ pgx.Tx, _ importrun.Run, rows []jobRow, res *jobResult) error {
			for _, r := range rows {
				if r.N == failOn {
					return errors.New("forced failure")
				}
				res.Sum += r.N
				res.Seen = append(res.Seen, r.N)
			}
			return nil
		},
		Finish: func(context.Context, jobResult) { *finished = true },
	}
}

func resultOf(t *testing.T, s *importrun.Store, id string) jobResult {
	t.Helper()
	run := stateOf(t, s, id)
	var res jobResult
	if err := json.Unmarshal(run.Result, &res); err != nil {
		t.Fatalf("result %q: %v", run.Result, err)
	}
	return res
}

// BR13, BR14: the job writes every chunk, completes the run with the result, and calls Finish once.
func TestRunJobCompletesTheRun(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := queuedRun(t, s)
	finished := false
	if _, err := dbtest.Pool(t).Exec(context.Background(), `UPDATE import_runs SET preview = '{"error_rows":4}'::jsonb WHERE id = $1::uuid`, run.ID); err != nil {
		t.Fatal(err)
	}

	if err := importrun.RunJob(context.Background(), dbtest.Pool(t), s, jobSpec(run.ID, &finished, 0)); err != nil {
		t.Fatal(err)
	}

	got := stateOf(t, s, run.ID)
	if got.State != importrun.StateCompleted || got.Progress != 100 || !finished {
		t.Fatalf("run = %+v, finished = %v", got, finished)
	}
	if res := resultOf(t, s, run.ID); res.Sum != 3 || res.Rejected != 4 || len(res.Seen) != 2 {
		t.Fatalf("result = %+v, want sum 3 and the rejected count of the preview", res)
	}
}

// A retry goes on at the next chunk with the counters of the chunk done: chunk 1 is not written twice.
func TestRunJobResumesWithThePartialResult(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := queuedRun(t, s)
	finished := false
	ctx, pool := context.Background(), dbtest.Pool(t)

	if err := importrun.RunJob(ctx, pool, s, jobSpec(run.ID, &finished, 2)); err == nil {
		t.Fatal("the first attempt must fail in chunk 2")
	}
	mid := stateOf(t, s, run.ID)
	if mid.State != importrun.StateActive || mid.ChunksDone != 1 {
		t.Fatalf("after attempt 1: %+v, want active with 1 chunk done", mid)
	}
	if err := importrun.RunJob(ctx, pool, s, jobSpec(run.ID, &finished, 0)); err != nil {
		t.Fatal(err)
	}

	if res := resultOf(t, s, run.ID); res.Sum != 3 || len(res.Seen) != 2 {
		t.Fatalf("result = %+v, want chunk 1 counted once", res)
	}
}

// FinishTx runs in the transaction that completes the run: a side effect of the module commits with the state, and a
// failure rolls the completion back, so a retry completes the run again and runs FinishTx again.
func TestRunJobFinishTxCommitsWithCompletion(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := queuedRun(t, s)
	ctx, pool := context.Background(), dbtest.Pool(t)
	setupWrites(t)

	finished, txCalls := false, 0
	spec := jobSpec(run.ID, &finished, 0)
	spec.FinishTx = func(ctx context.Context, tx pgx.Tx, res jobResult) error {
		txCalls++
		if txCalls == 1 {
			// The side effect is written, then the transaction fails: both rows must roll back.
			if err := insertSpan(ctx, tx, importrun.Span{From: res.Sum, To: res.Sum}); err != nil {
				return err
			}
			return errBoom
		}
		return insertSpan(ctx, tx, importrun.Span{From: res.Sum, To: res.Sum})
	}

	if err := importrun.RunJob(ctx, pool, s, spec); !errors.Is(err, errBoom) {
		t.Fatalf("attempt 1: err = %v, want errBoom", err)
	}
	mid := stateOf(t, s, run.ID)
	if mid.State != importrun.StateActive || mid.ChunksDone != 2 || finished {
		t.Fatalf("after attempt 1: %+v, finished = %v; want active with every chunk done and no Finish call", mid, finished)
	}
	if got := written(t); len(got) != 0 {
		t.Fatalf("side effect of the failed attempt = %v, want it rolled back", got)
	}

	if err := importrun.RunJob(ctx, pool, s, spec); err != nil {
		t.Fatalf("attempt 2: %v", err)
	}
	if got := stateOf(t, s, run.ID); got.State != importrun.StateCompleted || got.Progress != 100 || !finished {
		t.Fatalf("after attempt 2: %+v, finished = %v", got, finished)
	}
	if got := written(t); len(got) != 1 || got[0] != [2]int{3, 3} {
		t.Fatalf("side effect = %v, want one row for sum 3", got)
	}
	if txCalls != 2 {
		t.Fatalf("FinishTx calls = %d, want 2", txCalls)
	}
}

// A run that is gone, or already final, cancels the job and writes nothing. Bad arguments are an invalid payload.
func TestRunJobCancelsForAGoneOrFinishedRun(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx, pool := context.Background(), dbtest.Pool(t)
	finished := false
	var cancel *rivertype.JobCancelError

	err := importrun.RunJob(ctx, pool, s, jobSpec("11111111-1111-4111-8111-111111111111", &finished, 0))
	if !errors.As(err, &cancel) {
		t.Fatalf("gone run: err = %v, want a cancel", err)
	}

	run := queuedRun(t, s)
	if err := importrun.RunJob(ctx, pool, s, jobSpec(run.ID, &finished, 0)); err != nil {
		t.Fatal(err)
	}
	finished = false
	err = importrun.RunJob(ctx, pool, s, jobSpec(run.ID, &finished, 0))
	if !errors.As(err, &cancel) || finished {
		t.Fatalf("completed run: err = %v, finished = %v, want a cancel and no write", err, finished)
	}

	bad := jobSpec("", &finished, 0)
	if err := importrun.RunJob(ctx, pool, s, bad); !errors.Is(err, importrun.ErrInvalidPayload) {
		t.Fatalf("empty id: err = %v, want ErrInvalidPayload", err)
	}
}
