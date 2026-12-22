package plannedwork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Reader answers "what is planned for this employee on this date" (BR4 to BR10, BR19). It reads only, takes
// no lock, and holds no business value: every hour comes from a row and every limit from Settings (BR20).
// Several goroutines may share it.
type Reader struct {
	placements placement.Source
	settings   *settings.Reader
	calendar   Calendar
}

// Option configures a Reader.
type Option func(*Reader)

// WithSettings gives the reader the Settings reader. A half day (BR10) and the work arrangement mapping (BR48)
// need it. Without it the reader answers no arrangement layer.
func WithSettings(s *settings.Reader) Option { return func(r *Reader) { r.settings = s } }

// WithCalendar replaces the default calendar port, which answers "none" (plan N6).
func WithCalendar(c Calendar) Option { return func(r *Reader) { r.calendar = c } }

// NewReader returns a Reader.
func NewReader(opts ...Option) *Reader {
	r := &Reader{calendar: NoCalendar{}}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// ResolveWork returns the planned work of the employee on the local date (BR19). The caller passes a pool or a
// transaction and owns it. The date is read as a calendar date: its clock and zone are ignored.
//
// The order is: the employment period (BR39); the roster entries that readers may use (BR5, BR33); else the pattern
// of the nearest level (BR4) at the week of its cycle (BR61); a SHIFT pattern with no entry answers
// NO_ROSTER_ENTRY. A date holds up to three periods (BR62): the answer lists them in Occurrences and the fields
// of the first one. The calendar entries of the date then change a planned or day-off answer (BR8 to BR10). It
// never picks one of several matches: two entries of one period, or more than one assignment at the winning
// level, answer SCHEDULE_AMBIGUOUS (BR6).
func (r *Reader) ResolveWork(ctx context.Context, d DBTX, employeeID string, workDate time.Time) (Answer, error) {
	day := dateOf(workDate)
	where, found, err := r.placements.EffectivePlacement(ctx, d, employeeID, day)
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return Answer{}, ErrEmployeeNotFound
	}
	q := store.New(d)
	zone, zoneName, err := zoneOf(ctx, q, where.LocationID)
	if err != nil {
		return Answer{}, err
	}
	out := Answer{WorkDate: day, TimeZone: zoneName}

	outside, err := outsideEmployment(ctx, q, employeeID, day, zone)
	if err != nil {
		return Answer{}, err
	}
	if outside {
		return noMatch(out, ReasonOutsideEmployment), nil
	}

	in := calendarInput{subject: settings.Subject{
		EmployeeID: employeeID, CompanyID: where.CompanyID, LocationID: where.LocationID, DivisionID: where.DivisionID,
		PositionID: where.PositionID, EmployeeTypeID: where.EmployeeTypeID,
	}}
	occ, err := r.resolveBase(ctx, q, out, where, &in)
	if err != nil {
		return Answer{}, err
	}
	if occ[0].Status != StatusPlanned && occ[0].Status != StatusDayOff {
		return occ[0], nil
	}
	if occ[0].Status == StatusPlanned {
		if err := r.placeWork(ctx, d, q, where, in.subject, occ); err != nil {
			return Answer{}, err
		}
	}

	if in.days, err = r.calendar.DayEntries(ctx, d, where.CompanyID, where.LocationID, day); err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read calendar: %w", err)
	}
	if occ, err = r.applyCalendar(ctx, d, occ, in); err != nil {
		return Answer{}, err
	}
	if zoneName != "" {
		for i := range occ {
			occ[i].setInstants(zone, zoneName)
		}
	}
	return assemble(occ), nil
}

// assemble returns the first occurrence with the list of all of them (BR62). Only a PLANNED answer has a list.
func assemble(occ []Answer) Answer {
	first := occ[0]
	if first.Status != StatusPlanned {
		return first
	}
	first.Occurrences = slices.Clone(occ)
	return first
}

// patternDay is the pattern of an employee on one date: the version, the week of its cycle, and the period rows of
// the weekday (BR1, BR61, BR62). terminal is set when the pattern gave no usable day: no assignment, no version, a
// SHIFT pattern, or an ambiguous assignment.
type patternDay struct {
	terminal *Answer
	base     Answer
	periods  []store.ListPatternDayRow
	dayOff   bool
}

// period returns the working period row of the number, or nil.
func (p patternDay) period(no int) *store.ListPatternDayRow {
	for i := range p.periods {
		if int(p.periods[i].PeriodNo) == no && !p.periods[i].IsDayOff {
			return &p.periods[i]
		}
	}
	return nil
}

// resolvePattern resolves the pattern of the nearest level on the date (BR4) and reads the period rows of the
// weekday at the week of the cycle (BR61). It fills the substitute hours of in.
func (r *Reader) resolvePattern(ctx context.Context, q *store.Queries, out Answer, where settings.Placement, in *calendarInput) (patternDay, error) {
	pgDay := pgtype.Date{Time: out.WorkDate, Valid: true}
	assignments, err := q.ListCoveringAssignments(ctx, store.ListCoveringAssignmentsParams{
		DivisionID: where.DivisionID, CompanyID: where.CompanyID, WorkDate: pgDay, EmployeeID: in.subject.EmployeeID,
		EmployeeTypeID: where.EmployeeTypeID, PositionID: where.PositionID, LocationID: where.LocationID,
	})
	if err != nil {
		return patternDay{}, fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	winner, ambiguous := pickAssignment(assignments)
	switch {
	case ambiguous:
		a := out
		a.Status = StatusScheduleAmbiguous
		return patternDay{terminal: &a}, nil
	case winner == nil:
		a := noMatch(out, ReasonNoAssignment)
		return patternDay{terminal: &a}, nil
	}
	out.AssignmentID = winner.ID

	version, err := q.GetPatternVersionAt(ctx, store.GetPatternVersionAtParams{PatternID: winner.PatternID, WorkDate: pgDay})
	if errors.Is(err, pgx.ErrNoRows) {
		a := noMatch(out, ReasonNoPatternVersion)
		return patternDay{terminal: &a}, nil
	}
	if err != nil {
		return patternDay{}, fmt.Errorf("plannedwork: read pattern version: %w", err)
	}
	out.PatternVersionID = version.ID
	out.Kind = Kind(version.PatternType)
	in.substituteStart, in.substituteEnd = version.SubstituteStartLocal, version.SubstituteEndLocal

	if out.Kind == KindShift {
		// The roster entry step found none that readers may use (BR6, AC47).
		a := noMatch(out, ReasonNoRosterEntry)
		return patternDay{terminal: &a}, nil
	}
	week := cycleWeekOf(out.WorkDate, version.CycleAnchor.Time, int(version.CycleWeeks))
	out.CycleWeek = ptr(week)
	rows, err := q.ListPatternDay(ctx, store.ListPatternDayParams{
		VersionID: version.ID, WeekNo: int16(week), Weekday: isoWeekday(out.WorkDate),
	})
	if err != nil {
		return patternDay{}, fmt.Errorf("plannedwork: read weekday %d of version %s: %w", isoWeekday(out.WorkDate), version.ID, err)
	}
	if len(rows) == 0 {
		// A FIXED or FLEXIBLE version holds seven rows for each week (BR1, BR61), so a missing row is a broken record.
		return patternDay{}, fmt.Errorf("plannedwork: version %s has no row for week %d weekday %d", version.ID, week, isoWeekday(out.WorkDate))
	}
	return patternDay{base: out, periods: rows, dayOff: rows[0].IsDayOff}, nil
}

// PatternInfo is what the pattern of an employee says about one date, with no roster entry read (BR46, BR51). The
// roster findings use it to judge a work-mode entry of a DRAFT roster, which the reader does not read yet.
type PatternInfo struct {
	// Hours is true when a FIXED or FLEXIBLE pattern day with at least one working period answered.
	Hours bool
	// DayOff is true when that pattern day is a day off.
	DayOff bool
	// Periods is the number of working periods of the pattern day (BR62).
	Periods int
	// Arrangement is the work place that the Mode Kerja item maps to (ALWAYS_WFO or ALWAYS_WFA), and Scheduled is
	// true when the item maps to SCHEDULED (BR48).
	Arrangement WorkMode
	Scheduled   bool
}

// PatternInfoOf reads the pattern day and the arrangement mapping of an employee on a date. It reads only. A
// date with no assignment, no version, or a SHIFT pattern answers Hours false.
func (r *Reader) PatternInfoOf(ctx context.Context, d DBTX, employeeID string, workDate time.Time) (PatternInfo, error) {
	day := dateOf(workDate)
	where, found, err := r.placements.EffectivePlacement(ctx, d, employeeID, day)
	if err != nil {
		return PatternInfo{}, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return PatternInfo{}, ErrEmployeeNotFound
	}
	q := store.New(d)
	subject := settings.Subject{
		EmployeeID: employeeID, CompanyID: where.CompanyID, LocationID: where.LocationID, DivisionID: where.DivisionID,
		PositionID: where.PositionID, EmployeeTypeID: where.EmployeeTypeID,
	}
	var out PatternInfo
	_, mode, _, scheduled, err := r.arrangementOf(ctx, d, q, where, subject, day)
	if err != nil {
		return PatternInfo{}, err
	}
	out.Arrangement, out.Scheduled = mode, scheduled
	pat, err := r.resolvePattern(ctx, q, Answer{WorkDate: day}, where, &calendarInput{subject: subject})
	if err != nil {
		return PatternInfo{}, err
	}
	if pat.terminal != nil {
		return out, nil
	}
	out.DayOff = pat.dayOff
	for _, p := range pat.periods {
		if !p.IsDayOff {
			out.Periods++
		}
	}
	out.Hours = out.Periods > 0
	return out, nil
}

// resolveBase answers from the roster entries or the pattern, before the calendar. It returns one answer for each
// period of a planned date, or one answer for any other status. It fills the substitute hours and the entry flag
// of in.
func (r *Reader) resolveBase(ctx context.Context, q *store.Queries, out Answer, where settings.Placement, in *calendarInput) ([]Answer, error) {
	pgDay := pgtype.Date{Time: out.WorkDate, Valid: true}
	entries, err := q.ListEffectiveRosterEntries(ctx, store.ListEffectiveRosterEntriesParams{EmployeeID: in.subject.EmployeeID, WorkDate: pgDay})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read roster entry: %w", err)
	}
	var shifts, modes []store.ListEffectiveRosterEntriesRow
	seen := map[int32]bool{}
	for _, e := range entries {
		if seen[e.PeriodNo] {
			out.Status = StatusScheduleAmbiguous
			return []Answer{out}, nil
		}
		seen[e.PeriodNo] = true
	}
	for _, e := range entries {
		switch {
		case e.IsDayOff:
			in.fromEntry = true
			return []Answer{entryAnswer(out, e)}, nil
		case e.HasShift:
			shifts = append(shifts, e)
		default:
			modes = append(modes, e)
		}
	}
	in.fromEntry = len(entries) > 0

	var pat patternDay
	if len(modes) > 0 || len(shifts) == 0 {
		if pat, err = r.resolvePattern(ctx, q, out, where, in); err != nil {
			return nil, err
		}
		if pat.terminal != nil && pat.terminal.Status == StatusScheduleAmbiguous {
			return []Answer{*pat.terminal}, nil
		}
	}

	var occ []Answer
	for _, e := range shifts {
		occ = append(occ, entryAnswer(out, e))
	}
	modeMiss := false
	hasMode := map[int]bool{}
	for _, e := range modes {
		row := pat.period(int(e.PeriodNo))
		if row == nil {
			modeMiss = true
			continue
		}
		hasMode[int(e.PeriodNo)] = true
		a := withEntryIDs(patternAnswer(pat.base, *row), e)
		a.WorkMode, a.WfaAreaID, a.WfaAreaName = WorkMode(e.WorkMode), e.WfaAreaID, e.WfaAreaName
		occ = append(occ, a)
	}
	if len(shifts) == 0 {
		// No shift entry: every period of the pattern day without a work-mode entry follows the pattern (BR62).
		for i := range pat.periods {
			if row := &pat.periods[i]; !row.IsDayOff && !hasMode[int(row.PeriodNo)] && pat.terminal == nil {
				occ = append(occ, patternAnswer(pat.base, *row))
			}
		}
	}
	if len(occ) > 0 {
		slices.SortStableFunc(occ, func(a, b Answer) int { return a.OccurrenceNo - b.OccurrenceNo })
		return occ, nil
	}

	switch {
	case pat.terminal != nil && len(modes) > 0 && pat.terminal.Status == StatusNoScheduleMatch:
		// A work-mode entry where the pattern is SHIFT or absent has no hours (BR46).
		return []Answer{noMatch(*pat.terminal, ReasonNoHoursForMode)}, nil
	case pat.terminal != nil:
		return []Answer{*pat.terminal}, nil
	case pat.dayOff:
		a := patternAnswer(pat.base, pat.periods[0])
		return []Answer{a}, nil
	case modeMiss:
		return []Answer{noMatch(pat.base, ReasonNoHoursForMode)}, nil
	}
	return nil, fmt.Errorf("plannedwork: no answer for employee %s on %s", in.subject.EmployeeID, out.WorkDate.Format(time.DateOnly))
}

// placeWork fills the work place of each planned occurrence (BR47): the mode of the roster entry, else the
// mapped Mode Kerja item of the effective placement, else none. An explicit entry beats the arrangement.
func (r *Reader) placeWork(ctx context.Context, d DBTX, q *store.Queries, where settings.Placement, subject settings.Subject, occ []Answer) error {
	var item string
	var mapped WorkMode
	var versionID string
	read := false
	for i := range occ {
		a := &occ[i]
		if a.WorkMode != WorkModeNone {
			a.WorkModeSource = SourceRosterEntry
			continue
		}
		if !read {
			var err error
			if item, mapped, versionID, err = r.arrangement(ctx, d, q, where, subject, a.WorkDate); err != nil {
				return err
			}
			read = true
		}
		a.ArrangementItemID = item
		a.WorkMode = mapped
		a.WorkModeSource = SourceNoPlace
		if mapped != WorkModeNone {
			// The answer cites the mapping version only when the mapping gave the mode (BR19, BR48).
			a.WorkModeSource = SourceArrangement
			a.SettingsVersionIDs = append(a.SettingsVersionIDs, versionID)
		}
	}
	return nil
}

// arrangement reads the Mode Kerja item of the effective placement and maps its code by the Settings key (BR48).
// SCHEDULED, an unknown word, and a code with no entry give no mode. A mapping key that names no item is never read.
// With no item or no Settings reader the answer is empty and versionID is empty.
func (r *Reader) arrangement(ctx context.Context, d DBTX, q *store.Queries, where settings.Placement, subject settings.Subject, day time.Time) (item string, mode WorkMode, versionID string, err error) {
	item, mode, versionID, _, err = r.arrangementOf(ctx, d, q, where, subject, day)
	return item, mode, versionID, err
}

// arrangementOf is arrangement with the SCHEDULED flag of the mapping (BR48, BR51).
func (r *Reader) arrangementOf(ctx context.Context, d DBTX, q *store.Queries, where settings.Placement, subject settings.Subject, day time.Time) (item string, mode WorkMode, versionID string, scheduled bool, err error) {
	if where.WorkArrangementID == "" || r.settings == nil {
		return "", WorkModeNone, "", false, nil
	}
	code, err := q.GetWorkArrangementCode(ctx, where.WorkArrangementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", WorkModeNone, "", false, nil
	}
	if err != nil {
		return "", WorkModeNone, "", false, fmt.Errorf("plannedwork: read work arrangement: %w", err)
	}
	got, err := r.settings.Resolve(ctx, d, KeyWorkModeByArrangement, subject, day)
	if err != nil {
		return "", WorkModeNone, "", false, fmt.Errorf("plannedwork: read %s: %w", KeyWorkModeByArrangement, err)
	}
	var mapping map[string]string
	if err := json.Unmarshal(got.Value, &mapping); err != nil {
		return "", WorkModeNone, "", false, fmt.Errorf("plannedwork: read %s: %w", KeyWorkModeByArrangement, err)
	}
	switch mapping[code] {
	case arrangementAlwaysWFO:
		mode = WorkModeWFO
	case arrangementAlwaysWFA:
		mode = WorkModeWFA
	case arrangementScheduled:
		scheduled = true
	}
	return where.WorkArrangementID, mode, got.VersionID, scheduled, nil
}

// The words of the mapping value (BR48). They are the schema enum of the Settings key, not business values.
const (
	arrangementAlwaysWFO = "ALWAYS_WFO"
	arrangementAlwaysWFA = "ALWAYS_WFA"
	arrangementScheduled = "SCHEDULED"
)

// zoneOf loads the zone of the work location (BR7). With no location it returns UTC and an empty name: the
// answer then has no zone and no UTC instants.
func zoneOf(ctx context.Context, q *store.Queries, locationID string) (*time.Location, string, error) {
	if locationID == "" {
		return time.UTC, "", nil
	}
	name, err := q.GetLocationTimeZone(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.UTC, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("plannedwork: read location time zone: %w", err)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, "", fmt.Errorf("plannedwork: location zone %q: %w", name, err)
	}
	return loc, name, nil
}
