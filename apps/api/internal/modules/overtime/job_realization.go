package overtime

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The realization job (plan T57, flow.md section 5, BR8, BR9). After the window end plus the delay, it writes one
// realization for each ACTIVE order: the proposed minutes and the snapshot of the worked pairs. An order that is not ACTIVE
// has none, and a Clock Out with no order is not overtime (BR9). HR verifies the proposal later (T58).

// KeyRealizationDelayMinutes is the wait after the window end before the job reads the punches, so a late Clock Out or an
// attendance correction can land (data rule 7). The code holds no value (BR16): the Settings catalog holds the first value.
var KeyRealizationDelayMinutes = settings.NewKey("overtime.realization.delay_minutes")

const (
	titleRealizationWaiting   = "Realisasi lembur menunggu verifikasi"
	messageRealizationWaiting = "Realisasi perintah lembur %s menunggu verifikasi HR."
	realizationLink           = "/lembur/verifikasi/"
)

// RealizationArgs is the payload of the realization job. It has no field: one run at a time (J03).
type RealizationArgs struct{}

// Kind is the job kind name (platform/jobs).
func (RealizationArgs) Kind() string { return jobs.KindOvertimeRealization }

// InsertOpts: three attempts and one run at a time. A finished run does not block the next tick.
func (RealizationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: jobMaxAttempts, UniqueOpts: river.UniqueOpts{ByState: activeJobStates()}}
}

// RealizationWorker runs the realization job.
type RealizationWorker struct {
	river.WorkerDefaults[RealizationArgs]
	svc *jobService
}

// Work writes the due realizations. A failed batch rolls back as a whole, so no partial realization exists, and River
// retries the run (flow.md section 10).
func (w *RealizationWorker) Work(ctx context.Context, _ *river.Job[RealizationArgs]) error {
	res, err := w.svc.buildRealizations(ctx)
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "overtime realization job: record output", "error", recErr.Error())
	}
	return nil
}

// RealizationResult counts what one run did.
type RealizationResult struct {
	Created int `json:"created"`
}

// buildRealizations runs batches until no due order is left.
func (j *jobService) buildRealizations(ctx context.Context) (RealizationResult, error) {
	var res RealizationResult
	delay, err := j.realizationDelay(ctx)
	if err != nil {
		return res, err
	}
	for {
		due, created, err := j.realizationBatch(ctx, delay)
		if err != nil {
			return res, err
		}
		res.Created += created
		if due < jobBatchSize || created == 0 {
			return res, nil
		}
	}
}

// realizationDelay reads the delay from the global level of Settings, on the business date of the run. With no value the
// run fails and writes nothing (fail closed, D01).
func (j *jobService) realizationDelay(ctx context.Context) (int32, error) {
	got, err := j.settings.Resolve(ctx, j.pool, KeyRealizationDelayMinutes, settings.Subject{}, localDate(j.now(), j.zone))
	if err != nil {
		return 0, fmt.Errorf("overtime: setting %s: %w", KeyRealizationDelayMinutes, err)
	}
	var minutes int
	if err := json.Unmarshal(got.Value, &minutes); err != nil {
		return 0, fmt.Errorf("overtime: setting %s is not an integer: %w", KeyRealizationDelayMinutes, err)
	}
	if minutes < 0 || minutes > math.MaxInt32 {
		return 0, fmt.Errorf("overtime: setting %s is out of range: %d", KeyRealizationDelayMinutes, minutes)
	}
	return int32(minutes), nil //nolint:gosec // checked above
}

// realizationBatch writes one batch in one transaction. due is the number of orders that the query returned.
func (j *jobService) realizationBatch(ctx context.Context, delay int32) (due, created int, err error) {
	err = db.InTx(ctx, j.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		now := j.now()
		orders, err := q.DueRealization(ctx, store.DueRealizationParams{Now: pgTime(now), DelayMinutes: delay, BatchSize: jobBatchSize})
		if err != nil {
			return fmt.Errorf("overtime: read due orders: %w", err)
		}
		due = len(orders)
		if due == 0 {
			return nil
		}

		// One read gives the work location of every (employee, work date) pair. The zone of a location is read once.
		zones, err := j.orderZones(ctx, q, orders)
		if err != nil {
			return err
		}

		// One batch call asks for every date of every order, the day before each window start included.
		dates := make(map[string][]attendanceports.EmployeeDate, due)
		var pairs []attendanceports.EmployeeDate
		asked := map[attendanceports.EmployeeDate]bool{}
		for _, o := range orders {
			zone := zones[o.ID]
			for _, d := range realizationDates(o.WindowStart.Time, o.WindowEnd.Time, zone) {
				key := attendanceports.NewEmployeeDate(o.EmployeeID, d)
				dates[o.ID] = append(dates[o.ID], key)
				if !asked[key] {
					asked[key] = true
					pairs = append(pairs, key)
				}
			}
		}
		punches, err := j.punches.EffectivePunches(ctx, tx, pairs)
		if err != nil {
			return fmt.Errorf("overtime: read effective punches: %w", err)
		}

		// One statement writes the realizations of the batch. A row that exists is not returned: only the orders that this run
		// made get a notice (flow.md section 10, D09).
		insert := store.InsertRealizationsParams{Now: pgTime(now)}
		for _, o := range orders {
			var worked []attendanceports.WorkedInterval
			for _, key := range dates[o.ID] {
				worked = append(worked, punches[key]...)
			}
			minutes, used := clipMinutes(o.WindowStart.Time, o.WindowEnd.Time, worked)
			raw, err := encodeIntervals(used)
			if err != nil {
				return err
			}
			insert.OrderIds = append(insert.OrderIds, o.ID)
			insert.ProposedMinutes = append(insert.ProposedMinutes, int32(minutes)) //nolint:gosec // at most 1,440
			insert.WorkedIntervals = append(insert.WorkedIntervals, string(raw))
		}
		rows, err := q.InsertRealizations(ctx, insert)
		if err != nil {
			return fmt.Errorf("overtime: insert realizations: %w", err)
		}
		created = len(rows)
		return j.notifyHR(ctx, tx, orders, rows)
	})
	return due, created, err
}

// orderZones returns the zone of the work location of each order on its work date, by order id. The placements of the batch
// come from one query, and the zone of a location is read once.
func (j *jobService) orderZones(ctx context.Context, q *store.Queries, orders []store.OvertimeOrder) (map[string]*time.Location, error) {
	employeeIDs := make([]string, len(orders))
	workDates := make([]pgtype.Date, len(orders))
	for n, o := range orders {
		employeeIDs[n], workDates[n] = o.EmployeeID, o.WorkDate
	}
	found, err := q.PlacementLocations(ctx, store.PlacementLocationsParams{EmployeeIds: employeeIDs, WorkDates: workDates})
	if err != nil {
		return nil, fmt.Errorf("overtime: read placements of the orders: %w", err)
	}
	// The zone name rides on the placement row, so no query runs for each location (D09, tobo-r2-r2-s5-F1). A name that is
	// empty means no location applies on the date: UTC.
	zoneOf := make(map[attendanceports.EmployeeDate]string, len(found))
	for _, f := range found {
		zoneOf[attendanceports.NewEmployeeDate(f.EmployeeID, f.WorkDate.Time)] = f.TimeZone
	}
	byName := map[string]*time.Location{}
	out := make(map[string]*time.Location, len(orders))
	for _, o := range orders {
		name := zoneOf[attendanceports.NewEmployeeDate(o.EmployeeID, o.WorkDate.Time)]
		if name == "" {
			out[o.ID] = time.UTC
			continue
		}
		zone, ok := byName[name]
		if !ok {
			var err error
			if zone, err = time.LoadLocation(name); err != nil {
				return nil, fmt.Errorf("overtime: location zone %q: %w", name, err)
			}
			byName[name] = zone
		}
		out[o.ID] = zone
	}
	return out, nil
}

// notifyHR tells the holders of overtime:verify inside the company of each order that a realization waits (AC20, BR17). The
// holders of one company are read once for each batch. Only the realizations that this run made are in made.
func (j *jobService) notifyHR(ctx context.Context, tx pgx.Tx, orders []store.OvertimeOrder, made []store.OvertimeRealization) error {
	orderOf := make(map[string]store.OvertimeOrder, len(orders))
	for _, o := range orders {
		orderOf[o.ID] = o
	}
	holders := map[string][]string{}
	notices := make([]notify.Notice, 0, len(made))
	for _, row := range made {
		o := orderOf[row.OrderID]
		recipients, ok := holders[o.CompanyID]
		if !ok {
			var err error
			if recipients, err = approval.Holders(ctx, tx, permissionVerify, []string{o.CompanyID}, ""); err != nil {
				return err
			}
			holders[o.CompanyID] = recipients
		}
		notices = append(notices, notify.Notice{
			AccountIDs: recipients, Title: titleRealizationWaiting, Message: fmt.Sprintf(messageRealizationWaiting, o.Reference), Link: realizationLink + row.ID,
		})
	}
	return notify.InsertMany(ctx, tx, notices)
}
