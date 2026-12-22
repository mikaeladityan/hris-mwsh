package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// BR37: during act-as, a correct and a cancel of a version of a sensitive key are refused and change nothing.
func TestDuringActAsACorrectAndACancelOfASensitiveVersionAnswer403ActAsBlocked(t *testing.T) { // BR37
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	versionID := e.version(key, "global", "", "", "4.0", "2027-06-01", "")
	realActor := e.staff()
	token, _, _ := e.actAsToken(realActor, "actas-version", rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)

	put := e.do(http.MethodPut, versionsPath(key)+"/"+versionID, token, e.versionBody("global", nil, 6.5, "2027-06-01", "Koreksi"))
	wantError(t, put, http.StatusForbidden, "ACT_AS_BLOCKED")
	cancel := e.do(http.MethodPost, versionsPath(key)+"/"+versionID+"/cancel", token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()})
	wantError(t, cancel, http.StatusForbidden, "ACT_AS_BLOCKED")

	if v := e.versionRowByID(versionID); v.Value != "4.0" || v.Cancelled {
		t.Fatalf("the version changed: %+v", v)
	}
	if n := e.changeCount(key); n != 0 {
		t.Fatalf("%d settings_changes rows, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}
}
