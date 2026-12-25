package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// W1: Ledger, CompCreditor, and TypeReader are the leave implementations, and Ledger and CompCreditor are one object.
func TestAppWiringLeavePortsBound(t *testing.T) {
	bindings, _ := wiringBindings(t)

	ledger, ok := bindings.Ledger.(*leave.Ledger)
	if !ok {
		t.Fatalf("Ledger is %T, want *leave.Ledger", bindings.Ledger)
	}
	creditor, ok := bindings.CompCreditor.(*leave.Ledger)
	if !ok || creditor != ledger {
		t.Fatalf("CompCreditor is %T, want the same *leave.Ledger as Ledger", bindings.CompCreditor)
	}
	if _, ok := bindings.TypeReader.(*leave.Types); !ok {
		t.Fatalf("TypeReader is %T, want *leave.Types", bindings.TypeReader)
	}
}

// The leave routes answer through the real handler: no token gives 401 from the guard, never the 404 of the router.
func TestLeaveRoutesAreMounted(t *testing.T) {
	h := testHandler(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/app/leave/me/balances"},
		{http.MethodGet, "/api/app/leave/balances"},
		{http.MethodGet, "/api/app/leave/types"},
		{http.MethodPost, "/api/app/leave/adjustment-imports/execute"},
	} {
		rec := call(h, route.method, route.path, "X-BFF-Secret", testSecret)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// The seed holds no business role (generic base), so the leave keys reach an account through the generated catalog and
// the production RBAC route (towire-r1-s2-F2). The route refuses a key that the catalog lacks, and the role row keeps the
// keys that it accepted.
func TestSeedPermissionsLeave(t *testing.T) {
	for _, key := range []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust} {
		if !slices.Contains(rbac.Keys, key) {
			t.Errorf("the permission catalog lacks %s", key)
		}
	}

	w := newFlowWorld(t, false)
	admin := w.person("Admin", "", rbac.SystemRoleManage, rbac.CompanyAccessAll, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust)
	// The route and its response schema need GUID ids, and the world roles have text ids: add a role with GUID ids.
	const divisionID, positionID, roleID = "d1a00000-0000-4000-8000-000000000001", "d1a00000-0000-4000-8000-000000000002", "d1a00000-0000-4000-8000-000000000003"
	dbtest.SeedDivision(t, w.pool, divisionID, "")
	dbtest.SeedPosition(t, w.pool, positionID, nil, false)
	dbtest.SeedRole(t, w.pool, roleID, divisionID, positionID, nil)

	rec := w.do(admin, http.MethodPut, "/api/app/rbac/roles/"+roleID+"/permissions", map[string]any{
		"permissions": []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust},
	})
	flowWant(t, rec, http.StatusOK, "")

	for _, key := range []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust} {
		if n := w.count(`SELECT count(*) FROM roles WHERE id = $1 AND $2 = ANY(permissions)`, roleID, key); n != 1 {
			t.Errorf("the role does not hold %s after the update", key)
		}
	}
	flowWant(t, w.do(admin, http.MethodPut, "/api/app/rbac/roles/"+roleID+"/permissions", map[string]any{
		"permissions": []string{"leave:not-a-key"},
	}), http.StatusUnprocessableEntity, "")
}

// BR12: a leave type with no Settings value has zero numbers. The annual terms fail closed with ErrNoValue (BR7).
func TestLeaveSettingsWithoutValues(t *testing.T) {
	pool := dbtest.Pool(t)
	s := NewLeaveSettings(pool, platformsettings.NewReader())
	ctx := context.Background()
	on := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// The catalog sync and the post-sync seed (T68) write the values. A fresh test database has none of the three keys.
	got, err := s.TypeNumbers(ctx, pool, "00000000-0000-0000-0000-0000000000aa", on)
	if err != nil || got != (leave.TypeNumbers{}) {
		t.Fatalf("TypeNumbers = %+v, %v; want zero numbers and no error", got, err)
	}
	if _, err := s.AnnualTerms(ctx, pool, "00000000-0000-0000-0000-0000000000bb", on); !errors.Is(err, platformsettings.ErrNoValue) {
		t.Fatalf("AnnualTerms = %v, want ErrNoValue", err)
	}
}

func TestLeaveUnitsRefuseANegativeCount(t *testing.T) {
	if _, err := units(-1, platformsettings.NewKey("leave.annual.days")); err == nil {
		t.Fatal("units(-1) = nil error, want a refusal")
	}
	if u, err := units(12, platformsettings.NewKey("leave.annual.days")); err != nil || u != 24 {
		t.Fatalf("units(12) = %d, %v; want 24 half days", u, err)
	}
}
