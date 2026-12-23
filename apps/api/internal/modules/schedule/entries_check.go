package schedule

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	codePeriodOverlap = "PERIOD_OVERLAP"
	codeNoShiftList   = "NO_SHIFT_LIST"
	maxPeriodsPerDate = 3
	firstPeriod       = 1
)

// shiftWindow is the window of a shift in minutes after midnight of its date. The end is past 1440 for a shift that
// ends the next day (BR7).
type shiftWindow struct{ start, end int }

// periodItem is one entry of the save body on one date.
type periodItem struct {
	period int
	field  string
	// window is set for a shift entry only; a work-mode entry takes its hours from the pattern (BR46).
	window *shiftWindow
	dayOff bool
}

// checkEntries validates the body and builds the batch. It answers 422 DUPLICATE_ENTRY, VALIDATION_ERROR (date, shift
// code, mode, area, period), PERIOD_OVERLAP, NO_SHIFT_LIST, EMPLOYEE_COMPANY, 409 for a double assignment, and 422
// ATTENDANCE_EXISTS.
func (s *Service) checkEntries(ctx context.Context, q *store.Queries, d store.DBTX, row store.LockRosterRow, companyID string,
	entries []contract.ScheduleEntryInput, scope []string) (store.InsertRosterEntriesParams, error) {
	var args store.InsertRosterEntriesParams
	saved, err := q.ListRosterEntries(ctx, row.ID)
	if err != nil {
		return args, fmt.Errorf("list saved entries: %w", err)
	}
	if scope != nil {
		// A scoped save replaces the entries of the scope only (BR60): the other rows are neither changed nor sent to
		// the attendance port.
		saved = slices.DeleteFunc(saved, func(e store.ListRosterEntriesRow) bool { return !slices.Contains(scope, e.EmployeeID) })
	}
	shiftOf := map[string]store.ListShiftsRow{}
	if row.PatternVersionID.Valid {
		shifts, err := q.ListShifts(ctx, row.PatternVersionID.String)
		if err != nil {
			return args, fmt.Errorf("list shifts: %w", err)
		}
		for _, sh := range shifts {
			shiftOf[sh.Code] = sh
		}
	}
	areas, err := s.checkAreas(ctx, q, saved, entries)
	if err != nil {
		return args, err
	}
	type key struct {
		cell
		period int
	}
	seen := map[key]bool{}
	byCell := map[cell][]periodItem{}
	ids := make([]string, 0, len(entries))
	idSet := map[string]bool{}
	for i, e := range entries {
		day := dayOf(e.WorkDate.Time)
		field := fmt.Sprintf("entries[%d]", i)
		if day.Before(row.PeriodStart.Time) || day.After(row.PeriodEnd.Time) {
			return args, invalid(field+".work_date", "Tanggal di luar periode roster")
		}
		period := firstPeriod
		if e.PeriodNo != nil {
			period = *e.PeriodNo
		}
		if period < firstPeriod || period > maxPeriodsPerDate {
			return args, invalid(field+".period_no", "Nomor periode harus 1 sampai 3")
		}
		item := periodItem{period: period, field: field}
		code, mode, area := "", "", ""
		switch {
		case e.ShiftCode != nil && e.WorkMode != nil:
			return args, invalid(field, "Shift dan tempat kerja tidak boleh diisi bersamaan")
		case e.ShiftCode != nil:
			if !row.PatternVersionID.Valid {
				return args, unprocessable("Lokasi belum punya daftar shift untuk periode ini", codeNoShiftList,
					[]issue{{Field: field + ".shift_code", Message: "Roster ini tidak punya daftar shift"}})
			}
			sh, ok := shiftOf[*e.ShiftCode]
			if !ok {
				return args, invalid(field+".shift_code", "Kode shift tidak ada di pola roster")
			}
			code = sh.ID
			item.window = shiftWindowOf(sh)
		case e.WorkMode != nil:
			mode = string(*e.WorkMode)
		default:
			item.dayOff = true
			if period != firstPeriod {
				return args, invalid(field+".period_no", "Hari libur hanya memakai periode 1")
			}
		}
		if e.WfaAreaId != nil {
			if e.WorkMode == nil || *e.WorkMode != contract.WFA {
				return args, invalid(field+".wfa_area_id", "Area WFA hanya untuk tempat kerja WFA")
			}
			if !areas.allows(e.EmployeeId, day, period, *e.WfaAreaId) {
				return args, invalid(field+".wfa_area_id", "Area WFA tidak ditemukan atau tidak aktif")
			}
			area = *e.WfaAreaId
		}
		c := cell{e.EmployeeId, day}
		if seen[key{c, period}] {
			return args, unprocessable("Satu pegawai punya dua entri pada tanggal dan periode yang sama", codeDuplicateEntry,
				[]issue{{Field: field, Message: "Entri ganda untuk pegawai, tanggal, dan periode yang sama"}})
		}
		seen[key{c, period}] = true
		byCell[c] = append(byCell[c], item)
		if !idSet[e.EmployeeId] {
			idSet[e.EmployeeId] = true
			ids = append(ids, e.EmployeeId)
		}
		args.EmployeeIds = append(args.EmployeeIds, e.EmployeeId)
		args.WorkDates = append(args.WorkDates, pgDate(day))
		args.PeriodNos = append(args.PeriodNos, int32(period))
		args.ShiftIds = append(args.ShiftIds, code)
		args.WorkModes = append(args.WorkModes, mode)
		args.AreaIds = append(args.AreaIds, area)
	}
	for _, items := range byCell {
		if err := checkPeriods(items); err != nil {
			return args, err
		}
	}
	if len(ids) == 0 {
		return args, s.checkAttendance(ctx, d, saved, nil)
	}
	owners, err := q.ListEntryEmployees(ctx, ids)
	if err != nil {
		return args, fmt.Errorf("list employees: %w", err)
	}
	if len(owners) != len(ids) {
		return args, unprocessable("Pegawai tidak ditemukan", codeEmployeeCompany, []issue{{Field: "entries", Message: "Pegawai tidak ditemukan"}})
	}
	for _, o := range owners {
		if o.CompanyID != companyID {
			return args, unprocessable("Pegawai bukan dari perusahaan lokasi roster", codeEmployeeCompany,
				[]issue{{Field: "entries", Message: "Pegawai bukan dari perusahaan lokasi roster"}})
		}
	}
	others, err := q.ListDoubleAssignments(ctx, store.ListDoubleAssignmentsParams{
		LocationID: row.LocationID, PeriodStart: row.PeriodStart, PeriodEnd: row.PeriodEnd, EmployeeIds: ids,
	})
	if err != nil {
		return args, fmt.Errorf("list double assignments: %w", err)
	}
	for _, o := range others {
		if _, ok := byCell[cell{o.EmployeeID, o.WorkDate.Time}]; ok {
			return args, httpx.Conflict("Pegawai sudah punya entri pada tanggal itu di roster lain", codeDoubleAssignment,
				[]issue{{Field: "entries", Message: o.EmployeeID + " " + o.WorkDate.Time.Format(time.DateOnly)}})
		}
	}
	return args, s.checkAttendance(ctx, d, saved, entries)
}

// shiftWindowOf returns the window of a shift in minutes after midnight (BR7).
func shiftWindowOf(sh store.ListShiftsRow) *shiftWindow {
	start, _ := clockMinutes(sh.StartTime)
	end, _ := clockMinutes(sh.EndTime)
	if sh.EndsNextDay {
		end += minutesPerDay
	}
	return &shiftWindow{start: start, end: end}
}

// checkPeriods checks the entries of one employee and date (BR62): a day off stands alone, the periods are 1 to k with
// no gap, and the shift windows are in time order with no overlap. An overlap answers PERIOD_OVERLAP; a period that
// starts before the period of a lower number, with no overlap, is a VALIDATION_ERROR.
func checkPeriods(items []periodItem) error {
	if len(items) == 1 {
		return nil
	}
	slices.SortFunc(items, func(a, b periodItem) int { return a.period - b.period })
	for i, it := range items {
		if it.dayOff {
			return invalid(it.field, "Hari libur tidak boleh bersama entri lain pada tanggal yang sama")
		}
		if it.period != i+firstPeriod {
			return invalid(it.field+".period_no", "Periode harus berurutan 1 sampai k tanpa lompatan")
		}
	}
	for i := range items {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i].window, items[j].window
			if a == nil || b == nil {
				continue
			}
			if a.start < b.end && b.start < a.end {
				return unprocessable("Dua periode pada tanggal yang sama saling tumpang tindih", codePeriodOverlap,
					[]issue{{Field: items[j].field, Message: "Jam periode tumpang tindih dengan periode lain"}})
			}
			if b.start < a.start {
				return invalid(items[j].field+".period_no", "Periode harus berurutan menurut jam mulai")
			}
		}
	}
	return nil
}

// checkAreas validates the Area WFA ids of the body (BR49, AB21): each exists in the list kind wfa_area and is active,
// unless the saved roster already holds it (an old entry keeps an inactive item). It returns the accepted ids.
func (s *Service) checkAreas(ctx context.Context, q *store.Queries, saved []store.ListRosterEntriesRow, entries []contract.ScheduleEntryInput) (areaCheck, error) {
	var want []string
	for _, e := range entries {
		if e.WfaAreaId != nil {
			want = append(want, *e.WfaAreaId)
		}
	}
	if len(want) == 0 {
		return areaCheck{}, nil
	}
	rows, err := q.ListWfaAreas(ctx, want)
	if err != nil {
		return areaCheck{}, fmt.Errorf("list areas: %w", err)
	}
	out := areaCheck{exists: map[string]bool{}, active: map[string]bool{}, kept: map[string]bool{}}
	for _, r := range rows {
		out.exists[r.ID], out.active[r.ID] = true, r.Active
	}
	for _, e := range saved {
		if e.WfaAreaID.Valid {
			out.kept[areaKey(e.EmployeeID, e.WorkDate.Time, int(e.PeriodNo), e.WfaAreaID.String)] = true
		}
	}
	return out, nil
}

// areaCheck answers whether an Area WFA id may stand on an entry: the item exists in the list kind and is active, or
// the saved roster already holds that item on the same cell (an old entry keeps an inactive item, BR49).
type areaCheck struct{ exists, active, kept map[string]bool }

func areaKey(employee string, day time.Time, period int, area string) string {
	return fmt.Sprintf("%s|%s|%d|%s", employee, day.Format(time.DateOnly), period, area)
}

func (a areaCheck) allows(employee string, day time.Time, period int, area string) bool {
	return a.exists[area] && (a.active[area] || a.kept[areaKey(employee, day, period, area)])
}

// cellValue is the canonical text of the entries of one employee and date: every period with its shift code, mode,
// and area. Two equal texts mean an unchanged cell (BR34).
func cellValue(parts []string) string {
	sort.Strings(parts)
	return strings.Join(parts, ";")
}

// checkAttendance calls the attendance port once for the cells that differ from the saved ones (BR34, AC69). An
// unchanged cell passes.
func (s *Service) checkAttendance(ctx context.Context, d store.DBTX, saved []store.ListRosterEntriesRow, entries []contract.ScheduleEntryInput) error {
	before := map[cell][]string{}
	for _, e := range saved {
		c := cell{e.EmployeeID, e.WorkDate.Time}
		before[c] = append(before[c], fmt.Sprintf("%d|%t|%s|%s|%s", e.PeriodNo, e.IsDayOff, e.ShiftCode.String, e.WorkMode, e.WfaAreaID.String))
	}
	after := map[cell][]string{}
	for _, e := range entries {
		period, code, mode, area := firstPeriod, "", "", ""
		if e.PeriodNo != nil {
			period = *e.PeriodNo
		}
		if e.ShiftCode != nil {
			code = *e.ShiftCode
		}
		if e.WorkMode != nil {
			mode = string(*e.WorkMode)
		}
		if e.WfaAreaId != nil {
			area = *e.WfaAreaId
		}
		c := cell{e.EmployeeId, dayOf(e.WorkDate.Time)}
		after[c] = append(after[c], fmt.Sprintf("%d|%t|%s|%s|%s", period, e.ShiftCode == nil && e.WorkMode == nil, code, mode, area))
	}
	return s.checkChangedCells(ctx, d, before, after)
}

// cellsOfRows groups stored rows by employee and date in the canonical text of checkAttendance.
func cellsOfRows(rows []store.ListRosterEntriesRow) map[cell][]string {
	out := map[cell][]string{}
	for _, e := range rows {
		c := cell{e.EmployeeID, e.WorkDate.Time}
		out[c] = append(out[c], fmt.Sprintf("%d|%t|%s|%s|%s", e.PeriodNo, e.IsDayOff, e.ShiftCode.String, e.WorkMode, e.WfaAreaID.String))
	}
	return out
}

// checkRowsChange is checkChangedCells for a write that the service already made in the transaction (the copy, the
// bulk fill): it compares the rows before and after, takes the employee locks of the changed cells, and asks the port.
func (s *Service) checkRowsChange(ctx context.Context, d store.DBTX, before, after []store.ListRosterEntriesRow) error {
	return s.checkChangedCells(ctx, d, cellsOfRows(before), cellsOfRows(after))
}

// attendanceOf asks the attendance port about the changed cells (BR34). With lock it first takes the exclusive
// employee lock of lock step 4 (S2, T80): the employees of the cells, in ascending id, after the company and chain
// locks and before the port call. A clock-in holds the shared lock until it commits, so the port answer includes it.
// A dry run asks without the lock.
func (s *Service) attendanceOf(ctx context.Context, d store.DBTX, changed []plannedwork.EmployeeDate, lock bool) (map[plannedwork.EmployeeDate]bool, error) {
	if len(changed) == 0 {
		return map[plannedwork.EmployeeDate]bool{}, nil
	}
	if lock {
		employees := make([]string, 0, len(changed))
		for _, c := range changed {
			employees = append(employees, c.EmployeeID)
		}
		if err := plannedwork.LockEmployeesExclusive(ctx, d, employees); err != nil {
			return nil, err
		}
	}
	have, err := s.attendance.WithAttendance(ctx, d, changed)
	if err != nil {
		return nil, fmt.Errorf("attendance port: %w", err)
	}
	return have, nil
}

// checkChangedCells locks the employees of the cells that differ (S2, T80) and asks the attendance port about them (BR34).
func (s *Service) checkChangedCells(ctx context.Context, d store.DBTX, before, after map[cell][]string) error {
	var changed []plannedwork.EmployeeDate
	for c, v := range after {
		if old, ok := before[c]; !ok || cellValue(old) != cellValue(v) {
			changed = append(changed, plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day})
		}
	}
	for c := range before {
		if _, ok := after[c]; !ok {
			changed = append(changed, plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day})
		}
	}
	if len(changed) == 0 {
		return nil
	}
	have, err := s.attendanceOf(ctx, d, changed, true)
	if err != nil {
		return err
	}
	var cells []issue
	for _, c := range changed {
		if have[c] {
			cells = append(cells, issue{Field: c.EmployeeID + " " + c.Date.Format(time.DateOnly), Message: "Tanggal sudah punya absensi"})
		}
	}
	if len(cells) > 0 {
		return unprocessable("Tanggal sudah punya absensi dan tidak dapat diubah", codeAttendanceExists, cells)
	}
	return nil
}
