package permohonan

// Helpers that sit on top of the sqlc store (docs/modules/permohonan/data.md; plan T43): the request reference, the
// half-day slot of a day claim, and the mapping of Postgres errors by SQLSTATE and constraint name (E02, E03).
// The services of the later tasks call the store through these helpers and the generated queries.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgExclusionViolation  = "23P01"

	// Constraint names of 00046 that a service maps to an answer.
	constraintReference  = "permohonan_requests_reference_key"
	constraintCreateKey  = "permohonan_requests_created_by_account_id_idempotency_key_key"
	constraintDayOverlap = "permohonan_day_claims_no_overlap"
	// constraintResubmitOnce is the unique index of BR9: one resubmit per parent.
	constraintResubmitOnce = "permohonan_requests_previous_request_id_key"
	// constraintAttendanceOpen is the unique index of BR10: one open request per employee, date, and sub-kind.
	constraintAttendanceOpen = "permohonan_attendance_one_open_key"

	// maxReferenceAttempts bounds the retry on a taken reference. 8 hex digits give 4.3 billion values, so a
	// second attempt is already rare.
	maxReferenceAttempts = 5
	referenceBytes       = 4
)

var errReferenceExhausted = errors.New("permohonan: no free request reference after the retries")

// randomReference returns "PMH-" plus 8 upper-case hex digits, the form of the CHECK
// "permohonan_requests_reference_check" (as the import batch reference IMP-).
func randomReference() (string, error) {
	var b [referenceBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("permohonan: random reference: %w", err)
	}
	return fmt.Sprintf("PMH-%02X%02X%02X%02X", b[0], b[1], b[2], b[3]), nil
}

// requestInserter is the one query that insertRequest needs. *store.Queries satisfies it.
type requestInserter interface {
	InsertRequest(ctx context.Context, arg store.InsertRequestParams) (store.PermohonanRequest, error)
}

// insertRequest writes the header and gives it a reference. The query uses ON CONFLICT (reference) DO NOTHING, so
// a taken reference returns no row and does not abort the transaction (D03). The helper then tries a new one.
// Any other error, such as a taken create key, returns at once. gen is randomReference in production.
func insertRequest(ctx context.Context, q requestInserter, p store.InsertRequestParams, gen func() (string, error)) (store.PermohonanRequest, error) {
	for range maxReferenceAttempts {
		ref, err := gen()
		if err != nil {
			return store.PermohonanRequest{}, err
		}
		p.Reference = ref
		row, err := q.InsertRequest(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		return row, err
	}
	return store.PermohonanRequest{}, errReferenceExhausted
}

// daySlotBounds gives the lower and the upper bound of the half-open slot of a day part: [0,2) a full day,
// [0,1) the morning, [1,2) the afternoon (the CHECK "permohonan_day_claims_slot_check").
func daySlotBounds(part store.PermohonanDayPart) (lower, upper int32, err error) {
	switch part {
	case store.PermohonanDayPartFULL:
		return 0, 2, nil
	case store.PermohonanDayPartMORNING:
		return 0, 1, nil
	case store.PermohonanDayPartAFTERNOON:
		return 1, 2, nil
	default:
		return 0, 0, fmt.Errorf("permohonan: unknown day part %q", part)
	}
}

// daySlot is the int4range of a day claim, built from daySlotBounds.
func daySlot(part store.PermohonanDayPart) (pgtype.Range[pgtype.Int4], error) {
	lower, upper, err := daySlotBounds(part)
	if err != nil {
		return pgtype.Range[pgtype.Int4]{}, err
	}
	return pgtype.Range[pgtype.Int4]{
		Lower:     pgtype.Int4{Int32: lower, Valid: true},
		Upper:     pgtype.Int4{Int32: upper, Valid: true},
		LowerType: pgtype.Inclusive,
		UpperType: pgtype.Exclusive,
		Valid:     true,
	}, nil
}

// pgConstraint returns the SQLSTATE and the constraint name of a Postgres error, also when it is wrapped.
func pgConstraint(err error) (code, constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName, true
	}
	return "", "", false
}

// isUniqueViolation reports a unique violation (23505) of the named constraint or index.
func isUniqueViolation(err error, constraint string) bool {
	code, name, ok := pgConstraint(err)
	return ok && code == pgUniqueViolation && name == constraint
}

// isDayOverlap reports that a day claim overlaps a live claim of the employee (BR15, 23P01).
func isDayOverlap(err error) bool {
	code, name, ok := pgConstraint(err)
	return ok && code == pgExclusionViolation && name == constraintDayOverlap
}
