package rbac_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// T12: company access list of an account (ADR 0035 §2, BR28, AC38).

const (
	keyA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	keyB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	keyC = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

type companySetup struct {
	*accountSetup
	targetID string
	x, y     string // active company ids
	inactive string
}

// company inserts a company; the cleanup removes it, so a test leaves no row behind (L494).
func (e *env) company(code, name string, active bool) string {
	e.t.Helper()
	id := queryString(e.t, e.pool, `INSERT INTO companies (code, legal_name, active, updated_at)
		VALUES ($1, $2, $3, now()) RETURNING id`, code, name, active)
	e.t.Cleanup(func() {
		mustExec(e.t, e.pool, `DELETE FROM account_companies WHERE company_id = $1`, id)
		mustExec(e.t, e.pool, `DELETE FROM companies WHERE id = $1`, id)
	})
	return id
}

func newCompanySetup(t *testing.T) *companySetup {
	t.Helper()
	s := &companySetup{accountSetup: newAccountSetup(t)}
	s.targetID = s.target(s.plain.RoleID)
	s.x = s.e.company("T12X", "Company X", true)
	s.y = s.e.company("T12Y", "Company Y", true)
	s.inactive = s.e.company("T12Z", "Company Z", false)
	return s
}

func (s *companySetup) path() string { return accountBase + "/" + s.targetID + "/companies" }

func TestAccountCompaniesAuth(t *testing.T) {
	s := newCompanySetup(t)
	for _, method := range []string{"GET", "PUT"} {
		var body any
		if method == "PUT" {
			body = map[string]any{"company_ids": []string{}, "idempotency_key": keyA}
		}
		wantError(t, s.e.do(method, s.path(), "", body), 401, "UnauthorizedError", "UNAUTHORIZED")
		wantError(t, s.e.do(method, s.path(), s.roleManager, body), 403, "ForbiddenError", "FORBIDDEN")
		wantError(t, s.e.do(method, s.path(), s.noPerm, body), 403, "ForbiddenError", "FORBIDDEN")
	}
}

func TestAccountCompaniesUnknownAccountIs404(t *testing.T) {
	s := newCompanySetup(t)
	path := accountBase + "/" + missingID + "/companies"
	wantError(t, s.e.do("GET", path, s.assign, nil), 404, "NotFoundError", "NOT_FOUND")
	rec := s.e.do("PUT", path, s.assign, map[string]any{"company_ids": []string{}, "idempotency_key": keyA})
	wantError(t, rec, 404, "NotFoundError", "NOT_FOUND")
}

func TestAccountCompaniesPutValidation422(t *testing.T) {
	s := newCompanySetup(t)
	// An unknown company id.
	rec := s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{missingID}, "idempotency_key": keyA})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
	// An inactive company cannot join a new list.
	rec = s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.inactive}, "idempotency_key": keyB})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
	// A duplicate id and a missing key fail at the request validator.
	rec = s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.x, s.x}, "idempotency_key": keyC})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
	rec = s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.x}})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
	if got := queryInt(t, s.e.pool, `SELECT count(*)::int FROM account_companies WHERE account_id = $1`, s.targetID); got != 0 {
		t.Fatalf("a failed PUT stored %d rows", got)
	}
}

func TestAccountCompaniesGetShowsListAndActiveCompanies(t *testing.T) {
	s := newCompanySetup(t)
	mustExec(t, s.e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, s.targetID, s.x)

	rec := s.e.do("GET", s.path(), s.assign, nil)
	wantStatus(t, rec, 200)
	var got contract.ResponseRbacAccountCompanies
	strictData(t, rec, &got)
	if len(got.CompanyIds) != 1 || got.CompanyIds[0] != s.x || got.HasAllCompanies {
		t.Fatalf("response = %+v", got)
	}
	ids := map[string]bool{}
	for _, c := range got.Companies {
		ids[c.Id] = true
		if !c.Active {
			t.Fatalf("an inactive company is listed: %+v", c)
		}
	}
	if !ids[s.x] || !ids[s.y] || ids[s.inactive] {
		t.Fatalf("companies = %+v", got.Companies)
	}
}

func TestAccountCompaniesGetReportsTheAllKey(t *testing.T) {
	s := newCompanySetup(t)
	all := s.e.fixture("allco", fixtureOptions{perms: []string{platformrbac.CompanyAccessAll}})
	id := s.target(all.RoleID)
	rec := s.e.do("GET", accountBase+"/"+id+"/companies", s.assign, nil)
	wantStatus(t, rec, 200)
	var got contract.ResponseRbacAccountCompanies
	strictData(t, rec, &got)
	if !got.HasAllCompanies || len(got.CompanyIds) != 0 {
		t.Fatalf("response = %+v", got)
	}
}

func TestAccountCompaniesPutReplacesAndAppliesOnTheNextRequest(t *testing.T) {
	s := newCompanySetup(t)
	user := auth.User{ID: s.targetID}
	scope := func() platformrbac.Scope {
		t.Helper()
		got, err := platformrbac.CompanyScope(context.Background(), s.e.pool, user)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := scope(); got.All || len(got.IDs) != 0 {
		t.Fatalf("start scope = %+v", got)
	}

	rec := s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.x, s.y}, "idempotency_key": keyA})
	wantStatus(t, rec, 200)
	var got contract.ResponseRbacAccountCompanies
	strictData(t, rec, &got)
	if len(got.CompanyIds) != 2 {
		t.Fatalf("response = %+v", got)
	}
	if sc := scope(); !sc.Allows(s.x) || !sc.Allows(s.y) {
		t.Fatalf("scope after PUT = %+v", sc)
	}

	// The list is replaced as a whole: y leaves, and an empty list removes the rest.
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyB}), 200)
	if sc := scope(); !sc.Allows(s.x) || sc.Allows(s.y) {
		t.Fatalf("scope after replace = %+v", sc)
	}
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{}, "idempotency_key": keyC}), 200)
	if sc := scope(); sc.Allows(s.x) || len(sc.IDs) != 0 {
		t.Fatalf("scope after clear = %+v", sc)
	}
}

func TestAccountCompaniesPutWritesOneActivityRow(t *testing.T) {
	s := newCompanySetup(t)
	before := len(s.e.activityLog())
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyA}), 200)
	if after := len(s.e.activityLog()); after != before+1 {
		t.Fatalf("activity rows %d -> %d", before, after)
	}
	if got := s.e.lastActivity(); got.Activity != "UPDATE" || got.Email != "actor@test.local" {
		t.Fatalf("activity = %+v", got)
	}
	// A GET writes none.
	wantStatus(t, s.e.do("GET", s.path(), s.assign, nil), 200)
	if after := len(s.e.activityLog()); after != before+1 {
		t.Fatalf("a GET wrote an activity row: %d", after)
	}
}

func TestAccountCompaniesPutIdempotency(t *testing.T) {
	s := newCompanySetup(t)
	body := map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyA}
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, body), 200)
	rows := len(s.e.activityLog())

	// The same key and body replays the result and writes no second activity row.
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, body), 200)
	if got := len(s.e.activityLog()); got != rows {
		t.Fatalf("replay wrote an activity row: %d -> %d", rows, got)
	}

	// The same key with another body is a reuse.
	rec := s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.y}, "idempotency_key": keyA})
	wantError(t, rec, 409, "ConflictError", "IDEMPOTENCY_KEY_REUSED")
	if got := queryString(t, s.e.pool, `SELECT company_id FROM account_companies WHERE account_id = $1`, s.targetID); got != s.x {
		t.Fatalf("stored company = %s", got)
	}
}

func TestAccountListShowsCompanyAccess(t *testing.T) {
	s := newCompanySetup(t)
	mustExec(t, s.e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2), ($1, $3)`, s.targetID, s.x, s.y)
	allID := s.target(s.e.fixture("allco2", fixtureOptions{perms: []string{platformrbac.CompanyAccessAll}}).RoleID)

	rec := s.e.do("GET", accountBase+"?take=100", s.assign, nil)
	wantStatus(t, rec, 200)
	var list contract.ResponseRbacAccountList
	strictData(t, rec, &list)
	seen := 0
	for _, item := range list.Items {
		if item.CompanyAccess == nil {
			t.Fatalf("company_access is missing for %s", item.Email)
		}
		switch item.Id {
		case s.targetID:
			seen++
			if item.CompanyAccess.All || item.CompanyAccess.Count != 2 {
				t.Fatalf("target access = %+v", item.CompanyAccess)
			}
		case allID:
			seen++
			if !item.CompanyAccess.All || item.CompanyAccess.Count != 0 {
				t.Fatalf("all-key access = %+v", item.CompanyAccess)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("seen %d of 2 accounts", seen)
	}
}
