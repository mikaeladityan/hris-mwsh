package overtime

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Machine codes of the order lifecycle (docs/modules/overtime/api.md → Error cases). All of them are in the contract list.
const (
	// CodeStaleVersion is the 409 of an expected_version that is not the current row version (AB9).
	CodeStaleVersion = "STALE_VERSION"
	// CodeOrderNotApproved is the 409 of an accept or decline of an order that is not APPROVED (AC7).
	CodeOrderNotApproved = "ORDER_NOT_APPROVED"
	// CodeOrderStarted is the 409 of a command after the window start (AC18, AC27).
	CodeOrderStarted = "ORDER_STARTED"
	// CodeAlreadyDecided is the 409 of a step or an order that a parallel call or the expiry job closed (AB9, AC27).
	CodeAlreadyDecided = "ALREADY_DECIDED"
	// CodeSelfDecision is the 403 of a decider who is the creator of the order, Admin included (AB2).
	CodeSelfDecision = "SELF_DECISION"
)

const constraintCommandKey = "overtime_commands_actor_operation_idempotency_key_key"

// errConflict is a 409 with one machine code.
func errConflict(code, message string) *httpx.AppError { return httpx.Conflict(message, code, nil) }

// errIdempotencyConflict is the 409 of one command key sent with another body or target (S11).
func errIdempotencyConflict() *httpx.AppError {
	return errConflict(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk isi yang berbeda")
}

// mapCommandWriteError maps a clash of the command key by SQLSTATE and constraint name (E03). Two parallel calls with
// one key reach it only when the target differs, because the order row lock serializes the calls of one order.
func mapCommandWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == constraintCommandKey {
		return errIdempotencyConflict()
	}
	return err
}
