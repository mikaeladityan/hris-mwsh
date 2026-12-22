package organization

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of api.md → Error cases that this module raises itself. The codes of the assignment write rules
// (ASSIGNMENT_OVERLAP, EMPLOYEE_FINAL, and so on) come from platform/placement.
const codeIdempotencyKeyReused = "IDEMPOTENCY_KEY_REUSED"

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// actorName is the name that a row stores for its deciding actor: the email of the real actor, also in an
// act-as session (S10). The account has no separate display name.
func actorName(user auth.User) string {
	if user.Act != nil {
		return user.Act.Email
	}
	return user.Email
}

func notFoundEmployee() *httpx.AppError { return httpx.NotFound("Karyawan tidak ditemukan", "") }

func notFoundAssignment() *httpx.AppError { return httpx.NotFound("Penugasan tidak ditemukan", "") }

func notFoundContract() *httpx.AppError { return httpx.NotFound("Kontrak tidak ditemukan", "") }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// pgConstraint returns the constraint name of a Postgres error, or "" when err is not one.
func pgConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}
