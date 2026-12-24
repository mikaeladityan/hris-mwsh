package employee

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The password deadline job (plan T20; BR37, BR38; flow.md → Password deadline): every day at 00:30 WIB it disables
// the accounts that kept the default password for deadline_days or more, revokes their sessions, writes one activity
// line, and notifies the holders of employee:manage of the company. Each account has its own transaction.

// passwordDeadlineJobID is the fixed ID of the periodic job (J09).
const passwordDeadlineJobID = "employee-password-deadline"

// deadlineBatch is the number of accounts that one read of the job takes (D09).
const deadlineBatch = 200

// PasswordDeadlineArgs is the payload of the deadline job. It holds nothing: the worker reads the due rows (J04).
type PasswordDeadlineArgs struct{}

// Kind is the name stored in river_job (platform/jobs).
func (PasswordDeadlineArgs) Kind() string { return jobs.KindEmployeePasswordDeadline }

// InsertOpts: three attempts, one job at a time (J03, J05).
func (PasswordDeadlineArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// PasswordDeadlineWorker runs the deadline job.
type PasswordDeadlineWorker struct {
	river.WorkerDefaults[PasswordDeadlineArgs]
	svc *Service
}

// NewPasswordDeadlineWorker returns the worker of the deadline job.
func NewPasswordDeadlineWorker(svc *Service) *PasswordDeadlineWorker {
	return &PasswordDeadlineWorker{svc: svc}
}

// Work disables the accounts past the deadline. A failed account makes the run return an error, so River retries it;
// the conditional update keeps the rerun safe.
func (w *PasswordDeadlineWorker) Work(ctx context.Context, _ *river.Job[PasswordDeadlineArgs]) error {
	started := time.Now()
	res, err := w.svc.DisablePastDeadline(ctx)
	// One summary line per run (schedules.md): counts only.
	w.svc.log.InfoContext(ctx, "employee password deadline run", "disabled", res.Disabled, "skipped", res.Skipped, "failed", res.Failed,
		"duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, map[string]int{"disabled": res.Disabled, "skipped": res.Skipped}); recErr != nil {
		w.svc.log.DebugContext(ctx, "employee password deadline: record output", "error", recErr.Error())
	}
	return nil
}

// PasswordDeadlineSchedule is the schedule of the deadline job: every day at 00:30 WIB, after the start job (00:05).
func PasswordDeadlineSchedule() river.PeriodicSchedule { return dailySchedule{hour: 0, minute: 30} }

// PasswordDeadlineResult counts one run. Disabled accounts were locked; Skipped accounts changed in the meantime
// (a password change, a state change, or a re-enable won); Failed hit an error that a retry may fix.
type PasswordDeadlineResult struct {
	Disabled, Skipped, Failed int
}

// DisablePastDeadline locks every account whose period began deadline_days or more before the run (BR37). The cutoff
// is the clock minus the days, so an account is locked at the first run on or after its deadline and never before it
// (AC76). One failed account never holds back the others.
func (s *Service) DisablePastDeadline(ctx context.Context) (PasswordDeadlineResult, error) {
	var res PasswordDeadlineResult
	now := s.now()
	var days int
	err := s.inTx(ctx, func(tx pgx.Tx, _ *store.Queries) error {
		var err error
		days, err = s.hr.PasswordDeadlineDays(ctx, tx, dateOf(now.In(s.zone)))
		return err
	})
	if err != nil {
		return res, fmt.Errorf("employee password deadline: read the deadline days: %w", err)
	}
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)

	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		rows, err := store.New(s.pool).ListAccountsPastDeadline(ctx, store.ListAccountsPastDeadlineParams{
			Cutoff: pgtype.Timestamptz{Time: cutoff, Valid: true}, AfterID: after, RowLimit: deadlineBatch,
		})
		if err != nil {
			return res, fmt.Errorf("employee password deadline: list the accounts: %w", err)
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			locked, err := s.disableOne(ctx, row, cutoff, days)
			switch {
			case err != nil && ctx.Err() != nil:
				return res, ctx.Err()
			case err != nil:
				res.Failed++
				// Ids only: no personal value reaches the log (BR41).
				s.log.ErrorContext(ctx, "employee password deadline: an account failed", "account_id", row.AccountID, "employee_id", row.EmployeeID, "error", err.Error())
			case locked:
				res.Disabled++
			default:
				res.Skipped++
			}
		}
		if len(rows) < deadlineBatch {
			break
		}
		after = rows[len(rows)-1].AccountID
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("employee password deadline: %d of the accounts failed", res.Failed)
	}
	return res, nil
}

// disableOne locks one account in its own transaction: the employee row (step 3, only when the account has one),
// the session lock (step 4), the conditional update (D12), the revoke, the activity line, and the notification. It
// returns false when the conditional update matched no row.
//
// An account with no employee (User-menu create, A11) skips the employee lock and takes the session lock directly.
// An employee row that is gone between the select and the lock still skips the account (HasEmployee was true).
func (s *Service) disableOne(ctx context.Context, row store.ListAccountsPastDeadlineRow, cutoff time.Time, days int) (bool, error) {
	locked := false
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if row.HasEmployee {
			if _, err := q.LockEmployee(ctx, row.EmployeeID); errors.Is(err, pgx.ErrNoRows) {
				return nil
			} else if err != nil {
				return fmt.Errorf("lock employee: %w", err)
			}
		}
		if err := accountadmin.LockSessions(ctx, tx, row.AccountID); err != nil {
			return err
		}
		ok, err := accountadmin.LockForDeadline(ctx, tx, row.AccountID, cutoff)
		if err != nil || !ok {
			return err
		}
		if err := accountadmin.RevokeSessions(ctx, tx, row.AccountID); err != nil {
			return fmt.Errorf("revoke sessions: %w", err)
		}
		// BR41: the number, the id, and the days; no email and no name. An account with no employee has no number: the
		// line holds the account id.
		description := fmt.Sprintf("Akun karyawan %s (%s) dinonaktifkan karena kata sandi awal tidak diganti dalam %d hari",
			row.EmployeeNumber, row.EmployeeID, days)
		if !row.HasEmployee {
			description = fmt.Sprintf("Akun %s dinonaktifkan karena kata sandi awal tidak diganti dalam %d hari", row.AccountID, days)
		}
		if err := s.activity.LogAsTx(ctx, tx, systemActorEmail, "", activity.Update, description); err != nil {
			return fmt.Errorf("write activity log: %w", err)
		}
		if err := s.notifyDisabled(ctx, tx, q, row); err != nil {
			return err
		}
		locked = true
		return nil
	})
	return locked, err
}

// notifyDisabled writes the notification of BR38 to the holders of employee:manage of the company. The text holds
// the employee number and no email, no name, and no password. An empty list of holders writes nothing.
func (s *Service) notifyDisabled(ctx context.Context, tx pgx.Tx, q *store.Queries, row store.ListAccountsPastDeadlineRow) error {
	if !row.HasEmployee {
		return s.notifyDisabledAccount(ctx, tx, q, row)
	}
	holders, err := q.ListEmployeeManageHolders(ctx, store.ListEmployeeManageHoldersParams{
		Permission: rbac.EmployeeManage, AllKey: rbac.CompanyAccessAll, CompanyID: row.CompanyID,
	})
	if err != nil {
		return fmt.Errorf("list the notification holders: %w", err)
	}
	if len(holders) == 0 {
		return nil
	}
	message := fmt.Sprintf("Akun karyawan %s dinonaktifkan karena kata sandi awal tidak diganti sampai batas waktu. HR dapat mengaktifkannya kembali.", row.EmployeeNumber)
	return s.pusher.InsertAndPush(ctx, tx, s.businessDate(), holders, "Akun karyawan dinonaktifkan", message, "/employee/"+row.EmployeeID)
}

// notifyDisabledAccount is the notice of an account with no employee (A11): the active holders of user:update for
// whom the account is visible by user BR1. The text holds the account id, no email, no name, and no password.
func (s *Service) notifyDisabledAccount(ctx context.Context, tx pgx.Tx, q *store.Queries, row store.ListAccountsPastDeadlineRow) error {
	holders, err := q.ListUserUpdateHolders(ctx, store.ListUserUpdateHoldersParams{
		Permission: rbac.UserUpdate, AllKey: rbac.CompanyAccessAll, TargetAccountID: row.AccountID,
	})
	if err != nil {
		return fmt.Errorf("list the notification holders: %w", err)
	}
	if len(holders) == 0 {
		return nil
	}
	message := fmt.Sprintf("Akun %s dinonaktifkan karena kata sandi awal tidak diganti sampai batas waktu. Aktifkan kembali akun dari menu User.", row.AccountID)
	return s.pusher.InsertAndPush(ctx, tx, s.businessDate(), holders, "Akun dinonaktifkan", message, "/user")
}
