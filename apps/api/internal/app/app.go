// Package app builds the handler of the API from the process dependencies (ADR 0031 §2, §6). cmd/api
// owns the process; this package owns the routing, so a test (internal/parity) can boot the real handler.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/master"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/health"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformprivacynotice "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	// requestTimeout is the deadline of one request, as `timeout(60000)` of the TypeScript app.
	requestTimeout = 60 * time.Second
	// defaultBodyLimit caps a body on every route that sets no limit of its own.
	defaultBodyLimit = 1 << 20
)

// masterDataImportUploadPaths are the Data Master import preview routes. Each entry is an exact literal path:
// DefaultBodyLimit does not match a pattern such as {list} (master-data-import N5, S06, S19).
var masterDataImportUploadPaths = []string{
	// The seven settings lists.
	"/api/app/settings/master-data/import/companies/preview",
	"/api/app/settings/master-data/import/locations/preview",
	"/api/app/settings/master-data/import/location-types/preview",
	"/api/app/settings/master-data/import/employee-types/preview",
	"/api/app/settings/master-data/import/work-arrangements/preview",
	"/api/app/settings/master-data/import/assignment-types/preview",
	"/api/app/settings/master-data/import/status-change-reasons/preview",
	// Contract types, divisions, positions.
	"/api/app/organization/contract-types/import/preview",
	"/api/app/rbac/divisions/import/preview",
	"/api/app/rbac/positions/import/preview",
}

// uploadPaths are the routes with their own multipart limit above defaultBodyLimit (me/routes.go, calendar/routes.go,
// schedule/routes.go, attendance/punch_handler.go, the Data Master import previews, and employee/import_routes.go).
var uploadPaths = slices.Concat(
	[]string{"/api/app/me/photo", "/api/app/me/signature", "/api/app/employee/import/batches"},
	calendar.UploadPaths(),
	schedule.UploadPaths(),
	attendance.UploadPaths(),
	leave.UploadPaths(),
	permohonan.UploadPaths(),
	masterDataImportUploadPaths,
)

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
	h, _, err := buildHandler(p)
	return h, err
}

// buildHandler is NewHandler that also returns the platform bindings, so a wiring test can inspect them (plan T64).
func buildHandler(p ProcessDeps) (http.Handler, platformBindings, error) {
	cfg := p.Config
	bindings := newPlatformBindings(p)
	tokens, err := platformauth.NewTokens(cfg.PasetoLocalKey,
		time.Duration(cfg.AccessTokenTTLSec)*time.Second, time.Duration(cfg.RefreshTokenTTLSec)*time.Second)
	if err != nil {
		return nil, bindings, err
	}
	doc, err := contract.GetSpec()
	if err != nil {
		return nil, bindings, fmt.Errorf("load the contract: %w", err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		return nil, bindings, err
	}
	// One reader for the process: it keeps the cache of the Settings versions (ADR 0036 §4).
	settingsReader := platformsettings.NewReader()
	// The in-code catalog gives the Settings module the Check hook of each key.
	catalog, err := NewCatalog()
	if err != nil {
		return nil, bindings, err
	}
	d := deps.Deps{
		Pool: p.Pool, Redis: p.Redis, Config: cfg, Logger: p.Logger, Jobs: p.Jobs, Storage: p.Storage,
		// Without VAPID keys the pusher is off and a notification write inserts rows only (BR42).
		Pusher:  &notify.Pusher{Jobs: p.Jobs, Reader: settingsReader, Enabled: cfg.PushEnabled()},
		Catalog: catalog,
		Tokens:  tokens, Validate: validate, Now: time.Now,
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
	// The same reader serves the push sender and the organization policy, so both share one Settings cache.
	organization.Register(router, d, hrsettings.NewPolicy(settingsReader))
	calendar.Register(router, d)
	privacynotice.Register(router, d)
	employee.Register(router, d)
	activitylog.Register(router, d)
	announcement.Register(router, d, settingsReader)
	// The planned-work reader and the privacy reader are the real ones (ARC decision D8: no default for the privacy
	// gate). The three ports are the defaults of platform/attendanceports until Permohonan and overtime ship; each
	// default fails closed or answers "none" as its doc says. The calendar port is the schedule default (NoCalendar)
	// until the calendar reader is wired for the schedule module too.
	businessZone, err := time.LoadLocation(cfg.BusinessTimeZone)
	if err != nil {
		return nil, bindings, fmt.Errorf("load the business time zone: %w", err)
	}
	// leave (T65): the services and the three ports. permohonan and overtime take the ports from the bindings (T66, T67).
	leaveWiring := newLeaveBindings(p, settingsReader, businessZone)
	leave.Register(router, d, leaveWiring.Services)
	bindings.Ledger, bindings.CompCreditor, bindings.TypeReader = leaveWiring.Ledger, leaveWiring.Ledger, leaveWiring.Types
	// permohonan (T66): the ports that attendance and the schedule board take. NewPorts builds its own service for the zone
	// review opener, so the applier of attendance (built below) is not needed here.
	permohonanServices := newPermohonanServices(bindings.Ledger, bindings.TypeReader, settingsReader, bindings.Inbox, bindings.DayChange)
	permohonanPorts := permohonan.NewPorts(d, permohonanServices)
	bindings.TimeOff, bindings.RequestOpener, bindings.OpenRequests = permohonanPorts.TimeOff, permohonanPorts.Opener, permohonanPorts.OpenRequests
	// The board of the schedule reads the approved time off, so this instance (not the second one of the bindings, which
	// only applies day changes) gets the reader.
	schedule.Register(router, d, schedule.WithAttendancePort(attendance.NewPort()), schedule.WithTimeOffPort(permohonanPorts.TimeOff))
	attendanceServices := attendance.Services{
		Settings: settingsReader,
		Planned:  plannedwork.NewReader(plannedwork.WithSettings(settingsReader)),
		Privacy:  platformprivacynotice.New(settingsReader, businessZone),
		// The same placement source that the Settings reads use: the location and the Settings subject of an employee.
		Placement: placement.Source{},
		Ports: attendance.Ports{
			// T93 removes the old Overtime field.
			Overtime:        attendanceports.NoOvertimeOrders{},
			OvertimeWindows: bindings.OvertimeWindows,
			OpenRequests:    permohonanPorts.OpenRequests,
			Opener:          permohonanPorts.Opener,
		},
		TimeOff: permohonanPorts.TimeOff,
	}
	attendance.Register(router, d, attendanceServices)
	// The approval of an ATTENDANCE request applies its correction through the attendance applier (BR23).
	bindings.AttendanceApplier = attendance.NewApplier(d, attendanceServices)
	permohonanServices.Attendance = bindings.AttendanceApplier
	// overtime (T67): the service, its queue source, and the routes. The source is registered before permohonan mounts,
	// so the shared queue lists the orders from the first request. The TimeOffReader binding is shared (see wiring.go).
	overtimeService := newOvertimeService(d, settingsReader, bindings.CompCreditor)
	if err := bindings.Inbox.Register(overtime.NewInboxSource(overtimeService)); err != nil {
		return nil, bindings, fmt.Errorf("register the overtime queue source: %w", err)
	}
	overtime.Register(router, d, overtimeService)
	permohonan.Register(router, d, permohonanServices)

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
	return httpx.Base(root), bindings, nil
}
