package rbac

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two
// or more writes runs in one transaction with its advisory locks (D14); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// jobs is the insert-only River client of the structure import (WithJobs); nil in a process that executes none.
	jobs *river.Client[pgx.Tx]
	// policy reads the Settings rules of the name tidy-up (employee BR71); the position paths call it (BR74).
	policy *hrsettings.Policy
	// now is the clock and zone is the business time zone; together they give the business date of the rules version (BR74).
	now  func() time.Time
	zone *time.Location
}

// NewService returns the Service on the pool. The policy gives the name tidy rules of the position paths. now is the
// clock (nil means time.Now) and zone is the business time zone (nil means UTC).
func NewService(pool *pgxpool.Pool, log *slog.Logger, policy *hrsettings.Policy, now func() time.Time, zone *time.Location) *Service {
	if now == nil {
		now = time.Now
	}
	if zone == nil {
		zone = time.UTC
	}
	return &Service{pool: pool, log: log, activity: activity.New(pool, log), policy: policy, now: now, zone: zone}
}

// businessDate is the date of now in the business zone, as a UTC midnight.
func businessDate(now time.Time, zone *time.Location) time.Time {
	local := now.In(zone)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// nameTidyRules reads the tidy rules once for a request or a job, outside any write transaction (design D2). A missing
// or invalid value is an error: the caller answers 500 and writes nothing (BR79). The error text holds no name.
func (s *Service) nameTidyRules(ctx context.Context) (nametidy.Rules, error) {
	rules, err := s.policy.NameTidyRules(ctx, s.pool, businessDate(s.now(), s.zone))
	if err != nil {
		return nametidy.Rules{}, fmt.Errorf("rbac: read name tidy rules: %w", err)
	}
	return rules, nil
}

// Postgres error codes that the module maps to a client error.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgRestrictViolation   = "23001"
)

// Unique index names of the divisions table that a write can hit.
const (
	divisionSiblingNameKey = "divisions_sibling_name_key"
	divisionSlugKey        = "divisions_slug_key"
)

// pgConstraint returns the constraint name of a Postgres error, or "" when err is not one.
func pgConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// divisionUniqueConflict maps a unique violation of the divisions table to its 409 (BR8). It returns
// nil for any other error, so the caller keeps its own handling.
func divisionUniqueConflict(err error) *httpx.AppError {
	if db.ErrorCode(err) != pgUniqueViolation {
		return nil
	}
	switch pgConstraint(err) {
	case divisionSiblingNameKey:
		return conflict("Nama divisi sudah digunakan di induk yang sama")
	case divisionSlugKey:
		return conflict("Slug divisi sudah digunakan")
	}
	return nil
}

// isReferencedViolation reports a delete that a child row blocks. A RESTRICT foreign key fails with
// 23001, not 23503 (L395); map both codes.
func isReferencedViolation(err error) bool {
	code := db.ErrorCode(err)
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
