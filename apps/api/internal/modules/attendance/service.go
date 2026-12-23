package attendance

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// service holds what every use case of the module needs. A handler calls a method of it; the method opens the
// transaction, writes the activity line in it (S02), and returns the result.
type service struct {
	Services
	pool     *pgxpool.Pool
	redis    *goredis.Client
	storage  deps.Storage
	log      *slog.Logger
	activity *activity.Writer
	now      func() time.Time
	// zone is the business time zone (BUSINESS_TIME_ZONE). It dates a thing that has no location, such as an exception.
	zone *time.Location
}

func newService(d deps.Deps, s Services) *service {
	zone, err := time.LoadLocation(d.Config.BusinessTimeZone)
	if err != nil {
		zone = time.UTC
	}
	return &service{Services: s, pool: d.Pool, redis: d.Redis, storage: d.Storage, log: d.Logger, activity: activity.New(d.Pool, d.Logger), now: d.Now, zone: zone}
}

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// scopeOf is the company scope of the request user, read fresh on each call (ADR 0035 §4, S05).
func (s *service) scopeOf(ctx context.Context, user auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, s.pool, user)
}

// companyIDs is the list argument of a scope query: never nil, so the SQL `= ANY` gets an empty array.
func companyIDs(scope rbac.Scope) []string {
	if scope.IDs == nil {
		return []string{}
	}
	return scope.IDs
}

// civil returns the calendar date of t in loc as midnight UTC, so two dates compare with Before and Equal.
func civil(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dateArg is a date query argument. Only the year, month, and day of t count.
func dateArg(t time.Time) pgtype.Date {
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func dateOut(d pgtype.Date) contract.AttendanceDate { return openapi_types.Date{Time: d.Time} }

func datePtrOut(d pgtype.Date) *contract.AttendanceDate {
	if !d.Valid {
		return nil
	}
	v := dateOut(d)
	return &v
}

func instantPtrOut(t pgtype.Timestamptz) *contract.AttendanceInstant {
	if !t.Valid {
		return nil
	}
	v := contract.AttendanceInstant(t.Time)
	return &v
}

func textPtrOut(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// pageOf turns the validated `page` and `take` query values into the skip and take of a query.
func pageOf(page, take int) (skip, limit int32) {
	if page < 1 {
		page = 1
	}
	if take < 1 {
		take = defaultPageSize
	}
	if take > maxPageSize {
		take = maxPageSize
	}
	return int32((page - 1) * take), int32(take) //nolint:gosec // take is at most 100 and page is bounded by the validator
}
