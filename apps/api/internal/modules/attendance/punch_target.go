package attendance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// employeeRow is the employee of the token account (BR35).
type employeeRow struct {
	id, companyID string
}

// employeeOf reads the employee of the account. An account with no employee, or an employee who is not ACTIVE, cannot
// use the self-service routes (BR1). The answer is 403, never a record of another person.
func (s *service) employeeOf(ctx context.Context, user auth.User) (employeeRow, error) {
	row, err := store.New(s.pool).GetEmployeeOfAccount(ctx, pgtype.Text{String: user.ID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return employeeRow{}, httpx.Forbidden("Akun ini tidak terhubung dengan data karyawan", "")
	}
	if err != nil {
		return employeeRow{}, fmt.Errorf("attendance: read the employee of the account: %w", err)
	}
	if row.Status != "ACTIVE" {
		return employeeRow{}, httpx.Forbidden("Data karyawan belum aktif", "")
	}
	return employeeRow{id: row.ID, companyID: row.CompanyID}, nil
}

// target is the occurrence that a punch belongs to, with everything that the record stores about it.
type target struct {
	workDate         time.Time // the local date of the planned start (BR2)
	occurrenceNo     int
	workMode         string
	timeZone         string
	areaID           string
	assignmentID     string
	patternVersionID string
	rosterEntryID    string
	breakMinutes     *int
	window           plannedWindow
	locationID       string
	fromOrder        bool
	orderID          string // the overtime order of a day-off window; the record stores it at the first punch (amendment A7)

	// For a Clock Out: the record and its Clock In.
	recordID    string
	effectiveIn time.Time
}

// modeOf is the work mode that attendance applies. The reader may answer no mode (WorkModeNone: an arrangement with no entry
// in schedule.work_mode.by_arrangement). Attendance then judges the punch as WFO, so the zone is checked. The record column
// takes WFO or WFA only (data.md → Data rules). Only the none value maps to WFO: a mode that attendance does not know is an
// error, never a silent WFO.
func modeOf(m plannedwork.WorkMode) (plannedwork.WorkMode, error) {
	switch m {
	case plannedwork.WorkModeWFO, plannedwork.WorkModeWFA:
		return m, nil
	case plannedwork.WorkModeNone:
		return plannedwork.WorkModeWFO, nil
	}
	return "", fmt.Errorf("attendance: unknown work mode %q from the planned work reader", string(m))
}

func occurrenceOf(a plannedwork.Answer, day time.Time) (target, error) {
	w, err := windowOf(a)
	if err != nil {
		return target{}, err
	}
	mode, err := modeOf(a.WorkMode)
	if err != nil {
		return target{}, err
	}
	return target{
		workDate: day, occurrenceNo: a.OccurrenceNo, workMode: string(mode), timeZone: a.TimeZone, areaID: a.WfaAreaID,
		assignmentID: a.AssignmentID, patternVersionID: a.PatternVersionID, rosterEntryID: a.RosterEntryID,
		breakMinutes: a.BreakMinutes, window: w,
	}, nil
}

// pickClockInTarget chooses the period of a Clock In: the first period with no Clock In whose window is open (A11, S10).
// No request field names a period. It looks at yesterday, today, and tomorrow, because a night shift of yesterday and an
// early shift of tomorrow can both have an open window now. It runs inside the transaction, after the shared employee
// lock, so a roster save cannot change the answer under it (BR24).
func (s *service) pickClockInTarget(ctx context.Context, tx pgx.Tx, emp employeeRow, now time.Time, cfg attendanceSettings) (target, error) {
	q := store.New(tx)
	today := civil(now, s.zone)
	var cands []target
	var todayAnswer plannedwork.Answer
	for _, offset := range []int{-1, 0, 1} {
		day := today.AddDate(0, 0, offset)
		answer, err := s.Planned.ResolveWork(ctx, tx, emp.id, day)
		if err != nil {
			return target{}, fmt.Errorf("attendance: planned work of %s: %w", day.Format(time.DateOnly), err)
		}
		if offset == 0 {
			todayAnswer = answer
		}
		switch answer.Status {
		case plannedwork.StatusPlanned:
			occ := answer.Occurrences
			if len(occ) == 0 {
				occ = []plannedwork.Answer{answer}
			}
			for _, o := range occ {
				t, err := occurrenceOf(o, day)
				if err != nil {
					return target{}, err
				}
				cands = append(cands, t)
			}
		case plannedwork.StatusDayOff:
			orders, err := s.overtimeWindows(ctx, tx, emp.id, day)
			if err != nil {
				return target{}, err
			}
			for _, order := range orders { // occurrenceNo is set after the records are read (numberOrderTargets)
				cands = append(cands, target{
					workDate: day, workMode: string(plannedwork.WorkModeWFO), timeZone: answer.TimeZone,
					window: plannedWindow{Start: order.StartsAt, End: order.EndsAt}, fromOrder: true, orderID: order.OrderID,
				})
			}
		}
	}
	if len(cands) == 0 {
		return target{}, noWorkError(todayAnswer)
	}
	slices.SortStableFunc(cands, func(a, b target) int { return a.window.Start.Compare(b.window.Start) })

	records, err := q.ListRecordsOfDates(ctx, store.ListRecordsOfDatesParams{
		EmployeeID: emp.id, FromDate: dateArg(today.AddDate(0, 0, -1)), UntilDate: dateArg(today.AddDate(0, 0, 1)),
	})
	if err != nil {
		return target{}, fmt.Errorf("attendance: read the records: %w", err)
	}
	numberOrderTargets(cands, records)
	clockedIn := map[periodSlot]time.Time{}
	for _, r := range records {
		if r.ClockInAt.Valid {
			clockedIn[periodSlot{r.WorkDate.Time, int(r.OccurrenceNo)}] = r.ClockInAt.Time
		}
	}
	return chooseClockInTarget(cands, clockedIn, now, cfg.WindowBefore)
}

// periodSlot is one occurrence of one date: the key of the Clock Ins that exist.
type periodSlot struct {
	date time.Time
	no   int
}

// chooseClockInTarget takes the first candidate (in time order) whose window is open and that has no Clock In. A candidate that
// cannot be used does not stop the search: an overtime window that has number 0 (the three numbers of its date hold records of
// cancelled orders) and a candidate that has a Clock In both leave the later candidates in the race. The refusal comes after
// the loop. A Clock In that exists answers first; the cap answers next (tobd-r3-r3-s0-F2).
func chooseClockInTarget(cands []target, clockedIn map[periodSlot]time.Time, now time.Time, before time.Duration) (target, error) {
	var openTaken *target
	var firstIn time.Time
	capped := false
	allFromOrder := true
	for i := range cands {
		c := &cands[i]
		allFromOrder = allFromOrder && c.fromOrder
		if !clockInOpen(now, c.window.Start, c.window.End, before) {
			continue
		}
		if c.fromOrder && c.occurrenceNo == 0 { // the three numbers of the date hold records of cancelled orders
			capped = true
			continue
		}
		if at, taken := clockedIn[periodSlot{c.workDate, c.occurrenceNo}]; taken {
			if openTaken == nil {
				openTaken, firstIn = c, at
			}
			continue
		}
		return *c, nil
	}
	if openTaken != nil {
		return target{}, alreadyClockedIn(firstIn, openTaken.timeZone)
	}
	if capped {
		return target{}, domainError(CodeOutsideWindow, "Jumlah periode lembur pada tanggal ini sudah mencapai batas. Hubungi HR")
	}
	if allFromOrder {
		return target{}, domainError(CodeDayOff, "Hari ini hari libur. Absen masuk tersedia hanya dengan surat perintah lembur yang disetujui")
	}
	return target{}, domainError(CodeOutsideWindow, "Absen masuk belum dibuka atau sudah ditutup. Ajukan koreksi bila Anda sudah bekerja")
}

// numberOrderTargets gives each overtime order of a day off its occurrence number. A record that is linked to the order by
// its id keeps its number (amendment A7). An identical replacement order has another id, so it never meets the record of a
// cancelled order. An order that has an id matches only by id, so it never takes an unlinked record from before the
// migration (that record can belong to a cancelled order, tobd-r4-r4-s0-F1). An order with no id (the old port) matches an
// unlinked record by date, start, and end. A new order takes the smallest number that no record of the date uses.
// The position of the order in the active list must not decide the number (BR10, BR14, T29). The candidates are in time
// order, so the result is the same for every call. The number never goes above maxOccurrencesPerDate (CHECK of
// occurrence_no). When the three numbers hold records of cancelled orders, the order keeps number 0 and a Clock In answers
// 422 in place of a failed write.
func numberOrderTargets(cands []target, records []store.ListRecordsOfDatesRow) {
	used := map[string]map[int]bool{} // by local date text, so the zone of a time value never matters
	for _, r := range records {
		key := r.WorkDate.Time.Format(time.DateOnly)
		if used[key] == nil {
			used[key] = map[int]bool{}
		}
		used[key][int(r.OccurrenceNo)] = true
	}
	numbered := make([]bool, len(cands))
	for i := range cands {
		c := &cands[i]
		if !c.fromOrder {
			continue
		}
		for _, r := range records {
			if r.WorkDate.Time.Format(time.DateOnly) != c.workDate.Format(time.DateOnly) {
				continue
			}
			byID := c.orderID != "" && r.OvertimeOrderID.Valid && r.OvertimeOrderID.String == c.orderID
			byWindow := c.orderID == "" && !r.OvertimeOrderID.Valid && r.PlannedStartAt.Time.Equal(c.window.Start) && r.PlannedEndAt.Time.Equal(c.window.End)
			if byID || byWindow {
				c.occurrenceNo, numbered[i] = int(r.OccurrenceNo), true
				break
			}
		}
	}
	for i := range cands {
		c := &cands[i]
		if !c.fromOrder || numbered[i] {
			continue
		}
		key := c.workDate.Format(time.DateOnly)
		if used[key] == nil {
			used[key] = map[int]bool{}
		}
		no := 1
		for used[key][no] {
			no++
		}
		if no > maxOccurrencesPerDate { // the CHECK of occurrence_no allows 1 to 3 (data.md); 0 means no number is free
			continue
		}
		used[key][no], c.occurrenceNo = true, no
	}
}

// overtimeWindows gives the windows of a day off, ordered by start. It joins the list of the OvertimeWindowReader (a nil
// reader answers none, so the day stays closed) with the single order of the old port, which T93 removes. A window that
// both ports give counts once. Each window is one occurrence of the day, so two orders make two records (BR7 of overtime).
func (s *service) overtimeWindows(ctx context.Context, tx pgx.Tx, employeeID string, day time.Time) ([]attendanceports.OvertimeOrder, error) {
	var reader attendanceports.OvertimeWindowReader = attendanceports.NoOvertimeWindows{}
	if s.Ports.OvertimeWindows != nil {
		reader = s.Ports.OvertimeWindows
	}
	windows, err := reader.ActiveOrderWindows(ctx, tx, employeeID, day)
	if err != nil {
		return nil, fmt.Errorf("attendance: overtime windows: %w", err)
	}
	out := slices.Clone(windows)
	order, ok, err := s.Ports.Overtime.ApprovedOrder(ctx, tx, employeeID, day)
	if err != nil {
		return nil, fmt.Errorf("attendance: overtime order: %w", err)
	}
	if ok && !slices.ContainsFunc(out, func(w attendanceports.OvertimeOrder) bool {
		return w.StartsAt.Equal(order.StartsAt) && w.EndsAt.Equal(order.EndsAt)
	}) {
		out = append(out, order)
	}
	slices.SortStableFunc(out, func(a, b attendanceports.OvertimeOrder) int { return a.StartsAt.Compare(b.StartsAt) })
	return out, nil
}

// noWorkError names why a day has no period to clock in to (BR1, BR12, AC2, AC46).
func noWorkError(a plannedwork.Answer) error {
	switch {
	case a.Status == plannedwork.StatusDayOff:
		return domainError(CodeDayOff, "Hari ini hari libur. Absen masuk tidak tersedia")
	case a.Reason == plannedwork.ReasonOutsideEmployment:
		return domainError(CodeOutsideEmployment, "Tanggal ini di luar masa kerja Anda")
	default:
		return domainError(CodeNoPlannedWork, "Tidak ada jadwal kerja untuk hari ini")
	}
}

func alreadyClockedIn(at time.Time, zone string) error {
	loc := zoneLoc(zone)
	return domainError(CodeAlreadyClockedIn, "Anda sudah absen masuk pukul "+at.In(loc).Format("15:04"), map[string]string{
		"clock_in_at": at.UTC().Format(time.RFC3339), "local_time": at.In(loc).Format("15:04"),
	})
}

// pickClockOutTarget chooses the record of a Clock Out: the oldest record with a Clock In and no Clock Out. A record that
// a later Clock In closed answers 422 RECORD_CLOSED until its own cut-off passes; after that it is skipped, so the
// employee can clock out of the open record. An open record past its cut-off answers 422 OUTSIDE_WINDOW (AC19, AC81, AC83).
func (s *service) pickClockOutTarget(ctx context.Context, tx pgx.Tx, emp employeeRow, now time.Time, cfg attendanceSettings) (target, error) {
	rows, err := store.New(tx).ListRecordsAwaitingClockOut(ctx, emp.id)
	if err != nil {
		return target{}, fmt.Errorf("attendance: read the open records: %w", err)
	}
	for _, r := range rows {
		w := plannedWindow{Start: r.PlannedStartAt.Time, End: r.PlannedEndAt.Time}
		if r.LatestStartAt.Valid {
			t := r.LatestStartAt.Time
			w.LatestStart = &t
		}
		if r.RequiredMinutes.Valid {
			n := int(r.RequiredMinutes.Int32)
			w.RequiredMinutes = &n
		}
		cutoff, err := clockOutCutoffFor(ctx, s.Planned, tx, emp.id, w, cfg.cutoff())
		if err != nil {
			return target{}, err
		}
		open := clockOutOpen(now, cutoff)
		switch {
		case r.CloseReason.Valid && !open:
			continue
		case r.CloseReason.Valid:
			return target{}, domainError(CodeRecordClosed, "Absen masuk periode ini sudah ditutup oleh absen periode berikutnya. Ajukan koreksi")
		case !open:
			return target{}, domainError(CodeOutsideWindow, "Batas waktu absen pulang sudah lewat. Ajukan koreksi")
		}
		return target{
			recordID: r.ID, workDate: r.WorkDate.Time, occurrenceNo: int(r.OccurrenceNo), workMode: r.WorkMode, timeZone: r.TimeZone,
			window: w, locationID: r.LocationID, effectiveIn: r.EffectiveInAt.Time, assignmentID: r.AssignmentID.String,
			patternVersionID: r.PatternVersionID.String, rosterEntryID: r.RosterEntryID.String,
		}, nil
	}
	return target{}, domainError(CodeNotClockedIn, "Anda belum absen masuk")
}
