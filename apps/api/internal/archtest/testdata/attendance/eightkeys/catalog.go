package eightkeys

import "example.test/settings"

// Eight of the nine keys of BR30: attendance.request.deadline_days is missing.
var (
	a = settings.NewKey("attendance.break.fallback_allowance_minutes")
	b = settings.NewKey("attendance.clock_in.window_before_minutes")
	c = settings.NewKey("attendance.clock_out.cutoff_hours_after_end")
	d = settings.NewKey("attendance.early_leave.tolerance_minutes")
	e = settings.NewKey("attendance.evidence.retention_months")
	f = settings.NewKey("attendance.flag.action")
	g = settings.NewKey("attendance.gps.max_accuracy_meters")
	h = settings.NewKey("attendance.late.tolerance_minutes")
)
