package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The organization routes are mounted: with the credential and no access token they reach the guard (401).
func TestTheOrganizationRoutesAreMounted(t *testing.T) {
	h := testHandler(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/app/organization/employees/x/assignments"},
		{http.MethodPost, "/api/app/organization/employees/x/assignments"},
		{http.MethodPost, "/api/app/organization/assignments/x/cancel"},
	} {
		rec := call(h, route.method, route.path, "X-BFF-Secret", testSecret)
		if rec.Code != http.StatusUnauthorized || bodyOf(t, rec)["message"] != "Bearer token required" {
			t.Fatalf("%s %s = %d %s, want 401 Bearer token required", route.method, route.path, rec.Code, rec.Body.String())
		}
	}
}

// The organization module reads the Settings through hrsettings.Policy (T15). A POST for a valid primary assignment
// answers 201, and the stored priority is the seeded value of `organization.assignment.priority` (BR2, BR25), not a
// number of the code. The wiring is the real handler, the real policy, and the real seeded catalog.
func TestTheOrganizationWiringReadsThePriorityFromTheSeededSettings(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	scalar := func(sql string, args ...any) string {
		t.Helper()
		var out string
		if err := pool.QueryRow(t.Context(), sql, args...).Scan(&out); err != nil {
			t.Fatalf("query %q: %v", sql, err)
		}
		return out
	}
	const (
		div = "00000000-0000-4000-8000-0000000000d1"
		pos = "00000000-0000-4000-8000-0000000000a1"
	)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	exec(`DELETE FROM locations`)
	exec(`DELETE FROM companies`)
	// The production catalog seeds the first values, as cmd/migrate does. ResetAccessData above truncates the
	// divisions with CASCADE, which also empties the version rows, and the catalog tests of this package empty the
	// tables too. So this test seeds them after the reset and empties them again at the end (resetCatalogTables).
	resetCatalogTables(t, pool)
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	// The first version of each value is effective today in the business zone, as in a real deployment. The handler
	// uses the wall clock, so the test does too.
	wib := time.FixedZone("WIB", 7*60*60)
	y, m, d := time.Now().In(wib).Date()
	if _, err := SyncCatalog(t.Context(), pool, reg, time.Date(y, m, d, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t, nil)
	dbtest.SeedDivision(t, pool, div, "")
	rank := 1
	dbtest.SeedPosition(t, pool, pos, &rank, false)
	dbtest.SeedRole(t, pool, "role", div, pos, nil)
	dbtest.SeedAccount(t, pool, "hr", "ACTIVE", "role")
	dbtest.SeedAccount(t, pool, "emp-acc", "ACTIVE", "role")
	dbtest.SeedRefreshToken(t, pool, "rt-hr", "hr", "fam-hr", time.Hour, false)
	exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	for _, kind := range []string{"employee_type", "location_type"} {
		exec(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1::text, upper('T22_' || $1::text), 'x', true, now())
			ON CONFLICT (kind, code) DO NOTHING`, kind)
	}
	company := scalar(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('WIR', 'WIR', now()) RETURNING id`)
	location := scalar(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'WL', 'WL', (SELECT id FROM reference_list_items WHERE kind = 'location_type' AND code = 'T22_LOCATION_TYPE'), 'Asia/Jakarta', now()) RETURNING id`, company)
	employee := scalar(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('WIR202601010001', $1, 'emp-acc', 'ACTIVE', 'Wiring Employee', '2026-01-01', now()) RETURNING id`, company)
	item := func(kind, code string) string {
		return scalar(`SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}

	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := tokens.EncryptAccess(
		auth.AccessClaims{Sub: "hr", Role: "r", Perms: []string{"employee:read", "employee:manage", "company:access:all"}, Email: "hr@example.test", Fid: "fam-hr"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"idempotency_key":"00000000-0000-4000-8000-000000000001","assignment_type_id":"` + item("assignment_type", "PRIMARY") +
		`","division_id":"` + div + `","position_id":"` + pos + `","location_id":"` + location +
		`","employee_type_id":"` + item("employee_type", "T22_EMPLOYEE_TYPE") + `","work_arrangement_id":"` + item("work_arrangement", "FULL_WFO") +
		// A backdated first row (an employee who joined in 2020) starts before the first version of the Settings
		// value. The write reads the value on the business date of the write, so it must still answer 201.
		`","start_date":"2020-01-06","end_date":null,"manager_id":null}`
	req := httptest.NewRequest(http.MethodPost, "/api/app/organization/employees/"+employee+"/assignments", strings.NewReader(body))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s; want 201", rec.Code, rec.Body.String())
	}
	// The seed of the catalog (00009) lists PRIMARY first. The value comes from the Settings row, so read it there.
	want := scalar(`SELECT value ->> 'PRIMARY' FROM settings_parameter_versions
		WHERE parameter_key = 'organization.assignment.priority' AND scope_level = 'global' AND cancelled_at IS NULL
		ORDER BY effective_from DESC LIMIT 1`)
	if got := scalar(`SELECT priority::text FROM employee_assignments WHERE employee_id = $1`, employee); got != want {
		t.Fatalf("stored priority = %s, want %s from the Settings value", got, want)
	}
}
