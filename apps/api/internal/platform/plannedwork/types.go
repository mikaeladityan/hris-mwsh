package plannedwork

import (
	"errors"
	"time"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// DBTX is a pool or a transaction. The caller owns the transaction; the reader only reads (A08).
type DBTX = dbstore.DBTX

// ErrEmployeeNotFound means the employee id names no employee.
var ErrEmployeeNotFound = errors.New("plannedwork: employee not found")

// Status is the one status of an answer (BR6). The values equal the spec enum SchedulePlanStatus.
type Status string

// The statuses.
const (
	StatusPlanned             Status = "PLANNED"
	StatusDayOff              Status = "DAY_OFF"
	StatusNoScheduleMatch     Status = "NO_SCHEDULE_MATCH"
	StatusScheduleAmbiguous   Status = "SCHEDULE_AMBIGUOUS"
	StatusSubstituteUndefined Status = "SUBSTITUTE_UNDEFINED"
)

// Reason explains NO_SCHEDULE_MATCH (BR6) or a DAY_OFF of a half day (BR10). The values equal the spec
// enum SchedulePlanReason. The empty Reason means "no reason".
type Reason string

// The reasons.
const (
	ReasonNone              Reason = ""
	ReasonNoAssignment      Reason = "NO_ASSIGNMENT"
	ReasonNoRosterEntry     Reason = "NO_ROSTER_ENTRY"
	ReasonNoPatternVersion  Reason = "NO_PATTERN_VERSION"
	ReasonOutsideEmployment Reason = "OUTSIDE_EMPLOYMENT"
	ReasonHalfDayNoOverlap  Reason = "HALF_DAY_NO_OVERLAP"
	// ReasonNoHoursForMode is a work-mode entry on a date whose resolved pattern holds no hours (SHIFT or none, BR46).
	ReasonNoHoursForMode Reason = "NO_HOURS_FOR_MODE"
)

// WorkMode is the planned work place (BR46). The values equal the spec enum ScheduleWorkMode.
type WorkMode string

// The work modes. The empty WorkMode means none is planned.
const (
	WorkModeNone WorkMode = ""
	WorkModeWFO  WorkMode = "WFO"
	WorkModeWFA  WorkMode = "WFA"
)

// WorkModeSource says where the work place came from (BR47). The values equal the spec enum
// ScheduleWorkModeSource. A PLANNED answer always has one; other statuses have none.
type WorkModeSource string

// The sources.
const (
	SourceNone        WorkModeSource = ""
	SourceRosterEntry WorkModeSource = "ROSTER_ENTRY"
	SourceArrangement WorkModeSource = "ARRANGEMENT"
	SourceNoPlace     WorkModeSource = "NONE"
)

// Kind is the type of the pattern or the source that gave the window. FLEXIBLE lets a later consumer
// (attendance) read the start range of the day from the answer.
type Kind string

// The kinds.
const (
	KindNone     Kind = ""
	KindFixed    Kind = "FIXED"
	KindFlexible Kind = "FLEXIBLE"
	KindShift    Kind = "SHIFT"
)

// Answer is the planned work of one employee on one date (BR19). An id is empty and a number is nil when
// the field does not apply. Times are local times "HH:MM" with no zone; the zone and the UTC instants come
// with the time zone step (BR7).
type Answer struct {
	// WorkDate is the local date asked for.
	WorkDate time.Time
	Status   Status
	Reason   Reason
	// Kind is the type of the pattern version, or SHIFT when a roster entry gave the window.
	Kind Kind

	// LocalStart and LocalEnd are the planned window. For FLEXIBLE they are the core hours (BR1 note in
	// flow.md → Reader resolution). They are empty for DAY_OFF and for a status with no window.
	LocalStart string
	LocalEnd   string
	// EarliestStart and LatestStart are the start range of a FLEXIBLE working day (the contract fields
	// start_window_earliest and start_window_latest, S4). They are empty otherwise.
	EarliestStart string
	LatestStart   string
	// RequiredMinutes is the minimum work duration of a FLEXIBLE working day (S4). Nil otherwise. Kind is the
	// pattern_type of the answer.
	RequiredMinutes *int
	// ShiftCode is the code of the shift of a roster entry.
	ShiftCode string

	// PlannedMinutes is the length of the window in minutes (FLEXIBLE: the minimum work duration). The break
	// is not subtracted. Nil when there is no window.
	PlannedMinutes *int
	BreakMinutes   *int
	BreakPaid      *bool

	// EndsNextDay is true when LocalEnd falls on the day after WorkDate (a cross-midnight shift, BR7).
	EndsNextDay bool
	// TimeZone is the IANA zone of the work location (the effective placement location on the date). It is empty
	// when the employee has no placement on the date; then StartsAt and EndsAt stay zero.
	TimeZone string
	// StartsAt and EndsAt are the UTC instants of the window (BR7).
	StartsAt time.Time
	EndsAt   time.Time
	// HolidayWork is true when a roster entry works a calendar day with the effect OFF (BR8).
	HolidayWork bool

	// The ids of the records that the answer used (BR19, AC28).
	CalendarEntryIDs []string
	// SettingsVersionIDs are the Settings versions that the answer read (BR19, BR20).
	SettingsVersionIDs []string
	AssignmentID       string
	PatternVersionID   string
	RosterEntryID      string
	RosterID           string
	RevisionNo         *int

	// CycleWeek is the week of the pattern cycle that gave the hours (BR61). Nil when no pattern day answered.
	CycleWeek *int
	// OccurrenceNo is the period of this answer on its date, 1 to 3 (BR62). Zero when the answer has no window.
	OccurrenceNo int
	// Occurrences lists every work period of the date in time order (BR62). The fields above are those of the
	// first one. It is empty unless the status is PLANNED. An element holds no Occurrences itself.
	Occurrences []Answer

	// WorkMode, WorkModeSource, WfaAreaID, WfaAreaName, and ArrangementItemID are the work place (BR47). The mode
	// is empty and the source is SourceNone on a DAY_OFF or NO_SCHEDULE_MATCH answer.
	WorkMode          WorkMode
	WorkModeSource    WorkModeSource
	WfaAreaID         string
	WfaAreaName       string
	ArrangementItemID string

	// ExceptionID and ExceptionSource name the live day exception that gave the answer (schedule delta of time off
	// §1). They are empty when no exception applied. An exception beats the pattern and loses to a roster entry.
	ExceptionID     string
	ExceptionSource ExceptionSource
}

// ExceptionSource says who made a day exception. The values equal the spec enum of the planned-work answer.
type ExceptionSource string

// The exception sources.
const (
	ExceptionSourceNone    ExceptionSource = ""
	ExceptionSourceHR      ExceptionSource = "HR"
	ExceptionSourceRequest ExceptionSource = "REQUEST"
)

// ptr returns a pointer to v. The answer holds pointers so that "no value" and zero differ.
func ptr[T any](v T) *T { return &v }
