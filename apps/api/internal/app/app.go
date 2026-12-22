// Package app builds the handler of the API from the process dependencies (ADR 0031 §2, §6). cmd/api
// owns the process; this package owns the routing, so a test (internal/parity) can boot the real handler.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/master"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/health"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	// requestTimeout is the deadline of one request, as `timeout(60000)` of the TypeScript app.
	requestTimeout = 60 * time.Second
	// defaultBodyLimit caps a body on every route that sets no limit of its own.
	defaultBodyLimit = 1 << 20
)

// failClosedPolicy is a stand-in for the Settings adapter of placement.Policy; task T15 replaces it. It fails closed:
// no priority exists (an assignment write answers 422 PRIORITY_NOT_SET) and the backdate limit is an error.
type failClosedPolicy struct{}

func (failClosedPolicy) Priority(context.Context, placement.DBTX, string, time.Time) (int32, bool, error) {
	return 0, false, nil
}

func (failClosedPolicy) BackdateMaxDays(context.Context, placement.DBTX, time.Time) (int, error) {
	return 0, errors.New("app: the Settings policy of the assignment write is not wired yet")
}

func (failClosedPolicy) FixedTermMaxYears(context.Context, placement.DBTX, time.Time) (int, error) {
	return 0, errors.New("app: the Settings policy of the contract write is not wired yet")
}

// uploadPaths are the routes with their own multipart limit above defaultBodyLimit (me/routes.go).
var uploadPaths = []string{"/api/app/me/photo", "/api/app/me/signature"}

// ProcessDeps is what the process owns: the one pool, the Redis client, the insert-only River client,
// the object storage, and the parsed environment. NewHandler builds the rest from them.
type ProcessDeps struct {
	Config config.Config
	Pool   *pgxpool.Pool
	Redis  *goredis.Client
	Jobs   *river.Client[pgx.Tx]
	// Storage may be nil in a test that uploads nothing.
	Storage deps.Storage
	Logger  *slog.Logger
	// Started is the start time of the process, for the uptime of /health.
	Started time.Time
}

// NewHandler builds the handler of the API (ADR 0031 §2, §6). It mounts every module on one router
// with method patterns only, then wraps the router: the BFF credential first (BR3), then the client IP
// (BR7). Only GET /health stands outside the credential: a local probe has no secret. Request ID and
// recover wrap the whole.
func NewHandler(p ProcessDeps) (http.Handler, error) {
	cfg := p.Config
	tokens, err := platformauth.NewTokens(cfg.PasetoLocalKey,
		time.Duration(cfg.AccessTokenTTLSec)*time.Second, time.Duration(cfg.RefreshTokenTTLSec)*time.Second)
	if err != nil {
		return nil, err
	}
	doc, err := contract.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load the contract: %w", err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		return nil, err
	}
	d := deps.Deps{
		Pool: p.Pool, Redis: p.Redis, Config: cfg, Logger: p.Logger, Jobs: p.Jobs, Storage: p.Storage,
		// One reader for the process: it keeps the cache of the Settings versions (ADR 0036 §4).
		// Without VAPID keys the pusher is off and a notification write inserts rows only (BR42).
		Pusher: &notify.Pusher{Jobs: p.Jobs, Reader: platformsettings.NewReader(), Enabled: cfg.PushEnabled()},
		Tokens: tokens, Validate: validate, Now: time.Now,
		Guard: middleware.NewGuard(middleware.GuardOptions{
			DB: p.Pool, Tokens: tokens, ActAs: platformrbac.NewActAsStore(p.Redis),
			Activity: activity.New(p.Pool, p.Logger),
		}),
	}

	router := httpx.NewRouter()
	auth.Register(router, d)
	me.Register(router, d)
	rbac.Register(router, d)
	user.Register(router, d)
	master.Register(router, d)
	settings.Register(router, d)
	organization.Register(router, d, failClosedPolicy{})
	employee.Register(router, d)
	activitylog.Register(router, d)

	root := http.NewServeMux()
	root.Handle("GET /health", health.Handler(health.Options{
		Database: func(ctx context.Context) error { return p.Pool.Ping(ctx) },
		Redis:    func(ctx context.Context) error { return p.Redis.Ping(ctx).Err() },
		Now:      time.Now,
		Started:  p.Started,
	}))
	// The order follows the TypeScript app: the deadline, the sanitizer, the global limiter. The default body
	// limit comes last, and the two multipart uploads keep their own larger limit (S1-F3).
	globalLimit := middleware.GlobalRateLimitOptions(cfg.Env)
	globalLimit.Redis, globalLimit.Tokens = p.Redis, tokens
	root.Handle("/", httpx.Chain(router,
		middleware.BFFCredential(cfg.BFFSecret),
		middleware.ClientIP(),
		middleware.Timeout(requestTimeout),
		middleware.Sanitize(),
		middleware.RateLimit(globalLimit),
		middleware.DefaultBodyLimit(defaultBodyLimit, "Request body exceeds 1 MiB", uploadPaths...),
	))
	return httpx.Base(root), nil
}
