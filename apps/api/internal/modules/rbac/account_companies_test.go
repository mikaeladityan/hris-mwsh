package rbac_test

import (
	"context"
	"slices"
	"sort"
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
	// The default actor holds the all-companies key (ADR 0035 §3), so it sees and sets every company.
	// A scoped actor comes from scopedActor.
	mustExec(t, s.e.pool, `UPDATE roles SET permissions = permissions || ARRAY['company:access:all'] WHERE id = $1`, s.actorRoleID)
	s.assign = s.e.token(s.actorID, []string{platformrbac.SystemAccountAssign, platformrbac.CompanyAccessAll}, false)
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

// H05: an account that holds company:access:all lists `all: true, count: 0`, even with stored links.
func TestAccountListCountsNoCompanyWhenAllIsTrue(t *testing.T) {
	s := newCompanySetup(t)
	allID := s.target(s.e.fixture("allco3", fixtureOptions{perms: []string{platformrbac.CompanyAccessAll}}).RoleID)
	mustExec(t, s.e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2), ($1, $3)`, allID, s.x, s.y)

	rec := s.e.do("GET", accountBase+"?take=100", s.assign, nil)
	wantStatus(t, rec, 200)
	var list contract.ResponseRbacAccountList
	strictData(t, rec, &list)
	for _, item := range list.Items {
		if item.Id != allID {
			continue
		}
		if item.CompanyAccess == nil || !item.CompanyAccess.All || item.CompanyAccess.Count != 0 {
			t.Fatalf("all-key access with stored links = %+v", item.CompanyAccess)
		}
		return
	}
	t.Fatal("the all-key account is missing from the list")
}

// scopedActor creates an account that holds system:account:assign and activity_log:read (so it holds
// every key of the plain target) and no all-companies key. Its company list is the given ids.
func (s *companySetup) scopedActor(companyIDs ...string) (token, id string) {
	s.counter++
	n := itoa(int64(s.counter))
	role := s.e.fixture("scoped"+n, fixtureOptions{perms: []string{platformrbac.SystemAccountAssign, platformrbac.ActivityLogRead}})
	id = s.e.account("scoped"+n+"@test.local", "ACTIVE", role.RoleID, "Scoped")
	for _, c := range companyIDs {
		mustExec(s.e.t, s.e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, c)
	}
	return s.e.token(id, []string{platformrbac.SystemAccountAssign}, false), id
}

func (s *companySetup) link(accountID string, companyIDs ...string) {
	for _, c := range companyIDs {
		mustExec(s.e.t, s.e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, c)
	}
}

func (s *companySetup) linked(accountID string) []string {
	s.e.t.Helper()
	rows, err := s.e.pool.Query(context.Background(), `SELECT company_id FROM account_companies WHERE account_id = $1`, accountID)
	if err != nil {
		s.e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			s.e.t.Fatal(err)
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func sameIDs(got []string, want ...string) bool {
	want = append([]string(nil), want...)
	sort.Strings(want)
	return slices.Equal(got, want)
}

// T12-F1 (1): S2-F2. A non-system actor manages an account only when it holds every key of the account.
func TestAccountCompaniesRefuseATargetWithKeysTheActorLacks(t *testing.T) {
	s := newCompanySetup(t)
	rich := s.target(s.rich.RoleID) // activity_log:read + master:user:read; the actor lacks the second
	path := accountBase + "/" + rich + "/companies"
	wantError(t, s.e.do("GET", path, s.assign, nil), 403, "ForbiddenError", "FORBIDDEN")
	rec := s.e.do("PUT", path, s.assign, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyA})
	wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN")
	if got := s.linked(rich); len(got) != 0 {
		t.Fatalf("a refused PUT stored %v", got)
	}
	// A system account still passes.
	wantStatus(t, s.e.do("GET", path, s.e.superToken, nil), 200)
}

// T12-F1 (2a): ADR 0035 §5. A company outside the actor scope answers 404 and nothing is written.
func TestAccountCompaniesPutOutsideTheActorScopeIs404(t *testing.T) {
	s := newCompanySetup(t)
	token, _ := s.scopedActor(s.x)
	// The target holds {X}, so it is visible to the actor (an account with an empty list is hidden, BR-R2).
	s.link(s.targetID, s.x)
	rec := s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{s.y}, "idempotency_key": keyA})
	wantError(t, rec, 404, "NotFoundError", "NOT_FOUND")
	rec = s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{s.x, s.y}, "idempotency_key": keyB})
	wantError(t, rec, 404, "NotFoundError", "NOT_FOUND")
	if got := s.linked(s.targetID); !sameIDs(got, s.x) {
		t.Fatalf("a refused PUT changed the list: %v", got)
	}
	// An id inside the scope works.
	wantStatus(t, s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyC}), 200)
	if got := s.linked(s.targetID); !sameIDs(got, s.x) {
		t.Fatalf("linked = %v", got)
	}
}

// T12-F1 (2b): the PUT replaces only the links inside the actor scope.
func TestAccountCompaniesPutKeepsLinksOutsideTheActorScope(t *testing.T) {
	s := newCompanySetup(t)
	token, _ := s.scopedActor(s.x)
	s.link(s.targetID, s.x, s.y)

	// Setting a company inside the scope keeps the outside link too.
	wantStatus(t, s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyB}), 200)
	if linked := s.linked(s.targetID); !sameIDs(linked, s.x, s.y) {
		t.Fatalf("linked = %v", linked)
	}

	// An empty list removes only the link inside the scope. The account then has only the outside link, so it
	// leaves the scope of the actor: this is the last write that the actor can make (user BR1).
	rec := s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{}, "idempotency_key": keyA})
	wantStatus(t, rec, 200)
	var got contract.ResponseRbacAccountCompanies
	strictData(t, rec, &got)
	if len(got.CompanyIds) != 0 {
		t.Fatalf("the reply shows a company outside the scope: %+v", got)
	}
	if linked := s.linked(s.targetID); !sameIDs(linked, s.y) {
		t.Fatalf("linked = %v, want only %s", linked, s.y)
	}
}

// T12-F1 (2c): GET lists only the companies inside the actor scope.
func TestAccountCompaniesGetListsOnlyTheActorScope(t *testing.T) {
	s := newCompanySetup(t)
	token, _ := s.scopedActor(s.x)
	s.link(s.targetID, s.x, s.y)
	rec := s.e.do("GET", s.path(), token, nil)
	wantStatus(t, rec, 200)
	var got contract.ResponseRbacAccountCompanies
	strictData(t, rec, &got)
	if len(got.CompanyIds) != 1 || got.CompanyIds[0] != s.x {
		t.Fatalf("company_ids = %v", got.CompanyIds)
	}
	for _, c := range got.Companies {
		if c.Id != s.x {
			t.Fatalf("a company outside the scope is listed: %+v", c)
		}
	}
	if len(got.Companies) != 1 {
		t.Fatalf("companies = %+v", got.Companies)
	}
}

// T12-F1 (2): an actor cannot widen its own list beyond its scope.
func TestAccountCompaniesActorCannotWidenItsOwnList(t *testing.T) {
	s := newCompanySetup(t)
	token, id := s.scopedActor(s.x)
	own := accountBase + "/" + id + "/companies"
	wantStatus(t, s.e.do("PUT", own, token, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyA}), 200)
	rec := s.e.do("PUT", own, token, map[string]any{"company_ids": []string{s.x, s.y}, "idempotency_key": keyB})
	wantError(t, rec, 404, "NotFoundError", "NOT_FOUND")
	if got := s.linked(id); !sameIDs(got, s.x) {
		t.Fatalf("own list = %v", got)
	}
}

// logTags reads the company tags of the log rows with the description prefix. An untagged row shows as "".
func (s *companySetup) logTags(prefix string) []string {
	s.e.t.Helper()
	rows, err := s.e.pool.Query(context.Background(),
		`SELECT COALESCE(company_id, '') FROM logging_activities WHERE description LIKE $1 ORDER BY company_id NULLS FIRST`, prefix+"%")
	if err != nil {
		s.e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			s.e.t.Fatal(err)
		}
		out = append(out, tag)
	}
	return out
}

// AC-L1 (replace part), A5: Given the list {X} of an account, when an actor replaces it with {Y}, then the log holds
// two rows: one for X and one for Y.
func TestACL1_AReplaceWritesOneRowPerCompanyThatChanged(t *testing.T) {
	s := newCompanySetup(t)
	s.link(s.targetID, s.x)
	prefix := "Akses perusahaan akun " + s.targetID

	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.y}, "idempotency_key": keyA}), 200)

	want := []string{s.x, s.y}
	sort.Strings(want)
	if got := s.logTags(prefix); !slices.Equal(got, want) {
		t.Fatalf("log tags = %v, want %v", got, want)
	}
	// A replay of the same key writes no row.
	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.y}, "idempotency_key": keyA}), 200)
	if got := s.logTags(prefix); len(got) != 2 {
		t.Fatalf("a replay wrote rows: %v", got)
	}
}

// AC-L1: an account with no company before and after writes one untagged row.
func TestACL1_AReplaceOfAnEmptyListWritesOneUntaggedRow(t *testing.T) {
	s := newCompanySetup(t)

	wantStatus(t, s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{}, "idempotency_key": keyA}), 200)

	if got := s.logTags("Akses perusahaan akun " + s.targetID); !slices.Equal(got, []string{""}) {
		t.Fatalf("log tags = %v, want one untagged row", got)
	}
}

// AC-R1 (replace part), AC-L1: Given `hr` with {X} and `u-a` with {X}, when it replaces the list with {X}, then 200 and
// one row tagged X. A forced failure of the log insert rolls the change back (S02).
func TestACR1_AScopedReplaceLogsInItsTransactionAndRollsBackWithIt(t *testing.T) {
	s := newCompanySetup(t)
	token, _ := s.scopedActor(s.x)
	s.link(s.targetID, s.x)
	prefix := "Akses perusahaan akun " + s.targetID

	wantStatus(t, s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{s.x}, "idempotency_key": keyA}), 200)
	if got := s.logTags(prefix); !slices.Equal(got, []string{s.x}) {
		t.Fatalf("log tags = %v, want [%s]", got, s.x)
	}

	mustExec(t, s.e.pool, `CREATE OR REPLACE FUNCTION fail_company_log() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure'; END $$`)
	mustExec(t, s.e.pool, `CREATE TRIGGER fail_company_log BEFORE INSERT ON logging_activities FOR EACH ROW WHEN (NEW.description LIKE 'Akses perusahaan akun%') EXECUTE FUNCTION fail_company_log()`)
	t.Cleanup(func() {
		mustExec(t, s.e.pool, `DROP TRIGGER IF EXISTS fail_company_log ON logging_activities`)
		mustExec(t, s.e.pool, `DROP FUNCTION IF EXISTS fail_company_log()`)
	})
	wantStatus(t, s.e.do("PUT", s.path(), token, map[string]any{"company_ids": []string{}, "idempotency_key": keyB}), 500)
	if got := s.linked(s.targetID); !sameIDs(got, s.x) {
		t.Fatalf("a failed log row did not roll back the list: %v", got)
	}
	if n := queryInt(t, s.e.pool, `SELECT count(*)::int FROM settings_requests WHERE idempotency_key = $1`, keyB); n != 0 {
		t.Fatalf("the key of a rolled-back request stayed: %d", n)
	}
}

// T12-F1 (2d): the all-companies key keeps the full behavior.
func TestAccountCompaniesAllKeyActorSetsAnyCompany(t *testing.T) {
	s := newCompanySetup(t)
	s.link(s.targetID, s.x)
	rec := s.e.do("PUT", s.path(), s.assign, map[string]any{"company_ids": []string{s.y}, "idempotency_key": keyA})
	wantStatus(t, rec, 200)
	if got := s.linked(s.targetID); !sameIDs(got, s.y) {
		t.Fatalf("linked = %v", got)
	}
}
