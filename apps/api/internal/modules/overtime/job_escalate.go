package overtime

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// The step escalation job (plan T87, flow.md section 4). A PENDING step whose due time has passed goes to the holders of
// its escalation key, with one notice for each holder. The step gets a mark, so a second run and a retry add no notice.

const (
	titleStepEscalated   = "Persetujuan lembur melewati batas waktu"
	messageStepEscalated = "Perintah lembur %s menunggu persetujuan dan sudah melewati batas waktu."
)

// EscalateArgs is the payload of the escalation job. It has no field: one run at a time (J03).
type EscalateArgs struct{}

// Kind is the job kind name (platform/jobs).
func (EscalateArgs) Kind() string { return jobs.KindOvertimeOrderEscalate }

// InsertOpts: three attempts and one run at a time. A finished run does not block the next tick.
func (EscalateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: jobMaxAttempts, UniqueOpts: river.UniqueOpts{ByState: activeJobStates()}}
}

// EscalateWorker runs the escalation job.
type EscalateWorker struct {
	river.WorkerDefaults[EscalateArgs]
	svc *jobService
}

// Work escalates the due steps. A failed batch rolls back as a whole and River retries the run (J03).
func (w *EscalateWorker) Work(ctx context.Context, _ *river.Job[EscalateArgs]) error {
	res, err := w.svc.escalateSteps(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "overtime escalate job: record output", "error", recErr.Error())
	}
	return nil
}

// EscalateResult counts what one run did.
type EscalateResult struct {
	Escalated int `json:"escalated"`
}

// escalateSteps runs batches until no due step is left.
func (j *jobService) escalateSteps(ctx context.Context) (EscalateResult, error) {
	var res EscalateResult
	for {
		due, escalated, err := j.escalateBatch(ctx)
		if err != nil {
			return res, err
		}
		res.Escalated += escalated
		// A batch that moved nothing stops the loop: its rows moved under another writer, and the next tick reads them again.
		if due < jobBatchSize || escalated == 0 {
			return res, nil
		}
	}
}

// escalateBatch escalates one batch. One transaction is one batch, so the mark and the notices of a step commit together.
func (j *jobService) escalateBatch(ctx context.Context) (due, escalated int, err error) {
	err = db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		now := j.now()
		steps, err := q.DueEscalation(ctx, store.DueEscalationParams{Now: pgTime(now), BatchSize: jobBatchSize})
		if err != nil {
			return fmt.Errorf("overtime: read due steps: %w", err)
		}
		due = len(steps)
		if due == 0 {
			return nil
		}
		ids := make([]string, len(steps))
		orderIDs := make([]string, len(steps))
		for n, s := range steps {
			ids[n], orderIDs[n] = s.ID, s.OrderID
		}
		moved, err := q.MarkStepsEscalated(ctx, store.MarkStepsEscalatedParams{Ids: ids, Now: pgTime(now)})
		if err != nil {
			return fmt.Errorf("overtime: mark steps: %w", err)
		}
		movedSet := make(map[string]bool, len(moved))
		for _, id := range moved {
			movedSet[id] = true
		}
		orders, err := q.OrdersByIDs(ctx, orderIDs)
		if err != nil {
			return fmt.Errorf("overtime: read orders of the steps: %w", err)
		}
		orderOf := make(map[string]store.OvertimeOrder, len(orders))
		for _, o := range orders {
			orderOf[o.ID] = o
		}
		keys := newEscalationKeys(tx)
		var notices []notify.Notice
		for _, s := range steps {
			if !movedSet[s.ID] {
				continue
			}
			o := orderOf[s.OrderID]
			recipients, err := keys.holders(ctx, o, int(s.StepOrder))
			if err != nil {
				return err
			}
			notices = append(notices, notify.Notice{
				AccountIDs: recipients, Title: titleStepEscalated, Message: fmt.Sprintf(messageStepEscalated, o.Reference), Link: noticeLink + o.ID,
			})
			escalated++
		}
		return notify.InsertMany(ctx, tx, notices)
	})
	return due, escalated, err
}

// escalationKeys reads the escalation key of a step and the holders of that key. Both reads are cached for the batch (D09):
// a workflow version is read once, and the holders of one key in one company are read once.
type escalationKeys struct {
	tx     pgx.Tx
	steps  map[string][]dbstore.ListApprovalWorkflowStepsRow
	holder map[string][]string
}

func newEscalationKeys(tx pgx.Tx) *escalationKeys {
	return &escalationKeys{tx: tx, steps: map[string][]dbstore.ListApprovalWorkflowStepsRow{}, holder: map[string][]string{}}
}

// holders returns the accounts that hold the escalation key of the step inside the company of the order. The key comes from
// the workflow version of the order. An unknown step has no key and no holder.
func (k *escalationKeys) holders(ctx context.Context, o store.OvertimeOrder, stepOrder int) ([]string, error) {
	rows, ok := k.steps[o.WorkflowVersionID]
	if !ok {
		var err error
		if rows, err = dbstore.New(k.tx).ListApprovalWorkflowSteps(ctx, o.WorkflowVersionID); err != nil {
			return nil, fmt.Errorf("overtime: read the workflow steps: %w", err)
		}
		k.steps[o.WorkflowVersionID] = rows
	}
	key := ""
	for _, r := range rows {
		if int(r.StepOrder) == stepOrder {
			key = r.EscalationPermission
		}
	}
	if key == "" {
		return nil, nil
	}
	cacheKey := key + "|" + o.CompanyID
	if got, ok := k.holder[cacheKey]; ok {
		return got, nil
	}
	got, err := approval.Holders(ctx, k.tx, key, []string{o.CompanyID}, "")
	if err != nil {
		return nil, err
	}
	k.holder[cacheKey] = got
	return got, nil
}
