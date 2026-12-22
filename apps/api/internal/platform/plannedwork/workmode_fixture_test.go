package plannedwork_test

// cycleVersion inserts a live version of a FIXED or FLEXIBLE pattern with a cycle of weeks (BR61). An anchor of ""
// is null and needs weeks = 1.
func (f *fixture) cycleVersion(patternID, patternType string, versionNo int, from, to string, weeks int, anchor string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, cycle_weeks, cycle_anchor, updated_at)
		VALUES ($1, $2::schedule_pattern_type, $3, daterange($4::date, NULLIF($5, '')::date), $6, NULLIF($7, '')::date, now()) RETURNING id`,
		patternID, patternType, versionNo, from, to, weeks, anchor)
}

// cycleWeek writes the seven rows of one week of a FIXED cycle version: Monday to Friday 08:00-16:00, Saturday from
// 08:00 to saturdayEnd, Sunday off (AC138). weeks is the cycle length of the version.
func (f *fixture) cycleWeek(versionID string, weeks, week int, saturdayEnd string) {
	f.t.Helper()
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday == 7 {
			f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, week_no, cycle_weeks, weekday, is_day_off) VALUES ($1, 'FIXED', $2, $3, 7, true)`,
				versionID, week, weeks)
			continue
		}
		end := "16:00"
		if weekday == 6 {
			end = saturdayEnd
		}
		f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, week_no, cycle_weeks, weekday, is_day_off, start_time, end_time, break_minutes, break_paid)
			VALUES ($1, 'FIXED', $2, $3, $4, false, '08:00', $5::time, 0, false)`, versionID, week, weeks, weekday, end)
	}
}

// splitDay writes one period row of a FIXED weekday of week 1 of a one-week version (BR62).
func (f *fixture) splitDay(versionID string, weekday, period int, start, end string, breakMinutes int) {
	f.t.Helper()
	f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, period_no, is_day_off, start_time, end_time, break_minutes, break_paid)
		VALUES ($1, 'FIXED', $2, $3, false, $4::time, $5::time, $6, false)`, versionID, weekday, period, start, end, breakMinutes)
}

// rosterNoShift inserts a roster of a location with no shift list (BR50).
func (f *fixture) rosterNoShift(locationID, periodStart, periodEnd, status string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_rosters (location_id, period_start, period_end, status, created_by_account_id, updated_by_account_id, updated_at)
		VALUES ($1, $2::date, $3::date, $4::schedule_roster_status, 'acc', 'acc', now()) RETURNING id`, locationID, periodStart, periodEnd, status)
}

// modeEntry inserts a work-mode entry of a period (BR46). An empty area is null.
func (f *fixture) modeEntry(rosterID, employeeID, workDate, mode, areaID string, period int) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, period_no, is_day_off, work_mode, wfa_area_id, updated_at)
		VALUES ($1, $2, $3::date, $4, false, $5::schedule_work_mode, NULLIF($6, ''), now()) RETURNING id`,
		rosterID, employeeID, workDate, period, mode, areaID)
}

// mapArrangements sets the value of the Settings key schedule.work_mode.by_arrangement (BR48). The catalog sync of
// seedSettings wrote the first value; this replaces it.
func (f *fixture) mapArrangements(value string) {
	f.t.Helper()
	f.exec(`UPDATE settings_parameter_versions SET value = $1::jsonb WHERE parameter_key = 'schedule.work_mode.by_arrangement'`, value)
}

// employeeWith is an employee of company A at location A whose assignment has the work arrangement code.
func (f *fixture) employeeWith(arrangementCode string) string {
	f.t.Helper()
	saved := f.workArrangement
	defer func() { f.workArrangement = saved }()
	f.exec(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('work_arrangement', $1, $1, true, now()) ON CONFLICT (kind, code) DO NOTHING`, arrangementCode)
	f.workArrangement = f.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = $1`, arrangementCode)
	return f.standardEmployee()
}

// areaItem inserts an Area WFA item (BR49).
func (f *fixture) areaItem(code string) string {
	f.t.Helper()
	f.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('wfa_area') ON CONFLICT DO NOTHING`)
	return f.item("wfa_area", code)
}
