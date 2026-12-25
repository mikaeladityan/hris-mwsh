package leave

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// countingSettings counts the type-number reads so that a test can prove the batch read (D09).
type countingSettings struct {
	fixedSettings
	single int
	batch  int
}

func (c *countingSettings) TypeNumbers(ctx context.Context, d store.DBTX, typeID string, asOf time.Time) (TypeNumbers, error) {
	c.single++
	return c.fixedSettings.TypeNumbers(ctx, d, typeID, asOf)
}

func (c *countingSettings) TypeNumbersFor(ctx context.Context, d store.DBTX, typeIDs []string, asOf time.Time) (map[string]TypeNumbers, error) {
	c.batch++
	return c.fixedSettings.TypeNumbersFor(ctx, d, typeIDs, asOf)
}

// numbersMarkerSQL is the statement that dbtxSettings runs on the DBTX of the batch read. A traced pool shows in which
// transaction the statement ran (tobl-r4 s1-F1).
const numbersMarkerSQL = `SELECT 'leave type numbers marker'`

// dbtxSettings records the DBTX of each batch read of the type numbers, and runs a marker statement on it, so that a test
// can prove which transaction the read used (s3-F1). The PID of a finished transaction proves nothing: the pool gives the
// same connection to the next transaction.
type dbtxSettings struct {
	fixedSettings
	batchDB []store.DBTX
}

func (d *dbtxSettings) TypeNumbersFor(ctx context.Context, db store.DBTX, typeIDs []string, asOf time.Time) (map[string]TypeNumbers, error) {
	d.batchDB = append(d.batchDB, db)
	if _, err := db.Exec(ctx, numbersMarkerSQL); err != nil {
		return nil, err
	}
	return d.fixedSettings.TypeNumbersFor(ctx, db, typeIDs, asOf)
}

// seedType inserts a list item of the kind leave_type and its attributes row.
func (e *storeEnv) seedType(code, name string, sortOrder int, active bool, deducts, rule, basis string, gender any) string {
	e.t.Helper()
	ctx := context.Background()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT DO NOTHING`)
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO reference_list_items (kind, code, name, sort_order, active, updated_at)
		VALUES ('leave_type', $1, $2, $3, $4, now()) RETURNING id`, code, name, sortOrder, active).Scan(&id)
	if err != nil {
		e.t.Fatalf("seed type item: %v", err)
	}
	mustExec(e.t, e.pool, `INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance, eligible_gender, updated_at)
		VALUES ($1, $2, true, $3, $4, true, true, $5, now())`, id, deducts, rule, basis, gender)
	return id
}

// The form options list the active types with their policy and the numbers in force, for the employee and for HR. A
// type that only women may use is hidden from a man, an inactive type is hidden, and the order follows the list.
func TestLeaveTypeReaderFormOptions(t *testing.T) {
	l := newLedgerEnv(t)
	man := l.employee()
	woman := l.employee()
	mustExec(t, l.pool, `UPDATE employees SET gender = 'MALE'::gender WHERE id = $1`, man)
	mustExec(t, l.pool, `UPDATE employees SET gender = 'FEMALE'::gender WHERE id = $1`, woman)
	nogender := l.employee()

	annual := l.seedType("ANNUAL", "Tahunan", 10, true, "ANNUAL", "NEVER", "WORK_DAYS", nil)
	sick := l.seedType("SICK", "Sakit", 20, true, "NONE", "FROM_NTH_DAY", "CALENDAR_DAYS", nil)
	menstrual := l.seedType("MENS", "Haid", 30, true, "NONE", "ALWAYS", "CALENDAR_DAYS", "FEMALE")
	_ = l.seedType("OLD", "Lama", 5, false, "NONE", "NEVER", "WORK_DAYS", nil)

	// SICK carries the opposite attribute values of ANNUAL, so a reader that drops an attribute fails (BR10, BR11, BR12).
	mustExec(t, l.pool, `UPDATE leave_types SET paid = false, allows_half_day = false, excuses_attendance = false WHERE item_id = $1`, sick)

	settings := &countingSettings{fixedSettings: fixedSettings{numbers: map[string]TypeNumbers{
		annual:    {MaxDaysPerRequest: 12, BackdateMaxWorkDays: 0, AttachmentFromDay: 2},
		sick:      {MaxDaysPerRequest: 30, BackdateMaxWorkDays: 3, AttachmentFromDay: 2},
		menstrual: {MaxDaysPerRequest: 2, BackdateMaxWorkDays: 1, AttachmentFromDay: 1},
	}}}
	reader := NewTypes(settings)
	ctx := context.Background()
	asOf := day("2026-06-01")

	codes := func(types []timeoffports.LeaveType) []string {
		out := make([]string, 0, len(types))
		for _, ty := range types {
			out = append(out, ty.Code)
		}
		return out
	}

	for _, forHR := range []bool{false, true} {
		got, err := reader.FormOptions(ctx, l.pool, timeoffports.FormOptionsInput{EmployeeID: man, AsOf: asOf, ForHR: forHR})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(codes(got), []string{"ANNUAL", "SICK"}) {
			t.Fatalf("forHR %v, a man gets %v, want ANNUAL and SICK", forHR, codes(got))
		}
		if got[0].Deducts != timeoffports.DeductsAnnual || got[0].CountBasis != timeoffports.CountWorkDays ||
			got[0].MaxDaysPerRequest != 12 || got[0].BackdateMaxWorkDays != 0 || got[0].AttachmentFromDay != 2 ||
			got[0].AttachmentAllowed || got[0].AttachmentRequired {
			t.Fatalf("annual option = %+v", got[0])
		}
		if got[1].Deducts != timeoffports.DeductsNone || got[1].CountBasis != timeoffports.CountCalendarDays ||
			got[1].BackdateMaxWorkDays != 3 || !got[1].AttachmentAllowed || got[1].AttachmentRequired {
			t.Fatalf("sick option = %+v", got[1])
		}
		if !got[0].Paid || !got[0].AllowsHalfDay || !got[0].ExcusesAttendance {
			t.Fatalf("annual attributes = %+v, want paid, half day, and excuses attendance", got[0])
		}
		if got[1].Paid || got[1].AllowsHalfDay || got[1].ExcusesAttendance {
			t.Fatalf("sick attributes = %+v, want none of them", got[1])
		}
	}
	// D09: the numbers of all types come in one batch read, not one read per type.
	if settings.single != 0 || settings.batch != 2 {
		t.Fatalf("settings reads: single %d, batch %d; want 0 and 2 (one batch per FormOptions call)", settings.single, settings.batch)
	}

	got, err := reader.FormOptions(ctx, l.pool, timeoffports.FormOptionsInput{EmployeeID: woman, AsOf: asOf})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(codes(got), []string{"ANNUAL", "SICK", "MENS"}) || !got[2].AttachmentRequired || got[2].Gender != "FEMALE" {
		t.Fatalf("a woman gets %+v", got)
	}
	got, err = reader.FormOptions(ctx, l.pool, timeoffports.FormOptionsInput{EmployeeID: nogender, AsOf: asOf})
	if err != nil || !slices.Equal(codes(got), []string{"ANNUAL", "SICK"}) {
		t.Fatalf("an employee with no gender gets %v, %v; want no gendered type", codes(got), err)
	}
	_, err = reader.FormOptions(ctx, l.pool, timeoffports.FormOptionsInput{EmployeeID: "no-such-employee", AsOf: asOf})
	wantAppError(t, err, 404, "EMPLOYEE_NOT_FOUND")
}

// Get returns the type with its numbers. A missing id and an inactive type are 404.
func TestLeaveTypeReaderGet(t *testing.T) {
	l := newLedgerEnv(t)
	annual := l.seedType("ANNUAL", "Tahunan", 10, true, "ANNUAL", "NEVER", "WORK_DAYS", nil)
	old := l.seedType("OLD", "Lama", 5, false, "NONE", "NEVER", "WORK_DAYS", nil)
	free := l.seedType("FREE", "Bebas", 20, true, "NONE", "NEVER", "WORK_DAYS", nil)
	mustExec(t, l.pool, `UPDATE leave_types SET paid = false, allows_half_day = false, excuses_attendance = false WHERE item_id = $1`, free)
	reader := NewTypes(fixedSettings{numbers: map[string]TypeNumbers{annual: {MaxDaysPerRequest: 12, AttachmentFromDay: 2}}})
	ctx := context.Background()

	got, err := reader.Get(ctx, l.pool, annual, day("2026-06-01"))
	if err != nil || got.ID != annual || got.Name != "Tahunan" || got.MaxDaysPerRequest != 12 || got.Deducts != timeoffports.DeductsAnnual {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if !got.Paid || !got.AllowsHalfDay || !got.ExcusesAttendance {
		t.Fatalf("Get annual attributes = %+v, want paid, half day, and excuses attendance", got)
	}
	got, err = reader.Get(ctx, l.pool, free, day("2026-06-01"))
	if err != nil || got.Paid || got.AllowsHalfDay || got.ExcusesAttendance {
		t.Fatalf("Get free = %+v, %v; want none of the attributes", got, err)
	}
	for _, id := range []string{old, "missing"} {
		_, err := reader.Get(ctx, l.pool, id, day("2026-06-01"))
		if err == nil {
			t.Fatalf("Get(%s) must fail", id)
		}
		// The port never leaks a store error or an HTTP error: the caller maps the sentinel.
		if !errors.Is(err, timeoffports.ErrLeaveTypeNotFound) || errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("Get(%s) error = %v, want timeoffports.ErrLeaveTypeNotFound", id, err)
		}
	}
}
