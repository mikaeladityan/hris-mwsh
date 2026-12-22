package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
)

// startBatch is the number of ids that one read of the start job takes (D09: batches, never one query per row).
const startBatch = 200

const (
	// reasonStartDate is the technical reason item of the start job (seed migration 00009).
	reasonStartDate = "START_DATE"
	// systemActorName is the actor name of a history row that the job writes. The actor account is null.
	systemActorName = "system"
	// systemActorEmail names the job in the activity log.
	systemActorEmail = "system@system.local"
)

// StartResult counts one run of the start job.
type StartResult struct {
	// Started employees moved to ACTIVE; Skipped stayed in PRE_ONBOARDING because a required field is missing;
	// Failed hit an error that a retry may fix.
	Started, Skipped, Failed int
}

type startOutcome int

const (
	startNothing startOutcome = iota // another run started it, or it is gone
	startDone
	startSkipped
)

// StartDue moves every PRE_ONBOARDING employee whose join date came to ACTIVE, with its account (BR5, BR12). The
// date is today in the business zone. Each employee has its own transaction, so one failure never holds back
// the others (E-AC40). A row that lacks a field of the Settings list stays and gets a log line; HR can fix it and
// the next run starts it (BR9). The conditional update under the row lock makes a second run safe (D12, J03).
func (s *Service) StartDue(ctx context.Context) (StartResult, error) {
	var res StartResult
	reason, err := store.New(s.pool).GetReferenceItemByCode(ctx, store.GetReferenceItemByCodeParams{Kind: "status_change_reason", Code: reasonStartDate})
	if err != nil {
		return res, fmt.Errorf("employee: read the start reason: %w", err)
	}
	today := s.businessDate()
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		ids, err := store.New(s.pool).ListDueStarts(ctx, store.ListDueStartsParams{Today: pgDate(today), AfterID: after, RowLimit: startBatch})
		if err != nil {
			return res, fmt.Errorf("employee: list due starts: %w", err)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			outcome, err := s.startOne(ctx, id, reason.ID)
			switch {
			case err != nil && ctx.Err() != nil:
				return res, ctx.Err()
			case err != nil:
				res.Failed++
				s.log.ErrorContext(ctx, "employee start: a row failed", "employee_id", id, "error", err.Error())
			case outcome == startDone:
				res.Started++
			case outcome == startSkipped:
				res.Skipped++
			}
		}
		if len(ids) < startBatch {
			break
		}
		after = ids[len(ids)-1]
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("employee start: %d of the rows failed", res.Failed)
	}
	return res, nil
}

// startOne starts one employee in its own transaction.
func (s *Service) startOne(ctx context.Context, id, reasonID string) (startOutcome, error) {
	outcome := startNothing
	var missing []string
	var number string
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		locked, err := q.LockEmployee(ctx, id) // step 3
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}
		if locked.Status != store.EmployeeStatusPREONBOARDING {
			return nil // another run started it
		}
		number = locked.EmployeeNumber
		if missing, err = s.missingRequiredFields(ctx, tx, q, id); err != nil {
			return err
		}
		if len(missing) > 0 {
			outcome = startSkipped
			return nil
		}
		n, err := q.UpdateEmployeeStatus(ctx, store.UpdateEmployeeStatusParams{
			ID: id, FromStatus: locked.Status, ToStatus: store.EmployeeStatusACTIVE,
		})
		if err != nil {
			return fmt.Errorf("update status: %w", err)
		}
		if n == 0 {
			return nil
		}
		if locked.AccountID.Valid {
			if err := accountadmin.SetStatus(ctx, tx, locked.AccountID.String, accountadmin.StatusActive); err != nil {
				return fmt.Errorf("activate account: %w", err)
			}
		}
		if err := q.InsertStatusHistory(ctx, store.InsertStatusHistoryParams{
			EmployeeID: id, FromStatus: locked.Status, ToStatus: store.EmployeeStatusACTIVE, ReasonID: reasonID, ActorName: systemActorName,
		}); err != nil {
			return fmt.Errorf("insert status history: %w", err)
		}
		description := fmt.Sprintf("Status karyawan %s (%s) diubah dari %s ke %s karena tanggal bergabung tiba",
			locked.EmployeeNumber, id, locked.Status, store.EmployeeStatusACTIVE)
		if err := s.activity.LogAsTxCompanies(ctx, tx, systemActorEmail, "", []string{locked.CompanyID}, activity.Update, description); err != nil {
			return fmt.Errorf("write activity log: %w", err)
		}
		outcome = startDone
		return nil
	})
	if err != nil {
		return startNothing, err
	}
	if outcome == startSkipped {
		// Field names only: no personal value reaches the log (BR17).
		s.log.WarnContext(ctx, "employee start: a required field is missing, the employee stays in PRE_ONBOARDING",
			"employee_number", number, "employee_id", id, "missing_fields", strings.Join(missing, ","))
	}
	return outcome, nil
}
