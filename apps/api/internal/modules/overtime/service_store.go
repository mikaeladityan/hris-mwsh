package overtime

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// The store layer of the module (plan T54). The queries are in queries.sql and the generated code is in store/. A service
// takes store.DBTX, calls store.New(tx), and maps a write error with mapOrderWriteError.

// LockNamespaceEmployeeOrders is the first key of the advisory lock "overtime employee orders". The query
// LockEmployeeOrders takes it with hashtext(employee id) as the second key, and the SQL text holds the same number.
// The registry owns the meaning: .agents/skills/backend-database/references/queries.md → Lock namespace registry.
const LockNamespaceEmployeeOrders int32 = 7_312_004

// LockNamespaceHolidayJob is the first key of the advisory lock "overtime holiday job". The query TryLockHolidayPropose
// takes it with 0 as the second key, and the SQL text holds the same number. The registry owns the meaning.
const LockNamespaceHolidayJob int32 = 7_312_006

// SQLSTATE of the errors that the order writes map.
const (
	pgUniqueViolation    = "23505"
	pgExclusionViolation = "23P01"
)

// Constraint names of 00048_overtime.sql that a write can raise.
const (
	constraintOrderOverlap   = "overtime_orders_no_overlap"
	constraintOrderReference = "overtime_orders_reference_key"
	constraintOrderCreateKey = "overtime_orders_created_by_account_id_idempotency_key_key"
)

// mapOrderWriteError translates the constraint errors of InsertOrder by SQLSTATE and constraint name, never by message
// (E03). The exclusion constraint is the second guard behind the employee lock (D03). An error that is not one of these
// passes through unchanged.
func mapOrderWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == pgExclusionViolation && pgErr.ConstraintName == constraintOrderOverlap:
		return errOverlap()
	case pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == constraintOrderReference:
		return ErrReferenceTaken
	case pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == constraintOrderCreateKey:
		return ErrCreateKeyTaken
	}
	return err
}
