// Package organization keeps where and under which terms an employee works over time: versioned assignments
// and (later tasks) contracts and contract types (docs/modules/organization/). This file is the service shell:
// the dependencies, the scope check, and the idempotency of the POST writes. The assignment writes call the
// shared code of platform/placement and never import the employee module (A02, A08).
package organization

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Policy reads the Settings values that the writes of this module need (BR25: the code holds no value). It adds
// the fixed-term limit of BR19 to placement.Policy, which gives the priority of BR2 and the backdate limit N of BR9.
type Policy interface {
	placement.Policy
	ExpiryWindow
	// FixedTermMaxYears returns L of BR19 (`organization.contract.fixed_term_max_years`) on the business date.
	FixedTermMaxYears(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error)
}

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two or
// more writes runs in one transaction (D03); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	placer   *placement.Writer
	policy   Policy
	// now is the clock; a test fixes it.
	now func() time.Time
	// zone is the zone of the business date of a read that sends no date (BUSINESS_TIME_ZONE).
	zone *time.Location
	// jobs is the insert-only River client of the contract type import (WithJobs); nil in a process that executes none.
	jobs *river.Client[pgx.Tx]
}

// defaultBusinessZone is the zone of platform/config when the variable is not set.
const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service on the pool. policy reads the Settings values of an assignment or contract
// write (BR25); the wiring in app.go passes the Settings adapter, a test passes a fake. now is the clock (nil
// means time.Now). zoneName is the IANA zone of the default business date (empty means Asia/Jakarta).
func NewService(pool *pgxpool.Pool, log *slog.Logger, policy Policy, now func() time.Time, zoneName string) *Service {
	if now == nil {
		now = time.Now
	}
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	return &Service{
		pool: pool, log: log, activity: activity.New(pool, log),
		placer: placement.New(policy, now), policy: policy, now: now, zone: zone,
	}
}

// scopeOf is the company scope of the request user, read fresh (ADR 0035 §4, S05).
func (s *Service) scopeOf(ctx context.Context, user auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, s.pool, user)
}

// employeeInScope reads the employee and answers 404 when it is missing or outside the company scope (BR23).
func employeeInScope(ctx context.Context, q *store.Queries, scope rbac.Scope, employeeID string) (store.GetEmployeeForScopeRow, error) {
	emp, err := q.GetEmployeeForScope(ctx, employeeID)
	if isNoRows(err) || (err == nil && !scope.Allows(emp.CompanyID)) {
		return store.GetEmployeeForScopeRow{}, notFoundEmployee()
	}
	return emp, err
}

// today is the business date of now in the default zone.
func (s *Service) today() time.Time {
	y, m, d := s.now().In(s.zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
