package leave

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

const (
	opExpire = "EXPIRE"
	opCarry  = "CARRY"

	// lotSourceCarry is the source of the lot that a carry-over makes.
	lotSourceCarry = "CARRY"

	// expiryBatchSize is the number of lapsed lots that one page reads (flow.md §3).
	expiryBatchSize = 200
)

// ExpirySettings is the read of the Settings values of the expiry job. internal/app binds the real reader (plan T65), and
// a test binds fixed numbers. The values are those in force for the employee on the date.
type ExpirySettings interface {
	ExpiryTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (ExpiryTerms, error)
}

// ExpiryResult counts what one run did.
type ExpiryResult struct {
	// Lots is the number of lots that the run changed.
	Lots int
	// Expired is the number of units that the run expired.
	Expired int32
	// Carried is the number of units that the run moved into carry lots.
	Carried int32
	// Held is the number of lots that the run left whole because a hold protects all their units. The next run tries again.
	Held int
	// Raced is the number of lots that another worker settled first.
	Raced int
	// Failed is the number of lots that stopped with an error. The next run tries them again.
	Failed int
	// Deferred is the number of old adjustment lots that wait for the grant marks of the employee. Several start dates fit
	// and none is a known period start. The lot stays whole, and the next run tries again (s0-F1).
	Deferred int
}

// errLegacyStartUnknown means an old adjustment lot has several possible period starts and the grant marks name none. The
// job leaves the lot whole until the grant job writes the mark (s0-F1).
var errLegacyStartUnknown = errors.New("leave: the period start of an old adjustment lot is not known yet")

// ExpiryJob expires the lapsed lots and carries the allowed days (BR4, BR5, flow.md §3). It is idempotent per lot and
// run date (J03): the operation (SYSTEM, <lot id>:<run date>, EXPIRE) is unique, and a lot with no free units is skipped.
type ExpiryJob struct {
	pool     *pgxpool.Pool
	settings ExpirySettings
	now      func() time.Time
	loc      *time.Location
	log      *slog.Logger
}

// NewExpiryJob returns the job. now is the clock and loc is the business time zone of the deployment. A nil clock reads
// the system time, a nil location is UTC, and a nil logger is the default logger.
func NewExpiryJob(pool *pgxpool.Pool, settings ExpirySettings, now func() time.Time, loc *time.Location, log *slog.Logger) *ExpiryJob {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	if log == nil {
		log = slog.Default()
	}
	return &ExpiryJob{pool: pool, settings: settings, now: now, loc: loc, log: log}
}

func (j *ExpiryJob) businessDate() time.Time {
	y, m, d := j.now().In(j.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Run settles every lapsed lot, one transaction per lot. The lots come in pages by the keyset (expires_on, id). The run
// keeps its last key, so 200 held lots never block a later lot of the same run (J03). A failed lot does not stop the
// others: the run returns an error at the end, and River tries again.
func (j *ExpiryJob) Run(ctx context.Context) (ExpiryResult, error) {
	var res ExpiryResult
	today := j.businessDate()
	afterOn, afterID := time.Time{}, ""
	// settled holds the lots that the run settled from the carry queue. The keyset can still list them later.
	settled := map[string]bool{}
	var queue []string
	settle := func(lotID, employeeID string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		out, err := j.expireLot(ctx, lotID, today)
		switch {
		case isGrantRace(err):
			res.Raced++
		case errors.Is(err, errLegacyStartUnknown):
			res.Deferred++
			j.log.InfoContext(ctx, "leave expiry job: a lot waits for the grant marks", "lot_id", lotID, "employee_id", employeeID)
		case err != nil:
			res.Failed++
			j.log.WarnContext(ctx, "leave expiry job: a lot failed", "lot_id", lotID, "employee_id", employeeID, "error", err.Error())
		case out.Held:
			res.Held++
		case out.Expired > 0 || out.Carried > 0:
			res.Lots++
			res.Expired += out.Expired
			res.Carried += out.Carried
		}
		if err == nil && out.DueCarryLotID != "" {
			queue = append(queue, out.DueCarryLotID)
		}
		return nil
	}
	for {
		lots, err := store.New(j.pool).DueExpiryLots(ctx, store.DueExpiryLotsParams{
			Today: dateValue(today), AfterExpiresOn: dateValue(afterOn), AfterID: afterID, Take: expiryBatchSize,
		})
		if err != nil {
			return res, fmt.Errorf("leave: list the lapsed lots: %w", err)
		}
		if len(lots) == 0 {
			break
		}
		for _, lot := range lots {
			if settled[lot.ID] {
				continue
			}
			if err := settle(lot.ID, lot.EmployeeID); err != nil {
				return res, err
			}
		}
		// A carry in this run can make a lot that has lapsed already. It can sort before the key that this page ends on, so
		// the keyset never lists it. The run settles it from the queue, and the queue grows when a carry makes another
		// lapsed carry lot (s06-F3, s1-F1).
		for len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			if settled[next] {
				continue
			}
			settled[next] = true
			if err := settle(next, ""); err != nil {
				return res, err
			}
		}
		last := lots[len(lots)-1]
		afterOn, afterID = last.ExpiresOn.Time, last.ID
	}
	j.log.InfoContext(ctx, "leave expiry job run", "date", today.Format(time.DateOnly), "lots", res.Lots, "expired", res.Expired,
		"carried", res.Carried, "held", res.Held, "raced", res.Raced, "deferred", res.Deferred, "failed", res.Failed)
	if res.Failed > 0 {
		return res, fmt.Errorf("leave: the expiry run failed for %d lots", res.Failed)
	}
	return res, nil
}

// lotOutcome is what one lot got in one run.
type lotOutcome struct {
	Expired int32
	Carried int32
	// Held is true when units are left in the lot and a hold protects all of them.
	Held bool
	// DueCarryLotID is the carry lot that this settlement made when that lot has lapsed already on the run date.
	DueCarryLotID string
}

// expireLot settles one lot in one transaction. It takes the employee lock first and reads the lot under it, so a second
// worker that waited on the lock finds the lot settled and writes nothing.
func (j *ExpiryJob) expireLot(ctx context.Context, lotID string, today time.Time) (lotOutcome, error) {
	var out lotOutcome
	err := db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		out = lotOutcome{}
		first, err := store.New(tx).GetLot(ctx, lotID)
		if err != nil {
			return fmt.Errorf("leave: get the lot: %w", err)
		}
		if err := lockEmployeeLedger(ctx, tx, first.EmployeeID); err != nil {
			return err
		}
		state, err := readLotExpiryState(ctx, tx, lotID)
		if err != nil {
			return err
		}
		if state.UnitsLeft <= 0 || state.ExpiresOn.After(today) {
			return nil
		}
		if state.UnitsLeft-state.HeldInLot <= 0 {
			out.Held = state.HeldInLot > 0
			return nil
		}
		refID := lotID + ":" + today.Format(time.DateOnly)
		// A run of the same day already settled units of this lot. A later hold release is handled the next day.
		for _, kind := range []string{opExpire, opCarry} {
			_, err := store.New(tx).GetOperation(ctx, store.GetOperationParams{ReferenceType: refSystem, ReferenceID: refID, OperationKind: kind})
			if err == nil {
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("leave: get the %s operation: %w", kind, err)
			}
		}
		plan, target, err := j.planLot(ctx, tx, state)
		if err != nil {
			return err
		}
		if plan.Carry > 0 {
			carryLotID, err := j.carry(ctx, tx, state, plan.Carry, target, refID, today)
			if err != nil {
				return err
			}
			out.Carried = plan.Carry
			if !target.ExpiresOn.After(today) {
				out.DueCarryLotID = carryLotID
			}
		}
		if plan.Expire > 0 {
			if err := j.expire(ctx, tx, state, plan.Expire, refID, today); err != nil {
				return err
			}
			out.Expired = plan.Expire
			if err := j.notifyLapse(ctx, tx, state.EmployeeID, plan.Expire, today); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// lapseNotificationDue is true when an expiry of added units takes the expired total of the employee on the run date from
// below one day (two units) to one day or more. The notification is written once, in the transaction that crosses the line.
func lapseNotificationDue(before, added int32) bool {
	return added > 0 && before < unitsPerDay && before+added >= unitsPerDay
}

// lapseDaysText shows units as days with a comma for a half day: 3 units are "1,5".
func lapseDaysText(units int32) string {
	days := strconv.FormatFloat(float64(units)/unitsPerDay, 'f', -1, 64)
	return strings.Replace(days, ".", ",", 1)
}

// notifyLapse writes the one lapse notification of the employee for the run date (J02). The expired total of the date
// includes the units that this transaction just wrote, so a second lot of the same employee does not write a second row,
// and a repeat run writes no EXPIRE entry and so no notification. An employee with no account gets none.
func (j *ExpiryJob) notifyLapse(ctx context.Context, tx pgx.Tx, employeeID string, added int32, today time.Time) error {
	q := store.New(tx)
	total, err := q.SumExpiredOn(ctx, store.SumExpiredOnParams{EmployeeID: employeeID, OccurredOn: dateValue(today)})
	if err != nil {
		return fmt.Errorf("leave: sum the expired units: %w", err)
	}
	if !lapseNotificationDue(total-added, added) {
		return nil
	}
	account, err := q.GetAccountIDByEmployee(ctx, employeeID)
	if err != nil {
		return fmt.Errorf("leave: get the account of the employee: %w", err)
	}
	if !account.Valid {
		return nil
	}
	// The total sums every bucket, so the text names no bucket (s1-F2).
	message := fmt.Sprintf("Saldo cuti Anda yang hangus pada %s telah mencapai %s hari.", today.Format(time.DateOnly), lapseDaysText(total))
	if err := notify.Insert(ctx, tx, []string{account.String}, "Saldo cuti hangus", message, ""); err != nil {
		return fmt.Errorf("leave: write the lapse notification: %w", err)
	}
	return nil
}

// readLotExpiryState reads the lot and the sums of the formula.
func readLotExpiryState(ctx context.Context, tx pgx.Tx, lotID string) (lotExpiryState, error) {
	row, err := store.New(tx).GetLotExpiryState(ctx, lotID)
	if err != nil {
		return lotExpiryState{}, fmt.Errorf("leave: get the lot state: %w", err)
	}
	s := lotExpiryState{
		ID: row.ID, EmployeeID: row.EmployeeID, Bucket: row.Bucket, Source: row.Source, ExpiresOn: row.ExpiresOn.Time,
		CreatedAt: row.CreatedAt.Time, UnitsLeft: row.UnitsLeft, HeldInLot: row.HeldInLot, Returned: row.ReturnedUnits, Expired: row.ExpiredUnits,
	}
	if row.PeriodStart.Valid {
		start := row.PeriodStart.Time
		s.PeriodStart = &start
	}
	if row.PeriodEnd.Valid {
		end := row.PeriodEnd.Time
		s.PeriodEnd = &end
	}
	return s, nil
}

// carryTarget is the carry lot of one transfer: the start and the lapse date of the target period.
type carryTarget struct {
	Start     time.Time
	End       time.Time
	ExpiresOn time.Time
}

// planLot applies the formula to one lot. Only the annual bucket carries (BR14). The limit is read on the expires_on
// date of the lot, and the limit left is the limit minus the carry stored for the target period (AC32).
func (j *ExpiryJob) planLot(ctx context.Context, tx pgx.Tx, s lotExpiryState) (expiryPlan, carryTarget, error) {
	if s.Bucket != bucketAnnual {
		return planExpiry(s, 0), carryTarget{}, nil
	}
	terms, err := j.settings.ExpiryTerms(ctx, tx, s.EmployeeID, s.ExpiresOn)
	if err != nil {
		return expiryPlan{}, carryTarget{}, fmt.Errorf("leave: read the expiry terms: %w", err)
	}
	if err := terms.validate(); err != nil {
		return expiryPlan{}, carryTarget{}, err
	}
	if terms.CarryOverUnits == 0 {
		return planExpiry(s, 0), carryTarget{}, nil
	}
	// A lot with neither date was dated with the expiry months of its creation day, so the target follows that value and
	// not the value in force on expires_on (s2-F1).
	expiryMonths := terms.ExpiryMonths
	if s.PeriodEnd == nil && s.PeriodStart == nil {
		y, m, d := s.CreatedAt.In(j.loc).Date()
		created, err := j.settings.ExpiryTerms(ctx, tx, s.EmployeeID, time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
		if err != nil {
			return expiryPlan{}, carryTarget{}, fmt.Errorf("leave: read the expiry terms of the lot day: %w", err)
		}
		if err := created.validate(); err != nil {
			return expiryPlan{}, carryTarget{}, err
		}
		expiryMonths = created.ExpiryMonths
	}
	start := carryTargetStart(s, expiryMonths)
	if s.PeriodEnd == nil && s.PeriodStart == nil {
		// Month subtraction can give several dates at a month end. The grant marks of the employee name the real start (s0-F2).
		candidates := legacyStartCandidates(s.ExpiresOn, expiryMonths)
		if len(candidates) > 1 {
			values := make([]pgtype.Date, len(candidates))
			for i, c := range candidates {
				values[i] = dateValue(c)
			}
			known, err := store.New(tx).ListKnownPeriodStarts(ctx, store.ListKnownPeriodStartsParams{EmployeeID: s.EmployeeID, Candidates: values})
			if err != nil {
				return expiryPlan{}, carryTarget{}, fmt.Errorf("leave: list the known period starts: %w", err)
			}
			dates := make([]time.Time, len(known))
			for i, k := range known {
				dates[i] = k.Time
			}
			picked, ok := pickLegacyStart(candidates, dates)
			if !ok {
				return expiryPlan{}, carryTarget{}, errLegacyStartUnknown
			}
			start = picked
		}
	}
	stored, err := store.New(tx).SumCarryStored(ctx, store.SumCarryStoredParams{EmployeeID: s.EmployeeID, TargetStart: dateValue(start)})
	if err != nil {
		return expiryPlan{}, carryTarget{}, fmt.Errorf("leave: sum the stored carry: %w", err)
	}
	plan := planExpiry(s, carryLimitLeft(terms.CarryOverUnits, stored))
	if plan.Carry == 0 {
		return plan, carryTarget{}, nil
	}
	// The carry lot dates come from the terms of the target period, as the grant lot of that period would read them.
	targetTerms, err := j.settings.ExpiryTerms(ctx, tx, s.EmployeeID, start)
	if err != nil {
		return expiryPlan{}, carryTarget{}, fmt.Errorf("leave: read the expiry terms of the target period: %w", err)
	}
	if err := targetTerms.validate(); err != nil {
		return expiryPlan{}, carryTarget{}, err
	}
	end := addMonths(start, int(targetTerms.PeriodMonths))
	return plan, carryTarget{Start: start, End: end.AddDate(0, 0, -1), ExpiresOn: carryLotExpiresOn(start, targetTerms)}, nil
}

// carry moves units from the source lot into a new carry lot: one CARRY entry out and one in with the same transfer id.
// The pair changes the balance by zero (BR5, data rule 1). It returns the id of the new carry lot.
func (j *ExpiryJob) carry(ctx context.Context, tx pgx.Tx, s lotExpiryState, units int32, target carryTarget, refID string, today time.Time) (string, error) {
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opCarry, EmployeeID: s.EmployeeID, ReferenceType: refSystem, ReferenceID: refID, AsOf: dateValue(today),
	})
	if err != nil {
		return "", err
	}
	lot, err := store.New(tx).InsertLot(ctx, store.InsertLotParams{
		EmployeeID: s.EmployeeID, Bucket: bucketAnnual, Source: lotSourceCarry, GrantedUnits: units,
		PeriodStart: dateValue(target.Start), PeriodEnd: dateValue(target.End), ExpiresOn: dateValue(target.ExpiresOn),
		PeriodNo: pgtype.Int4{},
	})
	if err != nil {
		return "", fmt.Errorf("leave: insert the carry lot: %w", err)
	}
	for _, leg := range []struct {
		lotID string
		units int32
	}{{s.ID, -units}, {lot.ID, units}} {
		if _, err := appendOrConflict(ctx, tx, entryInput{
			EmployeeID: s.EmployeeID, LotID: leg.lotID, OperationID: op.ID, Bucket: bucketAnnual, Kind: kindCarry,
			BalanceUnits: leg.units, ReferenceType: refSystem, ReferenceID: refID, OccurredOn: today, TransferID: refID,
		}); err != nil {
			return "", err
		}
	}
	return lot.ID, nil
}

// expire writes the EXPIRE entry of the free units that lapse.
func (j *ExpiryJob) expire(ctx context.Context, tx pgx.Tx, s lotExpiryState, units int32, refID string, today time.Time) error {
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opExpire, EmployeeID: s.EmployeeID, ReferenceType: refSystem, ReferenceID: refID, AsOf: dateValue(today),
	})
	if err != nil {
		return err
	}
	_, err = appendOrConflict(ctx, tx, entryInput{
		EmployeeID: s.EmployeeID, LotID: s.ID, OperationID: op.ID, Bucket: s.Bucket, Kind: kindExpire,
		BalanceUnits: -units, ReferenceType: refSystem, ReferenceID: refID, OccurredOn: today,
	})
	return err
}
