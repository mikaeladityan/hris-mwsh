package leave

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// The operation reference of an upload row is `<import_id>:<csv row number>` (BR18, AC27).
func TestAdjustImportOperationKey(t *testing.T) {
	if got := adjustImportOperationKey("run-1", 7); got != "run-1:7" {
		t.Fatalf("key = %q, want run-1:7", got)
	}
}

// The Adjust errors that are a row outcome at write time become the issue code of the preview. Any other error stays a
// job error, so River retries the chunk.
func TestAdjustSkipCode(t *testing.T) {
	cases := []struct {
		err  error
		code string
		ok   bool
	}{
		{httpx.Forbidden("x", "SELF_ADJUST"), issueSelfAdjust, true},
		{unprocessable("INSUFFICIENT_BALANCE", "x"), issueWouldGoNegative, true},
		{unprocessable("EMPLOYEE_INACTIVE", "x"), issueEmployeeInactive, true},
		{httpx.NotFound("x", "EMPLOYEE_NOT_FOUND"), issueEmployeeNotFound, true},
		{fmt.Errorf("wrapped: %w", unprocessable("INSUFFICIENT_BALANCE", "x")), issueWouldGoNegative, true},
		{unprocessable("INVALID_ADJUSTMENT", "x"), "", false},
		{ledgerConflict("x"), "", false},
		{errors.New("boom"), "", false},
		{nil, "", false},
	}
	for _, c := range cases {
		code, ok := adjustSkipCode(c.err)
		if code != c.code || ok != c.ok {
			t.Errorf("adjustSkipCode(%v) = %q, %v; want %q, %v", c.err, code, ok, c.code, c.ok)
		}
	}
}

// The tally starts at the rows the preview refused, counts each applied row once, and keeps at most the platform
// number of issues while it counts every issue.
func TestAdjustImportTally(t *testing.T) {
	tally := newAdjustImportTally(3)
	tally.applied(10)
	tally.applied(11)
	tally.skipped(12, issueWouldGoNegative)
	res := tally.result()
	if res.Created != 2 || res.Skipped != 4 || res.Failed != 0 || res.Updated != 0 || res.IssuesTotal != 1 || len(res.Issues) != 1 {
		t.Fatalf("result = %+v", res)
	}
	if is := res.Issues[0]; is.RowNumber != 12 || is.Code != issueWouldGoNegative || is.Column == nil || *is.Column != colDays {
		t.Fatalf("issue = %+v", is)
	}
	if a, s := tally.counts(); a != 2 || s != 4 {
		t.Fatalf("counts = %d, %d; want 2, 4", a, s)
	}

	many := newAdjustImportTally(0)
	for i := 0; i < csvimport.DefaultKeepIssues+25; i++ {
		many.skipped(i+2, issueSelfAdjust)
	}
	got := many.result()
	if len(got.Issues) != csvimport.DefaultKeepIssues || got.IssuesTotal != csvimport.DefaultKeepIssues+25 {
		t.Fatalf("kept %d of %d issues", len(got.Issues), got.IssuesTotal)
	}
}

// A partial result of an earlier attempt decodes back into the tally, so a retry goes on from the chunks done.
func TestAdjustImportTallyResume(t *testing.T) {
	first := newAdjustImportTally(1)
	first.applied(2)
	first.skipped(3, issueSelfAdjust)
	body, err := first.marshal()
	if err != nil {
		t.Fatal(err)
	}
	next, err := resumeAdjustImportTally(body, 1)
	if err != nil {
		t.Fatal(err)
	}
	next.applied(4)
	if a, s := next.counts(); a != 2 || s != 2 {
		t.Fatalf("counts = %d, %d; want 2, 2", a, s)
	}
	if res := next.result(); res.IssuesTotal != 1 || len(res.Issues) != 1 {
		t.Fatalf("result = %+v", res)
	}
	fresh, err := resumeAdjustImportTally(nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if a, s := fresh.counts(); a != 0 || s != 5 {
		t.Fatalf("fresh counts = %d, %d; want 0, 5", a, s)
	}
	if _, err := resumeAdjustImportTally([]byte(`{`), 0); err == nil {
		t.Fatal("a partial result that does not decode must fail")
	}
}

// J03, J05: the job kind is fixed, one job lives for each import id, and three attempts run.
func TestAdjustImportArgs(t *testing.T) {
	a := AdjustImportArgs{ImportID: "i", OwnerAccountID: "o"}
	if a.Kind() != "leave_adjustment_import" || a.Kind() != jobs.KindLeaveAdjustmentImport {
		t.Fatalf("kind = %q", a.Kind())
	}
	opts := a.InsertOpts()
	if opts.MaxAttempts != 3 || !opts.UniqueOpts.ByArgs {
		t.Fatalf("opts = %+v", opts)
	}
	// s15-F1: every active state blocks a second job of the same import id.
	for _, want := range []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable, rivertype.JobStateRunning,
		rivertype.JobStateScheduled,
	} {
		if !slices.Contains(opts.UniqueOpts.ByState, want) {
			t.Fatalf("ByState %v lacks %q: a second job could start while the first one lives (J03)", opts.UniqueOpts.ByState, want)
		}
	}
	for _, s := range opts.UniqueOpts.ByState {
		if s == rivertype.JobStateCompleted {
			t.Fatal("a completed job must not block the unique key")
		}
	}
}
