package tenthkey

import "example.test/settings"

// The ten keys plus one more: the check must fail and name the extra one.
var (
	z = settings.NewKey("attendance.anomaly.not_clocked_in_after_minutes")
	a = settings.NewKey("attendance.break.fallback_allowance_minutes")
	b = settings.NewKey("attendance.clock_in.window_before_minutes")
	c = settings.NewKey("attendance.clock_out.cutoff_hours_after_end")
	d = settings.NewKey("attendance.early_leave.tolerance_minutes")
	e = settings.NewKey("attendance.evidence.retention_months")
	f = settings.NewKey("attendance.flag.action")
	g = settings.NewKey("attendance.gps.max_accuracy_meters")
	h = settings.NewKey("attendance.late.tolerance_minutes")
	i = settings.NewKey("attendance.request.deadline_days")
	j = settings.NewKey("attendance.tenth.knob")
	// A key of another family is not counted.
	k = settings.NewKey("employee.number.format")
)
