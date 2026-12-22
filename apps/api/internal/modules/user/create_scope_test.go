package user_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// createBody is the body of POST /users in the scope world. companies nil leaves the key out.
func createBody(address string, companies any) map[string]any {
	body := map[string]any{"email": address, "password": strongPassword, "role_id": scopeRoleT, "first_name": "Created"}
	if companies != nil {
		body["company_ids"] = companies
	}
	return body
}

// accountCount counts the accounts with the email: 0 proves that a refused create left nothing.
func (e *env) accountCount(address string) int {
	e.t.Helper()
	return queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE email = $1`, address)
}

// accountList reads the company access list of an account, sorted.
func (e *env) accountList(accountID string) []string {
	e.t.Helper()
	return queryOne[[]string](e, `SELECT COALESCE(array_agg(company_id ORDER BY company_id), '{}'::text[]) FROM account_companies WHERE account_id = $1`, accountID)
}

// logCompanies reads the company tags of the log rows with the description. An untagged row shows as "".
func (e *env) logCompanies(description string) []string {
	e.t.Helper()
	return queryOne[[]string](e, `SELECT COALESCE(array_agg(COALESCE(company_id, '') ORDER BY company_id NULLS FIRST), '{}'::text[]) FROM logging_activities WHERE description = $1`, description)
}

func (e *env) createAs(ids map[string]string, key string, body map[string]any) map[string]any {
	e.t.Helper()
	return data(e.t, e.do(http.MethodPost, base, e.adminToken(ids, key), body), 201)
}

// AC7: Given `hr-a`, when it creates an account with `company_ids` {CA}, then the answer is 201 and the list of the
// new account is {CA}.
func TestAC7_ANonAllActorCreatesAnAccountInsideItsScope(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")

	created := e.createAs(ids, "hr-a", createBody("in-scope@example.test", []string{scopeCompanyA}))

	if got := e.accountList(created["id"].(string)); !slices.Equal(got, []string{scopeCompanyA}) {
		t.Fatalf("list = %v, want [CA]", got)
	}
	if created["company_count"] != float64(1) {
		t.Fatalf("company_count = %v, want 1", created["company_count"])
	}
}

// AC7: Given `hr-a`, when it creates an account with `company_ids` {CB}, then the answer is 404 and no account row
// exists. A list with CA and an id that does not exist answers 404 too: the scope check comes before 422.
func TestAC7_AnIdOutOfScopeAnswers404BeforeAnyValidationAndCreatesNothing(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")
	token := e.adminToken(ids, "hr-a")

	cases := []struct {
		name      string
		companies []string
	}{
		{"CB only", []string{scopeCompanyB}},
		{"CA and CB", []string{scopeCompanyA, scopeCompanyB}},
		{"CA and an unknown id", []string{scopeCompanyA, gid(9999)}},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			address := "out-of-scope-" + string(rune('a'+i)) + "@example.test"
			wantError(t, e.do(http.MethodPost, base, token, createBody(address, c.companies)), 404, "NotFoundError", "NOT_FOUND", "")
			if n := e.accountCount(address); n != 0 {
				t.Fatalf("accounts with the email = %d, want 0", n)
			}
		})
	}
}

// AC7: Given `hr-a`, when it creates an account with an empty `company_ids`, then the answer is 422 on `company_ids`
// and no account row exists. A null list and a missing key answer the same.
func TestAC7_ANonAllActorWithoutACompanyGets422OnCompanyIds(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")
	token := e.adminToken(ids, "hr-a")

	bodies := map[string]map[string]any{
		"empty list":  createBody("empty-list@example.test", []string{}),
		"null":        {"email": "null-list@example.test", "password": strongPassword, "role_id": scopeRoleT, "first_name": "Created", "company_ids": nil},
		"missing key": createBody("missing-key@example.test", nil),
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			rec := e.do(http.MethodPost, base, token, body)
			wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
			if !containsPath(rec.Body.String(), "company_ids") {
				t.Fatalf("422 does not name company_ids: %s", rec.Body.String())
			}
			if n := e.accountCount(body["email"].(string)); n != 0 {
				t.Fatalf("accounts with the email = %d, want 0", n)
			}
		})
	}
}

func containsPath(body, path string) bool {
	return strings.Contains(body, `"`+path+`"`)
}

// AC8: Given `group`, when it creates an account with an empty or a missing `company_ids`, then the answer is 201 and
// the list is empty; `hr-a` cannot see the account.
func TestAC8_AnAllScopeActorMayLeaveTheListEmpty(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")

	for name, companies := range map[string]any{"empty list": []string{}, "missing key": nil} {
		t.Run(name, func(t *testing.T) {
			address := "group-" + name[:3] + "@example.test"
			created := e.createAs(ids, "group", createBody(address, companies))
			id := created["id"].(string)

			if got := e.accountList(id); len(got) != 0 {
				t.Fatalf("list = %v, want empty", got)
			}
			wantError(t, e.do(http.MethodGet, base+"/"+id, e.adminToken(ids, "hr-a"), nil), 404, "NotFoundError", "NOT_FOUND", "")
		})
	}
}

// AC8: Given `group`, when it creates an account with {CA, CB}, then the list holds both. An unknown id answers 422.
func TestAC8_AnAllScopeActorSetsAnyActiveCompanyAndAnUnknownOneAnswers422(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld()

	created := e.createAs(ids, "group", createBody("group-two@example.test", []string{scopeCompanyA, scopeCompanyB}))
	if got := e.accountList(created["id"].(string)); !slices.Equal(got, []string{scopeCompanyA, scopeCompanyB}) {
		t.Fatalf("list = %v, want [CA CB]", got)
	}

	rec := e.do(http.MethodPost, base, e.adminToken(ids, "group"), createBody("group-unknown@example.test", []string{gid(9999)}))
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	if n := e.accountCount("group-unknown@example.test"); n != 0 {
		t.Fatalf("accounts with the email = %d, want 0", n)
	}
	// An inactive company answers 422 as well.
	e.exec(`UPDATE companies SET active = false WHERE id = $1`, scopeCompanyB)
	t.Cleanup(func() { e.exec(`UPDATE companies SET active = true WHERE id = $1`, scopeCompanyB) })
	rec = e.do(http.MethodPost, base, e.adminToken(ids, "group"), createBody("group-inactive@example.test", []string{scopeCompanyB}))
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
}

// AC9: Given a forced error on the insert of the company list, when `hr-a` creates an account, then the answer is
// 500 and there is no account row, no profile row, no list row, and no log row.
func TestAC9_AFailureOnTheListInsertLeavesNoAccountNoProfileNoListAndNoLog(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")
	e.exec(`CREATE OR REPLACE FUNCTION fail_account_companies() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced failure'; END $$`)
	e.exec(`CREATE TRIGGER fail_account_companies BEFORE INSERT ON account_companies FOR EACH ROW EXECUTE FUNCTION fail_account_companies()`)
	t.Cleanup(func() {
		e.exec(`DROP TRIGGER IF EXISTS fail_account_companies ON account_companies`)
		e.exec(`DROP FUNCTION IF EXISTS fail_account_companies()`)
	})
	accountsBefore := queryOne[int](e, `SELECT count(*)::int FROM accounts`)
	profilesBefore := queryOne[int](e, `SELECT count(*)::int FROM users`)
	listsBefore := queryOne[int](e, `SELECT count(*)::int FROM account_companies`)

	rec := e.do(http.MethodPost, base, e.adminToken(ids, "hr-a"), createBody("forced@example.test", []string{scopeCompanyA}))

	wantStatus(t, rec, 500)
	if n := queryOne[int](e, `SELECT count(*)::int FROM accounts`); n != accountsBefore {
		t.Fatalf("accounts = %d, want %d", n, accountsBefore)
	}
	if n := queryOne[int](e, `SELECT count(*)::int FROM users`); n != profilesBefore {
		t.Fatalf("profiles = %d, want %d", n, profilesBefore)
	}
	if n := queryOne[int](e, `SELECT count(*)::int FROM account_companies`); n != listsBefore {
		t.Fatalf("list rows = %d, want %d", n, listsBefore)
	}
	if n := queryOne[int](e, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'User created:%'`); n != 0 {
		t.Fatalf("create log rows = %d, want 0", n)
	}
}

// AC10: Given `hr-a` and `hr-ab` with the same user keys and different lists, when each reads role-options, then
// both get the same options: the company scope does not filter the Roles.
func TestAC10_RoleOptionsDoNotDependOnTheCompanyList(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "hr-ab")
	optionIDs := func(key string) []string {
		d := e.do(http.MethodGet, base+"/role-options", e.adminToken(ids, key), nil)
		wantStatus(t, d, 200)
		var out []string
		for _, o := range decodeMap(t, d)["data"].([]any) {
			out = append(out, o.(map[string]any)["id"].(string))
		}
		slices.Sort(out)
		return out
	}

	a, ab := optionIDs("hr-a"), optionIDs("hr-ab")

	if len(a) == 0 || !slices.Equal(a, ab) {
		t.Fatalf("options differ: hr-a %v, hr-ab %v", a, ab)
	}
}

// AC19: Given `u-a` with {CA} and `u-ab` with {CA, CB}, when an administrator changes the status of each, then `u-a`
// gets one log line tagged CA and `u-ab` gets two lines tagged CA and CB.
func TestAC19_AMutationLogsOneRowPerCompanyOfTheTargetAccount(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-ab", "u-a", "u-ab")
	token := e.adminToken(ids, "hr-ab")

	wantStatus(t, e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/status", token, map[string]any{"status": "SUSPENDED"}), 200)
	wantStatus(t, e.do(http.MethodPatch, base+"/"+ids["u-ab"]+"/status", token, map[string]any{"status": "SUSPENDED"}), 200)

	if got := e.logCompanies("User status changed: " + ids["u-a"] + " → SUSPENDED"); !slices.Equal(got, []string{scopeCompanyA}) {
		t.Fatalf("u-a log tags = %v, want [CA]", got)
	}
	if got := e.logCompanies("User status changed: " + ids["u-ab"] + " → SUSPENDED"); !slices.Equal(got, []string{scopeCompanyA, scopeCompanyB}) {
		t.Fatalf("u-ab log tags = %v, want [CA CB]", got)
	}
	if n := queryOne[int](e, `SELECT count(DISTINCT email)::int FROM logging_activities WHERE description LIKE 'User status changed:%'`); n != 1 {
		t.Fatalf("actors of the status rows = %d, want 1", n)
	}
}

// AC-L1 (account create part) and AC-L12 (user module row of the caller table): every mutation of the module writes
// its log rows in the transaction of the change, with the companies of the target account: create with the list of
// the body, and profile, role, status, reset-password, and hard delete with the list of `u-ab`.
func TestACL1_ACL12_EveryUserMutationWritesOneRowPerCompanyOfTheTarget(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-ab")
	token := e.adminToken(ids, "group")
	target := ids["u-ab"]
	both := []string{scopeCompanyA, scopeCompanyB}

	created := e.createAs(ids, "group", createBody("log-create@example.test", []string{scopeCompanyA, scopeCompanyB}))
	if got := e.logCompanies("User created: log-create@example.test (" + created["role"].(map[string]any)["name"].(string) + ")"); !slices.Equal(got, both) {
		t.Fatalf("create log tags = %v, want [CA CB]", got)
	}

	steps := []struct {
		name, method, suffix, description string
		body                              any
	}{
		{"profile", http.MethodPatch, "/profile", "User profile updated: " + target, map[string]any{"first_name": "Renamed"}},
		{"reset-password", http.MethodPost, "/reset-password", "User password reset: " + target, map[string]any{"password": strongPassword}},
		{"status", http.MethodPatch, "/status", "User status changed: " + target + " → SUSPENDED", map[string]any{"status": "SUSPENDED"}},
		{"hard delete", http.MethodDelete, "/hard", "User hard-deleted: " + target, nil},
	}
	for _, s := range steps {
		wantStatus(t, e.do(s.method, base+"/"+target+s.suffix, token, s.body), 200)
		if got := e.logCompanies(s.description); !slices.Equal(got, both) {
			t.Fatalf("%s log tags = %v, want [CA CB]", s.name, got)
		}
	}
	// The hard delete removed the list; its log rows keep the companies the account held (AC-L12).
	if got := e.accountList(target); len(got) != 0 {
		t.Fatalf("list after hard delete = %v, want empty", got)
	}
}

// AC-L12: the role change writes its rows with the companies of the target account.
func TestACL12_TheRoleChangeWritesOneRowPerCompanyOfTheTarget(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-ab")

	rec := e.do(http.MethodPatch, base+"/"+ids["u-ab"]+"/role", e.adminToken(ids, "group"), map[string]any{"role_id": scopeRoleHR})
	updated := data(t, rec, 200)

	description := "User role changed: " + ids["u-ab"] + " → " + updated["role"].(map[string]any)["name"].(string)
	if got := e.logCompanies(description); !slices.Equal(got, []string{scopeCompanyA, scopeCompanyB}) {
		t.Fatalf("role log tags = %v, want [CA CB]", got)
	}
}

// AC-L12: an account with an empty list gets one untagged row (BR-L8).
func TestACL12_AnAccountWithoutCompaniesGetsOneUntaggedRow(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-none")

	wantStatus(t, e.do(http.MethodPatch, base+"/"+ids["u-none"]+"/profile", e.adminToken(ids, "group"), map[string]any{"first_name": "Renamed"}), 200)

	if got := e.logCompanies("User profile updated: " + ids["u-none"]); !slices.Equal(got, []string{""}) {
		t.Fatalf("log tags = %v, want one untagged row", got)
	}
}

// AC-L12: the act-as grant lines carry the companies of the target account, one row per company and line.
func TestACL12_TheActAsGrantLinesCarryTheCompaniesOfTheTarget(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-ab", "sys")
	token := e.token(ids["sys"], true)

	wantStatus(t, e.do(http.MethodPut, base+"/"+ids["u-ab"]+"/act-as-grant", token, map[string]any{"division_ids": []string{scopeMainDivision}}), 200)

	tags := queryOne[[]string](e, `SELECT COALESCE(array_agg(DISTINCT COALESCE(company_id, '')), '{}'::text[]) FROM logging_activities WHERE description LIKE 'Act-as grant diatur:%'`)
	slices.Sort(tags)
	if !slices.Equal(tags, []string{scopeCompanyA, scopeCompanyB}) {
		t.Fatalf("grant log tags = %v, want [CA CB]", tags)
	}
	if n := queryOne[int](e, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Act-as grant diatur:%' AND company_id IS NULL`); n != 0 {
		t.Fatalf("untagged grant rows = %d, want 0", n)
	}
}

// BR1, T02: create answers 401 without a token and 403 without the key user:create.
func TestCreateAnswers401And403(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a")
	body := createBody("denied@example.test", []string{scopeCompanyA})

	wantError(t, e.do(http.MethodPost, base, "", body), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	readOnly := e.scopedToken(ids["hr-a"], false, rbac.UserRead)
	wantError(t, e.do(http.MethodPost, base, readOnly, body), 403, "ForbiddenError", "FORBIDDEN", "")
	if n := e.accountCount("denied@example.test"); n != 0 {
		t.Fatalf("accounts with the email = %d, want 0", n)
	}
}
