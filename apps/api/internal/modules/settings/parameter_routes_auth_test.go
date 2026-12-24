package settings_test

import (
	"net/http"
	"testing"
)

// AC98 to AC100: the quiet hours page reads and writes through the versions route of the parameter.
// No token answers 401. Reading needs settings:read. Writing needs settings:manage, and a global
// value also needs company:access:all.
func TestTheParameterVersionRoutesAnswer401And403(t *testing.T) {
	e := newEnv(t)
	key := e.maxItems()
	body := func() map[string]any { return e.versionBody("global", nil, 5, "2027-04-01", "Auth check") }

	wantError(t, e.do(http.MethodGet, versionsPath(key), "", nil), http.StatusUnauthorized, "")
	wantError(t, e.do(http.MethodPost, versionsPath(key), "", body()), http.StatusUnauthorized, "")

	nobody := e.staff()
	wantError(t, e.do(http.MethodGet, versionsPath(key), nobody.Token, nil), http.StatusForbidden, "")

	// The reader holds the scope permission too, so the 403 below can come only from the missing settings:manage.
	reader := e.staff("settings:read", "company:access:all")
	wantStatus(t, e.do(http.MethodGet, versionsPath(key), reader.Token, nil), http.StatusOK)
	wantError(t, e.do(http.MethodPost, versionsPath(key), reader.Token, body()), http.StatusForbidden, "")

	noAllCompanies := e.staff("settings:read", "settings:manage")
	wantError(t, e.do(http.MethodPost, versionsPath(key), noAllCompanies.Token, body()), http.StatusForbidden, "FORBIDDEN")
}
