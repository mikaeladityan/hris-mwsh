// Package attendanceports holds the four interfaces between the attendance module and the modules that do not exist
// yet: Permohonan (requests) and overtime (docs/modules/attendance/flow.md → Cross-module calls). They live in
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

var (
	_ AttendanceRequestApplier = UnwiredApplier{}
	_ OpenRequestReader        = NoOpenRequests{}
	_ RequestOpener            = NoRequestOpener{}
	_ OvertimeOrderReader      = NoOvertimeOrders{}
)
