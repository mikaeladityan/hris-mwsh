// Package employee owns the employee record: the number, the employment state, and the create function that
// makes the employee, its profile, its login account, its company access row, and its first primary
// assignment in one transaction (docs/modules/employee). It reads Settings only through platform/hrsettings.
package employee

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two or
// more writes runs in one transaction (D03).
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// now is the clock; a test fixes it.
	now func() time.Time
	// zone is the zone of the business date when no location gives one (BUSINESS_TIME_ZONE).
	zone *time.Location
	// defaultPassword is the one password of every new account (BR10, BR11). It never reaches the database
	// or a log: Create hashes it.
	defaultPassword string
	// hr reads the Settings values of the create: the number width and the required fields.
	hr *hrsettings.Policy
	// placement writes the first assignment (BR8).
	placement *placement.Writer
}

// defaultBusinessZone is the zone of platform/config when BUSINESS_TIME_ZONE is not set.
const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service. now is the clock (nil means time.Now). zoneName is the IANA zone of the
// business date when no location gives one (BUSINESS_TIME_ZONE; empty means Asia/Jakarta; platform/config
// checked it).
func NewService(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName, defaultPassword string, hr *hrsettings.Policy) *Service {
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
		pool: pool, log: log, activity: activity.New(pool, log), now: now, zone: zone,
		defaultPassword: defaultPassword, hr: hr, placement: placement.New(hr, now),
	}
}

// businessDate is today as a calendar date in the business zone, for a read that has no location. A create
// uses the zone of its location (create.go); the server zone never counts.
func (s *Service) businessDate() time.Time { return dateOf(s.now().In(s.zone)) }

// inTx runs fn in one transaction with the generated queries bound to it.
func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx, q *store.Queries) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}
