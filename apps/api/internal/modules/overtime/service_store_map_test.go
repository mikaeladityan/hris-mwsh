package overtime

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Pure tests of the error mapping of the order writes (no database). The database half is TestOvertimeStore* in
// service_store_test.go.

func pgViolation(code, constraint string) error {
	return fmt.Errorf("insert: %w", &pgconn.PgError{Code: code, ConstraintName: constraint})
}

// AC9, BR7: the exclusion constraint is the 422 OVERLAP of api.md → Error cases.
func TestMapOrderWriteErrorOverlapIs422(t *testing.T) {
	err := mapOrderWriteError(pgViolation("23P01", "overtime_orders_no_overlap"))

	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want *httpx.AppError", err)
	}
	if app.Status != http.StatusUnprocessableEntity || app.Code != CodeOverlap {
		t.Fatalf("answer = %d %s, want 422 %s", app.Status, app.Code, CodeOverlap)
	}
}

// D03: a taken reference is a retry signal for the service, not a client error.
func TestMapOrderWriteErrorReferenceTakenIsASentinel(t *testing.T) {
	err := mapOrderWriteError(pgViolation("23505", "overtime_orders_reference_key"))

	if !errors.Is(err, ErrReferenceTaken) {
		t.Fatalf("error = %v, want ErrReferenceTaken", err)
	}
}

// S11: a second create with the same key of the same account is a replay candidate.
func TestMapOrderWriteErrorCreateKeyTakenIsASentinel(t *testing.T) {
	err := mapOrderWriteError(pgViolation("23505", "overtime_orders_created_by_account_id_idempotency_key_key"))

	if !errors.Is(err, ErrCreateKeyTaken) {
		t.Fatalf("error = %v, want ErrCreateKeyTaken", err)
	}
}

// Another exclusion or unique violation is not ours to translate: the caller sees the raw error.
func TestMapOrderWriteErrorKeepsAnUnknownError(t *testing.T) {
	cause := pgViolation("23P01", "some_other_exclusion")

	if got := mapOrderWriteError(cause); !errors.Is(got, cause) {
		t.Fatalf("error = %v, want the cause unchanged", got)
	}
	if got := mapOrderWriteError(nil); got != nil {
		t.Fatalf("nil error = %v, want nil", got)
	}
}
