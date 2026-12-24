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
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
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
	// credentialKey is the 32-byte key of the credential file of an import (BR55). It is nil when
	// IMPORT_CREDENTIAL_KEY is not set. It never reaches a log, a database row, or an error.
	credentialKey []byte
	// hashPasswords hashes the initial passwords of an import. It is nil in production (the real pool of
	// hashImportPasswords); a test sets a function that watches the state of the pool.
	hashPasswords func(context.Context, []string) ([]string, error)
	// importJobs is the River client that inserts the publish job of an approved batch (BR32). It is nil in a
	// process that approves nothing; the approve then refuses, so no batch is APPROVED without its job (J02).
	importJobs *river.Client[pgx.Tx]
	// pusher adds a push fan-out job to the notification of the password deadline job (BR38). A nil pusher writes
	// the notification rows only.
	pusher *notify.Pusher
	// links writes the account link table (platform/accountlink); limiter counts the issue calls of an actor in Redis
	// (AA-BR6). A nil limiter makes the link routes fail closed with a 503 (S01).
	links   *accountlink.Links
	limiter *accountlink.Limiter
	// linkReader reads the three link Settings keys (AA-BR4, AA-BR13).
	linkReader *settings.Reader
}

// WithAccountLinks sets the link writer and the actor limiter of the link routes. It returns the service.
func (s *Service) WithAccountLinks(links *accountlink.Links, limiter *accountlink.Limiter) *Service {
	s.links = links
	s.limiter = limiter
	return s
}

// WithPusher sets the pusher of the deadline job notification (BR34). A nil pusher is valid. It returns the service.
func (s *Service) WithPusher(p *notify.Pusher) *Service {
	s.pusher = p
	return s
}

// newServiceFromDeps builds the Service of the API and of the worker, with the credential key of the configuration.
// config.Load already refused a key that is set and is not 32 bytes in base64, so a decode error cannot happen
// here; it would leave the key empty, and the publish would then refuse to create accounts.
func newServiceFromDeps(d deps.Deps) *Service {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, d.Config.NewAccountDefaultPassword,
		hrsettings.NewPolicy(settings.NewReader()))
	svc.SetImportJobs(d.Jobs)
	svc.WithPusher(d.Pusher)
	svc.WithAccountLinks(accountlink.New(), accountlink.NewLimiter(d.Redis))
	if d.Config.ImportCredentialKeyEnabled() {
		if key, err := d.Config.ImportCredentialKeyBytes(); err == nil {
			svc.SetImportCredentialKey(key)
		}
	}
	return svc
}

// SetImportJobs sets the River client of the approve call (BR32). A nil client means that this process inserts no
// publish job.
func (s *Service) SetImportJobs(client *river.Client[pgx.Tx]) { s.importJobs = client }

// SetImportCredentialKey sets the key that encrypts the credential file of an import (BR55). A nil key means that
// the deployment has none: a batch that creates accounts is then not published.
func (s *Service) SetImportCredentialKey(key []byte) { s.credentialKey = key }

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
		linkReader: settings.NewReader(),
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
