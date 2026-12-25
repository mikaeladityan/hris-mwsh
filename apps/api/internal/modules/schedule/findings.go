package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const employeeStatusActive = "ACTIVE"

// ruleSettings are the Settings values that the conflict rules read (BR14). The switches carry no severity.
type ruleSettings struct {
	enabled        map[contract.ScheduleRuleCode]bool
	minRestMinutes int
	weekDays       int
	weekDaysOff    int
}

func (s *Service) ruleSettings(ctx context.Context, d store.DBTX, companyID, locationID string, on time.Time) (ruleSettings, error) {
	subject := platformsettings.Subject{CompanyID: companyID, LocationID: locationID}
	resolve := func(key platformsettings.Key) (json.RawMessage, error) {
		res, err := s.settings.Resolve(ctx, d, key, subject, on)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", key, err)
		}
		return res.Value, nil
	}
	out := ruleSettings{enabled: map[contract.ScheduleRuleCode]bool{}}
	raw, err := resolve(plannedwork.KeyConflictRules)
	if err != nil {
		return out, err
	}
	var rules map[string]struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(raw, &rules); err != nil {
		return out, fmt.Errorf("decode conflict rules: %w", err)
	}
	for code, r := range rules {
		out.enabled[contract.ScheduleRuleCode(code)] = r.Enabled
	}
	// A value stored before the UX delta holds five entries. A work-mode rule with no entry keeps its first value,
	// which is "on" (BR51, BR59).
	for _, code := range []contract.ScheduleRuleCode{contract.MODEONDAYOFF, contract.MODEARRANGEMENTMISMATCH, contract.EMPTYWORKMODE} {
		if _, ok := rules[string(code)]; !ok {
			out.enabled[code] = true
		}
	}
	numbers := []struct {
		key  platformsettings.Key
		into *int
		unit int
	}{
		{plannedwork.KeyRestMinHoursBetweenShifts, &out.minRestMinutes, 60},
		{plannedwork.KeyRestWeeklyWindowDays, &out.weekDays, 1},
		{plannedwork.KeyRestWeeklyDaysOff, &out.weekDaysOff, 1},
	}
	for _, n := range numbers {
		if raw, err = resolve(n.key); err != nil {
			return out, err
		}
		var v int
		if err := json.Unmarshal(raw, &v); err != nil {
			return out, fmt.Errorf("decode %s: %w", n.key, err)
		}
		*n.into = v * n.unit
	}
	return out, nil
}

// window is one shift of one employee on a timeline in minutes from the period start.
type window struct {
	date       time.Time
	start, end int
}

func finding(employeeID string, rule contract.ScheduleRuleCode, severity contract.ScheduleSeverity, msg string, day *time.Time, week *time.Time) contract.ScheduleFinding {
	f := contract.ScheduleFinding{EmployeeId: employeeID, RuleCode: rule, Severity: severity, Message: msg}
	if day != nil {
		f.WorkDate = &openapi_types.Date{Time: *day}
	}
	if week != nil {
		f.WeekStart = &openapi_types.Date{Time: *week}
	}
	return f
}

// findingsOf computes the findings of one roster from its stored entries (BR14, BR15). The server alone decides them;
// the client never sends them (AB1). OVERLAP and INACTIVE_EMPLOYEE are BLOCK with no switch. The other five rules are
// WARN and have a Settings switch. DOUBLE_ASSIGNMENT never appears here: the save refuses it (409).
func (s *Service) findingsOf(ctx context.Context, d store.DBTX, head store.GetRosterRow) ([]contract.ScheduleFinding, error) {
	q := store.New(d)
	rules, err := s.ruleSettings(ctx, d, head.CompanyID, head.LocationID, head.PeriodStart.Time)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListFindingRows(ctx, head.ID)
	if err != nil {
		return nil, fmt.Errorf("list finding rows: %w", err)
	}
	out := []contract.ScheduleFinding{}
	periodStart := head.PeriodStart.Time
	byEmployee := map[string][]store.ListFindingRowsRow{}
	order := []string{}
	for _, r := range rows {
		if _, seen := byEmployee[r.EmployeeID]; !seen {
			order = append(order, r.EmployeeID)
		}
		byEmployee[r.EmployeeID] = append(byEmployee[r.EmployeeID], r)
	}
	for _, emp := range order {
		out = append(out, employeeFindings(emp, byEmployee[emp], head, rules, periodStart)...)
	}
	modeFindings, err := s.workModeFindings(ctx, d, head, order, byEmployee, rules)
	if err != nil {
		return nil, err
	}
	out = append(out, modeFindings...)
	// EMPLOYEE_ON_TIME_OFF is WARN with no Settings switch (user decision 6): a reason is the only way past it.
	timeOff, err := s.timeOffFindings(ctx, d, order, byEmployee)
	if err != nil {
		return nil, err
	}
	out = append(out, timeOff...)
	if rules.enabled[contract.EMPTYSHIFT] {
		cells, err := q.ListEmptyShiftCells(ctx, store.ListEmptyShiftCellsParams{
			PeriodStart: head.PeriodStart, PeriodEnd: head.PeriodEnd, CompanyID: head.CompanyID, LocationID: head.LocationID, RosterID: head.ID,
		})
		if err != nil {
			return nil, fmt.Errorf("list empty shift cells: %w", err)
		}
		for _, c := range cells {
			day := c.WorkDate.Time
			out = append(out, finding(c.EmployeeID, contract.EMPTYSHIFT, contract.WARN, "Pegawai belum punya shift pada tanggal ini", &day, nil))
		}
	}
	return out, nil
}

// workModeFindings applies the rules of BR51 to the work-mode entries: MODE_WITHOUT_HOURS (BLOCK, no switch) when the
// pattern day has no period k for an entry of period k, MODE_ON_DAY_OFF and MODE_ARRANGEMENT_MISMATCH (WARN, each
// with a switch). It reads the pattern day once for each employee and date. EMPTY_WORK_MODE needs the calendar of the
// board and is not computed here (plan T59 open item).
func (s *Service) workModeFindings(ctx context.Context, d store.DBTX, head store.GetRosterRow, order []string, byEmployee map[string][]store.ListFindingRowsRow,
	rules ruleSettings) ([]contract.ScheduleFinding, error) {
	var out []contract.ScheduleFinding
	var withMode []string
	for _, emp := range order {
		for _, r := range byEmployee[emp] {
			if r.WorkMode != "" {
				withMode = append(withMode, emp)
				break
			}
		}
	}
	// EMPTY_WORK_MODE looks at every board employee, not only the ones that hold a mode entry.
	var board []store.ListBoardEmployeesRow
	if rules.enabled[contract.EMPTYWORKMODE] {
		var err error
		board, err = store.New(d).ListBoardEmployees(ctx, store.ListBoardEmployeesParams{
			CompanyID: head.CompanyID, RosterID: head.ID, LocationID: head.LocationID, PeriodStart: head.PeriodStart, PeriodEnd: head.PeriodEnd,
		})
		if err != nil {
			return nil, fmt.Errorf("list board: %w", err)
		}
		for _, b := range board {
			if !slices.Contains(withMode, b.ID) {
				withMode = append(withMode, b.ID)
			}
		}
	}
	// One batched read of the pattern days of every employee and date of the roster (D09).
	infos, err := s.planned.PatternInfoBoard(ctx, d, withMode, head.PeriodStart.Time, head.PeriodEnd.Time)
	if err != nil {
		return nil, fmt.Errorf("read pattern days: %w", err)
	}
	if rules.enabled[contract.EMPTYWORKMODE] {
		empty, err := s.emptyWorkMode(ctx, d, head, board, byEmployee, infos)
		if err != nil {
			return nil, err
		}
		out = append(out, empty...)
	}
	for _, emp := range order {
		for _, r := range byEmployee[emp] {
			if r.WorkMode == "" {
				continue
			}
			day := r.WorkDate.Time
			info := infos[plannedwork.BoardKey{EmployeeID: emp, Date: day}]
			switch {
			case info.DayOff:
				if rules.enabled[contract.MODEONDAYOFF] {
					out = append(out, finding(emp, contract.MODEONDAYOFF, contract.WARN, "Tempat kerja diisi pada hari libur pola kerja", &day, nil))
				}
				continue
			case !info.Hours || int(r.PeriodNo) > info.Periods:
				out = append(out, finding(emp, contract.MODEWITHOUTHOURS, contract.BLOCK, "Tempat kerja diisi pada tanggal yang tidak punya jam kerja", &day, nil))
				continue
			}
			mismatch := (r.WorkMode == string(contract.WFA) && info.Arrangement == plannedwork.WorkModeWFO) ||
				(r.WorkMode == string(contract.WFO) && info.Arrangement == plannedwork.WorkModeWFA)
			if mismatch && rules.enabled[contract.MODEARRANGEMENTMISMATCH] {
				out = append(out, finding(emp, contract.MODEARRANGEMENTMISMATCH, contract.WARN, "Tempat kerja berbeda dengan Mode Kerja pegawai", &day, nil))
			}
		}
	}
	return out, nil
}

// emptyWorkMode is EMPTY_WORK_MODE (WARN, BR51): an employee mapped SCHEDULED on a date with a planned pattern day, no
// calendar OFF entry, and no Tempat Kerja in the cell. A day-off cell and a holiday cell give no finding (AC137).
// The calendar port is read once for each date of the period, not for each employee.
func (s *Service) emptyWorkMode(ctx context.Context, d store.DBTX, head store.GetRosterRow, board []store.ListBoardEmployeesRow,
	byEmployee map[string][]store.ListFindingRowsRow, infos map[plannedwork.BoardKey]plannedwork.PatternInfo) ([]contract.ScheduleFinding, error) {
	off := map[time.Time]bool{}
	var out []contract.ScheduleFinding
	for _, b := range board {
		cells := map[time.Time]struct{ mode, dayOff bool }{}
		for _, r := range byEmployee[b.ID] {
			c := cells[r.WorkDate.Time]
			c.mode, c.dayOff = c.mode || r.WorkMode != "", c.dayOff || r.IsDayOff
			cells[r.WorkDate.Time] = c
		}
		for day := head.PeriodStart.Time; !day.After(head.PeriodEnd.Time); day = day.AddDate(0, 0, 1) {
			info := infos[plannedwork.BoardKey{EmployeeID: b.ID, Date: day}]
			if !info.Scheduled || !info.Hours || cells[day].mode || cells[day].dayOff {
				continue
			}
			if _, read := off[day]; !read {
				days, err := s.calendar.DayEntries(ctx, d, head.CompanyID, head.LocationID, day)
				if err != nil {
					return nil, fmt.Errorf("read calendar: %w", err)
				}
				off[day] = false
				for _, c := range days {
					if c.Effect == plannedwork.CalendarOff {
						off[day] = true
					}
				}
			}
			if off[day] {
				continue
			}
			date := day
			out = append(out, finding(b.ID, contract.EMPTYWORKMODE, contract.WARN, "Tempat kerja belum diisi pada tanggal ini", &date, nil))
		}
	}
	return out, nil
}

func minutesOf(hhmmss string) int {
	t, err := time.Parse(time.TimeOnly, hhmmss)
	if err != nil {
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

// employeeFindings applies the per-employee rules to the rows of one employee, ordered by date.
func employeeFindings(emp string, rows []store.ListFindingRowsRow, head store.GetRosterRow, rules ruleSettings, periodStart time.Time) []contract.ScheduleFinding {
	var out []contract.ScheduleFinding
	var windows []window
	offDays := map[int]int{} // week index → explicit days off
	weeks := map[int]bool{}
	// The date rules fire once for a date, however many periods it holds (BR62).
	dated := map[time.Time]bool{}
	for _, r := range rows {
		day := r.WorkDate.Time
		dayIdx := int(day.Sub(periodStart).Hours() / hoursPerDay)
		week := 0
		if rules.weekDays > 0 {
			week = dayIdx / rules.weekDays
		}
		weeks[week] = true
		first := !dated[day]
		dated[day] = true
		if first && r.EmployeeStatus != employeeStatusActive {
			out = append(out, finding(emp, contract.INACTIVEEMPLOYEE, contract.BLOCK, "Status pegawai tidak aktif pada tanggal ini", &day, nil))
		}
		switch {
		case r.IsDayOff:
			offDays[week]++
		case r.WorkMode != "":
			// A work-mode entry has no shift window: its hours come from the pattern (BR46).
		default:
			start := dayIdx*minutesPerDay + minutesOf(r.StartTime)
			end := dayIdx*minutesPerDay + minutesOf(r.EndTime)
			if r.EndsNextDay {
				end += minutesPerDay
			}
			windows = append(windows, window{date: day, start: start, end: end})
		}
		if first && rules.enabled[contract.PLACEMENTMISMATCH] && r.PlacementLocationID != "" && r.PlacementLocationID != head.LocationID {
			out = append(out, finding(emp, contract.PLACEMENTMISMATCH, contract.WARN, "Penempatan pegawai ada di lokasi lain", &day, nil))
		}
		if first && rules.enabled[contract.TIMEZONE] && r.PlacementZone != "" && r.PlacementZone != head.TimeZone {
			out = append(out, finding(emp, contract.TIMEZONE, contract.WARN, "Zona waktu lokasi penempatan berbeda dengan roster", &day, nil))
		}
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].start < windows[j].start })
	for i := 1; i < len(windows); i++ {
		prev, cur := windows[i-1], windows[i]
		gap := cur.start - prev.end
		day := cur.date
		switch {
		case gap < 0:
			out = append(out, finding(emp, contract.OVERLAP, contract.BLOCK, "Dua shift pegawai saling tumpang tindih", &day, nil))
		case rules.enabled[contract.MINREST] && gap < rules.minRestMinutes && !cur.date.Equal(prev.date):
			// MIN_REST is measured between dates: the last period of one date and the first of the next (BR62, AC150).
			// The gap between two periods of one date is a split, not a rest.
			out = append(out, finding(emp, contract.MINREST, contract.WARN,
				fmt.Sprintf("Waktu istirahat antar shift %d jam, kurang dari batas", gap/60), &day, nil))
		}
	}
	if rules.enabled[contract.WEEKLYOFFCOUNT] {
		idx := make([]int, 0, len(weeks))
		for w := range weeks {
			idx = append(idx, w)
		}
		sort.Ints(idx)
		periodDays := int(head.PeriodEnd.Time.Sub(periodStart).Hours()/hoursPerDay) + 1
		for _, w := range idx {
			// BR14: only a full week inside the period is checked; a partial last week is not.
			if rules.weekDays > 0 && (w+1)*rules.weekDays > periodDays {
				continue
			}
			if offDays[w] != rules.weekDaysOff {
				start := periodStart.AddDate(0, 0, w*rules.weekDays)
				out = append(out, finding(emp, contract.WEEKLYOFFCOUNT, contract.WARN,
					fmt.Sprintf("Jumlah hari libur %d, seharusnya %d dalam satu minggu penuh (minggu terakhir yang tidak penuh tidak diperiksa)",
						offDays[w], rules.weekDaysOff), nil, &start))
			}
		}
	}
	return out
}
