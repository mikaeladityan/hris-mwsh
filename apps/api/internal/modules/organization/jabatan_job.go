package organization

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// jabatanSyncJobID is the fixed ID of the periodic job (J09). A change of the schedule keeps it.
const jabatanSyncJobID = "organization-jabatan-sync"

// syncBatch is the number of ids that one read of the job takes (D09: batches, never one query per row).
const syncBatch = 200

// syncActorEmail names the job in the activity log.
const syncActorEmail = "system@system.local"

// SyncResult counts one run of the Jabatan sync job.
type SyncResult struct {
	// Applied accounts got the Jabatan of the primary row; Rejected rows failed the recheck of BR13 and stay live;
	// Failed hit an error that a retry may fix.
	Applied, Rejected, Failed int
}

type syncOutcome int

const (
	syncNothing syncOutcome = iota // another run did it, or nothing is left to apply
	syncApplied
	syncRejected
)

// JabatanSync gives the account of an employee the Jabatan of the primary assignment that applies today (BR12). The
// write path of a primary row that is effective at write time is placement.ApplyJabatan; this job covers the row that
// starts later. It checks again as BR13 says before it changes the account.
type JabatanSync struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	now      func() time.Time
	zone     *time.Location
}

// NewJabatanSync returns the job service. now is the clock (nil means time.Now); zoneName is the IANA zone of the
// business date (empty means Asia/Jakarta).
func NewJabatanSync(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string) *JabatanSync {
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
	return &JabatanSync{pool: pool, log: log, activity: activity.New(pool, log), now: now, zone: zone}
}

// businessDate is today in the business zone, as a date.
func (s *JabatanSync) businessDate() time.Time {
	y, m, d := s.now().In(s.zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Run applies the due Jabatan changes. Each employee has its own transaction, so one failure never holds back the
// others. A rerun is safe: the candidate query returns only rows that still differ.
func (s *JabatanSync) Run(ctx context.Context) (SyncResult, error) {
	var res SyncResult
	day := s.businessDate()
	after := ""
	for {
		ids, err := store.New(s.pool).ListJabatanSyncCandidates(ctx, store.ListJabatanSyncCandidatesParams{
			BusinessDate: pgDate(day), AfterID: after, BatchSize: syncBatch,
		})
		if err != nil {
			return res, fmt.Errorf("organization: list jabatan sync candidates: %w", err)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			outcome, err := s.syncOne(ctx, id, day)
			switch {
			case err != nil:
				res.Failed++
				s.log.ErrorContext(ctx, "organization jabatan sync: employee failed", "employee_id", id, "error", err.Error())
			case outcome == syncApplied:
				res.Applied++
			case outcome == syncRejected:
				res.Rejected++
			}
		}
		if len(ids) < syncBatch {
			break
		}
		after = ids[len(ids)-1]
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("organization: jabatan sync: %d employees failed", res.Failed)
	}
	return res, nil
}

// syncOne checks and applies one employee in one transaction. The lock order is D14: the employee row (step 3),
// the account session lock (step 4), then RBAC_GRANT (step 5).
func (s *JabatanSync) syncOne(ctx context.Context, employeeID string, day time.Time) (syncOutcome, error) {
	outcome := syncNothing
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		emp, err := q.LockEmployeeForSync(ctx, employeeID) // step 3
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}
		if !emp.AccountID.Valid || emp.Status == "DRAFT" || emp.Status == "INACTIVE" || emp.Status == "CANCELLED" {
			return nil
		}
		if err := accountadmin.LockSessions(ctx, tx, emp.AccountID.String); err != nil { // step 4
			return err
		}
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil { // step 5
			return err
		}
		// Read again under the locks: a Jabatan change may have run while this job waited.
		target, err := q.GetJabatanSyncTarget(ctx, store.GetJabatanSyncTargetParams{BusinessDate: pgDate(day), ID: employeeID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read target: %w", err)
		}

		roleID, err := placement.ResolveJabatan(ctx, tx, target.DivisionID, target.PositionID)
		if err == nil {
			err = accountadmin.AssertRoleAssignable(ctx, tx, target.DecidedByAccountID, emp.AccountID.String, roleID)
		}
		if err != nil {
			reason, rejected := recheckReason(err)
			if !rejected {
				return err
			}
			if err := s.reject(ctx, tx, emp, target.AssignmentID, day, reason); err != nil {
				return err
			}
			outcome = syncRejected
			return nil
		}
		if roleID == target.CurrentRoleID {
			return nil
		}
		n, err := q.SetAccountJabatan(ctx, store.SetAccountJabatanParams{RoleID: roleID, ID: emp.AccountID.String})
		if err != nil {
			return fmt.Errorf("set account jabatan: %w", err)
		}
		if n != 1 {
			return fmt.Errorf("set account jabatan: account %s not found", emp.AccountID.String)
		}
		// A Role change keeps the sessions (SP-BR12): only the access tokens end.
		if err := accountadmin.StampSessions(ctx, tx, emp.AccountID.String); err != nil {
			return err
		}
		description := fmt.Sprintf("Jabatan akun karyawan %s (%s) diubah ke jabatan %s karena penugasan utama %s mulai berlaku",
			emp.EmployeeNumber, employeeID, roleID, target.AssignmentID)
		if err := s.activity.LogAsTxCompanies(ctx, tx, syncActorEmail, "", []string{emp.CompanyID}, activity.Update, description); err != nil {
			return fmt.Errorf("write activity log: %w", err)
		}
		outcome = syncApplied
		return nil
	})
	if err != nil {
		return syncNothing, err
	}
	return outcome, nil
}

// recheckReason maps a failed check of BR13 to its reason text. Only an answer of the rules (a 4xx AppError) is a
// rejection; any other error is a failure that a retry may fix.
func recheckReason(err error) (string, bool) {
	var app *httpx.AppError
	if errors.As(err, &app) && app.Status >= 400 && app.Status < 500 {
		return app.Message, true
	}
	return "", false
}

// reject leaves the account and the row unchanged. It writes one log line and one notification for each holder of
// employee:manage in the company scope. The link names the row and the day: each account gets at most one
// notification for it, so a rerun sends nothing more, and an account that becomes a holder later the same day gets
// its own (AC41). The log line is written only when no account had the notification yet.
func (s *JabatanSync) reject(ctx context.Context, tx pgx.Tx, emp store.LockEmployeeForSyncRow, rowID string, day time.Time, reason string) error {
	link := fmt.Sprintf("/employee/%s#jabatan-%s-%s", emp.ID, rowID, day.Format(time.DateOnly))
	recipients, err := store.New(tx).ListJabatanSyncRecipients(ctx, store.ListJabatanSyncRecipientsParams{Link: link, CompanyID: emp.CompanyID})
	if err != nil {
		return fmt.Errorf("list recipients: %w", err)
	}
	var fresh []string
	repeat := false
	for _, r := range recipients {
		if r.Notified {
			repeat = true
			continue
		}
		fresh = append(fresh, r.ID)
	}
	if !repeat {
		description := fmt.Sprintf("Perubahan jabatan karyawan %s (%s) tidak diterapkan, penugasan %s tetap berlaku: %s",
			emp.EmployeeNumber, emp.ID, rowID, reason)
		if err := s.activity.LogAsTxCompanies(ctx, tx, syncActorEmail, "", []string{emp.CompanyID}, activity.Update, description); err != nil {
			return fmt.Errorf("write activity log: %w", err)
		}
		s.log.WarnContext(ctx, "organization jabatan sync: the recheck failed, the account keeps its Jabatan",
			"employee_number", emp.EmployeeNumber, "assignment_id", rowID, "reason", reason)
	}
	message := fmt.Sprintf("Jabatan akun karyawan %s belum dapat diubah sesuai penugasan utama. Penyebab: %s. Pekerjaan harian akan memeriksa lagi besok.",
		emp.EmployeeNumber, reason)
	if err := notify.Insert(ctx, tx, fresh, "Perubahan jabatan tertunda", message, link); err != nil {
		return fmt.Errorf("notify: %w", err)
	}
	return nil
}

// ── River job ─────────────────────────────────────────────────────────────────

// JabatanSyncArgs is the payload of the daily job. It holds nothing: the worker reads the due rows itself (J04).
type JabatanSyncArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (JabatanSyncArgs) Kind() string { return jobs.KindOrganizationJabatanSync }

// InsertOpts: three attempts, and one job at a time. A finished job does not block the next tick (J03, J05).
func (JabatanSyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// JabatanSyncWorker runs the Jabatan sync job.
type JabatanSyncWorker struct {
	river.WorkerDefaults[JabatanSyncArgs]
	svc *JabatanSync
}

// NewJabatanSyncWorker returns the worker of the job.
func NewJabatanSyncWorker(svc *JabatanSync) *JabatanSyncWorker { return &JabatanSyncWorker{svc: svc} }

// Work applies the due changes. A row error returns an error, so River retries the job; the run is idempotent.
func (w *JabatanSyncWorker) Work(ctx context.Context, _ *river.Job[JabatanSyncArgs]) error {
	started := time.Now()
	res, err := w.svc.Run(ctx)
	// One summary line per run (schedules.md).
	w.svc.log.InfoContext(ctx, "organization jabatan sync run", "applied", res.Applied, "rejected", res.Rejected,
		"failed", res.Failed, "duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, map[string]int{"applied": res.Applied, "rejected": res.Rejected}); recErr != nil {
		w.svc.log.DebugContext(ctx, "organization jabatan sync: record output", "error", recErr.Error())
	}
	return nil
}

// businessWIB is Asia/Jakarta: UTC+7 all year, no daylight saving time (J09).
var businessWIB = time.FixedZone("WIB", 7*60*60)

// jabatanSyncSchedule runs every day at 00:10 WIB, after the start job of the employee module (00:05).
type jabatanSyncSchedule struct{}

// Next returns the first 00:10 WIB after current.
func (jabatanSyncSchedule) Next(current time.Time) time.Time {
	local := current.In(businessWIB)
	next := time.Date(local.Year(), local.Month(), local.Day(), 0, 10, 0, 0, businessWIB)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// JabatanSyncSchedule is the schedule of the job.
func JabatanSyncSchedule() river.PeriodicSchedule { return jabatanSyncSchedule{} }

// RegisterJobs adds the worker to workers and returns the periodic job that inserts it. cmd/worker passes the
// result to jobs.NewWorkerClient (J01, J07).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	svc := NewJabatanSync(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)
	if err := river.AddWorkerSafely(workers, NewJabatanSyncWorker(svc)); err != nil {
		return nil, fmt.Errorf("organization: register jabatan sync worker: %w", err)
	}
	job := river.NewPeriodicJob(
		JabatanSyncSchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return JabatanSyncArgs{}, nil },
		&river.PeriodicJobOpts{ID: jabatanSyncJobID},
	)
	if err := river.AddWorkerSafely(workers, NewContractTypeImportWorker(d)); err != nil {
		return nil, fmt.Errorf("organization: register contract type import worker: %w", err)
	}
	expiry, err := registerExpiryJob(workers, d)
	if err != nil {
		return nil, err
	}
	return []*river.PeriodicJob{job, expiry}, nil
}
