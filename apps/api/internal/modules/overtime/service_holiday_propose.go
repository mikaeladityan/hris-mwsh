package overtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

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
//
// The roster source reads the day before the target first. A shift that was still running at the last run is left then
// (insertRosterRecords) and is proposed here once it has ended (tobo-r1-s24-F3).
func (j *jobService) proposeHoliday(ctx context.Context, target time.Time) (HolidayResult, error) {
	var res HolidayResult
	if target.IsZero() {
		target = localDate(j.now(), j.zone).AddDate(0, 0, -1)
	} else {
		target = localDate(target, time.UTC)
	}
	if j.roster != nil {
		// Both dates are validated before the first write: a missing value of the second date must not leave the first date
		// written (BR12, tobo-r2-r2-s10-F3).
		dates := []time.Time{target.AddDate(0, 0, -1), target}
		pcts := make([]holidayPercents, len(dates))
		for n, date := range dates {
			pct, err := j.holidayPercents(ctx, date)
			if err != nil {
				return res, err
			}
			pcts[n] = pct
		}
		for n, date := range dates {
			if err := j.proposeRosterSource(ctx, date, pcts[n], &res); err != nil {
				return res, err
			}
		}
	}
	skipped, err := j.proposeOrderSource(ctx, &res)
	res.Skipped = skipped
	return res, err
}

// errHolidayLockLost is the run that did not get the cluster lock for a page of a roster date. The job returns it, so River
// retries the run. The target date is in the job args, so the retry reads the same dates, also after midnight. The unique
// insert makes the pages that were done a no-op. The run that holds the lock can be a run of another date, so the run never
// leaves a roster date to it (tobo-r2-r2-s10-F2).
var errHolidayLockLost = errors.New("overtime: another run holds the holiday propose lock; the run is retried")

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
func (j *jobService) proposeRosterSource(ctx context.Context, date time.Time, pct holidayPercents, res *HolidayResult) error {
	after := ""
	for {
		var next string
		var created int
		locked, err := j.lockedBatch(ctx, func(tx pgx.Tx) error {
			days, cursor, err := j.roster.HolidayWorkDays(ctx, tx, date, after, jobBatchSize)
			if err != nil {
				return err
			}
			next = cursor
			created, err = j.insertRosterRecords(ctx, tx, date, days, pct)
			return err
		})
		if err != nil {
			return err
		}
		if !locked {
			return errHolidayLockLost
		}
		res.Created += created // counted after the commit of the batch (tobo-r1-s24-F7)
		if next == "" {
			return nil
		}
		after = next
	}
}

// insertRosterRecords writes the ROSTER records of one page in one statement. It asks attendance once for every date that
// the windows of every employee touch (rosterPairDates): a pair is stored under the local date of its Clock In. A day whose
// last window has not ended yet is left: the pairs are not complete, and a record that exists is never recomputed. The run
// of the next day reads the date again and proposes it then (tobo-r1-s24-F3).
func (j *jobService) insertRosterRecords(ctx context.Context, tx pgx.Tx, date time.Time, days []HolidayWorkDay, pct holidayPercents) (int, error) {
	now := j.now()
	var pairs []attendanceports.EmployeeDate
	var proposed []HolidayWorkDay
	datesOf := make(map[string][]time.Time, len(days))
	for _, d := range days {
		if windowsMinutes(d.Windows) <= 0 { // no planned window: nothing to measure against, so no proposal
			continue
		}
		if windowsEnd(d.Windows).After(now) {
			continue
		}
		zone := d.Zone
		if zone == nil {
			zone = j.zone
		}
		dates := rosterPairDates(d.Windows, date, zone)
		datesOf[d.EmployeeID] = dates
		proposed = append(proposed, d)
		for _, dt := range dates {
			pairs = append(pairs, attendanceports.NewEmployeeDate(d.EmployeeID, dt))
		}
	}
	if len(proposed) == 0 {
		return 0, nil
	}
	punches, err := j.punches.EffectivePunches(ctx, tx, pairs)
	if err != nil {
		return 0, fmt.Errorf("overtime: read effective punches: %w", err)
	}
	batch := store.InsertHolidayWorkBatchParams{Source: sourceRoster, Now: pgTime(now)}
	for _, d := range proposed {
		var worked []attendanceports.WorkedInterval
		for _, dt := range datesOf[d.EmployeeID] {
			worked = append(worked, punches[attendanceports.NewEmployeeDate(d.EmployeeID, dt)]...)
		}
		reference := windowsMinutes(d.Windows)
		minutes := clampWorked(workedInWindows(d.Windows, worked))
		batch.EmployeeIds = append(batch.EmployeeIds, d.EmployeeID)
		batch.WorkDates = append(batch.WorkDates, pgDate(date))
		batch.ReferenceMinutes = append(batch.ReferenceMinutes, int32(reference)) //nolint:gosec // bounded by a day
		batch.WorkedMinutes = append(batch.WorkedMinutes, int32(minutes))         //nolint:gosec // clamped
		batch.ProposedUnits = append(batch.ProposedUnits, holidayUnits(minutes, reference, pct.full, pct.half))
	}
	// A record that exists for the date is not returned: one credit per employee and date (BR11).
	made, err := store.New(tx).InsertHolidayWorkBatch(ctx, batch)
	if err != nil {
		return 0, fmt.Errorf("overtime: insert holiday work: %w", err)
	}
	ids := make([]string, len(made))
	for n, m := range made {
		ids[n] = m.EmployeeID
	}
	return len(made), j.notifyHolidayWork(ctx, tx, ids)
}

// proposeOrderSource walks the realizations of ACTIVE rest-day COMP_LEAVE orders that no record counts yet (source b).
//
// The scan walks the groups with a cursor on (work date, employee). A page whose groups the roster source owns writes
// nothing, and the next page is still read (tobo-r2-r2-s10-F1).
func (j *jobService) proposeOrderSource(ctx context.Context, res *HolidayResult) (skipped bool, err error) {
	first := true
	cursor := orderCursor{date: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)}
	for {
		var rows, created, recomputed int
		locked, err := j.lockedBatch(ctx, func(tx pgx.Tx) error {
			var err error
			cursor, rows, created, recomputed, err = j.orderBatch(ctx, tx, cursor)
			return err
		})
		if err != nil {
			return false, err
		}
		if !locked {
			return first, nil // the first batch means the run did nothing; a later one means another run took over
		}
		first = false
		res.Created += created // counted after the commit of the batch (tobo-r1-s24-F7)
		res.Recomputed += recomputed
		if rows < j.orderPageSize() {
			return false, nil
		}
	}
}

// orderCursor is the last group that a page of the order source read, in (work date, employee) order.
type orderCursor struct {
	date       time.Time
	employeeID string
}

// orderLinks collects the link rows of one batch, so that one statement writes them (D09).
type orderLinks struct {
	recordIDs, orderIDs, employeeIDs []string
	dates                            []pgtype.Date
}

func (l *orderLinks) add(recordID string, g store.OrderHolidayCandidatesRow, orderIDs []string) {
	for _, id := range orderIDs {
		l.recordIDs = append(l.recordIDs, recordID)
		l.orderIDs = append(l.orderIDs, id)
		l.employeeIDs = append(l.employeeIDs, g.EmployeeID)
		l.dates = append(l.dates, g.WorkDate)
	}
}

// orderBatch writes one batch of the order source. rows is the number of groups that the query returned. The percents of a
// group are those of its own work date, not of the date of the run (BR12, tobo-r1-s24-F1).
func (j *jobService) orderBatch(ctx context.Context, tx pgx.Tx, cur orderCursor) (next orderCursor, rows, created, recomputed int, err error) {
	q := store.New(tx)
	groups, err := q.OrderHolidayCandidates(ctx, store.OrderHolidayCandidatesParams{
		AfterDate: pgDate(cur.date), AfterEmployeeID: cur.employeeID, BatchSize: int32(j.orderPageSize()), //nolint:gosec // a small constant
	})
	if err != nil {
		return cur, 0, 0, 0, fmt.Errorf("overtime: read holiday order candidates: %w", err)
	}
	next = cur
	if len(groups) > 0 {
		last := groups[len(groups)-1]
		next = orderCursor{date: last.WorkDate.Time, employeeID: last.EmployeeID}
	}
	pcts := map[time.Time]holidayPercents{}
	pctOf := func(g store.OrderHolidayCandidatesRow) (holidayPercents, error) {
		date := g.WorkDate.Time
		if p, ok := pcts[date]; ok {
			return p, nil
		}
		p, err := j.holidayPercents(ctx, date)
		if err != nil {
			return holidayPercents{}, err
		}
		pcts[date] = p
		return p, nil
	}

	var fresh, existing []store.OrderHolidayCandidatesRow
	var links orderLinks
	for _, g := range groups {
		if g.HolidayWorkID.Valid {
			existing = append(existing, g)
		} else {
			fresh = append(fresh, g)
		}
	}
	if recomputed, err = j.applyExistingOrderGroups(ctx, q, existing, pctOf, &links); err != nil {
		return next, len(groups), 0, 0, err
	}
	if fresh, err = j.withoutRosterClaim(ctx, tx, fresh); err != nil {
		return next, len(groups), 0, 0, err
	}
	made, err := j.insertOrderRecords(ctx, q, fresh, pctOf, &links)
	if err != nil {
		return next, len(groups), 0, 0, err
	}
	if len(links.orderIDs) > 0 {
		if err := q.InsertHolidayWorkLinks(ctx, store.InsertHolidayWorkLinksParams{
			HolidayWorkIds: links.recordIDs, OrderIds: links.orderIDs, EmployeeIds: links.employeeIDs, WorkDates: links.dates,
		}); err != nil {
			return next, len(groups), 0, 0, fmt.Errorf("overtime: link holiday work orders: %w", err)
		}
	}
	return next, len(groups), len(made), recomputed, j.notifyHolidayWork(ctx, tx, made)
}

// withoutRosterClaim drops the groups that the roster source owns: a roster work day on a calendar OFF date for the same
// employee and date. The roster source makes that record, so the order source must not make an ORDER record first and
// keep the order basis for the date (tobo-r1-s24-F5, flow.md section 6 rule 4).
func (j *jobService) withoutRosterClaim(ctx context.Context, tx pgx.Tx, groups []store.OrderHolidayCandidatesRow) ([]store.OrderHolidayCandidatesRow, error) {
	if j.roster == nil || len(groups) == 0 {
		return groups, nil
	}
	byDate := map[time.Time][]string{}
	for _, g := range groups {
		byDate[g.WorkDate.Time] = append(byDate[g.WorkDate.Time], g.EmployeeID)
	}
	claimed := map[string]bool{}
	for date, ids := range byDate {
		owned, err := j.roster.HolidayWorkAmong(ctx, tx, date, ids)
		if err != nil {
			return nil, fmt.Errorf("overtime: read the roster claim: %w", err)
		}
		for _, id := range owned {
			claimed[id+"|"+date.Format(time.DateOnly)] = true
		}
	}
	var out []store.OrderHolidayCandidatesRow
	for _, g := range groups {
		if !claimed[g.EmployeeID+"|"+g.WorkDate.Time.Format(time.DateOnly)] {
			out = append(out, g)
		}
	}
	return out, nil
}

// insertOrderRecords writes the new ORDER records of a batch in one statement and collects their links. A group whose
// record another run made first is not returned and gets no link. It returns the employees of the new records.
func (j *jobService) insertOrderRecords(ctx context.Context, q *store.Queries, groups []store.OrderHolidayCandidatesRow,
	pctOf func(store.OrderHolidayCandidatesRow) (holidayPercents, error), links *orderLinks) ([]string, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	batch := store.InsertHolidayWorkBatchParams{Source: sourceOrder, Now: pgTime(j.now())}
	groupOf := make(map[string]store.OrderHolidayCandidatesRow, len(groups))
	for _, g := range groups {
		pct, err := pctOf(g)
		if err != nil {
			return nil, err
		}
		worked := clampWorked(int(g.WorkedMinutes))
		batch.EmployeeIds = append(batch.EmployeeIds, g.EmployeeID)
		batch.WorkDates = append(batch.WorkDates, g.WorkDate)
		batch.ReferenceMinutes = append(batch.ReferenceMinutes, g.ReferenceMinutes)
		batch.WorkedMinutes = append(batch.WorkedMinutes, int32(worked)) //nolint:gosec // clamped
		batch.ProposedUnits = append(batch.ProposedUnits, holidayUnits(worked, int(g.ReferenceMinutes), pct.full, pct.half))
		groupOf[g.EmployeeID+"|"+g.WorkDate.Time.Format(time.DateOnly)] = g
	}
	rows, err := q.InsertHolidayWorkBatch(ctx, batch)
	if err != nil {
		return nil, fmt.Errorf("overtime: insert holiday work: %w", err)
	}
	made := make([]string, 0, len(rows))
	for _, r := range rows {
		g := groupOf[r.EmployeeID+"|"+r.WorkDate.Time.Format(time.DateOnly)]
		links.add(r.ID, g, g.OrderIds)
		made = append(made, r.EmployeeID)
	}
	return made, nil
}

// applyExistingOrderGroups links and recomputes the PROPOSED ORDER records that the groups belong to, in three statements
// for the whole batch (D09, tobo-r2-r2-s11-F1). The record rows lock first, in id order (flow.md section 6 rule 6), and the
// source and status are read after the lock. A group whose record is no longer a PROPOSED ORDER record is left alone. The
// missing links go to links: the caller writes them in one statement. It returns the number of groups that changed.
func (j *jobService) applyExistingOrderGroups(ctx context.Context, q *store.Queries, groups []store.OrderHolidayCandidatesRow,
	pctOf func(store.OrderHolidayCandidatesRow) (holidayPercents, error), links *orderLinks) (recomputed int, err error) {
	if len(groups) == 0 {
		return 0, nil
	}
	// The percents come first: a missing Settings value fails the batch before the first lock (fail closed).
	pcts := make([]holidayPercents, len(groups))
	ids := make([]string, len(groups))
	for n, g := range groups {
		if pcts[n], err = pctOf(g); err != nil {
			return 0, err
		}
		ids[n] = g.HolidayWorkID.String
	}
	locked, err := q.LockHolidayWorkBatch(ctx, ids)
	if err != nil {
		return 0, fmt.Errorf("overtime: lock holiday work: %w", err)
	}
	proposed := make(map[string]bool, len(locked))
	var eligible []string
	for _, rec := range locked {
		if rec.Source == sourceOrder && rec.Status == "PROPOSED" { // a ROSTER record is never recomputed, a decided record is final
			proposed[rec.ID] = true
			eligible = append(eligible, rec.ID)
		}
	}
	if len(eligible) == 0 {
		return 0, nil
	}
	linked, err := q.ListHolidayWorkLinksBatch(ctx, eligible)
	if err != nil {
		return 0, fmt.Errorf("overtime: list holiday work orders: %w", err)
	}
	have := make(map[string]bool, len(linked))
	for _, l := range linked {
		have[l.HolidayWorkID+"|"+l.OrderID] = true
	}
	batch := store.RecomputeHolidayWorkBatchParams{Now: pgTime(j.now())}
	hasMissing := map[string]bool{}
	for n, g := range groups {
		id := g.HolidayWorkID.String
		if !proposed[id] {
			continue
		}
		var missing []string
		for _, orderID := range g.OrderIds {
			if !have[id+"|"+orderID] {
				missing = append(missing, orderID)
			}
		}
		links.add(id, g, missing)
		hasMissing[id] = len(missing) > 0
		worked := clampWorked(int(g.WorkedMinutes))
		batch.Ids = append(batch.Ids, id)
		batch.ReferenceMinutes = append(batch.ReferenceMinutes, g.ReferenceMinutes)
		batch.WorkedMinutes = append(batch.WorkedMinutes, int32(worked)) //nolint:gosec // clamped
		batch.ProposedUnits = append(batch.ProposedUnits, holidayUnits(worked, int(g.ReferenceMinutes), pcts[n].full, pcts[n].half))
	}
	changed, err := q.RecomputeHolidayWorkBatch(ctx, batch)
	if err != nil {
		return 0, fmt.Errorf("overtime: recompute holiday work: %w", err)
	}
	for _, id := range changed {
		hasMissing[id] = true
	}
	for _, yes := range hasMissing {
		if yes {
			recomputed++
		}
	}
	return recomputed, nil
}

// notifyHolidayWork tells the holders of overtime:holiday-work:validate in the company of each employee that records wait
// (BR17). It reads the companies of the employees in one query (D09) and writes one notice for each company and batch, in
// the transaction of the records (J02).
func (j *jobService) notifyHolidayWork(ctx context.Context, tx pgx.Tx, employeeIDs []string) error {
	if len(employeeIDs) == 0 {
		return nil
	}
	rows, err := store.New(tx).EmployeeCompanies(ctx, employeeIDs)
	if err != nil {
		return fmt.Errorf("overtime: read the companies of the records: %w", err)
	}
	companyOf := make(map[string]string, len(rows))
	for _, r := range rows {
		companyOf[r.EmployeeID] = r.CompanyID
	}
	counts := map[string]int{}
	var order []string
	for _, id := range employeeIDs {
		company, found := companyOf[id]
		if !found {
			continue
		}
		if counts[company] == 0 {
			order = append(order, company)
		}
		counts[company]++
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
