package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// W2 (plan T66, BR14): the TimeOffReader of production wiring is the permohonan reader. The unwired default fails with
// ErrNotWired; the real one answers an empty map when no request holds the day.
func TestAppWiringTimeOffReaderBound(t *testing.T) {
	bindings, p := wiringBindings(t)
	if _, isDefault := bindings.TimeOff.(timeoffports.UnwiredTimeOffReader); isDefault || bindings.TimeOff == nil {
		t.Fatalf("TimeOffReader is %T, want the permohonan implementation", bindings.TimeOff)
	}
	pair := timeoffports.EmployeeDate{EmployeeID: "00000000-0000-0000-0000-000000000001", Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	got, err := bindings.TimeOff.TimeOffForDates(context.Background(), p.Pool, []timeoffports.EmployeeDate{pair})
	if err != nil || errors.Is(err, timeoffports.ErrNotWired) || len(got) != 0 {
		t.Fatalf("TimeOffForDates = %v, %v; want an empty map and no error", got, err)
	}
}

// W2 (plan T66): the opener and the open request reader of attendance are the permohonan ones, not the no-op defaults,
// and the attendance applier of approved requests is bound for permohonan.
func TestAppWiringRequestOpenerBound(t *testing.T) {
	bindings, p := wiringBindings(t)
	if _, isDefault := bindings.RequestOpener.(attendanceports.NoRequestOpener); isDefault || bindings.RequestOpener == nil {
		t.Fatalf("RequestOpener is %T, want the permohonan implementation", bindings.RequestOpener)
	}
	if _, isDefault := bindings.OpenRequests.(attendanceports.NoOpenRequests); isDefault || bindings.OpenRequests == nil {
		t.Fatalf("OpenRequestReader is %T, want the permohonan implementation", bindings.OpenRequests)
	}
	if _, isDefault := bindings.AttendanceApplier.(attendanceports.UnwiredApplier); isDefault || bindings.AttendanceApplier == nil {
		t.Fatalf("AttendanceRequestApplier is %T, want the attendance implementation", bindings.AttendanceApplier)
	}
	// The real opener refuses a kind that it does not support. The no-op default answers "" and no error.
	_, err := bindings.RequestOpener.OpenRequest(context.Background(), p.Pool, attendanceports.OpenRequestInput{Kind: "NOT_A_KIND"})
	if err == nil {
		t.Fatal("OpenRequest of an unknown kind = nil error, want a refusal by the real opener")
	}
	// The real reader reads the table: an unknown punch id is not open, and the call needs no transaction of attendance.
	open, err := bindings.OpenRequests.OpenRequestPunchIDs(context.Background(), p.Pool, []string{"00000000-0000-0000-0000-000000000002"})
	if err != nil || len(open) != 0 {
		t.Fatalf("OpenRequestPunchIDs = %v, %v; want none and no error", open, err)
	}
}

// W2: the permohonan routes answer through the real handler. No token gives 401 from the guard, never the 404 of the router.
func TestPermohonanRoutesAreMounted(t *testing.T) {
	h := testHandler(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/app/permohonan/me/form-options"},
		{http.MethodGet, "/api/app/permohonan/me/requests"},
		{http.MethodPost, "/api/app/permohonan/me/requests"},
		{http.MethodGet, "/api/app/permohonan/inbox"},
		{http.MethodGet, "/api/app/permohonan/requests"},
		{http.MethodPost, "/api/app/permohonan/requests/00000000-0000-0000-0000-000000000003/decisions"},
		{http.MethodGet, "/api/app/permohonan/form-options"},
	} {
		rec := call(h, route.method, route.path, "X-BFF-Secret", testSecret)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// The seed holds no business role (generic base), so the permohonan keys reach an account through the generated catalog.
func TestSeedPermissionsPermohonan(t *testing.T) {
	for _, key := range []string{rbac.PermohonanRead, rbac.PermohonanApprove, rbac.PermohonanHrStepApprove, rbac.PermohonanCreateOnbehalf} {
		if !slices.Contains(rbac.Keys, key) {
			t.Errorf("the permission catalog lacks %s", key)
		}
	}
}

// top1-s1-F7: the form options of an employee and of HR come from the real leave TypeReader of the bindings. The
// reader gives the attributes that the form needs (Paid, AllowsHalfDay) and never ErrNotWired. This calls the binding that
// permohonan receives; the route tests of permohonan cover the handler on top of it.
func TestFormOptionsThroughLeaveBinding(t *testing.T) {
	bindings, p := wiringBindings(t)
	ctx := context.Background()
	pool := p.Pool

	var company, itemID, employeeID string
	if err := pool.QueryRow(ctx, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('WIRE66', 'Wire 66', now()) RETURNING id`).Scan(&company); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO reference_list_items (kind, code, name, sort_order, active, updated_at)
		VALUES ('leave_type', 'WIRE66-ANNUAL', 'Tahunan Wire 66', 1, true, now()) RETURNING id`).Scan(&itemID); err != nil {
		t.Fatalf("seed leave type item: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO leave_types (item_id, deducts, paid, document_rule, count_basis, allows_half_day, excuses_attendance, updated_at)
		VALUES ($1, 'ANNUAL', true, 'NEVER', 'WORK_DAYS', true, false, now())`, itemID); err != nil {
		t.Fatalf("seed leave type: %v", err)
	}
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, nil) // the account "acc" that the employee row requires
	if err := pool.QueryRow(ctx, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('EMP202601019966', $1, 'acc', 'ACTIVE'::employee_status, 'Pegawai Wire', '2026-01-01', now()) RETURNING id`, company).Scan(&employeeID); err != nil {
		t.Fatalf("seed employee: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM employees WHERE id = $1`, employeeID)
		dbtest.ResetAccessData(t, pool)
		_, _ = pool.Exec(bg, `DELETE FROM leave_types WHERE item_id = $1`, itemID)
		_, _ = pool.Exec(bg, `DELETE FROM reference_list_items WHERE id = $1`, itemID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, company)
	})

	for _, forHR := range []bool{false, true} {
		types, err := bindings.TypeReader.FormOptions(ctx, pool, timeoffports.FormOptionsInput{
			EmployeeID: employeeID, AsOf: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), ForHR: forHR,
		})
		if errors.Is(err, timeoffports.ErrNotWired) {
			t.Fatalf("forHR=%v: the TypeReader is still the unwired default", forHR)
		}
		if err != nil {
			t.Fatalf("forHR=%v: FormOptions: %v", forHR, err)
		}
		i := slices.IndexFunc(types, func(l timeoffports.LeaveType) bool { return l.Code == "WIRE66-ANNUAL" })
		if i < 0 {
			t.Fatalf("forHR=%v: the seeded type is not in %+v", forHR, types)
		}
		if got := types[i]; !got.Paid || !got.AllowsHalfDay || got.Deducts != timeoffports.Deducts("ANNUAL") {
			t.Errorf("forHR=%v: type = %+v, want Paid, AllowsHalfDay, and Deducts ANNUAL from the leave attributes", forHR, got)
		}
	}
	if _, err := bindings.TypeReader.Get(ctx, pool, itemID, time.Now()); err != nil {
		t.Errorf("Get of the seeded type: %v", err)
	}
}
