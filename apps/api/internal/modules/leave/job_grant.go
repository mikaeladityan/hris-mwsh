package leave

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/employeestatus"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const (
	opGrant   = "GRANT"
	refSystem = "SYSTEM"

	// lotSourceGrant is the source of the lot that the grant job makes.
	lotSourceGrant = "GRANT"

	// grantBatchSize is the number of due employees that one page reads (flow.md §2).
	grantBatchSize = 200
)

// GrantSettings is the read of the Settings values of the grant job. internal/app binds the real reader (plan T65), and
// a test binds fixed numbers. The values are those in force for the employee on the date.
type GrantSettings interface {
	GrantTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (GrantTerms, error)
}

// GrantResult counts what one run did.
type GrantResult struct {
	// Employees is the number of employees that the run settled.
	Employees int
	// Granted is the number of grant lots that the run made.
	Granted int
	// Marked is the number of periods that the run settled with no grant (opening marks are not counted).
	Marked int
	// Raced is the number of employees that another worker settled first.
	Raced int
	// Failed is the number of employees that stopped with an error. The next run tries them again.
	Failed int
}

// GrantJob is the annual leave grant (BR3, flow.md §2). It is idempotent per employee and period: the progress is the
// next_due_on of the latest mark of each employee, and the unique keys stop a second grant of one period (J03, AB9).
type GrantJob struct {
	pool     *pgxpool.Pool
	settings GrantSettings
	now      func() time.Time
	loc      *time.Location
	log      *slog.Logger
}

// NewGrantJob returns the job. now is the clock and loc is the business time zone of the deployment. A nil clock reads
// the system time, a nil location is UTC, and a nil logger is the default logger.
func NewGrantJob(pool *pgxpool.Pool, settings GrantSettings, now func() time.Time, loc *time.Location, log *slog.Logger) *GrantJob {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	if log == nil {
		log = slog.Default()
	}
	return &GrantJob{pool: pool, settings: settings, now: now, loc: loc, log: log}
}

func (j *GrantJob) businessDate() time.Time {
	y, m, d := j.now().In(j.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Run settles every employee that has a period due. Each employee is its own transaction, so a crash leaves the done
// employees marked and the next run starts from their marks. A failed employee does not stop the others: the run
// returns an error at the end, and River tries again.
func (j *GrantJob) Run(ctx context.Context) (GrantResult, error) {
	var res GrantResult
	today := j.businessDate()
	grantFrom, err := store.New(j.pool).GetGrantFrom(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return res, errors.New("leave: leave_cursors has no annual_grant row, the post-sync seed has not run")
	}
	if err != nil {
		return res, fmt.Errorf("leave: get the go-live date: %w", err)
	}

	after := ""
	for {
		ids, err := store.New(j.pool).DueAnniversaries(ctx, store.DueAnniversariesParams{After: after, Today: dateValue(today), Take: grantBatchSize})
		if err != nil {
			return res, fmt.Errorf("leave: list the due employees: %w", err)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			one, err := j.settleEmployee(ctx, id, grantFrom.Time, today)
			switch {
			case isGrantRace(err) && j.settledAfterRace(ctx, id, today):
				res.Raced++
			case err != nil:
				res.Failed++
				j.log.WarnContext(ctx, "leave grant job: an employee failed", "employee_id", id, "error", err.Error())
			default:
				res.Employees++
				res.Granted += one.Granted
				res.Marked += one.Marked
			}
		}
		if len(ids) < grantBatchSize {
			break
		}
		after = ids[len(ids)-1]
	}
	j.log.InfoContext(ctx, "leave grant job run", "date", today.Format(time.DateOnly), "employees", res.Employees,
		"granted", res.Granted, "marked", res.Marked, "raced", res.Raced, "failed", res.Failed)
	if res.Failed > 0 {
		return res, fmt.Errorf("leave: the grant run failed for %d employees", res.Failed)
	}
	return res, nil
}

// isGrantRace reports that another writer made the same grant, mark, or operation. The unique keys are the second guard
// behind the employee lock (D03). The transaction has rolled back, and the other writer's rows stand.
func isGrantRace(err error) bool {
	if err == nil {
		return false
	}
	if isUniqueViolation(err) {
		return true
	}
	var app *httpx.AppError
	return errors.As(err, &app) && app.Code == "LEDGER_CONFLICT"
}

// settledAfterRace reports that the due periods of the employee have a mark after a race. A unique violation of another
// table, such as a clash of lot ids, rolls the whole transaction back and leaves the period open. Then the run counts a
// failure, and River tries again (J03, s10-F1).
func (j *GrantJob) settledAfterRace(ctx context.Context, employeeID string, today time.Time) bool {
	mark, err := store.New(j.pool).GetLatestGrantMark(ctx, employeeID)
	return err == nil && mark.NextDueOn.Time.After(today)
}

// settled counts the rows of one employee.
type settled struct {
	Granted int
	Marked  int
}

// settleEmployee settles every due period of one employee in one transaction. It takes the employee lock first and reads
// the latest mark under it, so a second worker that waited on the lock finds the periods done and writes nothing.
func (j *GrantJob) settleEmployee(ctx context.Context, employeeID string, grantFrom, today time.Time) (settled, error) {
	var out settled
	err := db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		out = settled{}
		if err := lockEmployeeLedger(ctx, tx, employeeID); err != nil {
			return err
		}
		q := store.New(tx)
		// The batch picked the employee before the lock. An employee who is inactive now gets no mark and no lot (BR3, s10-F2).
		isActive, err := q.IsEmployeeActive(ctx, employeeID)
		if err != nil {
			return fmt.Errorf("leave: read the status of the employee: %w", err)
		}
		if !isActive {
			return nil
		}
		head, err := j.chainHead(ctx, tx, employeeID)
		if err != nil {
			return err
		}
		periods, err := planPeriods(head.chainHead, grantFrom, today, func(on time.Time) (GrantTerms, error) {
			terms, err := j.settings.GrantTerms(ctx, tx, employeeID, on)
			if err != nil {
				return GrantTerms{}, fmt.Errorf("leave: read the grant terms: %w", err)
			}
			return terms, nil
		})
		if err != nil {
			return err
		}
		if head.opening != nil {
			if err := q.InsertGrantMark(ctx, *head.opening); err != nil {
				return fmt.Errorf("leave: insert the opening mark: %w", err)
			}
		}
		active, err := j.activeOnStarts(ctx, tx, employeeID, periods)
		if err != nil {
			return err
		}
		for i, p := range periods {
			units := p.GrantUnits(active[i])
			var lotID string
			if units > 0 {
				lotID, err = j.grant(ctx, tx, employeeID, p, units, today)
				if err != nil {
					return err
				}
				out.Granted++
			} else {
				out.Marked++
			}
			err = q.InsertGrantMark(ctx, store.InsertGrantMarkParams{
				EmployeeID: employeeID, PeriodStart: dateValue(p.Start), PeriodNo: p.PeriodNo, PeriodMonths: p.Terms.PeriodMonths,
				NextDueOn: dateValue(p.NextDue), GrantedUnits: units, LotID: db.TextOrNull(lotID),
			})
			if err != nil {
				return fmt.Errorf("leave: insert the grant mark: %w", err)
			}
		}
		return nil
	})
	return out, err
}

// resolvedHead is the chain head and, for an employee with no mark, the opening mark that the caller inserts.
type resolvedHead struct {
	chainHead
	opening *store.InsertGrantMarkParams
}

// chainHead reads the latest mark under the employee lock. An employee with no mark gets an opening mark at the join
// date (period number 0, no grant) that holds the chain start.
func (j *GrantJob) chainHead(ctx context.Context, tx pgx.Tx, employeeID string) (resolvedHead, error) {
	q := store.New(tx)
	mark, err := q.GetLatestGrantMark(ctx, employeeID)
	if err == nil {
		return resolvedHead{chainHead: chainHead{PeriodNo: mark.PeriodNo, NextDue: mark.NextDueOn.Time}}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return resolvedHead{}, fmt.Errorf("leave: get the latest grant mark: %w", err)
	}
	join, err := q.GetEmployeeJoinDate(ctx, employeeID)
	if err != nil {
		return resolvedHead{}, fmt.Errorf("leave: get the join date: %w", err)
	}
	terms, err := j.settings.GrantTerms(ctx, tx, employeeID, join.Time)
	if err != nil {
		return resolvedHead{}, fmt.Errorf("leave: read the grant terms: %w", err)
	}
	head, err := openingHead(join.Time, terms)
	if err != nil {
		return resolvedHead{}, err
	}
	return resolvedHead{chainHead: head, opening: &store.InsertGrantMarkParams{
		EmployeeID: employeeID, PeriodStart: dateValue(join.Time), PeriodNo: 0, PeriodMonths: terms.PeriodMonths,
		NextDueOn: dateValue(head.NextDue), GrantedUnits: 0, LotID: pgtype.Text{},
	}}, nil
}

// activeOnStarts answers, for each planned period, whether the employee was active on its start date. It makes one batch
// read of the status history for all the dates that matter (flow.md §2 decision 3). A period that needs no status gets
// false.
func (j *GrantJob) activeOnStarts(ctx context.Context, tx pgx.Tx, employeeID string, periods []plannedPeriod) ([]bool, error) {
	out := make([]bool, len(periods))
	var dates []time.Time
	var at []int
	for i, p := range periods {
		if p.NeedsStatus() {
			dates = append(dates, p.Start)
			at = append(at, i)
		}
	}
	if len(dates) == 0 {
		return out, nil
	}
	active, err := employeestatus.IsActiveOn(ctx, tx, employeeID, dates, j.loc)
	if err != nil {
		return nil, err
	}
	for k, i := range at {
		out[i] = active[k]
	}
	return out, nil
}

// grant writes the operation, the lot, and the GRANT entry of one period, and returns the lot id. The lot and the entry
// carry the start date of the period, so a late run keeps the ledger true to the anniversary.
func (j *GrantJob) grant(ctx context.Context, tx pgx.Tx, employeeID string, p plannedPeriod, units int32, today time.Time) (string, error) {
	refID := employeeID + ":" + p.Start.Format(time.DateOnly)
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opGrant, EmployeeID: employeeID, ReferenceType: refSystem, ReferenceID: refID, AsOf: dateValue(today),
	})
	if err != nil {
		return "", err
	}
	lot, err := store.New(tx).InsertLot(ctx, store.InsertLotParams{
		EmployeeID: employeeID, Bucket: bucketAnnual, Source: lotSourceGrant, GrantedUnits: units,
		PeriodStart: dateValue(p.Start), PeriodEnd: dateValue(p.PeriodEnd()), ExpiresOn: dateValue(p.ExpiresOn()),
		PeriodNo: pgtype.Int4{Int32: p.PeriodNo, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("leave: insert the grant lot: %w", err)
	}
	if _, err := appendOrConflict(ctx, tx, entryInput{
		EmployeeID: employeeID, LotID: lot.ID, OperationID: op.ID, Bucket: bucketAnnual, Kind: kindGrant, BalanceUnits: units,
		ReferenceType: refSystem, ReferenceID: refID, OccurredOn: p.Start,
	}); err != nil {
		return "", err
	}
	return lot.ID, nil
}
