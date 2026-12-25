package importrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// BR12: a previewed run has no status.
func TestToStatusPreviewedIsNotFound(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := createRun(t, s, scopeA, 2, 1)
	if _, err := importrun.ToStatus(run); !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestToStatusStates(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)

	queued := createRun(t, s, scopeA, 2, 4)
	if _, err := s.Enqueue(ctx, pool, scopeA, queued.ID, ""); err != nil {
		t.Fatal(err)
	}
	got, err := importrun.ToStatus(stateOf(t, s, queued.ID))
	if err != nil {
		t.Fatal(err)
	}
	if got.State != contract.ImportRunStateQueued || got.Progress != 0 || got.TotalRows != 2 || got.ImportId != queued.ID || got.FailedCode != nil || got.Result != nil {
		t.Fatalf("queued: %+v", got)
	}

	active := activeRun(t, s, 2, 4)
	if err := s.AdvanceTx(ctx, pool, active.ID, 1, 4); err != nil {
		t.Fatal(err)
	}
	if got, _ = importrun.ToStatus(stateOf(t, s, active.ID)); got.State != contract.ImportRunStateActive || got.Progress != 25 {
		t.Fatalf("active: %+v", got)
	}

	done := doneRun(t, s, 2, 1)
	result := contract.ImportRunResult{Created: 2, Skipped: 1, IssuesTotal: 1, Issues: []contract.ImportRowIssue{{RowNumber: 3, Code: "X", Severity: contract.ImportIssueSeverity("ERROR")}}}
	raw, _ := json.Marshal(result)
	if err := s.Complete(ctx, done.ID, raw); err != nil {
		t.Fatal(err)
	}
	if got, _ = importrun.ToStatus(stateOf(t, s, done.ID)); got.State != contract.ImportRunStateCompleted || got.Progress != 100 || got.Result == nil || got.Result.Created != 2 || got.Result.IssuesTotal != 1 || len(got.Result.Issues) != 1 {
		t.Fatalf("completed: %+v (result %+v)", got, got.Result)
	}

	failed := activeRun(t, s, 2, 1)
	if err := s.Fail(ctx, failed.ID, importrun.FailedInvalidPayload); err != nil {
		t.Fatal(err)
	}
	got, _ = importrun.ToStatus(stateOf(t, s, failed.ID))
	if got.State != contract.ImportRunStateFailed || got.FailedCode == nil || *got.FailedCode != "INVALID_PAYLOAD" || got.Result != nil {
		t.Fatalf("failed: %+v", got)
	}
}

// s8-F4 (BR12): the partial result of an active run is internal. The status shows `result` only for a completed run.
func TestToStatusHidesPartialResult(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	run := activeRun(t, s, 2, 2)
	if err := s.SavePartialTx(ctx, dbtest.Pool(t), run.ID, json.RawMessage(`{"last_id":42}`)); err != nil {
		t.Fatal(err)
	}
	got, err := importrun.ToStatus(stateOf(t, s, run.ID))
	if err != nil || got.State != contract.ImportRunStateActive || got.Result != nil {
		t.Fatalf("status = %+v (result %+v), err = %v; want no result for an active run", got, got.Result, err)
	}
}

func TestToStatusResultKeepsAnEmptyIssueList(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := doneRun(t, s, 2, 1)
	if err := s.Complete(context.Background(), run.ID, json.RawMessage(`{"created":2,"updated":0,"skipped":0,"failed":0,"issues_total":0}`)); err != nil {
		t.Fatal(err)
	}
	got, err := importrun.ToStatus(stateOf(t, s, run.ID))
	if err != nil || got.Result == nil || got.Result.Issues == nil {
		t.Fatalf("issues must be an empty list, not null: %+v %v", got.Result, err)
	}
	body, _ := json.Marshal(got)
	var round map[string]any
	_ = json.Unmarshal(body, &round)
	if issues, ok := round["result"].(map[string]any)["issues"].([]any); !ok || len(issues) != 0 {
		t.Fatalf("json = %s", body)
	}
}

func TestToStatusRejectsAnUnknownState(t *testing.T) {
	if _, err := importrun.ToStatus(importrun.Run{State: "paused"}); err == nil {
		t.Fatal("want error")
	}
}
