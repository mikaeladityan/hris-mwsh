package app

import (
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// platformBindings holds the real implementation of each platform port of the time off design. The constructor
// newPlatformBindings fills the ports that exist before the time off modules mount (Inbox, DayChange, EffectivePunches,
// Rejudge, OvertimeWindows). The other ports (Ledger, CompCreditor, TypeReader, TimeOff, RequestOpener, OpenRequests,
// AttendanceApplier) are filled when their module mounts in buildHandler (T65 to T67). The all-port check of T67 covers
// every field.
//
// employeestatus is a set of package functions over the append-only status table, with no port and no state.
// A consumer calls employeestatus.IsActiveOn with its own transaction, so it needs no binding.
type platformBindings struct {
	// Inbox is the registry of the shared approval queue. It starts empty: T66 and T67 register their sources.
	Inbox *approvalinbox.Registry
	// DayChange applies a day change of permohonan to the schedule (schedule.Service.DayChangeApplier).
	DayChange timeoffports.DayChangeApplier
	// EffectivePunches reads the worked intervals of a day (attendance).
	EffectivePunches attendanceports.EffectivePunchReader
	// Rejudge inserts the rejudge job inside the caller's transaction (attendance, J02).
	Rejudge attendanceports.RejudgeScheduler
	// Ledger, CompCreditor, and TypeReader are the leave implementations (T65). Ledger and CompCreditor are one object.
	Ledger       timeoffports.Ledger
	CompCreditor timeoffports.CompCreditor
	TypeReader   timeoffports.TypeReader
	// TimeOff, RequestOpener, and OpenRequests are the permohonan implementations (T66). TimeOff serves attendance and the
	// schedule board; the overtime consumer takes it in T67.
	TimeOff           timeoffports.TimeOffReader
	RequestOpener     attendanceports.RequestOpener
	OpenRequests      attendanceports.OpenRequestReader
	AttendanceApplier attendanceports.AttendanceRequestApplier
	// OvertimeWindows is the overtime implementation of the window port (T67). It replaces NoOvertimeWindows.
	OvertimeWindows attendanceports.OvertimeWindowReader
}

// newPlatformBindings builds the bindings from the process dependencies. The schedule service is a second instance
// on the same pool: the applier holds no state besides the pool, the Settings reader, and the clock.
func newPlatformBindings(p ProcessDeps) platformBindings {
	scheduleSvc := schedule.NewService(p.Pool, p.Logger, time.Now, p.Config.BusinessTimeZone).
		WithAttendance(attendance.NewPort()).WithJobs(p.Jobs)
	return platformBindings{
		Inbox:            approvalinbox.NewRegistry(),
		DayChange:        scheduleSvc.DayChangeApplier(),
		EffectivePunches: attendance.NewEffectivePunchReader(),
		Rejudge:          attendance.NewRejudgeScheduler(p.Jobs),
		OvertimeWindows:  overtime.NewWindowReader(),
	}
}
