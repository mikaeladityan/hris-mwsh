package app

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// W2 (plan T67): the registry of the shared queue holds the overtime order source, and it is the real one.
func TestAppWiringOvertimeSourceRegistered(t *testing.T) {
	bindings, _ := wiringBindings(t)

	source, ok := bindings.Inbox.Source(overtime.InboxKind)
	if !ok {
		t.Fatalf("the registry has no source of kind %q", overtime.InboxKind)
	}
	if _, ok := source.(*overtime.InboxSource); !ok {
		t.Fatalf("the source of kind %q is %T, want *overtime.InboxSource", overtime.InboxKind, source)
	}
	if n := len(bindings.Inbox.Sources()); n != 1 {
		t.Fatalf("the registry has %d sources, want 1 (overtime; permohonan lists its own rows)", n)
	}
}

// W2 (plan T67): the overtime service has no TimeOffReader consumer today, so no field of overtime takes the reader. The
// shared binding stays the permohonan reader, so a later overtime consumer takes the real one and never the default.
func TestAppWiringTimeOffReaderBoundForOvertime(t *testing.T) {
	bindings, _ := wiringBindings(t)
	if _, isDefault := bindings.TimeOff.(timeoffports.UnwiredTimeOffReader); isDefault || bindings.TimeOff == nil {
		t.Fatalf("TimeOffReader is %T, want the permohonan implementation", bindings.TimeOff)
	}
}

// W2 (plan T67, BR10, AB10): the window port of attendance is the overtime reader, in the API bindings.
func TestAppWiringOvertimeWindowReaderBound(t *testing.T) {
	bindings, _ := wiringBindings(t)
	if _, isDefault := bindings.OvertimeWindows.(attendanceports.NoOvertimeWindows); isDefault || bindings.OvertimeWindows == nil {
		t.Fatalf("OvertimeWindowReader is %T, want the overtime implementation", bindings.OvertimeWindows)
	}
}

// W2 (plan T67, top1-s1-F1): the all-port check. Every port of the time off design has its real implementation in
// production wiring, and none is still a default of platform/timeoffports or platform/attendanceports.
func TestAppWiringPorts(t *testing.T) {
	bindings, _ := wiringBindings(t)

	for name, port := range map[string]any{
		"Ledger": bindings.Ledger, "CompCreditor": bindings.CompCreditor, "TypeReader": bindings.TypeReader,
		"TimeOffReader": bindings.TimeOff, "DayChangeApplier": bindings.DayChange,
		"EffectivePunchReader": bindings.EffectivePunches, "RejudgeScheduler": bindings.Rejudge,
		"OvertimeWindowReader": bindings.OvertimeWindows, "RequestOpener": bindings.RequestOpener,
		"OpenRequestReader": bindings.OpenRequests, "AttendanceRequestApplier": bindings.AttendanceApplier,
	} {
		if port == nil {
			t.Errorf("%s is nil", name)
			continue
		}
		switch port.(type) {
		case timeoffports.UnwiredLedger, timeoffports.UnwiredCompCreditor, timeoffports.UnwiredTypeReader,
			timeoffports.UnwiredTimeOffReader, timeoffports.UnwiredDayChangeApplier,
			attendanceports.NoEffectivePunches, attendanceports.UnwiredRejudgeScheduler,
			attendanceports.NoOvertimeWindows, attendanceports.NoRequestOpener,
			attendanceports.NoOpenRequests, attendanceports.UnwiredApplier:
			t.Errorf("%s is still the default %T", name, port)
		}
	}
}

// W2: the overtime routes answer through the real handler. No token gives 401 from the guard, never the 404 of the router.
func TestOvertimeRoutesAreMounted(t *testing.T) {
	h := testHandler(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/app/overtime/me/orders"},
		{http.MethodPost, "/api/app/overtime/me/orders/00000000-0000-0000-0000-000000000004/accept"},
		{http.MethodGet, "/api/app/overtime/orders"},
		{http.MethodPost, "/api/app/overtime/orders"},
		{http.MethodGet, "/api/app/overtime/realizations"},
		{http.MethodGet, "/api/app/overtime/holiday-work"},
		{http.MethodGet, "/api/app/overtime/lookups/employees"},
	} {
		rec := call(h, route.method, route.path, "X-BFF-Secret", testSecret)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// The seed holds no business role (generic base), so the overtime keys reach an account through the generated catalog.
func TestSeedPermissionsOvertime(t *testing.T) {
	for _, key := range []string{
		rbac.OvertimeRead, rbac.OvertimeOrderCreate, rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove,
		rbac.OvertimeVerify, rbac.OvertimeHolidayWorkValidate,
	} {
		if !slices.Contains(rbac.Keys, key) {
			t.Errorf("the permission catalog lacks %s", key)
		}
	}
}
