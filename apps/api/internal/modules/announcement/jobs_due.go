package announcement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The periodic due jobs (flow.md → Jobs, J09): fixed ids, so a restart keeps one schedule.
const (
	publishDueJobID = "announcement-publish-due"
	expireDueJobID  = "announcement-expire-due"

	publishDueEvery = time.Minute
	expireDueEvery  = 5 * time.Minute

	// dueBatchSize bounds the versions of one run. The rest waits for the next run (S22).
	dueBatchSize = 100

	// jobActorEmail names a job in the activity log when no account is behind the line.
	jobActorEmail = "system@system.local"
)

// DueResult counts what one run of a due job did.
type DueResult struct {
	Done     int // published or expired
	Skipped  int // no longer due: moved back to DRAFT, cancelled, or ended by the action
	Reverted int // a scheduled publish that went back to DRAFT because the audience is invalid (DD4)
	Failed   int // an error that stopped one version; the next run tries it again
}

// PublishDue publishes the SCHEDULED versions whose time came (BR11, AC18). Each version runs in its own transaction,
// so one failure never stops the others.
func (s *Service) PublishDue(ctx context.Context) (DueResult, error) {
	due, err := store.New(s.pool).ListDueScheduledVersions(ctx, store.ListDueScheduledVersionsParams{
		Now: pgTimestamp(ptr(s.now())), RowLimit: dueBatchSize,
	})
	if err != nil {
		return DueResult{}, fmt.Errorf("list due scheduled versions: %w", err)
	}
	var res DueResult
	for _, row := range due {
		outcome, err := s.publishScheduled(ctx, row.AnnouncementID, row.ID)
		if err != nil {
			res.Failed++
			s.logWarn(ctx, "announcement publish due: a version failed", "version_id", row.ID, "error", err.Error())
			continue
		}
		res.add(outcome)
	}
	return res, nil
}

// ExpireDue moves the PUBLISHED versions whose display end passed to EXPIRED (BR12, AC20). The conditional UPDATE
// gives one effect when the expire action runs together with the job (D12).
func (s *Service) ExpireDue(ctx context.Context) (DueResult, error) {
	due, err := store.New(s.pool).ListDueExpiredVersions(ctx, store.ListDueExpiredVersionsParams{
		Now: pgTimestamp(ptr(s.now())), RowLimit: dueBatchSize,
	})
	if err != nil {
		return DueResult{}, fmt.Errorf("list due expired versions: %w", err)
	}
	var res DueResult
	for _, row := range due {
		outcome, err := s.expireOne(ctx, row.AnnouncementID, row.ID)
		if err != nil {
			res.Failed++
			s.logWarn(ctx, "announcement expire due: a version failed", "version_id", row.ID, "error", err.Error())
			continue
		}
		res.add(outcome)
	}
	return res, nil
}

type dueOutcome int

const (
	outcomeSkipped dueOutcome = iota
	outcomeDone
	outcomeReverted
)

func (r *DueResult) add(o dueOutcome) {
	switch o {
	case outcomeDone:
		r.Done++
	case outcomeReverted:
		r.Reverted++
	default:
		r.Skipped++
	}
}

func (s *Service) logWarn(ctx context.Context, msg string, args ...any) {
	if s.log != nil {
		s.log.WarnContext(ctx, msg, args...)
	}
}

// jobsClient is the River client for InsertTx: the one set by WithJobs, or the client of the worker that runs the job.
func (s *Service) jobsClient(ctx context.Context) *river.Client[pgx.Tx] {
	if s.jobs != nil {
		return s.jobs
	}
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return nil
	}
	return client
}

// publishScheduled publishes one due version in one transaction. Lock order as flow.md: the announcement row, then the
// version row. The publish time is the scheduled time, so its business date fixes the recipient snapshot (AC18).
func (s *Service) publishScheduled(ctx context.Context, announcementID, versionID string) (dueOutcome, error) {
	outcome := outcomeSkipped
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		header, err := q.GetAnnouncementForUpdate(ctx, announcementID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		version, err := q.GetVersion(ctx, store.GetVersionParams{ID: versionID, AnnouncementID: announcementID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// A version moved back to DRAFT, or scheduled again for a later time, is not due: the job does nothing (AC19).
		if version.Status != store.AnnouncementVersionStatusSCHEDULED || !version.PublishAt.Valid || version.PublishAt.Time.After(s.now()) {
			return nil
		}
		if err := s.publishVersion(ctx, tx, q, header, version, store.AnnouncementVersionStatusSCHEDULED, version.PublishAt.Time); err != nil {
			return err
		}
		outcome = outcomeDone
		scheduler := s.schedulerEmail(ctx, q, versionID)
		return s.activity.LogAsTx(ctx, tx, scheduler, "", activity.Update,
			fmt.Sprintf("Pengumuman %s versi %d diterbitkan sesuai jadwal", announcementID, version.Number))
	})
	if err == nil {
		return outcome, nil
	}
	var app *httpx.AppError
	if errors.As(err, &app) {
		switch app.Code {
		case CodeNoRecipients:
			return s.revertScheduled(ctx, announcementID, versionID, "tidak ada penerima")
		case CodeAudienceTooLarge:
			return s.revertScheduled(ctx, announcementID, versionID, "penerima terlalu banyak")
		}
	}
	return outcomeSkipped, err
}

// schedulerEmail is the email of the account that scheduled the version, or the job actor when it is unknown.
func (s *Service) schedulerEmail(ctx context.Context, q *store.Queries, versionID string) string {
	row, err := q.GetScheduler(ctx, versionID)
	if err != nil {
		return jobActorEmail
	}
	return row.Email
}

// revertScheduled is DD4: a scheduled publish that finds no recipient, or too many, moves back to DRAFT in its own
// transaction, clears `publish_at`, writes the activity line, and notifies the account that scheduled it. The
// version is never PUBLISHED without a valid audience.
func (s *Service) revertScheduled(ctx context.Context, announcementID, versionID, reason string) (dueOutcome, error) {
	outcome := outcomeSkipped
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.GetAnnouncementForUpdate(ctx, announcementID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		version, err := q.GetVersion(ctx, store.GetVersionParams{ID: versionID, AnnouncementID: announcementID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		_, err = q.TransitionVersion(ctx, store.TransitionVersionParams{
			ToStatus: store.AnnouncementVersionStatusDRAFT, FromStatus: store.AnnouncementVersionStatusSCHEDULED, ID: versionID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another request changed the version first
		}
		if err != nil {
			return fmt.Errorf("transition version: %w", err)
		}
		outcome = outcomeReverted

		scheduler, schedulerErr := q.GetScheduler(ctx, versionID)
		email := jobActorEmail
		if schedulerErr == nil {
			email = scheduler.Email
		}
		line := fmt.Sprintf("Penjadwalan dibatalkan: %s (pengumuman %s versi %d)", reason, announcementID, version.Number)
		if err := s.activity.LogAsTx(ctx, tx, email, "", activity.Update, line); err != nil {
			return err
		}
		if schedulerErr != nil {
			return nil // no account to tell
		}
		return s.notifyScheduleCancelled(ctx, tx, q, scheduler.ActorAccountID, announcementID, version.Title)
	})
	if err != nil {
		return outcomeSkipped, err
	}
	return outcome, nil
}

// notifyScheduleCancelled writes the in-app notice from the Settings template (DD3). The code holds no sentence. A
// template with no version is a Settings gap: the line is skipped and logged, and the revert stays.
func (s *Service) notifyScheduleCancelled(ctx context.Context, tx pgx.Tx, q *store.Queries, accountID, announcementID, title string) error {
	tpl, err := q.GetEffectiveTemplate(ctx, store.GetEffectiveTemplateParams{
		TemplateKey: TemplateScheduleCancelledNotice, OnDate: pgDate(businessDateOf(s.now(), s.zone)),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.logWarn(ctx, "announcement: the template has no version", "template", TemplateScheduleCancelledNotice)
		return nil
	}
	if err != nil {
		return err
	}
	values := map[string]string{"title": title}
	return notify.Insert(ctx, tx, []string{accountID}, renderTemplate(tpl.Title, values), renderTemplate(tpl.Body, values), "/announcement/"+announcementID)
}

// renderTemplate replaces each {name} placeholder with its value. The catalog allows the names (settings.Template).
func renderTemplate(text string, values map[string]string) string {
	for name, value := range values {
		text = strings.ReplaceAll(text, "{"+name+"}", value)
	}
	return text
}

// expireOne expires one due version. A version that is no longer PUBLISHED (the action ended it first) is a no-op.
func (s *Service) expireOne(ctx context.Context, announcementID, versionID string) (dueOutcome, error) {
	outcome := outcomeSkipped
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.GetAnnouncementForUpdate(ctx, announcementID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		now := s.now()
		version, err := q.TransitionVersion(ctx, store.TransitionVersionParams{
			ToStatus: store.AnnouncementVersionStatusEXPIRED, FromStatus: store.AnnouncementVersionStatusPUBLISHED,
			ID: versionID, EndedAt: pgTimestamp(&now),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("transition version: %w", err)
		}
		outcome = outcomeDone
		return s.activity.LogAsTx(ctx, tx, jobActorEmail, "", activity.Update,
			fmt.Sprintf("Pengumuman %s versi %d berakhir otomatis", announcementID, version.Number))
	})
	if err != nil {
		return outcomeSkipped, err
	}
	return outcome, nil
}

// PublishDueWorker runs the periodic publish job.
type PublishDueWorker struct {
	river.WorkerDefaults[PublishDueArgs]
	svc *Service
}

// Work publishes the due versions. A failed version is counted and tried again by the next run.
func (w *PublishDueWorker) Work(ctx context.Context, _ *river.Job[PublishDueArgs]) error {
	res, err := w.svc.PublishDue(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.logWarn(ctx, "announcement publish due: record output", "error", recErr.Error())
	}
	return nil
}

// ExpireDueWorker runs the periodic expiry job.
type ExpireDueWorker struct {
	river.WorkerDefaults[ExpireDueArgs]
	svc *Service
}

// Work expires the due versions.
func (w *ExpireDueWorker) Work(ctx context.Context, _ *river.Job[ExpireDueArgs]) error {
	res, err := w.svc.ExpireDue(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.logWarn(ctx, "announcement expire due: record output", "error", recErr.Error())
	}
	return nil
}

// RegisterJobs adds the workers of this module to workers and returns its periodic jobs (J01, J07, J09). cmd/worker
// passes the result to jobs.NewWorkerClient. The four workers are due publish, due expiry, notify chunk, and reminder.
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	svc := NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, settings.NewReader()).WithPush(d.Config.PushEnabled())
	if err := river.AddWorkerSafely(workers, &PublishDueWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("announcement: register publish due worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &ExpireDueWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("announcement: register expire due worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &NotifyWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("announcement: register notify worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &RemindWorker{svc: svc}); err != nil {
		return nil, fmt.Errorf("announcement: register remind worker: %w", err)
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(hourlySchedule{},
			func() (river.JobArgs, *river.InsertOpts) { return RemindArgs{}, nil },
			&river.PeriodicJobOpts{ID: remindJobID}),
		river.NewPeriodicJob(river.PeriodicInterval(publishDueEvery),
			func() (river.JobArgs, *river.InsertOpts) { return PublishDueArgs{}, nil },
			&river.PeriodicJobOpts{ID: publishDueJobID}),
		river.NewPeriodicJob(river.PeriodicInterval(expireDueEvery),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireDueArgs{}, nil },
			&river.PeriodicJobOpts{ID: expireDueJobID}),
	}, nil
}
