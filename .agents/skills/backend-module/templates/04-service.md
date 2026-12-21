# Template 04 — `service.go`

The service holds the business rules and every store call (A04, A05). A `Service` struct holds the pool, the logger,
and the activity writer. It never imports `net/http` handler types. Mutating functions receive the actor as a parameter (S10).
Copy `apps/api/internal/modules/rbac/service.go` and `service_division.go`.

```go
package employee

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// Service holds the dependencies of the module.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
}

func NewService(pool *pgxpool.Pool, log *slog.Logger) *Service {
	return &Service{pool: pool, log: log, activity: activity.New(pool, log)}
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// inTx runs fn in one transaction with the generated queries bound to it (D03).
func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(store.New(tx)) })
}
```

## Read

```go
// GetEmployee returns one active employee. A trashed row is missing.
func (s *Service) GetEmployee(ctx context.Context, slug string) (employeeDTO, error) {
	row, err := store.New(s.pool).GetEmployeeBySlug(ctx, slug)
	if isNoRows(err) {
		return employeeDTO{}, errEmployeeNotFound()
	}
	if err != nil {
		return employeeDTO{}, fmt.Errorf("get employee: %w", err)
	}
	return toEmployeeDTO(row), nil
}
```

## Create — map the unique violation (E03)

```go
func (s *Service) CreateEmployee(ctx context.Context, in createInput, actorEmail string) (employeeDTO, error) {
	row, err := store.New(s.pool).InsertEmployee(ctx, store.InsertEmployeeParams{
		ID: newID(), Slug: slugOf(in.Name), Name: in.Name, Email: narg(in.Email), UpdatedBy: actorEmail,
	})
	if pgCode(err) == pgUniqueViolation {
		return employeeDTO{}, errEmployeeEmailTaken() // no pre-check read (E03)
	}
	if err != nil {
		return employeeDTO{}, fmt.Errorf("create employee: %w", err)
	}
	return toEmployeeDTO(row), nil
}
```

## Soft delete — one conditional update (D12)

```go
func (s *Service) SoftDelete(ctx context.Context, slug, actorEmail string) error {
	n, err := store.New(s.pool).SoftDeleteEmployee(ctx, store.SoftDeleteEmployeeParams{Slug: slug, UpdatedBy: actorEmail})
	if err != nil {
		return fmt.Errorf("delete employee: %w", err)
	}
	if n == 0 {
		return errEmployeeNotFound() // a parallel delete cannot run twice
	}
	return nil
}
```

Restore mirrors it with `RestoreEmployee`. Map `23505` on restore when another active row owns the unique value.

## Two or more writes — one transaction (D03)

```go
err := s.inTx(ctx, func(q *store.Queries) error {
	if err := takeLock(ctx, q, lockEmployeeOrder); err != nil { // fixed lock order (D14)
		return err
	}
	if _, err := q.InsertEmployee(ctx, params); err != nil {
		return err
	}
	return q.InsertEmployeeHistory(ctx, historyParams)
})
```

## Rules

- Every write path that changes state is atomic: a conditional update or a locked check-then-act (D12, D14).
- A function that may join a caller's transaction takes `store.DBTX` instead of the pool (A05).
- No network call inside `db.InTx` (S3, Google, HTTP).
- The activity log is written by the handler after success (`s.activity.Log`), or by `LogTx` in the same transaction when the entry must commit with the data.
- A map from a store row to the generated response type is one small function (`toEmployeeDTO`). It never returns a credential field (H04).
- Wrap an unexpected error with `fmt.Errorf("...: %w", err)`. `httpx.WriteError` logs it once and answers a generic 500 (E04).
- A best-effort side effect (a mirror, a notification) runs after the commit and logs its own failure (G06). A side effect that must not be lost uses `InsertTx` (`../../backend-jobs/SKILL.md`).
