// Package timeoffports holds the interfaces between the time off modules: permohonan (requests), leave (the
// half-day ledger and leave types), overtime, schedule, and attendance. They live in platform so that no module
// imports another (A02, A03, A08). Every port has a default that fails closed with ErrNotWired. internal/app binds
// the real implementation, and a startup test fails while a default is still bound (N2).
//
// All units are half days: 2 units are one day. Design: docs/modules/leave/flow.md,
// docs/modules/permohonan/flow.md → Cross-module calls, docs/modules/schedule/delta-time-off.md.
package timeoffports

import (
	"context"
	"errors"
	"time"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// DBTX is a pool or the caller's transaction. The caller owns the transaction.
type DBTX = dbstore.DBTX

// ErrNotWired means that a port has no real implementation yet. A caller must treat it as a failure.
var ErrNotWired = errors.New("timeoffports: no implementation is wired for this port")

// ErrLeaveTypeNotFound is what TypeReader.Get returns when the type does not exist or is not visible. A module port
// never leaks a store error such as pgx.ErrNoRows, so the caller maps this sentinel.
var ErrLeaveTypeNotFound = errors.New("timeoffports: leave type not found")

// EmployeeDate is an employee and a local date.
type EmployeeDate struct {
	EmployeeID string
	Date       time.Time
}

// LedgerEntry is one stored ledger row that a call returns. A replay returns the stored rows (AC27).
type LedgerEntry struct {
	ID     string
	Kind   string
	Bucket string
	Units  int
}

// HoldInput asks the ledger to protect units for a request.
type HoldInput struct {
	RequestID  string
	EmployeeID string
	Bucket     string
	Units      int
	// AsOf is the business date of the work location. It decides which lots are usable.
	AsOf time.Time
	// ActorAccountID is the account that causes the entry. It is required for a user action (the 00047 CHECK,
	// leave data.md BR1). A RELEASE that the expiry job writes has no actor, so Release takes none.
	ActorAccountID string
}

// UseInput converts the hold of a request into usage for the given days.
type UseInput struct {
	RequestID string
	Days      []time.Time
	// ActorAccountID is the approver account. It is required (the 00047 CHECK).
	ActorAccountID string
}

// ReverseInput gives units back for days of an approved request that is cancelled.
type ReverseInput struct {
	// SourceRequestID is the approved request that holds the USE entries of the days.
	SourceRequestID string
	// CancellationID is the CANCELLATION request. It is the idempotency reference of the REVERSE operation, so a
	// second cancellation of the same source request on other days is a new operation (S11).
	CancellationID string
	Days           []time.Time
	// ActorAccountID is the approver account of the cancellation. It is required (the 00047 CHECK).
	ActorAccountID string
}

// Balance is the balance of one bucket.
type Balance struct {
	Bucket    string
	Balance   int
	Held      int
	Available int
}

// Ledger is the half-day ledger. leave implements it and never decides a request (BR8). Every call runs in the
// transaction of the caller and is idempotent by the request id.
type Ledger interface {
	Hold(ctx context.Context, tx DBTX, in HoldInput) ([]LedgerEntry, error)
	Use(ctx context.Context, tx DBTX, in UseInput) ([]LedgerEntry, error)
	Release(ctx context.Context, tx DBTX, requestID string) ([]LedgerEntry, error)
	// Reverse is idempotent by in.CancellationID: a replay with the same CancellationID returns the stored entries,
	// and a second cancellation of the same source request has another CancellationID, so it is a new operation.
	// in.SourceRequestID only finds the USE entries of the days.
	Reverse(ctx context.Context, tx DBTX, in ReverseInput) ([]LedgerEntry, error)
	Balances(ctx context.Context, d DBTX, employeeID string, asOf time.Time) ([]Balance, error)
}

// UnwiredLedger is the default ledger. Every call fails with ErrNotWired.
type UnwiredLedger struct{}

// Hold fails with ErrNotWired.
func (UnwiredLedger) Hold(context.Context, DBTX, HoldInput) ([]LedgerEntry, error) {
	return nil, ErrNotWired
}

// Use fails with ErrNotWired.
func (UnwiredLedger) Use(context.Context, DBTX, UseInput) ([]LedgerEntry, error) {
	return nil, ErrNotWired
}

// Release fails with ErrNotWired.
func (UnwiredLedger) Release(context.Context, DBTX, string) ([]LedgerEntry, error) {
	return nil, ErrNotWired
}

// Reverse fails with ErrNotWired.
func (UnwiredLedger) Reverse(context.Context, DBTX, ReverseInput) ([]LedgerEntry, error) {
	return nil, ErrNotWired
}

// Balances fails with ErrNotWired.
func (UnwiredLedger) Balances(context.Context, DBTX, string, time.Time) ([]Balance, error) {
	return nil, ErrNotWired
}

// CreditInput asks leave to credit compensation leave for holiday work.
type CreditInput struct {
	EmployeeID string
	Units      int
	// Source and RecordID name the holiday work record, for example "OVERTIME" and its id. The pair is the
	// idempotency reference: a second call with the same pair creates no second lot.
	Source   string
	RecordID string
	// ActorAccountID is the account that causes the credit (the HR verifier). It is required (the 00047 CHECK).
	ActorAccountID string
}

// CompCreditor credits compensation leave. overtime calls it, leave implements it (BR13).
type CompCreditor interface {
	Credit(ctx context.Context, tx DBTX, in CreditInput) (LedgerEntry, error)
}

// UnwiredCompCreditor is the default creditor. It fails with ErrNotWired, so a validation never reports a credit
// that does not exist.
type UnwiredCompCreditor struct{}

// Credit fails with ErrNotWired.
func (UnwiredCompCreditor) Credit(context.Context, DBTX, CreditInput) (LedgerEntry, error) {
	return LedgerEntry{}, ErrNotWired
}

// Slot is the part of a day that a claim covers.
type Slot string

// The slots of a claim.
const (
	SlotFull      Slot = "FULL"
	SlotMorning   Slot = "MORNING"
	SlotAfternoon Slot = "AFTERNOON"
)

// TimeOffClaim is one approved claim on a day. Two half-day claims on one date give two entries.
type TimeOffClaim struct {
	TypeCode string
	// TypeName is the display name of the leave type, read in the same batch as the claim.
	TypeName          string
	Slot              Slot
	ExcusesAttendance bool
}

// TimeOffReader answers the approved time off of a batch of employee and date pairs. permohonan implements it.
// Only an APPROVED request answers. A pair with no claim is absent from the map.
type TimeOffReader interface {
	TimeOffForDates(ctx context.Context, d DBTX, pairs []EmployeeDate) (map[EmployeeDate][]TimeOffClaim, error)
}

// UnwiredTimeOffReader is the default reader. It fails with ErrNotWired. It never answers "no time off", because
// that would mark an excused day as absent.
type UnwiredTimeOffReader struct{}

// TimeOffForDates fails with ErrNotWired.
func (UnwiredTimeOffReader) TimeOffForDates(context.Context, DBTX, []EmployeeDate) (map[EmployeeDate][]TimeOffClaim, error) {
	return nil, ErrNotWired
}

// DayChangeInput is what permohonan hands to the applier when a day change is approved.
type DayChangeInput struct {
	EmployeeID     string
	WorkDate       time.Time
	Kind           string
	CustomStart    *time.Time
	CustomEnd      *time.Time
	Reason         string
	RequestID      string
	ActorAccountID string
}

// DayChangeApplier writes and removes a schedule day exception inside the approval transaction. schedule
// implements it.
type DayChangeApplier interface {
	// Apply returns the exception id. The same (RequestID, WorkDate) returns the first id.
	Apply(ctx context.Context, tx DBTX, in DayChangeInput) (exceptionID string, err error)
	// Remove cancels the exception rows of a request for the given future dates.
	Remove(ctx context.Context, tx DBTX, requestID string, dates []time.Time, actorAccountID string) error
}

// UnwiredDayChangeApplier is the default applier. It fails with ErrNotWired, so an approval never reports an
// exception that does not exist.
type UnwiredDayChangeApplier struct{}

// Apply fails with ErrNotWired.
func (UnwiredDayChangeApplier) Apply(context.Context, DBTX, DayChangeInput) (string, error) {
	return "", ErrNotWired
}

// Remove fails with ErrNotWired.
func (UnwiredDayChangeApplier) Remove(context.Context, DBTX, string, []time.Time, string) error {
	return ErrNotWired
}

// LeaveType is a leave type with the attributes in force on a date. permohonan copies it into the request snapshot
// (BR12).
type LeaveType struct {
	ID                 string
	Code               string
	Name               string
	Gender             string
	AttachmentRequired bool
	AttachmentAllowed  bool
	// Paid is the leave_types.paid flag. The form option of permohonan shows it (contract PermohonanTypeOption.paid).
	Paid bool
	// AllowsHalfDay is true when a request of the type may cover one morning or one afternoon (leave BR10, BR11). The zero value refuses it.
	AllowsHalfDay bool
	// ExcusesAttendance is the leave_types.excuses_attendance flag: an approved request of the type excuses the absence (BR12).
	ExcusesAttendance bool
	// Deducts names the balance bucket that the type uses. DeductsNone means no ledger call.
	Deducts Deducts
	// CountBasis decides whether days are counted from the work calendar or the plain calendar.
	CountBasis CountBasis
	// The three numbers in force on the AsOf date (BR12). The snapshot of a request copies them.
	MaxDaysPerRequest   int
	BackdateMaxWorkDays int
	AttachmentFromDay   int
}

// Deducts is the balance bucket that a leave type uses.
type Deducts string

// The values of Deducts. They match leave_types.deducts.
const (
	DeductsNone         Deducts = "NONE"
	DeductsAnnual       Deducts = "ANNUAL"
	DeductsCompensatory Deducts = "COMPENSATORY"
)

// CountBasis is how the days of a leave request are counted.
type CountBasis string

// The values of CountBasis. They match leave_types.count_basis.
const (
	CountWorkDays     CountBasis = "WORK_DAYS"
	CountCalendarDays CountBasis = "CALENDAR_DAYS"
)

// FormOptionsInput selects the leave types for a request form.
type FormOptionsInput struct {
	// EmployeeID is the subject employee of the request.
	EmployeeID string
	AsOf       time.Time
	// ForHR is true when HR files the request for another employee, so the options ignore the own-balance view.
	ForHR bool
}

// TypeReader reads leave types for the request form. leave implements it. permohonan calls it.
type TypeReader interface {
	Get(ctx context.Context, d DBTX, typeID string, asOf time.Time) (LeaveType, error)
	FormOptions(ctx context.Context, d DBTX, in FormOptionsInput) ([]LeaveType, error)
}

// UnwiredTypeReader is the default reader. It fails with ErrNotWired.
type UnwiredTypeReader struct{}

// Get fails with ErrNotWired.
func (UnwiredTypeReader) Get(context.Context, DBTX, string, time.Time) (LeaveType, error) {
	return LeaveType{}, ErrNotWired
}

// FormOptions fails with ErrNotWired.
func (UnwiredTypeReader) FormOptions(context.Context, DBTX, FormOptionsInput) ([]LeaveType, error) {
	return nil, ErrNotWired
}

var (
	_ Ledger           = UnwiredLedger{}
	_ CompCreditor     = UnwiredCompCreditor{}
	_ TimeOffReader    = UnwiredTimeOffReader{}
	_ DayChangeApplier = UnwiredDayChangeApplier{}
	_ TypeReader       = UnwiredTypeReader{}
)
