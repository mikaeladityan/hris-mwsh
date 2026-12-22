package privacynotice

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
)

// publishChunkSize is the number of audience employees that one transaction of the publish job notifies (D09).
const publishChunkSize = 500

// maxStepOrder is the highest step order of a workflow (data.md → privacy_notice_steps).
const maxStepOrder = 10

// PublishNotifyWorker runs the publication job in cmd/worker.
type PublishNotifyWorker struct {
	river.WorkerDefaults[PublishNotifyArgs]
	svc *Service
}

// NewPublishNotifyWorker builds the worker from the process dependencies. The worker process has no pusher: the
// notification rows are the record, a push is a later addition.
func NewPublishNotifyWorker(d deps.Deps) *PublishNotifyWorker {
	return &PublishNotifyWorker{svc: NewService(d.Pool, d.Logger).WithClock(d.Now, d.Config.BusinessTimeZone)}
}

// Work notifies the audience of a published version once per account (BR16, AC27). A failure returns the error, so
// River retries; the publication itself is already committed and never rolls back. A payload that no retry can fix
// is cancelled (J06).
func (w *PublishNotifyWorker) Work(ctx context.Context, job *river.Job[PublishNotifyArgs]) error {
	if job.Args.VersionID == "" {
		return river.JobCancel(fmt.Errorf("privacynotice: publish notify payload is not valid: %+v", job.Args))
	}
	return w.svc.notifyAudience(ctx, job.Args.VersionID)
}

// StepEscalationWorker runs the escalation job in cmd/worker.
type StepEscalationWorker struct {
	river.WorkerDefaults[StepEscalationArgs]
	svc *Service
}

// NewStepEscalationWorker builds the worker from the process dependencies.
func NewStepEscalationWorker(d deps.Deps) *StepEscalationWorker {
	return &StepEscalationWorker{svc: NewService(d.Pool, d.Logger).WithClock(d.Now, d.Config.BusinessTimeZone)}
}

// Work tells the escalation holders of a step once, after its time limit (BR17, AC28). A payload that no retry can
// fix is cancelled (J06).
func (w *StepEscalationWorker) Work(ctx context.Context, job *river.Job[StepEscalationArgs]) error {
	args := job.Args
	if args.VersionID == "" || args.Round < 1 || args.StepOrder < 1 || args.StepOrder > maxStepOrder {
		return river.JobCancel(fmt.Errorf("privacynotice: escalation payload is not valid: %+v", args))
	}
	return w.svc.escalateStep(ctx, args)
}

// RegisterJobs adds the workers of the module to workers (J01). The module has no periodic job: a submit and a
// decision insert the escalation job, and the final approval inserts the publish job (J02).
func RegisterJobs(workers *river.Workers, d deps.Deps) ([]*river.PeriodicJob, error) {
	if err := river.AddWorkerSafely(workers, NewPublishNotifyWorker(d)); err != nil {
		return nil, fmt.Errorf("privacynotice: register publish notify worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, NewStepEscalationWorker(d)); err != nil {
		return nil, fmt.Errorf("privacynotice: register escalation worker: %w", err)
	}
	return nil, nil
}

// notifyAudience walks the audience of a PUBLISHED version in keyset chunks. Each chunk is one transaction that
// writes the dedupe rows and the notifications together, so a failed chunk leaves neither and a retry or a rerun
// sends no second notification (J03). A version that is not PUBLISHED has no audience: the job ends.
func (s *Service) notifyAudience(ctx context.Context, versionID string) error {
	row, err := store.New(s.pool).GetVersionRow(ctx, versionID)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get version: %w", err)
	}
	if row.Status != store.PrivacyNoticeStatusPUBLISHED {
		return nil
	}
	today := s.businessToday()
	cursor := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		last, size, err := s.notifyChunk(ctx, versionID, row.Title, cursor, today)
		if err != nil {
			return err
		}
		if size < publishChunkSize {
			return nil
		}
		cursor = last
	}
}

// notifyChunk notifies one chunk of the audience and returns its last employee id and its size.
func (s *Service) notifyChunk(ctx context.Context, versionID, title, cursor string, today time.Time) (string, int, error) {
	last, size := cursor, 0
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.ListAudienceAccountChunk(ctx, store.ListAudienceAccountChunkParams{
			VersionID: versionID, AfterEmployeeID: cursor, BusinessDate: pgtype.Date{Time: today, Valid: true}, ChunkSize: publishChunkSize,
		})
		if err != nil {
			return fmt.Errorf("list audience chunk: %w", err)
		}
		size = len(rows)
		accounts := make([]string, 0, len(rows))
		for _, r := range rows {
			last = r.EmployeeID
			if r.AccountID.Valid {
				accounts = append(accounts, r.AccountID.String)
			}
		}
		if len(accounts) == 0 {
			return nil
		}
		fresh, err := q.InsertNoticesReturningNew(ctx, store.InsertNoticesReturningNewParams{VersionID: versionID, AccountIds: accounts})
		if err != nil {
			return fmt.Errorf("insert notices: %w", err)
		}
		return s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacyPublished, fresh, map[string]string{"subject": title}, versionLink(versionID), today)
	})
	return last, size, err
}

// escalateStep marks the step escalated and tells the holders of its escalation key, in one transaction (D12, J03).
// A step that is decided, no longer current, not yet due, or already escalated matches no row: no notification follows.
func (s *Service) escalateStep(ctx context.Context, args StepEscalationArgs) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		permission, err := q.EscalateStep(ctx, store.EscalateStepParams{VersionID: args.VersionID, Round: args.Round, StepOrder: int16(args.StepOrder)}) //nolint:gosec // a step order is 1 to 3
		if isNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("escalate step: %w", err)
		}
		v, err := readVersion(ctx, q, args.VersionID)
		if err != nil {
			return fmt.Errorf("read version: %w", err)
		}
		companies := make([]string, len(v.Companies))
		for i, c := range v.Companies {
			companies[i] = c.ID
		}
		holders, err := approval.Holders(ctx, tx, permission.String, companies, v.AuthorAccountID)
		if err != nil {
			return err
		}
		makerName, err := q.GetAccountName(ctx, v.AuthorAccountID)
		if err != nil {
			return fmt.Errorf("get author name: %w", err)
		}
		vars := map[string]string{"maker_name": makerName, "subject": v.Title, "step_order": fmt.Sprint(args.StepOrder)}
		return s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacyStepEscalated, holders, vars, versionLink(v.ID), s.businessToday())
	})
}
