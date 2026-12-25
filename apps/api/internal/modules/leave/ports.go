package leave

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Settings is the read of the Settings values that the ports of leave need. A narrow interface keeps the ledger free of
// the scope plumbing of platform/settings: internal/app binds the real reader (plan T65), and a test binds fixed numbers.
type Settings interface {
	// CompExpiryDays is leave.comp.expiry_days in force for the employee on the date (BR14).
	CompExpiryDays(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (int, error)
	// AnnualTerms are leave.annual.period_months and leave.annual.expiry_months in force for the employee on the date.
	// A positive annual adjustment reads them to date its lot (data rule 4).
	AnnualTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (AnnualTerms, error)
	// PeriodMonthsHistory reads leave.annual.period_months for the employee over the dates from to to in one read (D09).
	// The first change has From on or before the date from, so it holds the value on that date. The changes are in order
	// of From. A positive annual adjustment uses it to find the length of every period without a read for each period.
	PeriodMonthsHistory(ctx context.Context, d store.DBTX, employeeID string, from, to time.Time) ([]PeriodMonthsChange, error)
	// TypeNumbers are the three numbers of a leave type in force on the date (BR12).
	TypeNumbers(ctx context.Context, d store.DBTX, typeID string, asOf time.Time) (TypeNumbers, error)
	// TypeNumbersFor reads the numbers of many types in one batch, keyed by type id (D09). A type with no value has the
	// zero TypeNumbers, as TypeNumbers gives.
	TypeNumbersFor(ctx context.Context, d store.DBTX, typeIDs []string, asOf time.Time) (map[string]TypeNumbers, error)
}

// PeriodMonthsChange is one value of leave.annual.period_months and the first date it holds.
type PeriodMonthsChange struct {
	From   time.Time
	Months int
}

// periodMonthsOn is the value that holds on the date. It fails when the history has no value for the date.
func periodMonthsOn(history []PeriodMonthsChange, on time.Time) (int, error) {
	months, found := 0, false
	for _, c := range history {
		if c.From.After(on) {
			break
		}
		months, found = c.Months, true
	}
	if !found {
		return 0, fmt.Errorf("leave: leave.annual.period_months has no value on %s", on.Format(time.DateOnly))
	}
	return months, nil
}

// TypeNumbers are the Settings values at the scope leave type that a request copies into its snapshot.
type TypeNumbers struct {
	MaxDaysPerRequest   int
	BackdateMaxWorkDays int
	AttachmentFromDay   int
}

// Ledger implements timeoffports.Ledger and timeoffports.CompCreditor. It decides no request (BR8).
type Ledger struct {
	settings Settings
	now      func() time.Time
	loc      *time.Location
}

// NewLedger returns the ledger. now is the clock and loc is the business time zone of the deployment. A nil clock
// reads the system time, and a nil location is UTC.
func NewLedger(settings Settings, now func() time.Time, loc *time.Location) *Ledger {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	return &Ledger{settings: settings, now: now, loc: loc}
}

var (
	_ timeoffports.Ledger       = (*Ledger)(nil)
	_ timeoffports.CompCreditor = (*Ledger)(nil)
	_ timeoffports.TypeReader   = (*Types)(nil)
)

// Balances returns the balance, the held units, and the usable units of both buckets on a business date. Available is
// usable(asOf) of data rule 3a: it leaves out lots that lapse on or before the date, so it can be lower than
// balance minus held.
func (l *Ledger) Balances(ctx context.Context, d timeoffports.DBTX, employeeID string, asOf time.Time) ([]timeoffports.Balance, error) {
	// One statement gives the balance, the held units, and the usable units of both buckets from one snapshot (L-AC28).
	rows, err := store.New(d).BalanceSnapshot(ctx, store.BalanceSnapshotParams{EmployeeID: employeeID, AsOf: dateValue(asOf)})
	if err != nil {
		return nil, fmt.Errorf("leave: balance snapshot: %w", err)
	}
	out := make([]timeoffports.Balance, 0, len(rows))
	for _, r := range rows {
		out = append(out, timeoffports.Balance{
			Bucket: r.Bucket, Balance: int(r.BalanceUnits), Held: int(r.HeldUnits), Available: int(r.UsableUnits),
		})
	}
	return out, nil
}

// Credit makes a compensatory lot for holiday work (BR14, AC17). The operation (OVERTIME, record id, CREDIT) is unique,
// so a second call for the same record returns the first entry and makes no second lot.
func (l *Ledger) Credit(ctx context.Context, tx timeoffports.DBTX, in timeoffports.CreditInput) (timeoffports.LedgerEntry, error) {
	if in.ActorAccountID == "" {
		return timeoffports.LedgerEntry{}, errActorRequired
	}
	if in.EmployeeID == "" || in.RecordID == "" || in.Source != refOvertime || in.Units <= 0 || in.Units > maxHoldUnits {
		return timeoffports.LedgerEntry{}, unprocessable("INVALID_CREDIT", "Permintaan kredit cuti pengganti tidak valid")
	}
	if err := lockEmployeeLedger(ctx, tx, in.EmployeeID); err != nil {
		return timeoffports.LedgerEntry{}, err
	}
	if op, found, err := storedOperation(ctx, tx, refOvertime, in.RecordID, opCredit); err != nil {
		return timeoffports.LedgerEntry{}, err
	} else if found {
		entries, err := replayOf(ctx, tx, op)
		if err != nil {
			return timeoffports.LedgerEntry{}, err
		}
		if len(entries) != 1 {
			return timeoffports.LedgerEntry{}, fmt.Errorf("leave: credit operation %s has %d entries", op.ID, len(entries))
		}
		return entries[0], nil
	}

	today := l.businessDate()
	days, err := l.settings.CompExpiryDays(ctx, tx, in.EmployeeID, today)
	if err != nil {
		return timeoffports.LedgerEntry{}, fmt.Errorf("leave: read leave.comp.expiry_days: %w", err)
	}
	if days <= 0 {
		return timeoffports.LedgerEntry{}, fmt.Errorf("leave: leave.comp.expiry_days is %d", days)
	}
	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opCredit, EmployeeID: in.EmployeeID, ReferenceType: refOvertime, ReferenceID: in.RecordID,
		ActorAccountID: db.TextOrNull(in.ActorAccountID), AsOf: dateValue(today),
	})
	if err != nil {
		return timeoffports.LedgerEntry{}, err
	}
	lot, err := store.New(tx).InsertLot(ctx, store.InsertLotParams{
		EmployeeID: in.EmployeeID, Bucket: bucketCompensatory, Source: "COMP_CREDIT", GrantedUnits: int32(in.Units),
		ExpiresOn: dateValue(today.AddDate(0, 0, days)),
	})
	if err != nil {
		return timeoffports.LedgerEntry{}, fmt.Errorf("leave: insert comp lot: %w", err)
	}
	entry, err := appendOrConflict(ctx, tx, entryInput{
		EmployeeID: in.EmployeeID, LotID: lot.ID, OperationID: op.ID, Bucket: bucketCompensatory, Kind: kindCompCredit,
		BalanceUnits: int32(in.Units), ReferenceType: refOvertime, ReferenceID: in.RecordID, OccurredOn: today,
		ActorAccountID: in.ActorAccountID,
	})
	if err != nil {
		return timeoffports.LedgerEntry{}, err
	}
	return toPortEntry(entry), nil
}

// Types implements timeoffports.TypeReader. It reads the item and the attributes of a leave type and the three numbers
// in force from Settings (BR12). It stores no snapshot: permohonan does.
type Types struct {
	settings Settings
}

// NewTypes returns the type reader.
func NewTypes(settings Settings) *Types { return &Types{settings: settings} }

// attachmentFlags maps the document rule of a type. ALWAYS needs a file. FROM_NTH_DAY accepts a file from the start and
// needs one by the threshold of the request, which permohonan counts. NEVER accepts none (BR13).
func attachmentFlags(rule string) (required, allowed bool) {
	switch rule {
	case "ALWAYS":
		return true, true
	case "FROM_NTH_DAY":
		return false, true
	}
	return false, false
}

func typeNotFound() *httpx.AppError {
	return httpx.NotFound("Jenis cuti tidak ditemukan", "LEAVE_TYPE_NOT_FOUND")
}

type typeRow struct {
	ID             string
	Code           string
	Name           string
	Deducts        string
	DocumentRule   string
	CountBasis     string
	EligibleGender string
	// Paid, AllowsHalfDay, and ExcusesAttendance are the leave_types attributes that a request needs (BR10 to BR12).
	Paid              bool
	AllowsHalfDay     bool
	ExcusesAttendance bool
}

func (r typeRow) build(numbers TypeNumbers) timeoffports.LeaveType {
	required, allowed := attachmentFlags(r.DocumentRule)
	return timeoffports.LeaveType{
		ID: r.ID, Code: r.Code, Name: r.Name, Gender: r.EligibleGender,
		AttachmentRequired: required, AttachmentAllowed: allowed,
		Paid: r.Paid, AllowsHalfDay: r.AllowsHalfDay, ExcusesAttendance: r.ExcusesAttendance,
		Deducts: timeoffports.Deducts(r.Deducts), CountBasis: timeoffports.CountBasis(r.CountBasis),
		MaxDaysPerRequest: numbers.MaxDaysPerRequest, BackdateMaxWorkDays: numbers.BackdateMaxWorkDays,
		AttachmentFromDay: numbers.AttachmentFromDay,
	}
}

// Get returns one active type with the numbers in force on asOf. A missing or inactive type returns
// timeoffports.ErrLeaveTypeNotFound, never a store error: the caller maps it.
func (t *Types) Get(ctx context.Context, d timeoffports.DBTX, typeID string, asOf time.Time) (timeoffports.LeaveType, error) {
	row, err := store.New(d).GetLeaveType(ctx, typeID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Active) {
		return timeoffports.LeaveType{}, timeoffports.ErrLeaveTypeNotFound
	}
	if err != nil {
		return timeoffports.LeaveType{}, fmt.Errorf("leave: get leave type: %w", err)
	}
	numbers, err := t.settings.TypeNumbers(ctx, d, row.ID, asOf)
	if err != nil {
		return timeoffports.LeaveType{}, fmt.Errorf("leave: read the numbers of type %s: %w", row.ID, err)
	}
	return typeRow{
		ID: row.ID, Code: row.Code, Name: row.Name, Deducts: row.Deducts, DocumentRule: row.DocumentRule,
		CountBasis: row.CountBasis, EligibleGender: row.EligibleGender.String,
		Paid: row.Paid, AllowsHalfDay: row.AllowsHalfDay, ExcusesAttendance: row.ExcusesAttendance,
	}.build(numbers), nil
}

// FormOptions lists the active types that the subject employee may request, in list order. A type with an eligible
// gender needs the same gender on the employee, and an employee with no gender gets none of them (data rule 8). ForHR
// changes nothing in the list: the options depend on the subject employee, and the own-balance view is a screen concern.
func (t *Types) FormOptions(ctx context.Context, d timeoffports.DBTX, in timeoffports.FormOptionsInput) ([]timeoffports.LeaveType, error) {
	q := store.New(d)
	gender, err := q.GetEmployeeGender(ctx, in.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("Karyawan tidak ditemukan", "EMPLOYEE_NOT_FOUND")
	}
	if err != nil {
		return nil, fmt.Errorf("leave: get employee gender: %w", err)
	}
	rows, err := q.ListActiveLeaveTypes(ctx)
	if err != nil {
		return nil, fmt.Errorf("leave: list leave types: %w", err)
	}
	eligible := make([]typeRow, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.EligibleGender.Valid && r.EligibleGender.String != gender {
			continue
		}
		eligible = append(eligible, typeRow{
			ID: r.ID, Code: r.Code, Name: r.Name, Deducts: r.Deducts, DocumentRule: r.DocumentRule,
			CountBasis: r.CountBasis, EligibleGender: r.EligibleGender.String,
			Paid: r.Paid, AllowsHalfDay: r.AllowsHalfDay, ExcusesAttendance: r.ExcusesAttendance,
		})
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 {
		return []timeoffports.LeaveType{}, nil
	}
	// One batch read of the numbers (D09); the result keeps the list order.
	numbers, err := t.settings.TypeNumbersFor(ctx, d, ids, in.AsOf)
	if err != nil {
		return nil, fmt.Errorf("leave: read the numbers of the form types: %w", err)
	}
	out := make([]timeoffports.LeaveType, 0, len(eligible))
	for _, row := range eligible {
		out = append(out, row.build(numbers[row.ID]))
	}
	return out, nil
}
