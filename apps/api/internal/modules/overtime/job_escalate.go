package overtime

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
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
		// The escalation keys of every version, and the holders of every (key, company) pair, come in two statements for the
		// whole batch (D09, tobo-r2-r2-s1-F1). An unknown step has no key and no holder.
		var versionIDs []string
		seenVersion := map[string]bool{}
		for _, s := range steps {
			if v := orderOf[s.OrderID].WorkflowVersionID; movedSet[s.ID] && !seenVersion[v] {
				seenVersion[v] = true
				versionIDs = append(versionIDs, v)
			}
		}
		keyOf, err := escalationKeysOf(ctx, q, versionIDs)
		if err != nil {
			return err
		}
		pairOf := make(map[string]approval.KeyCompany, len(steps))
		var pairs []approval.KeyCompany
		for _, s := range steps {
			if !movedSet[s.ID] {
				continue
			}
			o := orderOf[s.OrderID]
			if key := keyOf[stepKey(o.WorkflowVersionID, int(s.StepOrder))]; key != "" {
				pair := approval.KeyCompany{Permission: key, CompanyID: o.CompanyID}
				pairOf[s.ID] = pair
				pairs = append(pairs, pair)
			}
		}
		holders, err := approval.HoldersForPairs(ctx, tx, pairs)
		if err != nil {
			return err
		}
		var notices []notify.Notice
		for _, s := range steps {
			if !movedSet[s.ID] {
				continue
			}
			o := orderOf[s.OrderID]
			notices = append(notices, notify.Notice{
				AccountIDs: holders[pairOf[s.ID]], Title: titleStepEscalated, Message: fmt.Sprintf(messageStepEscalated, o.Reference), Link: noticeLink + o.ID,
			})
			escalated++
		}
		return notify.InsertMany(ctx, tx, notices)
	})
	return due, escalated, err
}

func stepKey(versionID string, stepOrder int) string {
	return fmt.Sprintf("%s|%d", versionID, stepOrder)
}

// escalationKeysOf reads the escalation key of every step of the workflow versions in one query. The map key is stepKey.
func escalationKeysOf(ctx context.Context, q *store.Queries, versionIDs []string) (map[string]string, error) {
	rows, err := q.WorkflowEscalationKeys(ctx, versionIDs)
	if err != nil {
		return nil, fmt.Errorf("overtime: read the workflow steps: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[stepKey(r.VersionID, int(r.StepOrder))] = r.EscalationPermission
	}
	return out, nil
}
