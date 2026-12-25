// Package attendanceports holds the interfaces between the attendance module and the modules that do not exist
// yet: Permohonan (requests) and overtime (docs/modules/attendance/flow.md → Cross-module calls). The time off
// delta adds EffectivePunchReader, OvertimeWindowReader, and RejudgeScheduler. They live in
// platform so that no module imports another (A02, A03, A08). Each has a default that internal/app wires until the
// real module ships. The privacy gate has no port here: attendance reads platform/privacynotice directly (D8).
//
// A default fails closed where a wrong answer would let a punch through (the overtime order), answers "none" where
// no request can exist yet (open requests), and is a no-op where the README says so (the request opener).
package attendanceports

import (
	"context"
	"errors"
	"time"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// DBTX is a pool or the caller's transaction. The caller owns the transaction.
type DBTX = dbstore.DBTX

// ErrNotWired means that a port has no real implementation yet. A caller must treat it as a failure.
var ErrNotWired = errors.New("attendanceports: no implementation is wired for this port")

// RequestKind is the kind of a Permohonan request. The values equal the enum `attendance_request_kind` of data.md.
type RequestKind string

// The request kinds.
const (
	RequestForgotClockIn          RequestKind = "FORGOT_CLOCK_IN"
	RequestForgotClockOut         RequestKind = "FORGOT_CLOCK_OUT"
	RequestDeviceOrNetworkFailure RequestKind = "DEVICE_OR_NETWORK_FAILURE"
	RequestLateReason             RequestKind = "LATE_REASON"
	RequestEarlyLeaveReason       RequestKind = "EARLY_LEAVE_REASON"
	RequestOutOfZoneReview        RequestKind = "OUT_OF_ZONE_REVIEW"
)

// RequestKinds lists every kind, in the order of the database enum.
func RequestKinds() []RequestKind {
	return []RequestKind{
		RequestForgotClockIn, RequestForgotClockOut, RequestDeviceOrNetworkFailure,
		RequestLateReason, RequestEarlyLeaveReason, RequestOutOfZoneReview,
	}
}

// ApplyInput is what Permohonan hands to the applier when a request is approved (BR23).
type ApplyInput struct {
	EmployeeID   string
	WorkDate     time.Time
	OccurrenceNo int
	Kind         RequestKind
	// NewIn and NewOut are the requested effective times. A kind that sets none leaves them nil.
	NewIn, NewOut *time.Time
	Reason        string
	// RequestID is the id of the Permohonan request. Attendance keeps it on the correction (no foreign key).
	RequestID string
	// ActorAccountID is the account of the approver.
	ActorAccountID string
}

// AttendanceRequestApplier applies an approved request inside the approval transaction of Permohonan (BR23). The
// attendance module implements it; Permohonan calls it. It returns the id of the correction it wrote.
type AttendanceRequestApplier interface {
	ApplyRequest(ctx context.Context, tx DBTX, in ApplyInput) (correctionID string, err error)
}

// UnwiredApplier is the default applier. It applies nothing and fails with ErrNotWired, so an approval can never
// report a correction that does not exist (AC30).
type UnwiredApplier struct{}

// ApplyRequest fails with ErrNotWired.
func (UnwiredApplier) ApplyRequest(context.Context, DBTX, ApplyInput) (string, error) {
	return "", ErrNotWired
}

// OpenRequestReader tells which punches have an open request. The retention job skips their evidence (BR25).
type OpenRequestReader interface {
	// OpenRequestPunchIDs returns the subset of punchIDs that an open request names.
	OpenRequestPunchIDs(ctx context.Context, d DBTX, punchIDs []string) (map[string]bool, error)
}

// NoOpenRequests is the default reader: with no Permohonan, no request is open.
type NoOpenRequests struct{}

// OpenRequestPunchIDs answers none.
func (NoOpenRequests) OpenRequestPunchIDs(context.Context, DBTX, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

// OpenRequestInput is what attendance hands to the opener (BR10).
type OpenRequestInput struct {
	EmployeeID string
	PunchID    string
	Kind       RequestKind
}

// RequestOpener opens a request for the employee, inside the transaction of a punch (BR10: OUT_OF_ZONE_REVIEW).
type RequestOpener interface {
	// OpenRequest returns the id of the request, or "" when none was opened.
	OpenRequest(ctx context.Context, tx DBTX, in OpenRequestInput) (requestID string, err error)
}

// NoRequestOpener is the default opener: a no-op until Permohonan ships. A punch is not refused for a missing module.
type NoRequestOpener struct{}

// OpenRequest opens nothing.
func (NoRequestOpener) OpenRequest(context.Context, DBTX, OpenRequestInput) (string, error) {
	return "", nil
}

// OvertimeOrder is the window of an approved overtime order on a day off (BR18, AC76). Both are UTC instants.
type OvertimeOrder struct {
	// OrderID is the id of the overtime order. OvertimeWindowReader fills it, and attendance stores it on the
	// occurrence record to match a later punch to the same order, not to an identical cancelled one (amendment A7).
	// The old OvertimeOrderReader leaves it empty.
	OrderID          string
	StartsAt, EndsAt time.Time
}

// OvertimeOrderReader tells which approved overtime order covers a day off (BR18). The Clock In window of the order
// opens before its start by the Settings minutes and closes at its end, like a planned period.
type OvertimeOrderReader interface {
	// ApprovedOrder returns the order of the employee on the local date, and false when none is approved.
	ApprovedOrder(ctx context.Context, d DBTX, employeeID string, day time.Time) (OvertimeOrder, bool, error)
}

// NoOvertimeOrders is the default reader. It fails closed: no order exists, so a day off stays closed.
type NoOvertimeOrders struct{}

// ApprovedOrder answers none.
func (NoOvertimeOrders) ApprovedOrder(context.Context, DBTX, string, time.Time) (OvertimeOrder, bool, error) {
	return OvertimeOrder{}, false, nil
}

// CalendarDate is a local calendar day: year, month, and day only. It has no clock time and no zone, so two
// forms of the same local day are one map key.
type CalendarDate struct {
	Year  int
	Month time.Month
	Day   int
}

// DateOf returns the calendar day of t in the zone of t. The caller passes the local day of the work location.
func DateOf(t time.Time) CalendarDate {
	y, m, d := t.Date()
	return CalendarDate{Year: y, Month: m, Day: d}
}

// Time returns midnight UTC of the day.
func (c CalendarDate) Time() time.Time {
	return time.Date(c.Year, c.Month, c.Day, 0, 0, 0, 0, time.UTC)
}

// EmployeeDate is an employee and a local date. It is a map key (s2-F1).
type EmployeeDate struct {
	EmployeeID string
	Date       CalendarDate
}

// NewEmployeeDate builds the key from the local day of t.
func NewEmployeeDate(employeeID string, t time.Time) EmployeeDate {
	return EmployeeDate{EmployeeID: employeeID, Date: DateOf(t)}
}

// WorkedInterval is one effective Clock In and Clock Out pair. In and Out are UTC instants. An open Clock In has a
// nil Out and Open = true. The port returns intervals only: the caller owns the minute math.
type WorkedInterval struct {
	In, Out *time.Time
	Open    bool
}

// EffectivePunchReader answers the worked intervals of a batch of employee and date pairs. attendance implements it;
// overtime reads it. An interval sits under the local date of its Clock In. A pair with no punch is absent from the map.
type EffectivePunchReader interface {
	EffectivePunches(ctx context.Context, d DBTX, pairs []EmployeeDate) (map[EmployeeDate][]WorkedInterval, error)
}

// NoEffectivePunches is the default reader. It answers an empty map: no punch, no overtime.
type NoEffectivePunches struct{}

// EffectivePunches answers none.
func (NoEffectivePunches) EffectivePunches(context.Context, DBTX, []EmployeeDate) (map[EmployeeDate][]WorkedInterval, error) {
	return map[EmployeeDate][]WorkedInterval{}, nil
}

// OvertimeWindowReader lists the windows of all ACTIVE overtime orders of an employee on a local date. Several orders
// can share one date. It replaces the single-window OvertimeOrderReader, which T93 removes.
type OvertimeWindowReader interface {
	// ActiveOrderWindows returns the windows ordered by start, each with the OrderID of its order. An empty list means
	// that no order is active.
	ActiveOrderWindows(ctx context.Context, d DBTX, employeeID string, day time.Time) ([]OvertimeOrder, error)
}

// NoOvertimeWindows is the default reader. It fails closed: no window exists, so a day off stays closed.
type NoOvertimeWindows struct{}

// ActiveOrderWindows answers none.
func (NoOvertimeWindows) ActiveOrderWindows(context.Context, DBTX, string, time.Time) ([]OvertimeOrder, error) {
	return nil, nil
}

// RejudgeScheduler schedules a new judgment of the days of a batch of pairs. attendance implements it. The caller
// runs it inside its approval or cancel transaction, so the job exists exactly when that transaction commits.
type RejudgeScheduler interface {
	Schedule(ctx context.Context, tx DBTX, pairs []EmployeeDate) error
}

// UnwiredRejudgeScheduler is the default scheduler. It fails with ErrNotWired, so an approval without a real
// scheduler rolls back and never leaves a judged day stale.
type UnwiredRejudgeScheduler struct{}

// Schedule fails with ErrNotWired.
func (UnwiredRejudgeScheduler) Schedule(context.Context, DBTX, []EmployeeDate) error {
	return ErrNotWired
}

var (
	_ EffectivePunchReader     = NoEffectivePunches{}
	_ OvertimeWindowReader     = NoOvertimeWindows{}
	_ RejudgeScheduler         = UnwiredRejudgeScheduler{}
	_ AttendanceRequestApplier = UnwiredApplier{}
	_ OpenRequestReader        = NoOpenRequests{}
	_ RequestOpener            = NoRequestOpener{}
	_ OvertimeOrderReader      = NoOvertimeOrders{}
)
