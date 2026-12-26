package overtime

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// The order expiry job (plan T57, flow.md section 4, BR4). An order that is PENDING or APPROVED when its window starts
// can no longer be decided or accepted: the job sets EXPIRED, closes the steps that wait, and tells the creator and the
// employee. An ACTIVE order never expires; it goes to realization.

const (
	titleOrderExpired   = "Perintah lembur kedaluwarsa"
	messageOrderExpired = "Perintah lembur %s kedaluwarsa karena jendela lembur sudah dimulai."
)

// ExpireArgs is the payload of the expiry job. It has no field: one run at a time (J03).
type ExpireArgs struct{}

// Kind is the job kind name (platform/jobs).
func (ExpireArgs) Kind() string { return jobs.KindOvertimeOrderExpire }

// InsertOpts: three attempts and one run at a time. A finished run does not block the next tick.
func (ExpireArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: jobMaxAttempts, UniqueOpts: river.UniqueOpts{ByState: activeJobStates()}}
}

// ExpireWorker runs the expiry job.
type ExpireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	svc *jobService
}

// Work expires the due orders. A failed batch rolls back as a whole and River retries the run (J03).
func (w *ExpireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	res, err := w.svc.expireOrders(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "overtime expire job: record output", "error", recErr.Error())
	}
	return nil
}

// ExpireResult counts what one run did.
type ExpireResult struct {
	Expired int `json:"expired"`
}

// expireOrders runs batches until no due order is left. One transaction is one batch, so the status, the steps, and the
// notices of an order commit together.
func (j *jobService) expireOrders(ctx context.Context) (ExpireResult, error) {
	var res ExpireResult
	for {
		due, expired, err := j.expireBatch(ctx)
		if err != nil {
			return res, err
		}
		res.Expired += expired
		// A batch that expired nothing stops the loop: its rows moved under another writer, and the next tick reads them again.
		if due < jobBatchSize || expired == 0 {
			return res, nil
		}
	}
}

// expireBatch expires one batch. due is the number of rows that the query returned, expired the number that moved.
func (j *jobService) expireBatch(ctx context.Context) (due, expired int, err error) {
	err = db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		now := j.now()
		rows, err := q.DueExpiry(ctx, store.DueExpiryParams{Now: pgTime(now), BatchSize: jobBatchSize})
		if err != nil {
			return fmt.Errorf("overtime: read due orders: %w", err)
		}
		due = len(rows)
		if due == 0 {
			return nil
		}
		ids := make([]string, len(rows))
		for n, o := range rows {
			ids[n] = o.ID
		}
		// One conditional UPDATE moves the batch. Only the rows that it returns get their steps closed and their notices (D09).
		moved, err := q.ExpireOrders(ctx, store.ExpireOrdersParams{Ids: ids, Now: pgTime(now)})
		if err != nil {
			return fmt.Errorf("overtime: expire orders: %w", err)
		}
		expired = len(moved)
		if expired == 0 {
			return nil
		}
		movedIDs := make([]string, len(moved))
		employeeIDs := make([]string, len(moved))
		for n, o := range moved {
			movedIDs[n], employeeIDs[n] = o.ID, o.EmployeeID
		}
		if _, err := q.SkipOpenStepsOfOrders(ctx, store.SkipOpenStepsOfOrdersParams{OrderIds: movedIDs, Now: pgTime(now)}); err != nil {
			return fmt.Errorf("overtime: close steps: %w", err)
		}
		accounts, err := employeeAccountsOf(ctx, q, employeeIDs)
		if err != nil {
			return err
		}
		notices := make([]notify.Notice, 0, len(moved))
		for _, o := range moved {
			notices = append(notices, notify.Notice{
				AccountIDs: append([]string{o.CreatedByAccountID}, accounts[o.EmployeeID]...),
				Title:      titleOrderExpired, Message: fmt.Sprintf(messageOrderExpired, o.Reference), Link: noticeLink + o.ID,
			})
		}
		return notify.InsertMany(ctx, tx, notices)
	})
	return due, expired, err
}

// employeeAccountsOf reads the accounts of many employees in one query. An employee with no account has no entry.
func employeeAccountsOf(ctx context.Context, q *store.Queries, employeeIDs []string) (map[string][]string, error) {
	rows, err := q.EmployeeAccounts(ctx, employeeIDs)
	if err != nil {
		return nil, fmt.Errorf("overtime: read accounts: %w", err)
	}
	out := make(map[string][]string, len(rows))
	for _, r := range rows {
		if r.AccountID.Valid {
			out[r.EmployeeID] = append(out[r.EmployeeID], r.AccountID.String)
		}
	}
	return out, nil
}
