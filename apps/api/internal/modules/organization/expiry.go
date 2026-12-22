package organization

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// expiryJobID is the fixed ID of the periodic job (J09). A change of the schedule keeps it.
const expiryJobID = "organization-contract-expiry"

// expiryBatch is the number of contracts that one read of the job takes (D09).
const expiryBatch = 200

// ExpiryWindow reads W of BR22, the days ahead that the worklist and the job look at.
type ExpiryWindow interface {
	// ExpiryWindowDays returns `organization.contract.expiry_window_days` on the business date.
	ExpiryWindowDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error)
}

// ── worklist (GET /contracts/expiring) ────────────────────────────────────────

// ExpiringQuery is the validated query of the worklist. WithinDays nil means W of the Settings (BR22).
type ExpiringQuery struct {
	WithinDays *int
	CompanyID  *string
	Page, Take int32
	// Echo is the validated query that the response sends back.
	Echo contract.QueryEcho
}

// ListExpiringContracts lists the live contracts that end within the window, in the company scope of the actor
// (BR22, BR23, ADR 0035). A company filter outside the scope gives an empty page and never shows the company.
func (s *Service) ListExpiringContracts(ctx context.Context, q ExpiringQuery) (contract.ResponseExpiringContractList, error) {
	empty := contract.ResponseExpiringContractList{}
	user, err := requestUser(ctx)
	if err != nil {
		return empty, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return empty, err
	}
	today := s.today()
	days, err := s.windowDays(ctx, q.WithinDays, today)
	if err != nil {
		return empty, err
	}
	out := contract.ResponseExpiringContractList{
		Items: []contract.ResponseExpiringContract{}, Page: int(q.Page), Take: int(q.Take), Query: q.Echo,
	}
	if q.CompanyID != nil && !scope.Allows(*q.CompanyID) {
		return out, nil
	}
	arg := store.ListExpiringContractsParams{
		BusinessDate: pgDate(today), WindowEnd: pgDate(today.AddDate(0, 0, days)),
		CompanyID: textArg(q.CompanyID), RowLimit: q.Take, RowOffset: (q.Page - 1) * q.Take,
	}
	if !scope.All {
		// A non-nil empty list means no company. A nil list would mean the all scope in the query.
		arg.CompanyIds = append([]string{}, scope.IDs...)
	}
	queries := store.New(s.pool)
	rows, err := queries.ListExpiringContracts(ctx, arg)
	if err != nil {
		return empty, fmt.Errorf("list expiring contracts: %w", err)
	}
	total, err := queries.CountExpiringContracts(ctx, store.CountExpiringContractsParams{
		BusinessDate: arg.BusinessDate, WindowEnd: arg.WindowEnd, CompanyIds: arg.CompanyIds, CompanyID: arg.CompanyID,
	})
	if err != nil {
		return empty, fmt.Errorf("count expiring contracts: %w", err)
	}
	for _, r := range rows {
		item := contract.ResponseExpiringContract{
			Id: r.ID, EmployeeId: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, FullName: r.FullName,
			ContractType:   contract.OrganizationNamedRef{Id: r.ContractTypeID, Name: r.ContractTypeName},
			ContractNumber: r.ContractNumber,
			LastDay:        openapi_types.Date{Time: r.LastDay.Time},
			DaysLeft:       int(r.LastDay.Time.Sub(today).Hours() / 24),
		}
		item.Company.Id, item.Company.Code, item.Company.Name = r.CompanyID, r.CompanyCode, r.CompanyName
		out.Items = append(out.Items, item)
	}
	out.Total = int(total)
	return out, nil
}

// windowDays is the window of the request, or W of the Settings on the business date.
func (s *Service) windowDays(ctx context.Context, within *int, today time.Time) (int, error) {
	if within != nil {
		return *within, nil
	}
	days, err := s.policy.ExpiryWindowDays(ctx, s.pool, today)
	if err != nil {
		return 0, fmt.Errorf("read expiry window: %w", err)
	}
	return days, nil
}

// readExpiringQuery reads the worklist query. The request validator checked the types and the bounds.
func readExpiringQuery(values url.Values) (ExpiringQuery, error) {
	q := ExpiringQuery{Page: 1, Take: 25}
	if n, err := strconv.ParseInt(values.Get("page"), 10, 32); err == nil {
		q.Page = int32(n)
	}
	if n, err := strconv.ParseInt(values.Get("page_size"), 10, 32); err == nil {
		q.Take = int32(n)
	}
	if err := httpx.CheckListWindow(int(q.Page), int(q.Take)); err != nil {
		return ExpiringQuery{}, err
	}
	q.Echo = contract.QueryEcho{"page": q.Page, "page_size": q.Take}
	if n, err := strconv.Atoi(values.Get("within_days")); err == nil {
		q.WithinDays = &n
		q.Echo["within_days"] = n
	}
	if values.Has("company_id") {
		id := values.Get("company_id")
		q.CompanyID = &id
		q.Echo["company_id"] = id
	}
	return q, nil
}

func (h handler) listExpiringContracts(w http.ResponseWriter, r *http.Request) error {
	q, err := readExpiringQuery(r.URL.Query())
	if err != nil {
		return err
	}
	out, err := h.svc.ListExpiringContracts(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// ── the job ───────────────────────────────────────────────────────────────────

// ExpiryResult counts one run of the expiry job.
type ExpiryResult struct {
	// Contracts found in the window; Notified is the number of new notifications; Failed hit an error that a retry may fix.
	Contracts, Notified, Failed int
}

// ContractExpiry warns about the contracts that end within W days (BR22). It never changes an employee or a
// contract (BR21): it writes only the notice rows and the notifications.
type ContractExpiry struct {
	pool   *pgxpool.Pool
	log    *slog.Logger
	window ExpiryWindow
	now    func() time.Time
	zone   *time.Location
}

// NewContractExpiry returns the job service. now is the clock (nil means time.Now); zoneName is the IANA zone of
// the business date (empty means Asia/Jakarta).
func NewContractExpiry(pool *pgxpool.Pool, log *slog.Logger, window ExpiryWindow, now func() time.Time, zoneName string) *ContractExpiry {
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
	return &ContractExpiry{pool: pool, log: log, window: window, now: now, zone: zone}
}

// Run sends the notifications that are due. Each contract has its own transaction: the notice rows and the
// notifications commit together, so a crash never leaves a notice with no notification. The unique key of the
// notice makes a rerun, and two runs at the same time, send nothing twice.
func (j *ContractExpiry) Run(ctx context.Context) (ExpiryResult, error) {
	var res ExpiryResult
	y, m, d := j.now().In(j.zone).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	days, err := j.window.ExpiryWindowDays(ctx, j.pool, today)
	if err != nil {
		return res, fmt.Errorf("organization: read expiry window: %w", err)
	}
	after := ""
	for {
		rows, err := store.New(j.pool).ListContractsExpiringIn(ctx, store.ListContractsExpiringInParams{
			BusinessDate: pgDate(today), WindowEnd: pgDate(today.AddDate(0, 0, days)), AfterID: after, BatchSize: expiryBatch,
		})
		if err != nil {
			return res, fmt.Errorf("organization: list expiring contracts: %w", err)
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			res.Contracts++
			n, err := j.notifyOne(ctx, row, today)
			if err != nil {
				res.Failed++
				j.log.ErrorContext(ctx, "organization contract expiry: contract failed", "contract_id", row.ID, "error", err.Error())
				continue
			}
			res.Notified += n
		}
		if len(rows) < expiryBatch {
			break
		}
		after = rows[len(rows)-1].ID
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("organization: contract expiry: %d contracts failed", res.Failed)
	}
	return res, nil
}

// notifyOne records the notices of one contract and sends a notification for each new one.
func (j *ContractExpiry) notifyOne(ctx context.Context, row store.ListContractsExpiringInRow, today time.Time) (int, error) {
	sent := 0
	err := db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		recipients, err := q.ListExpiryRecipients(ctx, row.CompanyID)
		if err != nil {
			return fmt.Errorf("list recipients: %w", err)
		}
		if len(recipients) == 0 {
			return nil
		}
		fresh, err := q.InsertExpiryNotices(ctx, store.InsertExpiryNoticesParams{
			ContractID: row.ID, LastDay: row.LastDay, RecipientIds: recipients,
		})
		if err != nil {
			return fmt.Errorf("insert notices: %w", err)
		}
		if len(fresh) == 0 {
			return nil
		}
		left := int(row.LastDay.Time.Sub(today).Hours() / 24)
		message := fmt.Sprintf("Kontrak karyawan %s berakhir pada %s (%d hari lagi).",
			row.EmployeeNumber, row.LastDay.Time.Format(time.DateOnly), left)
		if err := notify.Insert(ctx, tx, fresh, "Kontrak segera berakhir", message, "/organization/contracts/expiring"); err != nil {
			return fmt.Errorf("notify: %w", err)
		}
		sent = len(fresh)
		return nil
	})
	return sent, err
}

// ── River job ─────────────────────────────────────────────────────────────────

// ExpiryArgs is the payload of the daily job. It holds nothing: the worker reads the due rows itself (J04).
type ExpiryArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (ExpiryArgs) Kind() string { return jobs.KindOrganizationContractExpiry }

// InsertOpts: three attempts, and one job at a time. A finished job does not block the next tick (J03, J05).
func (ExpiryArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// ExpiryWorker runs the contract expiry job.
type ExpiryWorker struct {
	river.WorkerDefaults[ExpiryArgs]
	svc *ContractExpiry
}

// NewExpiryWorker returns the worker of the job.
func NewExpiryWorker(svc *ContractExpiry) *ExpiryWorker { return &ExpiryWorker{svc: svc} }

// Work sends the due notifications. A row error returns an error, so River retries the job; the run is idempotent.
func (w *ExpiryWorker) Work(ctx context.Context, _ *river.Job[ExpiryArgs]) error {
	started := time.Now()
	res, err := w.svc.Run(ctx)
	w.svc.log.InfoContext(ctx, "organization contract expiry run", "contracts", res.Contracts, "notified", res.Notified,
		"failed", res.Failed, "duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, map[string]int{"contracts": res.Contracts, "notified": res.Notified}); recErr != nil {
		w.svc.log.DebugContext(ctx, "organization contract expiry: record output", "error", recErr.Error())
	}
	return nil
}

// expirySchedule runs every day at 00:15 WIB, after the Jabatan job (00:10).
type expirySchedule struct{}

// Next returns the first 00:15 WIB after current.
func (expirySchedule) Next(current time.Time) time.Time {
	local := current.In(businessWIB)
	next := time.Date(local.Year(), local.Month(), local.Day(), 0, 15, 0, 0, businessWIB)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// ExpirySchedule is the schedule of the job.
func ExpirySchedule() river.PeriodicSchedule { return expirySchedule{} }

// registerExpiryJob adds the expiry worker to workers and returns its periodic job.
func registerExpiryJob(workers *river.Workers, d deps.Deps) (*river.PeriodicJob, error) {
	svc := NewContractExpiry(d.Pool, d.Logger, hrsettings.NewPolicy(settings.NewReader()), d.Now, d.Config.BusinessTimeZone)
	if err := river.AddWorkerSafely(workers, NewExpiryWorker(svc)); err != nil {
		return nil, fmt.Errorf("organization: register contract expiry worker: %w", err)
	}
	return river.NewPeriodicJob(
		ExpirySchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return ExpiryArgs{}, nil },
		&river.PeriodicJobOpts{ID: expiryJobID},
	), nil
}
