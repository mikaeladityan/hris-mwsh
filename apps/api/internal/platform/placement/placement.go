// Package placement is the shared assignment write code (plan N3, A02, A08). The employee and organization
// modules call it, so neither imports the other. The caller passes the DBTX and owns the transaction: this
// package never opens one (A08), and any error from Add means that the caller must roll back.
//
// Lock order (D14, employee/flow.md): the company advisory lock (step 2, only with a manager), then the
// employee row (step 3). The caller takes the request lock (step 1) before it calls Add, and the account
// session lock and RBAC_GRANT (steps 4 and 5) after it.
package placement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement/store"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

// PrimaryTypeCode is the code of the item of the list assignment_type that means "primary assignment". The
// seed migration creates it and a list item cannot change its code. It is a system invariant, not a business
// value: BR12 ties the account Jabatan to this type (decision of the orchestrator, 2026-12-22).
const PrimaryTypeCode = "PRIMARY"

// The reference list kinds that an assignment row uses.
const (
	kindAssignmentType  = "assignment_type"
	kindEmployeeType    = "employee_type"
	kindWorkArrangement = "work_arrangement"
)

// Employee states that refuse a new row (BR14).
var finalStatuses = map[string]bool{"INACTIVE": true, "CANCELLED": true}

// Error codes of api.md → Errors.
const (
	CodeAssignmentOverlap = "ASSIGNMENT_OVERLAP"
	CodeEmployeeFinal     = "EMPLOYEE_FINAL"
	CodePriorityNotSet    = "PRIORITY_NOT_SET"
	CodeManagerCycle      = "MANAGER_CYCLE"
	CodeInactiveReference = "INACTIVE_REFERENCE"
	CodeBackdateLimit     = "BACKDATE_LIMIT"
	CodeEndDateRule       = "END_DATE_RULE"
	CodeNoJabatanForPair  = "NO_JABATAN_FOR_PAIR"
)

const pgExclusionViolation = "23P01"

// Policy reads the Settings values that an assignment write needs. The organization wiring implements it on the
// Settings reader (BR25: the code holds no value). A fake stands in for it in tests of this package.
type Policy interface {
	// Priority returns the priority of an assignment type on the business date. ok is false when no value exists (BR2).
	Priority(ctx context.Context, d DBTX, typeCode string, businessDate time.Time) (priority int32, ok bool, err error)
	// BackdateMaxDays returns N of BR9.
	BackdateMaxDays(ctx context.Context, d DBTX, businessDate time.Time) (int, error)
}

// Writer adds assignment rows.
type Writer struct {
	policy Policy
	now    func() time.Time
}

// New returns a Writer. now is the clock; a test passes a fixed one.
func New(policy Policy, now func() time.Time) *Writer {
	return &Writer{policy: policy, now: now}
}

// LockCompany takes the company advisory lock (lock step 2). A caller that needs the lock for its own check
// takes it through this function, so the key lives in one place.
func LockCompany(ctx context.Context, d DBTX, companyID string) error {
	if err := store.New(d).LockCompany(ctx, companyID); err != nil {
		return fmt.Errorf("placement: lock company: %w", err)
	}
	return nil
}

// AddInput is one new assignment row (BR1). Dates are local business dates: only the year, month, and day count.
// The end date is the first day that the row no longer applies; nil means no end.
type AddInput struct {
	EmployeeID         string
	AssignmentTypeID   string
	DivisionID         string
	PositionID         string
	LocationID         string
	EmployeeTypeID     string
	WorkArrangementID  string
	ManagerID          *string
	StartsOn           time.Time
	EndsOn             *time.Time
	DecidedByAccountID string
	DecidedByName      string
}

// Added is the result of Add.
type Added struct {
	ID string
	// TypeCode is the code of the assignment type item. Compare it with PrimaryTypeCode.
	TypeCode string
	Priority int32
	// Effective is true when the row applies today (business date in the location time zone): it started and
	// has not ended. ApplyJabatan acts only on an effective primary row (BR12).
	Effective bool
	// ClosedID is the id of the previous live row of the same type that Add closed, or empty.
	ClosedID string
}

// Add writes one assignment row in the caller's transaction (BR1 to BR9, BR14). It validates the references,
// reads the priority snapshot, closes the previous live row of the same type, and inserts. It does not choose
// the account Jabatan (BR12) and does not write the activity log: the caller does both.
func (w *Writer) Add(ctx context.Context, d DBTX, in AddInput) (Added, error) {
	q := store.New(d)

	// Lock step 2, before step 3. The company of an employee never changes, so the plain read is safe.
	if in.ManagerID != nil {
		company, err := q.GetEmployeeCompany(ctx, in.EmployeeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Added{}, httpx.NotFound("Karyawan tidak ditemukan", "")
		}
		if err != nil {
			return Added{}, fmt.Errorf("placement: read company: %w", err)
		}
		if err := LockCompany(ctx, d, company); err != nil {
			return Added{}, err
		}
	}

	// Lock step 3.
	emp, err := q.LockEmployee(ctx, in.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Added{}, httpx.NotFound("Karyawan tidak ditemukan", "")
	}
	if err != nil {
		return Added{}, fmt.Errorf("placement: lock employee: %w", err)
	}
	if finalStatuses[emp.Status] {
		return Added{}, httpx.Conflict("Karyawan sudah berstatus final", CodeEmployeeFinal, nil)
	}

	starts := dateOf(in.StartsOn)
	if in.EndsOn != nil && !dateOf(*in.EndsOn).After(starts) {
		return Added{}, unprocessable(CodeEndDateRule, "Tanggal selesai harus setelah tanggal mulai")
	}

	refs, err := w.checkReferences(ctx, q, emp.CompanyID, in)
	if err != nil {
		return Added{}, err
	}

	// The Settings value is read on the business date of the write, not on the start date: a backdated first row
	// starts before the first version of the value. The row stores the priority that it got.
	priority, ok, err := w.policy.Priority(ctx, d, refs.typeCode, refs.today)
	if err != nil {
		return Added{}, fmt.Errorf("placement: read priority: %w", err)
	}
	if !ok {
		return Added{}, unprocessable(CodePriorityNotSet, "Prioritas untuk tipe penugasan ini belum diatur")
	}

	open, err := q.FindOpenAssignmentOfType(ctx, store.FindOpenAssignmentOfTypeParams{
		EmployeeID: in.EmployeeID, AssignmentTypeID: in.AssignmentTypeID,
	})
	hasOpen := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Added{}, fmt.Errorf("placement: find open row: %w", err)
	}
	if hasOpen {
		openStart := dateOf(open.StartsOn.Time)
		switch {
		case starts.Equal(openStart):
			// The same type already holds this start date: a second row would be empty after the close.
			return Added{}, overlap()
		case starts.Before(openStart):
			return Added{}, unprocessable(CodeBackdateLimit, "Tanggal mulai lebih awal dari tanggal mulai baris yang akan ditutup")
		}
	}

	if err := w.checkBackdate(ctx, d, q, in.EmployeeID, starts, refs.today); err != nil {
		return Added{}, err
	}

	if in.ManagerID != nil {
		if err := checkManager(ctx, q, in, emp.CompanyID, starts); err != nil {
			return Added{}, err
		}
	}

	closedID := ""
	if hasOpen {
		n, err := q.CloseLiveAssignment(ctx, store.CloseLiveAssignmentParams{ID: open.ID, EndsOn: pgDate(starts)})
		if err != nil {
			return Added{}, fmt.Errorf("placement: close row: %w", err)
		}
		if n != 1 {
			// The employee row lock makes this impossible; fail closed if it ever happens.
			return Added{}, overlap()
		}
		closedID = open.ID
	}

	params := store.InsertAssignmentParams{
		EmployeeID: in.EmployeeID, AssignmentTypeID: in.AssignmentTypeID, DivisionID: in.DivisionID,
		PositionID: in.PositionID, LocationID: in.LocationID, EmployeeTypeID: in.EmployeeTypeID,
		WorkArrangementID: in.WorkArrangementID, Priority: priority, StartsOn: pgDate(starts),
		DecidedByAccountID: in.DecidedByAccountID, DecidedByName: in.DecidedByName,
	}
	if in.ManagerID != nil {
		params.ManagerID = pgtype.Text{String: *in.ManagerID, Valid: true}
	}
	if in.EndsOn != nil {
		params.EndsOn = pgDate(dateOf(*in.EndsOn))
	}
	id, err := q.InsertAssignment(ctx, params)
	if err != nil {
		if pgCode(err) == pgExclusionViolation {
			return Added{}, overlap()
		}
		return Added{}, fmt.Errorf("placement: insert row: %w", err)
	}
	effective := !starts.After(refs.today) && (in.EndsOn == nil || refs.today.Before(dateOf(*in.EndsOn)))
	return Added{ID: id, TypeCode: refs.typeCode, Priority: priority, Effective: effective, ClosedID: closedID}, nil
}

type checkedRefs struct {
	typeCode string
	today    time.Time
}

// checkReferences makes sure that every chosen item exists and is active (BR7), that the location belongs to the
// company of the employee (BR5), and returns the type code and the business date of today in the location time zone.
func (w *Writer) checkReferences(ctx context.Context, q *store.Queries, companyID string, in AddInput) (checkedRefs, error) {
	var out checkedRefs
	for _, item := range []struct{ kind, id, label string }{
		{kindAssignmentType, in.AssignmentTypeID, "Tipe penugasan"},
		{kindEmployeeType, in.EmployeeTypeID, "Tipe karyawan"},
		{kindWorkArrangement, in.WorkArrangementID, "Mode kerja"},
	} {
		row, err := q.GetReferenceItem(ctx, store.GetReferenceItemParams{ID: item.id, Kind: item.kind})
		if errors.Is(err, pgx.ErrNoRows) {
			return out, unprocessable(CodeInactiveReference, item.label+" tidak ditemukan")
		}
		if err != nil {
			return out, fmt.Errorf("placement: read %s: %w", item.kind, err)
		}
		if !row.Active {
			return out, unprocessable(CodeInactiveReference, item.label+" tidak aktif")
		}
		if item.kind == kindAssignmentType {
			out.typeCode = row.Code
		}
	}

	division, err := q.GetDivision(ctx, in.DivisionID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !division.Active) {
		return out, unprocessable(CodeInactiveReference, "Divisi tidak ditemukan atau sudah dihapus")
	}
	if err != nil {
		return out, fmt.Errorf("placement: read division: %w", err)
	}
	if _, err := q.GetPosition(ctx, in.PositionID); errors.Is(err, pgx.ErrNoRows) {
		return out, unprocessable(CodeInactiveReference, "Posisi tidak ditemukan")
	} else if err != nil {
		return out, fmt.Errorf("placement: read position: %w", err)
	}

	loc, err := q.GetLocation(ctx, in.LocationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, unprocessable(CodeInactiveReference, "Lokasi tidak ditemukan")
	}
	if err != nil {
		return out, fmt.Errorf("placement: read location: %w", err)
	}
	if loc.CompanyID != companyID {
		return out, httpx.Validation("Lokasi bukan milik perusahaan karyawan", nil)
	}
	if !loc.Active {
		return out, unprocessable(CodeInactiveReference, "Lokasi tidak aktif")
	}
	zone, err := time.LoadLocation(loc.TimeZone)
	if err != nil {
		return out, fmt.Errorf("placement: location time zone %q: %w", loc.TimeZone, err)
	}
	out.today = dateOf(w.now().In(zone))
	return out, nil
}

// checkBackdate applies BR9: the first row of an employee may start on any past date; a later row at most N days back.
func (w *Writer) checkBackdate(ctx context.Context, d DBTX, q *store.Queries, employeeID string, starts, today time.Time) error {
	live, err := q.CountLiveAssignments(ctx, employeeID)
	if err != nil {
		return fmt.Errorf("placement: count rows: %w", err)
	}
	if live == 0 {
		return nil
	}
	days, err := w.policy.BackdateMaxDays(ctx, d, today)
	if err != nil {
		return fmt.Errorf("placement: read backdate limit: %w", err)
	}
	if starts.Before(today.AddDate(0, 0, -days)) {
		return unprocessable(CodeBackdateLimit, fmt.Sprintf("Tanggal mulai melewati batas mundur %d hari", days))
	}
	return nil
}

// checkManager applies BR6: the manager is another employee of the same company, and the chain has no cycle.
func checkManager(ctx context.Context, q *store.Queries, in AddInput, companyID string, starts time.Time) error {
	if *in.ManagerID == in.EmployeeID {
		return unprocessable(CodeManagerCycle, "Karyawan tidak dapat menjadi atasan dirinya sendiri")
	}
	mgr, err := q.GetManager(ctx, *in.ManagerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Validation("Atasan tidak ditemukan", nil)
	}
	if err != nil {
		return fmt.Errorf("placement: read manager: %w", err)
	}
	if mgr.CompanyID != companyID {
		return httpx.Validation("Atasan harus berasal dari perusahaan yang sama", nil)
	}
	arg := store.ManagerChainCycleParams{EmployeeID: in.EmployeeID, ManagerID: *in.ManagerID, StartsOn: pgDate(starts)}
	if in.EndsOn != nil {
		arg.EndsOn = pgDate(dateOf(*in.EndsOn))
	}
	cycle, err := q.ManagerChainCycle(ctx, arg)
	if err != nil {
		return fmt.Errorf("placement: manager cycle check: %w", err)
	}
	if cycle {
		return unprocessable(CodeManagerCycle, "Rantai atasan membentuk siklus")
	}
	return nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func overlap() *httpx.AppError {
	return httpx.Conflict("Penugasan dengan prioritas yang sama bentrok dengan baris yang sudah ada", CodeAssignmentOverlap, nil)
}

// unprocessable is a 422 that carries a stable machine code of api.md.
func unprocessable(code, message string) *httpx.AppError {
	e := httpx.Validation(message, nil)
	e.Code = code
	return e
}

// dateOf drops the time of day and the zone: only the calendar date counts.
func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
