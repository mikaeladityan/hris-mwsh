package importrun

import (
	"encoding/json"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// ToStatus builds the shared status body of a run (BR12). A previewed run is internal: it
// gives ErrNotFound, so a status call answers 404 for it. The run may come from GetStatus,
// which has no payload. The failed code is the fixed code of the run, never an error text.
func ToStatus(run Run) (contract.ImportRunStatus, error) {
	if run.State == StatePreviewed {
		return contract.ImportRunStatus{}, ErrNotFound
	}
	state := contract.ImportRunState(run.State)
	if !state.Valid() {
		return contract.ImportRunStatus{}, fmt.Errorf("importrun: unknown state %q", run.State)
	}
	status := contract.ImportRunStatus{
		ImportId:  run.ID,
		State:     state,
		Progress:  run.Progress,
		TotalRows: run.TotalRows,
	}
	if run.FailedCode != "" {
		code := run.FailedCode
		status.FailedCode = &code
	}
	// Only a completed run shows its result. An active run keeps a partial result of a module for its retry (SavePartialTx).
	if run.State == StateCompleted && len(run.Result) > 0 {
		var result contract.ImportRunResult
		if err := json.Unmarshal(run.Result, &result); err != nil {
			return contract.ImportRunStatus{}, fmt.Errorf("importrun: decode result: %w", err)
		}
		if result.Issues == nil {
			result.Issues = []contract.ImportRowIssue{}
		}
		status.Result = &result
	}
	return status, nil
}
