package calendar

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Job kind names. A kind name is stored in the river_job table: never rename one (J07). They live here and not in
// platform/jobs, so this module and the privacy-notice module do not edit one file.
const (
	// KindStepEscalation notifies the escalation target of a calendar change step that passed its time limit (BR18).
	KindStepEscalation = "calendar_step_escalation"
	// KindExpireChanges expires the pending calendar change requests whose item date has begun (BR8, BR39).
	KindExpireChanges = "calendar_expire_changes"
)

const (
	jobMaxAttempts = 3
	// maxStepOrder is the highest step order of a workflow.
	maxStepOrder = 10
	// expireJobID names the one periodic job, so a worker restart keeps one schedule (J09).
	expireJobID = "calendar-expire-changes-cron"
	// expireCron runs at minute 0 of every hour. An hourly schedule does not depend on a time zone.
	expireCron = "0 * * * *"
	// expireBatchSize is the number of candidates that one read returns.
	expireBatchSize = 500
)

// liveStates are the states in which a unique job blocks a second insert. `completed` is left out, so the next run
// can insert.
var liveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// StepEscalationArgs is the payload of the escalation job. Ids only (J04).
type StepEscalationArgs struct {
	ChangeID  string `json:"change_id"`
	StepOrder int32  `json:"step_order"`
}

// Kind is the job kind name.
func (StepEscalationArgs) Kind() string { return KindStepEscalation }

// InsertOpts makes one job for each step of a request.
func (StepEscalationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// ExpireChangesArgs is the payload of the periodic expiry job. It carries no data.
type ExpireChangesArgs struct{}

// Kind is the job kind name.
func (ExpireChangesArgs) Kind() string { return KindExpireChanges }

// InsertOpts allows one expiry run at a time.
func (ExpireChangesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// ExpireSchedule is the schedule of the expiry job: every hour.
func ExpireSchedule() river.PeriodicSchedule {
	schedule, err := cron.ParseStandard(expireCron)
	if err != nil {
		panic(fmt.Sprintf("calendar: expire schedule %q: %v", expireCron, err)) // a constant: a failure is a bug
	}
	return schedule
}

// jobService builds the service of a job worker. A worker has no request user. A source run creates SYNC requests, so
// the worker needs the submit notifier too, and d.Jobs (an insert-only client) for the escalation job of each request.
func jobService(d deps.Deps) *Service {
	n := newNotifier(d)
	return NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone).WithNotifier(n).WithDecisionNotifier(n).
		WithSourceSync(settings.NewReader(), nil, sourceFetcherOf(d))
}

// StepEscalationWorker runs the escalation job in cmd/worker.
type StepEscalationWorker struct {
	river.WorkerDefaults[StepEscalationArgs]
	svc *Service
}

// NewStepEscalationWorker builds the worker from the process dependencies.
func NewStepEscalationWorker(d deps.Deps) *StepEscalationWorker {
	return &StepEscalationWorker{svc: jobService(d)}
}

// Work notifies the escalation target of a step once (BR18). A payload that no retry can fix is cancelled (J06).
func (w *StepEscalationWorker) Work(ctx context.Context, job *river.Job[StepEscalationArgs]) error {
	args := job.Args
	if args.ChangeID == "" || args.StepOrder < 1 || args.StepOrder > maxStepOrder {
		return river.JobCancel(fmt.Errorf("calendar: escalation payload is not valid: %+v", args))
	}
	return w.svc.escalateStep(ctx, args.ChangeID, int16(args.StepOrder))
}

// ExpireChangesWorker runs the expiry job in cmd/worker.
type ExpireChangesWorker struct {
	river.WorkerDefaults[ExpireChangesArgs]
	svc *Service
}

// NewExpireChangesWorker builds the worker from the process dependencies.
func NewExpireChangesWorker(d deps.Deps) *ExpireChangesWorker {
	return &ExpireChangesWorker{svc: jobService(d)}
}

// Work expires every pending request whose item date has begun (BR8, BR39).
func (w *ExpireChangesWorker) Work(ctx context.Context, _ *river.Job[ExpireChangesArgs]) error {
	n, err := w.svc.expireBegunChanges(ctx)
	if err != nil {
		return err
	}
	w.svc.log.InfoContext(ctx, "calendar changes expired", "expired", n)
	return nil
}

// RegisterJobs adds the workers of the module to workers and returns the periodic jobs that insert them (J01, J09).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	if err := river.AddWorkerSafely(workers, NewStepEscalationWorker(d)); err != nil {
		return nil, fmt.Errorf("calendar: register escalation worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewExpireChangesWorker(d)); err != nil {
		return nil, fmt.Errorf("calendar: register expiry worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewSourceSyncWorker(d)); err != nil {
		return nil, fmt.Errorf("calendar: register source sync worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewEntryImportWorker(d)); err != nil {
		return nil, fmt.Errorf("calendar: register entry import worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewSourceImportWorker(d)); err != nil {
		return nil, fmt.Errorf("calendar: register source import worker: %w", err)
	}
	expire := river.NewPeriodicJob(
		ExpireSchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return ExpireChangesArgs{}, nil },
		&river.PeriodicJobOpts{ID: expireJobID},
	)
	// The weekly source run. The kill switch is read in the job, not here, so a change of the parameter needs no
	// restart (BR29). The fixed ID keeps one schedule across worker restarts (J09).
	sourceSync := river.NewPeriodicJob(
		SourceSyncSchedule(d.Config.BusinessTimeZone),
		func() (river.JobArgs, *river.InsertOpts) { return SourceSyncArgs{}, nil },
		&river.PeriodicJobOpts{ID: sourceSyncJobID},
	)
	return []*river.PeriodicJob{expire, sourceSync}, nil
}

// escalateStep marks the step escalated and tells the escalation target, in one transaction (BR18, J03). A step that
// is decided, no longer current, not yet due, or already escalated changes nothing: the conditional UPDATE touches
// no row and no notification follows.
func (s *Service) escalateStep(ctx context.Context, changeID string, stepOrder int16) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		n, err := q.EscalateChangeStep(ctx, store.EscalateChangeStepParams{
			EscalatedAt: pgtype.Timestamptz{Time: s.now(), Valid: true}, ChangeID: changeID, StepOrder: stepOrder,
		})
		if err != nil {
			return fmt.Errorf("escalate step %d of %s: %w", stepOrder, changeID, err)
		}
		if n == 0 {
			return nil
		}
		header, err := q.GetChangeForDecision(ctx, changeID)
		if err != nil {
			return fmt.Errorf("get change %s: %w", changeID, err)
		}
		current, err := readChange(ctx, q, changeID)
		if err != nil {
			return err
		}
		for i := range current.Steps {
			if current.Steps[i].Order != int(stepOrder) {
				continue
			}
			return s.sendAdvanced(ctx, tx, ChangeAdvancedEvent{
				ChangeID: changeID, CalendarID: header.CalendarID, CompanyID: header.CompanyID, MakerID: header.MakerAccountID.String,
				Outcome: OutcomeEscalated, WaitingStep: &current.Steps[i],
			})
		}
		return nil
	})
}

// expireBegunChanges expires the pending requests whose item date has begun at a location of the company (BR8,
// BR39) and returns how many it expired. It reads the candidates in id order, in batches, and works on each in its
// own transaction (J01, D09).
func (s *Service) expireBegunChanges(ctx context.Context) (int, error) {
	// The horizon is the business date (BUSINESS_TIME_ZONE) plus one day. A location may sit east of the business
	// zone, so the extra day keeps every request that may have begun there. The locks and the real zones decide below.
	horizon := s.businessToday().AddDate(0, 0, 1)
	expired, after := 0, ""
	for {
		if err := ctx.Err(); err != nil {
			return expired, err
		}
		rows, err := store.New(s.pool).ListExpiryCandidates(ctx, store.ListExpiryCandidatesParams{
			AfterID: after, Horizon: dateArg(horizon), BatchSize: expireBatchSize,
		})
		if err != nil {
			return expired, fmt.Errorf("list expiry candidates: %w", err)
		}
		for _, row := range rows {
			done, err := s.expireIfBegun(ctx, row)
			if err != nil {
				return expired, err
			}
			if done {
				expired++
			}
			after = row.ID
		}
		if len(rows) < expireBatchSize {
			return expired, nil
		}
	}
}

// expireIfBegun takes the locks in the order of the final approval (BR39): the calendar lock, the request row, then
// the step rows. It reads the status under the locks, so a request that the approval or another run ended since the
// candidate read changes nothing. It expires the whole request when a touched date has begun, and otherwise leaves
// it PENDING and untouched.
func (s *Service) expireIfBegun(ctx context.Context, c store.ListExpiryCandidatesRow) (bool, error) {
	expired := false
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: c.CalendarID}); err != nil {
			return fmt.Errorf("take calendar lock: %w", err)
		}
		d := decision{}
		status, err := q.LockChangeForUpdate(ctx, c.ID)
		if err != nil {
			return fmt.Errorf("lock change %s: %w", c.ID, err)
		}
		if status != store.CalendarChangeStatusPENDING {
			return nil
		}
		if _, err := q.LockChangeSteps(ctx, c.ID); err != nil {
			return fmt.Errorf("lock steps of %s: %w", c.ID, err)
		}
		items, err := q.ListChangeItemsForApply(ctx, c.ID)
		if err != nil {
			return fmt.Errorf("list items of %s: %w", c.ID, err)
		}
		begun, err := s.mostAdvancedLocalDate(ctx, q, c.CompanyID)
		if err != nil {
			return err
		}
		if _, hit := firstBegun(items, begun); !hit {
			return nil
		}
		if d.header, err = q.GetChangeForDecision(ctx, c.ID); err != nil {
			return fmt.Errorf("get change %s: %w", c.ID, err)
		}
		expired = true
		return s.expire(ctx, tx, q, d)
	})
	return expired && err == nil, err
}
