package employee

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// The SQLSTATE values that the publish worker reads (flow.md rule 7).
const (
	pgLockNotAvailable = "55P03" // lock_timeout passed
	pgQueryCanceled    = "57014" // statement_timeout passed
)

// importFailure is a business failure of the publish: the batch becomes FAILED with a fixed code and, for a row
// failure, the row number (BR32, BR33). A retry cannot fix it, so the worker ends the job with river.JobCancel
// (flow.md rule 11). The cause stays in the error chain for the log and never reaches the batch: a cause may
// hold a cell value, so it is never stored or returned (BR41).
type importFailure struct {
	code contract.EmployeeImportFailure
	// rowNumber is the row of the file; zero when the failure belongs to the batch.
	rowNumber int
	cause     error
}

func (f *importFailure) Error() string {
	if f.rowNumber > 0 {
		return fmt.Sprintf("employee import: batch failed with %s at row %d", f.code, f.rowNumber)
	}
	return fmt.Sprintf("employee import: batch failed with %s", f.code)
}

func (f *importFailure) Unwrap() error { return f.cause }

func batchFailure(code contract.EmployeeImportFailure) *importFailure {
	return &importFailure{code: code}
}

// rowFailure turns the error of createRecords for one row into a fixed failure code (BR33). It returns false for
// an error that is not a business failure of the row (a lost connection, a lock timeout, a bug): the caller
// treats that as a system error and River retries.
func rowFailure(rowNumber int, err error) (*importFailure, bool) {
	var app *httpx.AppError
	if !errors.As(err, &app) {
		return nil, false
	}
	code := contract.EmployeeImportFailureROWINVALID
	switch {
	case app.Status == http.StatusConflict && app.Code == "NUMBER_TAKEN":
		// A file number that an employee or a username holds (BR42 item 4, BR58): the identifier key or the
		// employee key refused it.
		code = contract.EmployeeImportFailureNUMBERTAKEN
	case app.Status == http.StatusConflict:
		// The only conflict of the create is the login email that an account took after the preview.
		code = contract.EmployeeImportFailureEMAILTAKEN
	case app.Status == http.StatusForbidden:
		// accountadmin.AssertRoleAssignable: the uploader lacks a key of the Jabatan of the row (AC70).
		code = contract.EmployeeImportFailureJABATANNOTASSIGNABLE
	case app.Code == placement.CodeNoJabatanForPair:
		code = contract.EmployeeImportFailureJABATANNOTASSIGNABLE
	case app.Status == http.StatusUnprocessableEntity && hasIssuePath(app, "location_id"):
		code = contract.EmployeeImportFailureLOCATIONINVALID
	}
	return &importFailure{code: code, rowNumber: rowNumber, cause: err}, true
}

func hasIssuePath(app *httpx.AppError, name string) bool {
	issues, _ := app.Details.([]httpx.Issue)
	for _, issue := range issues {
		if len(issue.Path) > 0 && fmt.Sprint(issue.Path[0]) == name {
			return true
		}
	}
	return false
}

// pgErrorCode returns the SQLSTATE of a Postgres error in the chain, or "".
func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// isLockTimeout reports a lock wait that passed lock_timeout (flow.md rule 7).
func isLockTimeout(err error) bool { return pgErrorCode(err) == pgLockNotAvailable }

// isTimeout reports a statement over statement_timeout or a job over its River timeout (flow.md rule 7). A
// cancelled context is not a timeout: it is a shutdown, and River retries the job.
func isTimeout(err error) bool {
	return pgErrorCode(err) == pgQueryCanceled || errors.Is(err, context.DeadlineExceeded)
}
