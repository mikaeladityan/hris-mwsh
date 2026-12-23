package importrun

import (
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of the execute reply that no contract schema names (settings api.md → Import error cases).
const (
	// CodePreviewExpired answers an execute of a `previewed` run past its expiry (BR16, BR59).
	CodePreviewExpired = "IMPORT_PREVIEW_EXPIRED"
	// CodeNoValidRows answers an execute of a run with no valid row (BR21).
	CodeNoValidRows = "IMPORT_NO_VALID_ROWS"
)

// EnqueueError maps the error of Store.Enqueue to the one execute reply of every import (settings BR59): an unknown,
// foreign, or other-list run 404; a run that is not `previewed` 409; an expired preview 400; no valid row 400.
// Any other error is wrapped and stays a 500.
func EnqueueError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return httpx.NotFound("Impor tidak ditemukan", "")
	case errors.Is(err, ErrNotPreviewed):
		return httpx.Conflict("Impor ini sudah dijalankan", "", nil)
	case errors.Is(err, ErrExpired):
		return httpx.BadRequest("Pratinjau sudah kedaluwarsa. Unggah ulang berkas.", CodePreviewExpired)
	case errors.Is(err, ErrNoValidRows):
		return httpx.BadRequest("Tidak ada baris valid untuk diimpor.", CodeNoValidRows)
	}
	return fmt.Errorf("enqueue import: %w", err)
}

// IssuesOf turns the kept issues into the contract rows of a preview or a result. The slice is never nil, so the
// JSON has an empty array. A param never holds cell text (BR26).
func IssuesOf(is *csvimport.Issues) []contract.ImportRowIssue {
	items := is.Items()
	out := make([]contract.ImportRowIssue, 0, len(items))
	for _, it := range items {
		issue := contract.ImportRowIssue{Code: it.Code, RowNumber: it.Row, Severity: contract.ImportIssueSeverity(it.Severity)}
		if it.Column != "" {
			col := it.Column
			issue.Column = &col
		}
		if len(it.Params) > 0 {
			params := it.Params
			issue.Params = &params
		}
		out = append(out, issue)
	}
	return out
}
