package schedule

import (
	"context"
	"encoding/json"
	"fmt"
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
	for _, r := range rows {
		day := r.WorkDate.Time
		dayIdx := int(day.Sub(periodStart).Hours() / hoursPerDay)
		week := 0
		if rules.weekDays > 0 {
			week = dayIdx / rules.weekDays
		}
		weeks[week] = true
		if r.EmployeeStatus != employeeStatusActive {
			out = append(out, finding(emp, contract.INACTIVEEMPLOYEE, contract.BLOCK, "Status pegawai tidak aktif pada tanggal ini", &day, nil))
		}
		if r.IsDayOff {
			offDays[week]++
		} else {
			start := dayIdx*minutesPerDay + minutesOf(r.StartTime)
			end := dayIdx*minutesPerDay + minutesOf(r.EndTime)
			if r.EndsNextDay {
				end += minutesPerDay
			}
			windows = append(windows, window{date: day, start: start, end: end})
		}
		if rules.enabled[contract.PLACEMENTMISMATCH] && r.PlacementLocationID != "" && r.PlacementLocationID != head.LocationID {
			out = append(out, finding(emp, contract.PLACEMENTMISMATCH, contract.WARN, "Penempatan pegawai ada di lokasi lain", &day, nil))
		}
		if rules.enabled[contract.TIMEZONE] && r.PlacementZone != "" && r.PlacementZone != head.TimeZone {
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
		case rules.enabled[contract.MINREST] && gap < rules.minRestMinutes:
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
		for _, w := range idx {
			if offDays[w] != rules.weekDaysOff {
				start := periodStart.AddDate(0, 0, w*rules.weekDays)
				out = append(out, finding(emp, contract.WEEKLYOFFCOUNT, contract.WARN,
					fmt.Sprintf("Jumlah hari libur %d, seharusnya %d dalam satu minggu", offDays[w], rules.weekDaysOff), nil, &start))
			}
		}
	}
	return out
}
