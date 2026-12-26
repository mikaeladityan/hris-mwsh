package leave

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// adjustImportOperationKey is the operation reference of one upload row: `<import_id>:<csv row number>` (BR18, AC27).
// The row number is the source line of the stored file, so a retry of a chunk replays each row with the same key.
func adjustImportOperationKey(importID string, row int) string {
	return fmt.Sprintf("%s:%d", importID, row)
}

// adjustSkipCode maps an error of Ledger.Adjust that is a row outcome at write time to the issue code of the preview.
// The state may have changed since the preview: the employee left, the balance fell, or the row is the own number of
// the uploader. Such a row is skipped. Any other error is not a row outcome, so the chunk fails and River retries it.
func adjustSkipCode(err error) (string, bool) {
	var app *httpx.AppError
	if !errors.As(err, &app) {
		return "", false
	}
	switch app.Code {
	case "SELF_ADJUST":
		return issueSelfAdjust, true
	case "INSUFFICIENT_BALANCE":
		return issueWouldGoNegative, true
	case "EMPLOYEE_INACTIVE":
		return issueEmployeeInactive, true
	case "EMPLOYEE_NOT_FOUND":
		return issueEmployeeNotFound, true
	}
	return "", false
}

// adjustImportTally is the running result of a run. It starts at the rows that the preview refused, so the final
// skipped count is the rows of the file that wrote no entry. It is saved with each chunk, so a retry resumes from it.
type adjustImportTally struct {
	res contract.ImportRunResult
}

func newAdjustImportTally(previewSkipped int) *adjustImportTally {
	return &adjustImportTally{res: contract.ImportRunResult{Skipped: previewSkipped, Issues: []contract.ImportRowIssue{}}}
}

// resumeAdjustImportTally decodes the partial result of an earlier attempt. An empty result starts a new tally. A
// partial result that does not decode is a payload that no retry can fix.
func resumeAdjustImportTally(partial []byte, previewSkipped int) (*adjustImportTally, error) {
	if len(partial) == 0 {
		return newAdjustImportTally(previewSkipped), nil
	}
	t := newAdjustImportTally(previewSkipped)
	if err := json.Unmarshal(partial, &t.res); err != nil {
		return nil, fmt.Errorf("leave: the partial result of the adjustment run does not decode: %w", err)
	}
	if t.res.Issues == nil {
		t.res.Issues = []contract.ImportRowIssue{}
	}
	return t, nil
}

func (t *adjustImportTally) applied(int) { t.res.Created++ }

// skipped counts a row that wrote no entry at execute time and keeps its issue, up to the platform number.
func (t *adjustImportTally) skipped(row int, code string) {
	t.res.Skipped++
	t.res.IssuesTotal++
	if len(t.res.Issues) < csvimport.DefaultKeepIssues {
		col := colEmployeeNumber
		if code == issueWouldGoNegative { // the preview puts this issue on the days cell
			col = colDays
		}
		t.res.Issues = append(t.res.Issues, contract.ImportRowIssue{
			RowNumber: row, Column: &col, Code: code, Severity: contract.ImportIssueSeverity(csvimport.SeverityError),
		})
	}
}

func (t *adjustImportTally) result() contract.ImportRunResult { return t.res }

// counts are the two numbers of the summary row.
func (t *adjustImportTally) counts() (applied, skipped int) { return t.res.Created, t.res.Skipped }

func (t *adjustImportTally) marshal() ([]byte, error) { return json.Marshal(t.res) }
