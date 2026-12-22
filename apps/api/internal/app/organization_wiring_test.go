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

// The Settings adapter of the assignment write (task T15) is not wired yet. The stand-in fails closed: a POST for a
// valid request answers 422 PRIORITY_NOT_SET and writes no row.
func TestTheFailClosedPolicyAnswers422PriorityNotSet(t *testing.T) {
	h := testHandler(t, nil)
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
	exec(`TRUNCATE employees CASCADE`)
	exec(`DELETE FROM locations`)
	exec(`DELETE FROM companies`)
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
		`","start_date":"2026-01-01","end_date":null,"manager_id":null}`
	req := httptest.NewRequest(http.MethodPost, "/api/app/organization/employees/"+employee+"/assignments", strings.NewReader(body))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity || bodyOf(t, rec)["code"] != "PRIORITY_NOT_SET" {
		t.Fatalf("status = %d, body = %s; want 422 PRIORITY_NOT_SET", rec.Code, rec.Body.String())
	}
	if n := scalar(`SELECT count(*)::text FROM employee_assignments WHERE employee_id = $1`, employee); n != "0" {
		t.Fatalf("rows = %s, want 0", n)
	}
}
