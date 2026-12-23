package schedule

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	codeRangeTooLong  = "RANGE_TOO_LONG"
	codeCycleInactive = "CYCLE_INACTIVE"
)

// fillRow is one stored or wanted entry of an employee on a date (BR62: one row for each period).
type fillRow struct {
	period    int
	dayOff    bool
	shiftCode string
	mode      string
	area      string
}

// text is the canonical text of checkAttendance and cellsOfRows, so two equal texts mean an unchanged row (BR34).
func (r fillRow) text() string {
	return fmt.Sprintf("%d|%t|%s|%s|%s", r.period, r.dayOff, r.shiftCode, r.mode, r.area)
}

func rowsText(rows []fillRow) string {
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		parts = append(parts, r.text())
	}
	return cellValue(parts)
}

func fillRowOf(e store.ListRosterEntriesRow) fillRow {
	return fillRow{period: int(e.PeriodNo), dayOff: e.IsDayOff, shiftCode: e.ShiftCode.String, mode: e.WorkMode, area: e.WfaAreaID.String}
}

// valueSpec is the value of the value source of a bulk fill (BR36, BR37, BR46).
type valueSpec struct {
	kind   contract.ScheduleCellKind
	period int
	row    fillRow
}

// apply returns the rows of a date after the value is written. A day off and "Ikut pola" clear every period of the
// date; a shift and a work place write one period and keep the others (BR62). A stored day off gives way to them.
func (v valueSpec) apply(before []fillRow) []fillRow {
	switch v.kind {
	case contract.ScheduleCellKindDAYOFF:
		return []fillRow{{period: firstPeriod, dayOff: true}}
	case contract.ScheduleCellKindFOLLOWPATTERN:
		return nil
	}
	out := []fillRow{v.row}
	for _, r := range before {
		if !r.dayOff && r.period != v.period {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b fillRow) int { return a.period - b.period })
	return out
}

// cycleSlot is the key of a Siklus cell.
type cycleSlot struct {
	employee string
	dayNo    int
}

// cycleSource is a Siklus as the source of a fill (BR53).
type cycleSource struct {
	id, name string
	weeks    int
	anchor   time.Time
	cells    map[cycleSlot][]fillRow
}

// fillSource is the source of a bulk fill: the value source or the Siklus source (BR36, BR53).
type fillSource struct {
	employees []string
	weekdays  map[int]bool
	value     *valueSpec
	cycle     *cycleSource
}

// fillCell is the plan of one employee on one date.
type fillCell struct {
	employee string
	day      time.Time
	before   []fillRow
	after    []fillRow
	changed  bool
}

// periodPlan is the plan of one roster period of the range.
type periodPlan struct {
	start, end   time.Time
	headID       string
	status       string
	openRevision bool
	hasChain     bool
	writable     bool
	versionID    string
	shifts       map[string]store.ListShiftsRow
	scope        []string
	versions     map[string]string
	cells        []*fillCell
	rosterID     string
}

// fillPlan is the plan of a whole bulk fill. skipped holds every cell that the fill did not write, with its reason.
type fillPlan struct {
	cycleName string
	periods   []*periodPlan
	skipped   []contract.ScheduleBulkSkippedCell
	pairs     []contract.ScheduleScopePeriodVersion
}

func (p *fillPlan) count(reason contract.ScheduleBulkSkipReason) int {
	n := 0
	for _, c := range p.skipped {
		if c.Reason == reason {
			n++
		}
	}
	return n
}

// fillRequest is what the planning needs from the request.
type fillRequest struct {
	loc store.GetLocationRow
	in  contract.RequestScheduleBulkFill
	// load reads the source after the locks (the Siklus changes under its row lock).
	load func(ctx context.Context, d store.DBTX, lock bool) (fillSource, error)
	src  fillSource
	lock bool
}

// presence is the board answer for one employee and period.
type presence struct {
	status  string
	onBoard bool
}

// planFill builds the plan of a bulk fill. With lock it runs in the transaction of the real request and takes the
// company lock, the chain locks in ascending order, and the employee locks (lock order of data.md → Locks; the
// idempotency lock came first). A dry run reads without a lock.
func (s *Service) planFill(ctx context.Context, d store.DBTX, f fillRequest) (*fillPlan, error) {
	q := store.New(d)
	plan := &fillPlan{}
	// The source loads inside this function, after the locks.
	loadSource := func() error {
		src, err := f.load(ctx, d, f.lock)
		f.src = src
		if src.cycle != nil {
			plan.cycleName = src.cycle.name
		}
		return err
	}
	from, until := dayOf(f.in.FromPeriodStart.Time), dayOf(f.in.UntilDate.Time)
	if until.Before(from) {
		return nil, invalid("until_date", "Tanggal akhir tidak boleh sebelum periode awal")
	}
	limit, err := s.settingInt(ctx, d, plannedwork.KeyRosterBulkMaxPeriods, f.loc.CompanyID, f.loc.ID, from)
	if err != nil {
		return nil, err
	}
	for start := from; !start.After(until); {
		if len(plan.periods) >= limit {
			return nil, unprocessable(fmt.Sprintf("Rentang melebihi batas %d periode", limit), codeRangeTooLong,
				[]issue{{Field: "until_date", Message: "Rentang periode melebihi batas pengaturan"}})
		}
		days, err := s.rosterPeriod(ctx, d, f.loc.CompanyID, f.loc.ID, start)
		if err != nil {
			return nil, err
		}
		end := start.AddDate(0, 0, days-1)
		plan.periods = append(plan.periods, &periodPlan{start: start, end: end})
		start = end.AddDate(0, 0, 1)
	}
	if f.lock {
		// Lock step 2: the company lock; step 3: the chain locks in ascending period start.
		if err := q.TakeCompanyEntriesLock(ctx, f.loc.CompanyID); err != nil {
			return nil, fmt.Errorf("take company lock: %w", err)
		}
		for _, p := range plan.periods {
			if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: f.loc.ID, PeriodStart: pgDate(p.start)}); err != nil {
				return nil, fmt.Errorf("take chain lock: %w", err)
			}
		}
	}
	if err := loadSource(); err != nil {
		return nil, err
	}
	if err := s.readChains(ctx, q, f, plan); err != nil {
		return nil, err
	}
	present, err := s.readPresence(ctx, q, f, plan)
	if err != nil {
		return nil, err
	}
	if f.src.cycle == nil {
		// BR36 (answer d4): one employee outside the board list of the shown period refuses the whole request.
		for _, id := range f.src.employees {
			if !present[plan.periods[0].start][id].onBoard {
				return nil, unprocessable("Pegawai tidak ada di papan jadwal", codeEmployeeNotOnBoard, []issue{{Field: "employee_ids", Message: id}})
			}
		}
	}
	offDays := map[time.Time]bool{}
	for _, p := range plan.periods {
		if !p.writable {
			continue
		}
		if err := s.planPeriod(ctx, q, d, f, plan, p, present, offDays); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// readChains reads the chain of each period and decides whether the period is written: a chain with no revision, or
// with a DRAFT revision only, is written. Any other chain is skipped and listed (BR36, AC84).
func (s *Service) readChains(ctx context.Context, q *store.Queries, f fillRequest, plan *fillPlan) error {
	last := plan.periods[len(plan.periods)-1]
	rows, err := q.ListChainRows(ctx, store.ListChainRowsParams{
		LocationID: f.loc.ID, FromStart: pgDate(plan.periods[0].start), UntilStart: pgDate(last.start),
	})
	if err != nil {
		return fmt.Errorf("list chains: %w", err)
	}
	byStart := map[time.Time][]store.ListChainRowsRow{}
	for _, r := range rows {
		byStart[r.PeriodStart.Time] = append(byStart[r.PeriodStart.Time], r)
	}
	for _, p := range plan.periods {
		chain := byStart[p.start]
		p.hasChain = len(chain) > 0
		p.writable = len(chain) == 0 || (len(chain) == 1 && chain[0].Status == statusDraft)
		if p.hasChain {
			p.headID, p.status = chain[0].ID, chain[0].Status
			p.versionID = chain[0].PatternVersionID.String
		}
		for _, r := range chain {
			if r.RevisionNo > 1 && (r.Status == statusDraft || r.Status == "SUBMITTED" || r.Status == "APPROVED") {
				p.openRevision = true
			}
		}
		if p.writable && !p.hasChain {
			p.versionID, err = s.shiftVersionAt(ctx, q, f.loc, p.start)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func openapiDate(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

// shiftVersionAt is the SHIFT version that a new roster of the period binds to (BR11); none gives an empty text.
func (s *Service) shiftVersionAt(ctx context.Context, q *store.Queries, loc store.GetLocationRow, start time.Time) (string, error) {
	id, err := q.ShiftVersionForLocation(ctx, store.ShiftVersionForLocationParams{OnDate: pgDate(start), CompanyID: loc.CompanyID, LocationID: loc.ID})
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find shift version: %w", err)
	}
	return id, nil
}

// readPresence reads, in one query, the status and the board presence of every candidate employee in every period.
func (s *Service) readPresence(ctx context.Context, q *store.Queries, f fillRequest, plan *fillPlan) (map[time.Time]map[string]presence, error) {
	out := map[time.Time]map[string]presence{}
	if len(f.src.employees) == 0 {
		return out, nil
	}
	starts, ends, heads := make([]pgtype.Date, 0, len(plan.periods)), make([]pgtype.Date, 0, len(plan.periods)), make([]string, 0, len(plan.periods))
	for _, p := range plan.periods {
		starts, ends, heads = append(starts, pgDate(p.start)), append(ends, pgDate(p.end)), append(heads, p.headID)
	}
	rows, err := q.ListBoardPresence(ctx, store.ListBoardPresenceParams{
		LocationID: f.loc.ID, CompanyID: f.loc.CompanyID, Starts: starts, Ends: ends, RosterIds: heads, EmployeeIds: f.src.employees,
	})
	if err != nil {
		return nil, fmt.Errorf("list board presence: %w", err)
	}
	for _, r := range rows {
		if out[r.PeriodStart.Time] == nil {
			out[r.PeriodStart.Time] = map[string]presence{}
		}
		out[r.PeriodStart.Time][r.EmployeeID] = presence{status: r.Status, onBoard: r.OnBoard}
	}
	return out, nil
}

// planPeriod plans the cells of one writable period.
func (s *Service) planPeriod(ctx context.Context, q *store.Queries, d store.DBTX, f fillRequest, plan *fillPlan, p *periodPlan,
	present map[time.Time]map[string]presence, offDays map[time.Time]bool) error {
	p.shifts = map[string]store.ListShiftsRow{}
	if p.versionID != "" {
		shifts, err := q.ListShifts(ctx, p.versionID)
		if err != nil {
			return fmt.Errorf("list shifts: %w", err)
		}
		for _, sh := range shifts {
			p.shifts[sh.Code] = sh
		}
	}
	stored := map[string][]store.ListRosterEntriesRow{}
	if p.hasChain {
		rows, err := q.ListRosterEntries(ctx, p.headID)
		if err != nil {
			return fmt.Errorf("list entries: %w", err)
		}
		for _, r := range rows {
			stored[r.EmployeeID] = append(stored[r.EmployeeID], r)
		}
	}
	for _, id := range f.src.employees {
		pres := present[p.start][id]
		switch {
		case !pres.onBoard:
			plan.skip(p.start, id, nil, contract.ScheduleBulkSkipReasonNOTONBOARD)
		case pres.status != "ACTIVE":
			plan.skip(p.start, id, nil, contract.ScheduleBulkSkipReasonNOTACTIVE)
		default:
			p.scope = append(p.scope, id)
		}
	}
	slices.Sort(p.scope)
	if p.hasChain {
		p.rosterID = p.headID
		vers, err := employeeVersions(ctx, q, p.headID, p.scope)
		if err != nil {
			return err
		}
		p.versions = vers
	} else {
		p.versions = map[string]string{}
		for _, id := range p.scope {
			p.versions[id] = emptyVersion()
		}
	}
	for _, id := range p.scope {
		plan.pairs = append(plan.pairs, contract.ScheduleScopePeriodVersion{PeriodStart: openapiDate(p.start), EmployeeId: id, Version: p.versions[id]})
	}
	for _, id := range p.scope {
		byDay := map[time.Time][]fillRow{}
		for _, r := range stored[id] {
			byDay[r.WorkDate.Time] = append(byDay[r.WorkDate.Time], fillRowOf(r))
		}
		for day := p.start; !day.After(p.end); day = day.AddDate(0, 0, 1) {
			cell, skip, err := s.planCell(ctx, d, f, p, id, day, byDay[day], offDays)
			if err != nil {
				return err
			}
			if skip != "" {
				plan.skip(p.start, id, &day, skip)
				continue
			}
			if cell != nil {
				p.cells = append(p.cells, cell)
			}
		}
	}
	return nil
}

func (p *fillPlan) skip(period time.Time, employee string, day *time.Time, reason contract.ScheduleBulkSkipReason) {
	c := contract.ScheduleBulkSkippedCell{PeriodStart: openapiDate(period), EmployeeId: employee, Reason: reason}
	if day != nil {
		c.WorkDate = ptr(openapiDate(*day))
	}
	p.skipped = append(p.skipped, c)
}

// planCell plans one employee on one date. It returns a nil cell when the date is outside the source or unchanged, and a
// skip reason when the cell must not be written.
func (s *Service) planCell(ctx context.Context, d store.DBTX, f fillRequest, p *periodPlan, employee string, day time.Time,
	before []fillRow, offDays map[time.Time]bool) (*fillCell, contract.ScheduleBulkSkipReason, error) {
	var after []fillRow
	if f.src.cycle == nil {
		if !f.src.weekdays[isoWeekday(day)] {
			return nil, "", nil
		}
		after = f.src.value.apply(before)
	} else {
		cells, has := f.src.cycle.cells[cycleSlot{employee, cycleDayNo(f.src.cycle.anchor, day, f.src.cycle.weeks)}]
		if has {
			off, err := s.calendarOff(ctx, d, f.loc, day, offDays)
			if err != nil {
				return nil, "", err
			}
			if off {
				return nil, contract.ScheduleBulkSkipReasonCALENDAROFF, nil
			}
		}
		after = cells
	}
	if rowsText(before) == rowsText(after) {
		return nil, "", nil
	}
	items := make([]periodItem, 0, len(after))
	for _, r := range after {
		item := periodItem{period: r.period, field: "cells", dayOff: r.dayOff}
		if r.shiftCode != "" {
			sh, ok := p.shifts[r.shiftCode]
			if !ok {
				return nil, contract.ScheduleBulkSkipReasonSHIFTNOTINVERSION, nil
			}
			item.window = shiftWindowOf(sh)
		}
		items = append(items, item)
	}
	if err := checkPeriods(items); err != nil {
		return nil, "", err
	}
	return &fillCell{employee: employee, day: day, before: before, after: after, changed: true}, "", nil
}

// calendarOff answers whether a calendar entry OFF covers the date at the location (BR53, UX2-Q1). One port call for
// each date of the range.
func (s *Service) calendarOff(ctx context.Context, d store.DBTX, loc store.GetLocationRow, day time.Time, cache map[time.Time]bool) (bool, error) {
	if off, ok := cache[day]; ok {
		return off, nil
	}
	entries, err := s.calendar.DayEntries(ctx, d, loc.CompanyID, loc.ID, day)
	if err != nil {
		return false, fmt.Errorf("calendar port: %w", err)
	}
	off := false
	for _, e := range entries {
		off = off || e.Effect == plannedwork.CalendarOff
	}
	cache[day] = off
	return off, nil
}

// checkVersions compares the version pairs of the request with the stored ones (BR60). A pair that the request lacks
// answers 422; a stale pair answers 409 STALE_SCOPE with the pairs.
func checkVersions(plan *fillPlan, sent *[]contract.ScheduleScopePeriodVersion) error {
	have := map[string]string{}
	if sent != nil {
		for _, v := range *sent {
			have[pairKey(v.PeriodStart.Time, v.EmployeeId)] = v.Version
		}
	}
	var stale []issue
	for _, want := range plan.pairs {
		got, ok := have[pairKey(want.PeriodStart.Time, want.EmployeeId)]
		if !ok {
			return invalid("scope_versions", "Versi baris pegawai untuk setiap periode dan pegawai wajib dikirim")
		}
		if got != want.Version {
			stale = append(stale, issue{Field: "scope_versions", Message: want.PeriodStart.Format(time.DateOnly) + " " + want.EmployeeId})
		}
	}
	if len(stale) > 0 {
		return httpx.Conflict("Baris pegawai telah diubah; ulangi pratinjau", codeStaleScope, stale)
	}
	return nil
}

func pairKey(period time.Time, employee string) string {
	return period.Format(time.DateOnly) + "|" + employee
}

// skipAttendance asks the attendance port about the changed cells of every written period and drops the cells that
// have attendance (BR34, AC76). With lock it takes the exclusive employee locks first (S2, T80).
func (s *Service) skipAttendance(ctx context.Context, d store.DBTX, plan *fillPlan, lock bool) error {
	var changed []plannedwork.EmployeeDate
	for _, p := range plan.periods {
		for _, c := range p.cells {
			changed = append(changed, plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day})
		}
	}
	have, err := s.attendanceOf(ctx, d, changed, lock)
	if err != nil {
		return err
	}
	for _, p := range plan.periods {
		kept := p.cells[:0]
		for _, c := range p.cells {
			if have[plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day}] {
				day := c.day
				plan.skip(p.start, c.employee, &day, contract.ScheduleBulkSkipReasonATTENDANCEEXISTS)
				continue
			}
			kept = append(kept, c)
		}
		p.cells = kept
	}
	return nil
}

// entriesOf is the whole entry set of the employees in scope after the fill: the planned rows of a changed cell and the
// stored rows of every other cell. checkEntries validates it and the write replaces the scope with it.
func (p *periodPlan) entriesOf(stored []store.ListRosterEntriesRow) []contract.ScheduleEntryInput {
	changed := map[cell][]fillRow{}
	for _, c := range p.cells {
		changed[cell{c.employee, c.day}] = c.after
	}
	var out []contract.ScheduleEntryInput
	add := func(employee string, day time.Time, r fillRow) {
		e := contract.ScheduleEntryInput{EmployeeId: employee, WorkDate: openapiDate(day), PeriodNo: ptr(r.period)}
		switch {
		case r.shiftCode != "":
			e.ShiftCode = ptr(r.shiftCode)
		case r.mode != "":
			e.WorkMode = ptr(contract.ScheduleWorkMode(r.mode))
			if r.area != "" {
				e.WfaAreaId = ptr(r.area)
			}
		}
		out = append(out, e)
	}
	for _, r := range stored {
		if !slices.Contains(p.scope, r.EmployeeID) {
			continue
		}
		if _, ok := changed[cell{r.EmployeeID, r.WorkDate.Time}]; ok {
			continue
		}
		add(r.EmployeeID, r.WorkDate.Time, fillRowOf(r))
	}
	keys := make([]cell, 0, len(changed))
	for k := range changed {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].employee != keys[j].employee {
			return keys[i].employee < keys[j].employee
		}
		return keys[i].day.Before(keys[j].day)
	})
	for _, k := range keys {
		for _, r := range changed[k] {
			add(k.employee, k.day, r)
		}
	}
	return out
}
