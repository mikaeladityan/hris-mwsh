package attendance

import (
	"context"
	"errors"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// PlannedReader is what the module needs from platform/plannedwork. *plannedwork.Reader satisfies it, and a test
// passes a fake that answers up to three occurrences.
type PlannedReader interface {
	ResolveWork(ctx context.Context, d plannedwork.DBTX, employeeID string, workDate time.Time) (plannedwork.Answer, error)
	NextPlannedStart(ctx context.Context, d plannedwork.DBTX, employeeID string, after time.Time) (time.Time, bool, error)
}

// PrivacyReader is the privacy gate (BR26, D8). *privacynotice.Reader satisfies it. It has no default: a missing
// reader is a wiring error, never "not required".
type PrivacyReader interface {
	Status(ctx context.Context, db dbstore.DBTX, employeeID string, businessDate time.Time) (privacynotice.Status, error)
}

// Ports are the interfaces to the modules that do not exist yet (platform/attendanceports). internal/app wires the
// defaults of that package until Permohonan and overtime ship.
type Ports struct {
	Overtime attendanceports.OvertimeOrderReader
	// OvertimeWindows lists every ACTIVE overtime window of a day off (BR7 and BR10 of overtime). It is nil-safe: nil means
	// attendanceports.NoOvertimeWindows, so a day off stays closed. Plan T64 sets it to that default and T67 binds the real
	// reader. T93 removes the old Overtime field.
	OvertimeWindows attendanceports.OvertimeWindowReader
	OpenRequests    attendanceports.OpenRequestReader
	Opener          attendanceports.RequestOpener
}

// Services is what the module needs besides the process dependencies of deps.Deps.
type Services struct {
	Settings *settings.Reader
	Planned  PlannedReader
	Privacy  PrivacyReader
	// Placement gives the location and the Settings subject of an employee on a date. platform/placement implements it.
	Placement settings.PlacementSource
	Ports     Ports
	// TimeOff gives the approved time off of a date to the daily judgment (delta-time-off.md §3). It is nil-safe: nil
	// means no claim, the behavior before time off. internal/app and cmd/worker bind the real reader in plan task T66.
	TimeOff timeoffports.TimeOffReader
}

// validate names the first dependency that is missing. Register panics on this error at start: a punch service with a
// missing gate must never run (D8).
func (s Services) validate() error {
	switch {
	case s.Settings == nil:
		return errors.New("attendance: the settings reader is missing")
	case s.Planned == nil:
		return errors.New("attendance: the planned-work reader is missing")
	case s.Privacy == nil:
		return errors.New("attendance: the privacy reader is missing")
	case s.Placement == nil:
		return errors.New("attendance: the placement source is missing")
	case s.Ports.Overtime == nil:
		return errors.New("attendance: the overtime order reader is missing")
	case s.Ports.OpenRequests == nil:
		return errors.New("attendance: the open request reader is missing")
	case s.Ports.Opener == nil:
		return errors.New("attendance: the request opener is missing")
	}
	return nil
}
