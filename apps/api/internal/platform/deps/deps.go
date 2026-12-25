// Package deps defines the dependencies that cmd/api hands to every module (ADR 0031 §2, plan N5).
//
// Each module exposes `func Register(mux *http.ServeMux, d deps.Deps)`. cmd/api builds one Deps and
// calls Register for each module (T14). A module test builds a Deps from the test pool, a test Redis
// client, and fakes, and mounts the module on its own mux.
package deps

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Storage is the object storage that a module uses (avatar, signature). It is the one interface
// of external IO that platform defines for modules: a module test passes a fake. The S3 client lives
// in internal/platform/storage (T10) and satisfies it.
type Storage interface {
	// Put stores the bytes under the key.
	Put(ctx context.Context, key string, body []byte, contentType string) error
	// Delete removes the object under the key.
	Delete(ctx context.Context, key string) error
	// PresignGet returns a signed download URL that is valid for ttl.
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// Deps is what a module needs from the process.
type Deps struct {
	// Pool is the one pgx pool of the process. A service takes it, or a transaction opened with db.InTx.
	Pool  *pgxpool.Pool
	Redis *goredis.Client
	// Config is the parsed environment. It holds secrets: never log it whole (it prints a safe form).
	Config config.Config
	Logger *slog.Logger
	// Jobs is the insert-only River client. A module enqueues a job with it; cmd/worker runs the job.
	Jobs *river.Client[pgx.Tx]
	// Pusher adds a Web Push fan-out job to a notification write. Nil means rows only (no VAPID keys).
	Pusher  *notify.Pusher
	Storage Storage
	// Catalog is the in-code Settings registry. The Settings module reads the Check hook of a key from it.
	// Nil means no hooks: the value schema is the only rule.
	Catalog *platformsettings.Registry
	// Tokens issues and reads the access and refresh tokens.
	Tokens *auth.Tokens
	// Guard builds the Authenticate, RequireActive, and RequireActAsCapability middleware.
	Guard *middleware.Guard
	// Validate is the request validator of the OpenAPI spec. Chain it after RequirePerm on a route.
	Validate httpx.Middleware
	// Now is the clock. A test sets a fixed one. cmd/api sets time.Now.
	Now func() time.Time
}
