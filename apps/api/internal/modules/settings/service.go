package settings

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two
// or more writes runs in one transaction (D03); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// now is the clock; a test fixes it (flow.md → Business dates and time zones).
	now func() time.Time
	// zone is the zone of the business date when no active location gives one (BUSINESS_TIME_ZONE).
	zone *time.Location
	// jobs is the River client that inserts the escalation job (nil in a process that inserts none).
	jobs *river.Client[pgx.Tx]
	// pusher adds a push fan-out job to each notification write (nil: rows only).
	pusher *notify.Pusher
	// catalog is the in-code registry. validateValue reads the Check hook of a key from it (nil: no hooks).
	catalog *platformsettings.Registry
}

// defaultBusinessZone is the zone of platform/config when the variable is not set.
const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service on the pool. now is the clock (nil means time.Now) and zoneName the
// IANA zone of the fallback business date (empty means Asia/Jakarta; platform/config checked it).
// jobs is the River client for the escalation job; nil inserts none.
func NewService(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string, jobs *river.Client[pgx.Tx]) *Service {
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
	return &Service{pool: pool, log: log, activity: activity.New(pool, log), now: now, zone: zone, jobs: jobs}
}

// Postgres error codes that the module maps to a client error.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgRestrictViolation   = "23001"
)

// Unique constraints that a master data write can hit.
const (
	companyCodeKey       = "companies_code_key"
	locationCodeKey      = "locations_company_id_code_key"
	referenceItemCodeKey = "reference_list_items_kind_code_key"
)

// pgConstraint returns the constraint name of a Postgres error, or "" when err is not one.
func pgConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// isUniqueViolation reports a duplicate on the named unique constraint.
func isUniqueViolation(err error, constraint string) bool {
	return db.ErrorCode(err) == pgUniqueViolation && pgConstraint(err) == constraint
}

// isReferencedViolation reports a delete that a child row blocks. A RESTRICT foreign key fails with
// 23001, not 23503 (L395); map both codes.
func isReferencedViolation(err error) bool {
	code := db.ErrorCode(err)
	return code == pgForeignKeyViolation || code == pgRestrictViolation
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// inTx runs fn in one transaction with the generated queries bound to it.
func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx, q *store.Queries) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

func notFound(message string) *httpx.AppError { return httpx.NotFound(message, "") }

func conflict(message string) *httpx.AppError { return httpx.Conflict(message, "", nil) }

// invalid is a 422 with one issue, the `{ code, path, message }` shape of a zod issue.
func invalid(code, message string, path ...any) *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: code, Path: path, Message: message}})
}

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// actorEmail is the email that `updated_by` and the history hold: the real actor in an act-as session (S10).
func actorEmail(user auth.User) string {
	if user.Act != nil {
		return user.Act.Email
	}
	return user.Email
}

// companyScope is the company scope of the request user, read fresh (ADR 0035 §4, S05).
type companyScope struct {
	all bool
	ids []string
}

func (s *Service) scopeOf(ctx context.Context, user auth.User) (companyScope, error) {
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return companyScope{}, err
	}
	ids := scope.IDs
	if ids == nil {
		ids = []string{}
	}
	return companyScope{all: scope.All, ids: ids}, nil
}

// requireAllCompanies answers 403 unless the user holds `company:access:all` (BR27).
func requireAllCompanies(user auth.User, message string) error {
	if !rbac.HasPerm(user, rbac.CompanyAccessAll) {
		return httpx.Forbidden(message, "")
	}
	return nil
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

// textArg is an optional text filter: nil and "" mean no filter.
func textArg(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{}
	}
	return text(*s)
}

// textPtrArg is the nullable text of a pointer: nil is NULL, any string (even "") is a value.
func textPtrArg(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return text(*s)
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func int4Arg(n *int32) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *n, Valid: true}
}

func boolArg(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}

// logActivity writes one activity log entry for the request user in the transaction of the write (S02).
// The row is untagged: use it for a value or a master record that belongs to no company (BR-L8).
func (s *Service) logActivity(ctx context.Context, tx pgx.Tx, kind, description string) error {
	return s.logActivityFor(ctx, tx, "", kind, description)
}

// logActivityFor is logActivity for a change with a scope target: the row carries the company of the target (the
// company itself, the company of a location or employee). An empty id writes an untagged row (BR-L1, BR-L8).
func (s *Service) logActivityFor(ctx context.Context, tx pgx.Tx, companyID, kind, description string) error {
	return s.activity.LogTxCompanies(ctx, tx, []string{companyID}, kind, description)
}

// offsetOf is the row offset of a page. httpx.CheckListWindow keeps page × take at or under 10 000.
func offsetOf(page, take int32) int32 { return (page - 1) * take }
