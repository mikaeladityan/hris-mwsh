package permohonan

import (
	"errors"
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// basePath is the prefix of every route of the module (api.md). The eight self-service routes sit under
// basePath + "/me/" and carry no permission key (S01 exact pairs, BSEC001).
const basePath = "/api/app/permohonan"

const (
	// writeBodyLimit caps a JSON body of a write route. The fields are short; the longest is a 1,000 character reason.
	writeBodyLimit = 64 << 10
	// createBodyLimit caps the create route: the payload and up to 3 files of 5 MiB, with some room for the framing.
	createBodyLimit = maxAttachments*maxAttachmentBytes + 1<<20
	// writeRatePerMinute is the shared bucket of the preview, create, cancel, and cancellation routes of one account.
	writeRatePerMinute = 60
	writeRateWindow    = time.Minute
)

// WorkCalendar is the part of platform/plannedwork that the validation reads. *plannedwork.Reader satisfies it, and a
// test passes a fake.
type WorkCalendar = workCalendar

// Services is what the module needs besides the process dependencies of deps.Deps. Every field is required: a module
// that falls back to "not wired" at run time would answer 500 on the first request, so Register refuses to start.
type Services struct {
	// Types reads the leave types of the form. leave implements it (platform/timeoffports).
	Types timeoffports.TypeReader
	// Ledger holds and releases the balance. leave implements it.
	Ledger timeoffports.Ledger
	// Work reads the planned work of the employee. platform/plannedwork implements it.
	Work WorkCalendar
	// Placement gives the location and the Settings subject of an employee on a date. platform/placement implements it.
	Placement settings.PlacementSource
	Settings  *settings.Reader
	// Inbox holds the sources of the approval queue that other modules own. nil means the queue shows only the
	// requests of this module.
	Inbox *approvalinbox.Registry
	// DayChange and Attendance run the effect of an approved DAY_CHANGE and ATTENDANCE request. internal/app binds the
	// schedule and attendance implementations (plan T66); a nil port keeps its fail-closed default.
	DayChange  timeoffports.DayChangeApplier
	Attendance attendanceports.AttendanceRequestApplier
	// Rejudge schedules the new judgment of the attendance days of an approved or cancelled time off (plan T69 found that
	// no approval scheduled it). internal/app binds the attendance scheduler; a nil port keeps its fail-closed default.
	Rejudge attendanceports.RejudgeScheduler
}

func (s Services) validate() error {
	switch {
	case s.Types == nil:
		return errors.New("permohonan: the leave type reader is missing")
	case s.Ledger == nil:
		return errors.New("permohonan: the ledger is missing")
	case s.Work == nil:
		return errors.New("permohonan: the planned-work reader is missing")
	case s.Placement == nil:
		return errors.New("permohonan: the placement source is missing")
	case s.Settings == nil:
		return errors.New("permohonan: the settings reader is missing")
	}
	return nil
}

// UploadPaths are the routes with a multipart body above the default body limit of the process (internal/app).
func UploadPaths() []string {
	return []string{basePath + "/me/requests", basePath + "/requests"}
}

// Register checks the wiring and mounts the routes of the module. A missing dependency panics at start.
//
// Each route chains Authenticate, RequireActive, RequirePerm, the body limit where the route has one, and Validate, in
// this order, so 401 comes before 403, and 403 before 413 and 422 (S01). The eight /me/ routes drop RequirePerm only:
// the handler reads the employee from the token (api.md). The nine HR and approver routes (T51) keep RequirePerm or
// RequireAnyPerm with their own key list. The two overtime inbox routes use the overtime keys.
func Register(mux *http.ServeMux, d deps.Deps, services Services) {
	if err := services.validate(); err != nil {
		panic(err)
	}
	if d.Storage == nil {
		panic(errors.New("permohonan: the object storage is missing"))
	}
	mount(mux, d, newService(d, services))
}

// newService builds the service of the routes. NewPorts builds the same one for the zone review opener.
func newService(d deps.Deps, services Services) *service {
	svc := &service{
		Types: services.Types, Ledger: services.Ledger, Work: services.Work, Placement: services.Placement, Settings: services.Settings,
		Now: d.Now, Pool: d.Pool, Storage: d.Storage, Activity: activity.New(d.Pool, d.Logger), Inbox: services.Inbox,
	}
	svc.withKindApplier(services.DayChange, services.Attendance)
	svc.withRejudge(services.Rejudge)
	return svc
}

// mount registers the routes over a built service. Register checks the wiring first; a test passes a service with fakes.
func mount(mux *http.ServeMux, d deps.Deps, svc *service) {
	h := handler{svc: svc}

	route := func(pattern string, fn func(http.ResponseWriter, *http.Request) error, perm httpx.Middleware, extra ...httpx.Middleware) {
		chain := append([]httpx.Middleware{d.Guard.Authenticate, d.Guard.RequireActive, perm}, extra...)
		chain = append(chain, d.Validate)
		mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))
	}

	// A /me/ route has no permission key: the handler reads the employee from the token. A write route also refuses an
	// act-as token (x-guards forbid-act-as); the guard runs where the permission check would run.
	noPerm := func(next http.Handler) http.Handler { return next }
	self := middleware.ForbidActAs
	rate := middleware.RateLimit(middleware.RateLimitOptions{
		Redis: d.Redis, Tokens: d.Tokens, Namespace: "permohonan-write", MaxRequests: writeRatePerMinute, Window: writeRateWindow,
		Enabled: d.Config.Env != "test",
	})
	limit := middleware.BodyLimit(writeBodyLimit, "Permohonan request body exceeds 64 KiB")
	createLimit := middleware.BodyLimit(createBodyLimit, "Permohonan request body exceeds 16 MiB")

	route("GET "+basePath+"/me/form-options", h.meFormOptions, noPerm)
	route("POST "+basePath+"/me/requests/preview", h.mePreview, noPerm, rate, limit)
	route("POST "+basePath+"/me/requests", h.meCreate, self, rate, createLimit)
	route("GET "+basePath+"/me/requests", h.meList, noPerm)
	route("GET "+basePath+"/me/requests/{id}", h.meGet, noPerm)
	route("POST "+basePath+"/me/requests/{id}/cancel", h.meCancel, self, rate, limit)
	route("POST "+basePath+"/me/requests/{id}/cancellations", h.meCancellation, self, rate, limit)
	route("GET "+basePath+"/me/requests/{id}/attachments/{aid}", h.meAttachmentURL, noPerm)

	// The HR and approver routes. Each one has its own key list (S01, api.md). A route with several keys uses
	// RequireAnyPerm: the service then cuts the rows or checks the step by the key that the data needs (BR20, AC37).
	// A write route also refuses an act-as token, before the key check (internal/parity TestGuards).
	read := middleware.RequirePerm(rbac.PermohonanRead)
	onBehalf := middleware.RequirePerm(rbac.PermohonanCreateOnbehalf)
	inboxKeys := middleware.RequireAnyPerm(rbac.PermohonanApprove, rbac.PermohonanHrStepApprove, rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove)
	readKeys := middleware.RequireAnyPerm(rbac.PermohonanRead, rbac.PermohonanApprove, rbac.PermohonanHrStepApprove)
	decideKeys := middleware.RequireAnyPerm(rbac.PermohonanApprove, rbac.PermohonanHrStepApprove)
	chain := func(keys httpx.Middleware, more ...httpx.Middleware) httpx.Middleware {
		return func(next http.Handler) http.Handler {
			return httpx.Chain(next, append([]httpx.Middleware{keys}, more...)...)
		}
	}

	route("GET "+basePath+"/inbox", h.inboxList, inboxKeys)
	route("GET "+basePath+"/requests", h.hrList, read)
	route("POST "+basePath+"/requests", h.hrCreate, chain(self, onBehalf), rate, createLimit)
	route("POST "+basePath+"/requests/preview", h.hrPreview, onBehalf, rate, limit)
	route("GET "+basePath+"/requests/{id}", h.hrGet, readKeys)
	route("GET "+basePath+"/requests/{id}/attachments/{aid}", h.hrAttachmentURL, readKeys)
	route("POST "+basePath+"/requests/{id}/decisions", h.decide, chain(self, decideKeys), rate, limit)
	route("GET "+basePath+"/form-options", h.hrFormOptions, onBehalf)
	route("GET "+basePath+"/lookups/employees", h.hrLookupEmployees, onBehalf)

	// The overtime order items of the queue: the keys of the overtime source; its step check is the authority (S05).
	overtimeKeys := middleware.RequireAnyPerm(rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove)
	route("GET "+basePath+"/inbox/overtime-orders/{id}", h.inboxOvertimeGet, overtimeKeys)
	route("POST "+basePath+"/inbox/overtime-orders/{id}/decisions", h.inboxOvertimeDecide, chain(self, overtimeKeys), rate, limit)
}
