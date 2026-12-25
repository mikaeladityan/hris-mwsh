package user_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The company scope world of the user module (docs/modules/user/README.md → Acceptance criteria). Companies CA and CB.
// An account key names the account in a test; scopeID gives its GUID. Each test asks for the accounts it needs, so
// a count such as `total` holds only the accounts of the example.
//
//	group      Role with company:access:all (the all-companies scope); holds an act-as grant on the main Division
//	hr-a       administrator with the list {CA}; hr-ab: {CA, CB}
//	u-a {CA}, u-b {CB}, u-ab {CA, CB}, u-none (empty list), u-all (Role with the all key, list {CA})
//	u-rich {CA} and u-rich-b {CB}: a Role with a key that the administrators lack (S2-F2)
//	old, old1, old2: accounts with an empty list and a plain Role (the release accounts of BR7)
//	sys: system Position; dev: Role slug "developer"
var scopeKeys = []string{
	"group", "hr-a", "hr-ab", "u-a", "u-b", "u-ab", "u-none", "u-all", "u-rich", "u-rich-b", "old", "old1", "old2", "sys", "dev",
}

func scopeID(key string) string {
	i := slices.Index(scopeKeys, key)
	if i < 0 {
		panic("unknown scope account " + key)
	}
	return gid(3000 + i)
}

const (
	// The ids are GUIDs: the create body checks company_ids against the GUID pattern of the contract.
	scopeCompanyA = "00000000-0000-4000-8000-00000000c0a1"
	scopeCompanyB = "00000000-0000-4000-8000-00000000c0b1"
)

// seedScopeCompanies inserts the two companies of the scope world with the codes CA and CB. Other tests leave
// employees that point to a company, so the companies stay; a repeated insert is a no-op.
func (e *env) seedScopeCompanies() {
	e.t.Helper()
	e.exec(`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, 'CA', 'CA', now()), ($2::text, 'CB', 'CB', now()) ON CONFLICT (id) DO NOTHING`,
		scopeCompanyA, scopeCompanyB)
}

var (
	scopeRoleHR, scopeRoleGroup, scopeRoleT, scopeRoleTAll = gid(3101), gid(3102), gid(3103), gid(3104)
	scopeRoleRich, scopeRoleDev, scopeRoleSys              = gid(3105), gid(3106), gid(3107)
	scopeMainDivision                                      = gid(3201)
)

// scopeSpec says the Role and the company list of each account key.
func scopeSpec(key string) (role string, companies []string) {
	switch key {
	case "group":
		return scopeRoleGroup, nil
	case "hr-a":
		return scopeRoleHR, []string{scopeCompanyA}
	case "u-a":
		return scopeRoleT, []string{scopeCompanyA}
	case "u-rich":
		return scopeRoleRich, []string{scopeCompanyA}
	case "hr-ab":
		return scopeRoleHR, []string{scopeCompanyA, scopeCompanyB}
	case "u-b":
		return scopeRoleT, []string{scopeCompanyB}
	case "u-rich-b":
		return scopeRoleRich, []string{scopeCompanyB}
	case "u-ab":
		return scopeRoleT, []string{scopeCompanyA, scopeCompanyB}
	case "u-all":
		return scopeRoleTAll, []string{scopeCompanyA}
	case "sys":
		return scopeRoleSys, nil
	case "dev":
		return scopeRoleDev, nil
	default: // u-none, old, old1, old2
		return scopeRoleT, nil
	}
}

// seedScopeWorld resets the access data and seeds the accounts of keys, plus group. It returns the id of every key
// of scopeKeys, also of one that it did not seed.
func (e *env) seedScopeWorld(keys ...string) map[string]string {
	e.t.Helper()
	dbtest.ResetAccessData(e.t, e.pool)
	dbtest.SeedNameTidyRules(e.t, e.pool) // the reset removed the catalog seed; a profile update reads it
	e.exec(`TRUNCATE logging_activities`)
	mainDiv, devDiv, sysDiv := scopeMainDivision, gid(3202), gid(3203)
	for _, id := range []string{mainDiv, devDiv, sysDiv} {
		e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, id)
	}
	// A unique index allows one Role per (Division, Position): each Role gets its own Position.
	ranks := map[string]int{"hr": 1, "group": 1, "t": 2, "tall": 3, "rich": 4, "dev": 5}
	positions := map[string]string{}
	for name, rank := range ranks {
		rank := rank
		positions[name] = gid(3300 + rank*10 + len(name))
		dbtest.SeedPosition(e.t, e.pool, positions[name], &rank, false)
	}
	sysPosition := gid(3399)
	dbtest.SeedPosition(e.t, e.pool, sysPosition, nil, true)
	adminKeys := []string{rbac.UserRead, rbac.UserCreate, rbac.UserUpdate, rbac.UserDelete}
	dbtest.SeedRole(e.t, e.pool, scopeRoleHR, mainDiv, positions["hr"], adminKeys)
	dbtest.SeedRole(e.t, e.pool, scopeRoleGroup, mainDiv, positions["group"], append(slices.Clone(adminKeys), rbac.CompanyAccessAll))
	dbtest.SeedRole(e.t, e.pool, scopeRoleT, mainDiv, positions["t"], []string{rbac.UserRead})
	dbtest.SeedRole(e.t, e.pool, scopeRoleTAll, mainDiv, positions["tall"], []string{rbac.UserRead, rbac.CompanyAccessAll})
	dbtest.SeedRole(e.t, e.pool, scopeRoleRich, mainDiv, positions["rich"], []string{rbac.UserRead, rbac.ActivityLogRead})
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1, 'developer', $2, $3, '{}'::text[], now())`,
		scopeRoleDev, devDiv, positions["dev"])
	dbtest.SeedRole(e.t, e.pool, scopeRoleSys, sysDiv, sysPosition, nil)

	e.seedScopeCompanies()
	ids := map[string]string{}
	for _, key := range scopeKeys {
		ids[key] = scopeID(key)
	}
	seeded := map[string]bool{}
	for _, key := range append([]string{"group"}, keys...) {
		if seeded[key] {
			continue
		}
		seeded[key] = true
		role, companies := scopeSpec(key)
		dbtest.SeedAccount(e.t, e.pool, ids[key], "ACTIVE", role)
		e.profile(ids[key], key, "Scope")
		for _, company := range companies {
			e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, ids[key], company)
		}
	}
	dbtest.SeedActAsGrant(e.t, e.pool, ids["group"], mainDiv)
	return ids
}

// adminToken is the token of a scope world account. Every administrator holds the four user keys; only `group`
// holds company:access:all. The scope of a non-all administrator comes from its list in the database.
func (e *env) adminToken(ids map[string]string, key string) string {
	e.t.Helper()
	keys := []string{rbac.UserRead, rbac.UserCreate, rbac.UserUpdate, rbac.UserDelete}
	if key == "group" {
		return e.scopedToken(ids[key], false, append(keys, rbac.CompanyAccessAll)...)
	}
	return e.scopedToken(ids[key], false, keys...)
}

// listAs sends GET /users as the account key with the query string and returns the data object.
func (e *env) listAs(ids map[string]string, key, query string) map[string]any {
	e.t.Helper()
	return data(e.t, e.do(http.MethodGet, base+"?take=100"+query, e.adminToken(ids, key), nil), 200)
}

// presentKeys returns the scope world keys of the rows of a list, sorted.
func presentKeys(t *testing.T, ids map[string]string, d map[string]any) []string {
	t.Helper()
	byID := map[string]string{}
	for key, id := range ids {
		byID[id] = key
	}
	var out []string
	for _, row := range itemsOf(t, d) {
		if key, ok := byID[row["id"].(string)]; ok {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

func wantKeys(t *testing.T, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
}

// AC1: Given `hr-a`, when it lists users, then the rows are `u-a` and `u-ab`; `u-b`, `u-none`, `u-all`, `sys`, and
// `dev` are absent and `total` is 2.
func TestAC1_AnAdministratorListsTheAccountsThatShareItsCompany(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b", "u-ab", "u-none", "u-all", "sys", "dev")

	d := e.listAs(ids, "hr-a", "")

	wantKeys(t, presentKeys(t, ids, d), "u-a", "u-ab")
	if d["total"] != float64(2) {
		t.Fatalf("total = %v, want 2", d["total"])
	}
}

// AC2: Given `hr-ab`, when it lists users, then the rows are `u-a`, `u-b`, `u-ab`; `u-none` and `u-all` are absent.
func TestAC2_AnAdministratorOfTwoCompaniesListsTheAccountsOfBoth(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-ab", "u-a", "u-b", "u-ab", "u-none", "u-all")

	d := e.listAs(ids, "hr-ab", "")

	wantKeys(t, presentKeys(t, ids, d), "u-a", "u-b", "u-ab")
	if d["total"] != float64(3) {
		t.Fatalf("total = %v, want 3", d["total"])
	}
}

// AC3: Given `group`, when it lists users, then `u-a`, `u-b`, `u-ab`, `u-none`, `u-all`, and `sys` appear and `dev`
// stays absent.
func TestAC3_TheAllCompaniesScopeListsEveryAccountExceptTheDeveloper(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a", "u-b", "u-ab", "u-none", "u-all", "sys", "dev")

	d := e.listAs(ids, "group", "")

	wantKeys(t, presentKeys(t, ids, d), "u-a", "u-b", "u-ab", "u-none", "u-all", "sys")
}

// AC6, AB1: Given `hr-a` with `search` equal to the email of `u-b`, when it lists, then `items` is empty and `total` is 0.
func TestAC6_ASearchForAnAccountOutsideTheScopeFindsNothing(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b")

	d := e.listAs(ids, "hr-a", "&search="+email(ids["u-b"]))

	if len(itemsOf(t, d)) != 0 || d["total"] != float64(0) {
		t.Fatalf("items = %v total = %v, want none", d["items"], d["total"])
	}
	// The control: the same search finds u-a, an account inside the scope.
	d = e.listAs(ids, "hr-a", "&search="+email(ids["u-a"]))
	wantKeys(t, presentKeys(t, ids, d), "u-a")
}

// AC14, AB5: Given `hr-a` with a token issued before its company A was removed, when it lists users on the next
// request, then the list is empty. The scope is read from the database on each request, not from the token.
func TestAC14_ARemovedCompanyAppliesOnTheNextRequestWithTheSameToken(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-ab")
	token := e.adminToken(ids, "hr-a")
	if d := data(t, e.do(http.MethodGet, base+"?take=100", token, nil), 200); d["total"] != float64(2) {
		t.Fatalf("before the change: total = %v, want 2", d["total"])
	}

	e.exec(`DELETE FROM account_companies WHERE account_id = $1`, ids["hr-a"])

	d := data(t, e.do(http.MethodGet, base+"?take=100", token, nil), 200)
	if len(itemsOf(t, d)) != 0 || d["total"] != float64(0) {
		t.Fatalf("after the change: items = %v total = %v, want none", d["items"], d["total"])
	}
}

// AC15: Given `group` (all-companies scope) in an act-as session as `u-a`, when it lists users, then the scope is
// {A}: `u-ab` appears; `u-b`, `u-none`, `u-all` do not; `u-a` is the request user and is left out.
func TestAC15_AnActAsSessionListsInsideTheScopeOfTheTarget(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a", "u-b", "u-ab", "u-none", "u-all")
	session, _, err := rbac.NewActAsStore(dbtest.Redis(t, redisSlot)).Start(context.Background(), ids["group"], ids["u-a"], time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// The token claims hold nothing but the identity: the keys of the target come from the database.
	token, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: ids["u-a"], Role: "r", Email: email(ids["u-a"]),
		Act: &auth.ActClaim{Sub: ids["group"], Email: email(ids["group"]), SID: session.SID},
	}, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	d := data(t, e.do(http.MethodGet, base+"?take=100", token, nil), 200)

	wantKeys(t, presentKeys(t, ids, d), "u-ab")
}

// AC16: Given an old account `old` with an empty list and a Jabatan with `user:read`, when `old` lists users after
// the release, then `items` is empty and `total` is 0; after `group` sets its list to {A}, then `u-a` appears.
func TestAC16_AnOldAccountWithAnEmptyListSeesNothingUntilItGetsACompany(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("old", "u-a")

	d := e.listAs(ids, "old", "")

	if len(itemsOf(t, d)) != 0 || d["total"] != float64(0) {
		t.Fatalf("items = %v total = %v, want none (fail closed)", d["items"], d["total"])
	}
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, ids["old"], scopeCompanyA)

	d = e.listAs(ids, "old", "")

	wantKeys(t, presentKeys(t, ids, d), "u-a")
}

// AC21 (service part) and the field kinds of BR10: `company_count` holds the companies inside the scope of the
// reader. For `hr-a` every returned row has `company_count` 1 or more and `u-ab` reads 1 (only A counts); for
// `group` `u-ab` reads 2, `u-none` has `company_all` false and 0, and `u-all` has `company_all` true.
func TestAC21_CompanyCountHoldsTheCompaniesInsideTheScopeOfTheReader(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b", "u-ab", "u-none", "u-all")
	row := func(d map[string]any, key string) map[string]any {
		t.Helper()
		r := itemByID(itemsOf(t, d), ids[key])
		if r == nil {
			t.Fatalf("the list has no row of %s", key)
		}
		return r
	}

	hr := e.listAs(ids, "hr-a", "")

	for _, r := range itemsOf(t, hr) {
		if r["company_count"].(float64) < 1 || r["company_all"] != false {
			t.Fatalf("a row of hr-a = %v, want company_count 1 or more and company_all false", r)
		}
	}
	if row(hr, "u-a")["company_count"] != float64(1) || row(hr, "u-ab")["company_count"] != float64(1) {
		t.Fatalf("u-a = %v, u-ab = %v, want 1 company each (only A counts)", row(hr, "u-a"), row(hr, "u-ab"))
	}

	group := e.listAs(ids, "group", "")

	if r := row(group, "u-ab"); r["company_count"] != float64(2) || r["company_all"] != false {
		t.Fatalf("u-ab for group = %v, want 2 and not all", r)
	}
	if r := row(group, "u-none"); r["company_count"] != float64(0) || r["company_all"] != false {
		t.Fatalf("u-none for group = %v, want 0 and not all", r)
	}
	if r := row(group, "u-all"); r["company_all"] != true {
		t.Fatalf("u-all for group = %v, want company_all true", r)
	}
	if r := row(group, "u-a"); r["company_count"] != float64(1) {
		t.Fatalf("u-a for group = %v, want 1", r)
	}
}

// AC22: Given the same accounts, when `group` lists with `without_company=true`, then only `u-none` appears and
// `total` is 1; when `hr-a` sends the same query, then `items` is empty and `total` is 0.
func TestAC22_WithoutCompanyShowsAccountsWithAnEmptyListToTheAllScopeOnly(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-ab", "u-none", "u-all")

	d := e.listAs(ids, "group", "&without_company=true")

	wantKeys(t, presentKeys(t, ids, d), "u-none")
	if d["total"] != float64(1) {
		t.Fatalf("total = %v, want 1", d["total"])
	}
	if q := d["query"].(map[string]any); q["without_company"] != true {
		t.Fatalf("query echo = %v, want without_company true", q)
	}

	d = e.listAs(ids, "hr-a", "&without_company=true")

	if len(itemsOf(t, d)) != 0 || d["total"] != float64(0) {
		t.Fatalf("hr-a: items = %v total = %v, want none and no 422", d["items"], d["total"])
	}
}

// AC24: Release check. Given `old1`, `old2` with empty lists, `sys`, `dev`, and `u-all`, when `group` lists with
// `without_company=true`, then `total` is 2 and the rows are `old1` and `old2`; after `group` sets their lists to {A},
// the same query answers 0. `sys`, `dev`, and `u-all` are absent before and after.
func TestAC24_TheReleaseCheckListsOnlyTheOldAccountsWithoutACompany(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("old1", "old2", "sys", "dev", "u-all")
	// u-all holds the all key and no list: the exclusion of BR11 is then the key, not a list.
	e.exec(`DELETE FROM account_companies WHERE account_id = $1`, ids["u-all"])

	d := e.listAs(ids, "group", "&without_company=true")

	wantKeys(t, presentKeys(t, ids, d), "old1", "old2")
	if d["total"] != float64(2) {
		t.Fatalf("total = %v, want 2", d["total"])
	}

	for _, key := range []string{"old1", "old2"} {
		e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, ids[key], scopeCompanyA)
	}

	d = e.listAs(ids, "group", "&without_company=true")

	if len(itemsOf(t, d)) != 0 || d["total"] != float64(0) {
		t.Fatalf("after the assignment: items = %v total = %v, want none", d["items"], d["total"])
	}
}
