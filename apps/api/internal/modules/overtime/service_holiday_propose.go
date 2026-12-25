package overtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The holiday work proposal (plan T59, flow.md section 6, BR11, BR12). The service half of the daily job: two sources, one
// record per employee and date, units by integer math. HR decides later (T88).

const (
	titleHolidayWaiting       = "Kerja hari libur menunggu validasi"
	messageHolidayWaiting     = "%d kerja hari libur menunggu validasi HR."
	holidayWorkLink           = "/lembur/hari-libur"
	permissionHolidayValidate = "overtime:holiday-work:validate"

	sourceRoster = "ROSTER"
	sourceOrder  = "ORDER"
)

// HolidayResult counts what one run did. Skipped is true when another run holds the cluster lock.
type HolidayResult struct {
	Created    int  `json:"created"`
	Recomputed int  `json:"recomputed"`
	Skipped    bool `json:"skipped"`
}

// holidayPercents are the two Settings values of BR12.
type holidayPercents struct{ full, half int }

// proposeHoliday proposes the holiday work of one local date from the roster source, then the realizations of the order
// source (any date, AC25). A zero target is the local date before now. The roster source runs first, so a day that has both
// is a ROSTER record (flow.md section 6 rule 4). With no Settings value the run fails and writes nothing (D01).
func (j *jobService) proposeHoliday(ctx context.Context, target time.Time) (HolidayResult, error) {
	var res HolidayResult
	if target.IsZero() {
		target = localDate(j.now(), j.zone).AddDate(0, 0, -1)
	} else {
		target = localDate(target, time.UTC)
	}
	pct, err := j.holidayPercents(ctx, target)
	if err != nil {
		return res, err
	}
	if j.roster != nil {
		skipped, err := j.proposeRosterSource(ctx, target, pct, &res)
		if err != nil || skipped {
			res.Skipped = skipped
			return res, err
		}
	}
	skipped, err := j.proposeOrderSource(ctx, pct, &res)
	res.Skipped = skipped
	return res, err
}

// holidayPercents reads the percents from the global level of Settings on the target date (fail closed).
func (j *jobService) holidayPercents(ctx context.Context, date time.Time) (holidayPercents, error) {
	full, err := j.percentSetting(ctx, KeyHolidayFullDayMinPercent, date)
	if err != nil {
		return holidayPercents{}, err
	}
	half, err := j.percentSetting(ctx, KeyHolidayHalfDayMinPercent, date)
	if err != nil {
		return holidayPercents{}, err
	}
	return holidayPercents{full: full, half: half}, nil
}

func (j *jobService) percentSetting(ctx context.Context, key settings.Key, date time.Time) (int, error) {
	got, err := j.settings.Resolve(ctx, j.pool, key, settings.Subject{}, date)
	if err != nil {
		return 0, fmt.Errorf("overtime: setting %s: %w", key, err)
	}
	var value int
	if err := json.Unmarshal(got.Value, &value); err != nil {
		return 0, fmt.Errorf("overtime: setting %s is not an integer: %w", key, err)
	}
	if value < 0 || value > 100 {
		return 0, fmt.Errorf("overtime: setting %s is not a percent: %d", key, value)
	}
	return value, nil
}

// lockedBatch runs fn in one transaction that holds the cluster lock (flow.md section 8). It reports locked false, and runs
// nothing, when another run holds the lock.
func (j *jobService) lockedBatch(ctx context.Context, fn func(tx pgx.Tx) error) (locked bool, err error) {
	err = db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		ok, err := store.New(tx).TryLockHolidayPropose(ctx)
		if err != nil {
			return fmt.Errorf("overtime: lock holiday propose: %w", err)
		}
		if !ok {
			return nil
		}
		locked = true
		return fn(tx)
	})
	return locked, err
}

// proposeRosterSource walks the pages of roster work days on calendar OFF dates (source a).
func (j *jobService) proposeRosterSource(ctx context.Context, date time.Time, pct holidayPercents, res *HolidayResult) (skipped bool, err error) {
	after := ""
	for {
		var next string
		locked, err := j.lockedBatch(ctx, func(tx pgx.Tx) error {
			days, cursor, err := j.roster.HolidayWorkDays(ctx, tx, date, after, jobBatchSize)
			if err != nil {
				return err
			}
			next = cursor
			created, err := j.insertRosterRecords(ctx, tx, date, days, pct)
			res.Created += created
			return err
		})
		if err != nil {
			return false, err
		}
		if !locked {
			return true, nil
		}
		if next == "" {
			return false, nil
		}
		after = next
	}
}

// insertRosterRecords writes the ROSTER records of one page. It asks attendance once for the date and the day before of
// every employee: a pair is stored under the local date of its Clock In.
func (j *jobService) insertRosterRecords(ctx context.Context, tx pgx.Tx, date time.Time, days []HolidayWorkDay, pct holidayPercents) (int, error) {
	var pairs []attendanceports.EmployeeDate
	var proposed []HolidayWorkDay
	for _, d := range days {
		if windowsMinutes(d.Windows) <= 0 { // no planned window: nothing to measure against, so no proposal
			continue
		}
		proposed = append(proposed, d)
		pairs = append(pairs, attendanceports.NewEmployeeDate(d.EmployeeID, date.AddDate(0, 0, -1)), attendanceports.NewEmployeeDate(d.EmployeeID, date))
	}
	if len(proposed) == 0 {
		return 0, nil
	}
	punches, err := j.punches.EffectivePunches(ctx, tx, pairs)
	if err != nil {
		return 0, fmt.Errorf("overtime: read effective punches: %w", err)
	}
	q := store.New(tx)
	now := j.now()
	var made []madeRecord
	for _, d := range proposed {
		worked := append(append([]attendanceports.WorkedInterval(nil), punches[attendanceports.NewEmployeeDate(d.EmployeeID, date.AddDate(0, 0, -1))]...),
			punches[attendanceports.NewEmployeeDate(d.EmployeeID, date)]...)
		reference := windowsMinutes(d.Windows)
		minutes := clampWorked(workedInWindows(d.Windows, worked))
		_, err := q.InsertHolidayWork(ctx, store.InsertHolidayWorkParams{
			EmployeeID: d.EmployeeID, WorkDate: pgDate(date), Source: sourceRoster,
			ReferenceMinutes: int32(reference), WorkedMinutes: int32(minutes), //nolint:gosec // bounded by a day
			ProposedUnits: holidayUnits(minutes, reference, pct.full, pct.half), Now: pgTime(now),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // a record exists for the date: one credit per employee and date (BR11)
		}
		if err != nil {
			return 0, fmt.Errorf("overtime: insert holiday work: %w", err)
		}
		made = append(made, madeRecord{employeeID: d.EmployeeID, date: date})
	}
	return len(made), j.notifyHolidayWork(ctx, tx, made)
}

// madeRecord is a record that a batch created. The notice goes to the validators of the company of the employee.
type madeRecord struct {
	employeeID string
	date       time.Time
}

// proposeOrderSource walks the realizations of ACTIVE rest-day COMP_LEAVE orders that no record counts yet (source b).
func (j *jobService) proposeOrderSource(ctx context.Context, pct holidayPercents, res *HolidayResult) (skipped bool, err error) {
	first := true
	for {
		var rows, changed int
		locked, err := j.lockedBatch(ctx, func(tx pgx.Tx) error {
			var created, recomputed int
			var err error
			rows, created, recomputed, err = j.orderBatch(ctx, tx, pct)
			res.Created += created
			res.Recomputed += recomputed
			changed = created + recomputed
			return err
		})
		if err != nil {
			return false, err
		}
		if !locked {
			return first, nil // the first batch means the run did nothing; a later one means another run took over
		}
		first = false
		if rows < jobBatchSize || changed == 0 {
			return false, nil
		}
	}
}

// orderBatch writes one batch of the order source. rows is the number of groups that the query returned.
func (j *jobService) orderBatch(ctx context.Context, tx pgx.Tx, pct holidayPercents) (rows, created, recomputed int, err error) {
	q := store.New(tx)
	groups, err := q.OrderHolidayCandidates(ctx, jobBatchSize)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("overtime: read holiday order candidates: %w", err)
	}
	var made []madeRecord
	for _, g := range groups {
		isNew, changed, err := j.applyOrderGroup(ctx, q, g, pct)
		if err != nil {
			return len(groups), created, recomputed, err
		}
		switch {
		case isNew:
			created++
			made = append(made, madeRecord{employeeID: g.EmployeeID, date: g.WorkDate.Time})
		case changed:
			recomputed++
		}
	}
	return len(groups), created, recomputed, j.notifyHolidayWork(ctx, tx, made)
}

// applyOrderGroup inserts the record of a group, or links and recomputes the PROPOSED ORDER record it belongs to. The record
// row is locked first (flow.md section 6 rule 6). A group whose record is no longer a PROPOSED ORDER record is left alone.
func (j *jobService) applyOrderGroup(ctx context.Context, q *store.Queries, g store.OrderHolidayCandidatesRow, pct holidayPercents) (isNew, changed bool, err error) {
	now := j.now()
	reference := int(g.ReferenceMinutes)
	worked := clampWorked(int(g.WorkedMinutes))
	units := holidayUnits(worked, reference, pct.full, pct.half)

	if !g.HolidayWorkID.Valid {
		rec, err := q.InsertHolidayWork(ctx, store.InsertHolidayWorkParams{
			EmployeeID: g.EmployeeID, WorkDate: g.WorkDate, Source: sourceOrder,
			ReferenceMinutes: g.ReferenceMinutes, WorkedMinutes: int32(worked), ProposedUnits: units, Now: pgTime(now), //nolint:gosec // clamped
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return false, false, nil // another run made the record first
		}
		if err != nil {
			return false, false, fmt.Errorf("overtime: insert holiday work: %w", err)
		}
		return true, false, j.linkOrders(ctx, q, rec.ID, g, g.OrderIds)
	}

	rec, err := q.LockHolidayWork(ctx, g.HolidayWorkID.String)
	if err != nil {
		return false, false, fmt.Errorf("overtime: lock holiday work: %w", err)
	}
	if rec.Source != sourceOrder || rec.Status != "PROPOSED" {
		return false, false, nil // a ROSTER record is never recomputed, a decided record is final
	}
	linked, err := q.ListHolidayWorkOrderIDs(ctx, rec.ID)
	if err != nil {
		return false, false, fmt.Errorf("overtime: list holiday work orders: %w", err)
	}
	have := make(map[string]bool, len(linked))
	for _, id := range linked {
		have[id] = true
	}
	var missing []string
	for _, id := range g.OrderIds {
		if !have[id] {
			missing = append(missing, id)
		}
	}
	if err := j.linkOrders(ctx, q, rec.ID, g, missing); err != nil {
		return false, false, err
	}
	n, err := q.RecomputeHolidayWork(ctx, store.RecomputeHolidayWorkParams{
		ID: rec.ID, ReferenceMinutes: g.ReferenceMinutes, WorkedMinutes: int32(worked), ProposedUnits: units, Now: pgTime(now), //nolint:gosec // clamped
	})
	if err != nil {
		return false, false, fmt.Errorf("overtime: recompute holiday work: %w", err)
	}
	return false, n > 0 || len(missing) > 0, nil
}

func (j *jobService) linkOrders(ctx context.Context, q *store.Queries, recordID string, g store.OrderHolidayCandidatesRow, orderIDs []string) error {
	for _, id := range orderIDs {
		if err := q.InsertHolidayWorkLink(ctx, store.InsertHolidayWorkLinkParams{
			HolidayWorkID: recordID, OrderID: id, EmployeeID: g.EmployeeID, WorkDate: g.WorkDate,
		}); err != nil {
			return fmt.Errorf("overtime: link holiday work order: %w", err)
		}
	}
	return nil
}

// notifyHolidayWork tells the holders of overtime:holiday-work:validate in the company of each employee that records wait
// (BR17). One notice for each company and batch, in the transaction of the records (J02).
func (j *jobService) notifyHolidayWork(ctx context.Context, tx pgx.Tx, made []madeRecord) error {
	counts := map[string]int{}
	var order []string
	for _, m := range made {
		place, found, err := j.placements.EffectivePlacement(ctx, tx, m.employeeID, m.date)
		if err != nil {
			return fmt.Errorf("overtime: %w", err)
		}
		if !found {
			continue
		}
		if counts[place.CompanyID] == 0 {
			order = append(order, place.CompanyID)
		}
		counts[place.CompanyID]++
	}
	for _, company := range order {
		holders, err := approval.Holders(ctx, tx, permissionHolidayValidate, []string{company}, "")
		if err != nil {
			return err
		}
		if err := notify.Insert(ctx, tx, holders, titleHolidayWaiting, fmt.Sprintf(messageHolidayWaiting, counts[company]), holidayWorkLink); err != nil {
			return err
		}
	}
	return nil
}
