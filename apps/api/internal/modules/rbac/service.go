package rbac

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two
// or more writes runs in one transaction with its advisory locks (D14); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
}

// NewService returns the Service on the pool.
func NewService(pool *pgxpool.Pool, log *slog.Logger) *Service {
	return &Service{pool: pool, log: log, activity: activity.New(pool, log)}
}

// Postgres error codes that the module maps to a client error.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgRestrictViolation   = "23001"
)

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// isReferencedViolation reports a delete that a child row blocks. A RESTRICT foreign key fails with
// 23001, not 23503 (L395); map both codes.
func isReferencedViolation(err error) bool {
	code := pgCode(err)
	return code == pgForeignKeyViolation || code == pgRestrictViolation
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// inTx runs fn in one transaction with the generated queries bound to it.
func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}

func takeLock(ctx context.Context, q *store.Queries, key int64) error {
	return q.TakeAdvisoryLock(ctx, key)
}

// logActivity writes one activity log entry for the request user (BR12, platform/activity). It is
// fail-safe: a failure is logged and never breaks the request.
func (s *Service) logActivity(ctx context.Context, kind, description string) {
	s.activity.Log(ctx, kind, description)
}

func notFound(message string) *httpx.AppError { return httpx.NotFound(message, "") }

func forbidden(message string) *httpx.AppError { return httpx.Forbidden(message, "") }

func conflict(message string) *httpx.AppError { return httpx.Conflict(message, "", nil) }

func conflictCode(message, code string) *httpx.AppError { return httpx.Conflict(message, code, nil) }

// offsetOf is the row offset of a page. httpx.CheckListWindow keeps page × take at or under 10 000.
func offsetOf(pageNo, take int32) int32 { return (pageNo - 1) * take }
