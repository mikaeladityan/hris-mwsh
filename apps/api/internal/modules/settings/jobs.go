package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	jobMaxAttempts = 3
	// maxStepOrder is the highest step order of a workflow (data.md → workflow_steps).
	maxStepOrder = 10
	// expireJobID names the one periodic job, so a worker restart keeps one schedule (J09).
	expireJobID = "settings-expire-changes-cron"
	// expireCron runs at minute 0 of every hour. An hourly schedule does not depend on a time zone.
	expireCron = "0 * * * *"
)

// liveStates are the states in which a unique job blocks a second insert. `completed` is left out, so
// the next run can insert (S1-F2).
var liveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// StepEscalationArgs is the payload of the escalation job. Ids only (J04).
type StepEscalationArgs struct {
	ChangeID  string `json:"change_id"`
	StepOrder int32  `json:"step_order"`
}

// Kind is the job kind name (platform/jobs).
func (StepEscalationArgs) Kind() string { return jobs.KindSettingsStepEscalation }

// InsertOpts makes one job for each step of a change.
func (StepEscalationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// ExpireChangesArgs is the payload of the periodic expiry job. It carries no data.
type ExpireChangesArgs struct{}

// Kind is the job kind name (platform/jobs).
func (ExpireChangesArgs) Kind() string { return jobs.KindSettingsExpireChanges }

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
		panic(fmt.Sprintf("settings: expire schedule %q: %v", expireCron, err)) // a constant: a failure is a bug
	}
	return schedule
}

// StepEscalationWorker runs the escalation job in cmd/worker.
type StepEscalationWorker struct {
	river.WorkerDefaults[StepEscalationArgs]
	svc *Service
}

// NewStepEscalationWorker builds the worker from the process dependencies.
func NewStepEscalationWorker(d deps.Deps) *StepEscalationWorker {
	return &StepEscalationWorker{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, nil)}
}

// Work notifies the escalation target of a step once (BR23). A payload that no retry can fix is cancelled (J06).
func (w *StepEscalationWorker) Work(ctx context.Context, job *river.Job[StepEscalationArgs]) error {
	args := job.Args
	if args.ChangeID == "" || args.StepOrder < 1 || args.StepOrder > maxStepOrder {
		return river.JobCancel(fmt.Errorf("settings: escalation payload is not valid: %+v", args))
	}
	return w.svc.escalateStep(ctx, args.ChangeID, args.StepOrder)
}

// ExpireChangesWorker runs the expiry job in cmd/worker.
type ExpireChangesWorker struct {
	river.WorkerDefaults[ExpireChangesArgs]
	svc *Service
}

// NewExpireChangesWorker builds the worker from the process dependencies.
func NewExpireChangesWorker(d deps.Deps) *ExpireChangesWorker {
	return &ExpireChangesWorker{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, nil)}
}

// Work expires every pending change whose start date began (BR18).
func (w *ExpireChangesWorker) Work(ctx context.Context, _ *river.Job[ExpireChangesArgs]) error {
	n, err := w.svc.expireBegunChanges(ctx)
	if err != nil {
		return err
	}
	w.svc.log.InfoContext(ctx, "settings changes expired", "expired", n)
	return nil
}

// RegisterJobs adds the workers of the module to workers and returns the periodic jobs that insert them (J01, J09).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	if err := river.AddWorkerSafely(workers, NewStepEscalationWorker(d)); err != nil {
		return nil, fmt.Errorf("settings: register escalation worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewExpireChangesWorker(d)); err != nil {
		return nil, fmt.Errorf("settings: register expiry worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewImportWorker(d)); err != nil {
		return nil, fmt.Errorf("settings: register import worker: %w", err)
	}
	job := river.NewPeriodicJob(
		ExpireSchedule(),
		func() (river.JobArgs, *river.InsertOpts) { return ExpireChangesArgs{}, nil },
		&river.PeriodicJobOpts{ID: expireJobID},
	)
	return []*river.PeriodicJob{job}, nil
}

// insertEscalationJob commits the escalation job with the step that starts its time limit (J02, BR23).
// A process with no client inserts none.
func (s *Service) insertEscalationJob(ctx context.Context, tx pgx.Tx, changeID string, stepOrder int32, dueAt time.Time) error {
	if s.jobs == nil {
		return nil
	}
	_, err := s.jobs.InsertTx(ctx, tx, StepEscalationArgs{ChangeID: changeID, StepOrder: stepOrder}, &river.InsertOpts{ScheduledAt: dueAt})
	if err != nil {
		return fmt.Errorf("insert escalation job: %w", err)
	}
	return nil
}

// escalateStep marks the step escalated and tells the escalation target, in one transaction (J03).
// A step that is decided, no longer current, or already escalated changes nothing: the conditional
// UPDATE touches no row and no notification follows.
func (s *Service) escalateStep(ctx context.Context, changeID string, stepOrder int32) error {
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		n, err := q.EscalateChangeStep(ctx, store.EscalateChangeStepParams{ChangeID: changeID, StepOrder: stepOrder})
		if err != nil {
			return fmt.Errorf("escalate change step: %w", err)
		}
		if n == 0 {
			return nil
		}
		notice, err := q.GetChangeNotice(ctx, changeID)
		if err != nil {
			return fmt.Errorf("get change notice: %w", err)
		}
		permission, err := q.GetChangeStepEscalation(ctx, store.GetChangeStepEscalationParams{ChangeID: changeID, StepOrder: stepOrder})
		if err != nil {
			return fmt.Errorf("get step escalation: %w", err)
		}
		holders, err := q.ListStepHolders(ctx, store.ListStepHoldersParams{
			ExcludeID: notice.MakerID, Permission: permission, AllKey: rbac.CompanyAccessAll, CompanyID: optionalText(notice.CompanyID),
		})
		if err != nil {
			return fmt.Errorf("list escalation holders: %w", err)
		}
		makerName, err := q.GetAccountName(ctx, notice.MakerID)
		if err != nil {
			return fmt.Errorf("get maker name: %w", err)
		}
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		return s.notifyTemplate(ctx, tx, q, TemplateStepEscalated, holders,
			map[string]string{"maker_name": makerName, "subject": notice.TargetName, "step_order": fmt.Sprint(stepOrder)},
			changeLink(changeID), today)
	})
}

// expireBegunChanges expires the pending changes whose start date began at any active location and tells
// each maker once (BR18, BR25). It works in batches of 500; each batch is one transaction.
func (s *Service) expireBegunChanges(ctx context.Context) (int, error) {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := s.expireBatch(ctx)
		if err != nil {
			return total, err
		}
		total += n
		if n < expireBatchSize {
			return total, nil
		}
	}
}

// expireBatchSize is the LIMIT of ExpireBegunChanges.
const expireBatchSize = 500

func (s *Service) expireBatch(ctx context.Context) (int, error) {
	expired := 0
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		rows, err := q.ExpireBegunChanges(ctx, dateArg(today))
		if err != nil {
			return fmt.Errorf("expire begun changes: %w", err)
		}
		expired = len(rows)
		if expired == 0 {
			return nil
		}
		// D09: one template read and one insert for the whole batch, whatever its size.
		tpl, err := effectiveTemplate(ctx, q, TemplateChangeDecided, today)
		if err != nil {
			return err
		}
		batch := store.InsertNotificationBatchParams{
			AccountIds: make([]string, 0, len(rows)), Titles: make([]string, 0, len(rows)),
			Messages: make([]string, 0, len(rows)), Links: make([]string, 0, len(rows)),
		}
		for _, r := range rows {
			vars := map[string]string{"checker_name": "Sistem", "subject": r.TargetName, "decision": decisionExpired}
			batch.AccountIds = append(batch.AccountIds, r.MakerID)
			batch.Titles = append(batch.Titles, truncateRunes(renderTemplate(tpl.Title, vars), 200))
			batch.Messages = append(batch.Messages, renderTemplate(tpl.Body, vars))
			batch.Links = append(batch.Links, changeLink(r.ID))
		}
		if err := q.InsertNotificationBatch(ctx, batch); err != nil {
			return fmt.Errorf("insert expiry notifications: %w", err)
		}
		return nil
	})
	return expired, err
}
