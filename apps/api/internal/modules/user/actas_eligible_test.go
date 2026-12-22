package user_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The world of the company act-as flags (user BR5, AC13). Every account has the last name "Cas", so the search
// "cas" finds exactly these accounts and no account of seedWorld.
//
//	Actors (grant on the Division "casdiv", rank 1): hr-a {A}, hr-ab {A, B}, group (Role with the all key).
//	Targets (rank 2, same Division): u-a {A}, u-b {B}, u-ab {A, B}, u-none (empty list),
//	u-all (its Role holds company:access:all, list {A}).
func (e *env) seedCompanyActAsWorld() map[string]string {
	e.t.Helper()
	ids := map[string]string{}
	next := 0
	// The ids are GUIDs (hex digits only): the response check of the list matches them against the contract pattern.
	newID := func() string { next++; return fmt.Sprintf("ca5%05d-0000-4000-8000-%012d", next, next) }
	// One Role per (Division, Position): a unique index forbids two, so each Role gets its own Position.
	division, posHR, posGroup, posT, posTAll := newID(), newID(), newID(), newID(), newID()
	e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, 'Cas', $1::text, now())`, division)
	one, two, three := 1_000_901, 1_000_902, 1_000_903
	dbtest.SeedPosition(e.t, e.pool, posHR, &one, false)
	dbtest.SeedPosition(e.t, e.pool, posGroup, &one, false)
	dbtest.SeedPosition(e.t, e.pool, posT, &two, false)
	dbtest.SeedPosition(e.t, e.pool, posTAll, &three, false)
	roleHR, roleGroup, roleT, roleTAll := newID(), newID(), newID(), newID()
	dbtest.SeedRole(e.t, e.pool, roleHR, division, posHR, []string{rbac.UserRead})
	dbtest.SeedRole(e.t, e.pool, roleGroup, division, posGroup, []string{rbac.UserRead, rbac.CompanyAccessAll})
	dbtest.SeedRole(e.t, e.pool, roleT, division, posT, []string{rbac.UserRead})
	dbtest.SeedRole(e.t, e.pool, roleTAll, division, posTAll, []string{rbac.UserRead, rbac.CompanyAccessAll})
	account := func(key, roleID string, companies ...string) {
		id := newID()
		ids[key] = id
		dbtest.SeedAccount(e.t, e.pool, id, "ACTIVE", roleID)
		e.profile(id, key, "Cas")
		for _, company := range companies {
			e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, company)
		}
		if len(key) >= 2 && (key[:2] == "hr" || key == "group") {
			dbtest.SeedActAsGrant(e.t, e.pool, id, division)
		}
	}
	// seedWorld cleared account_companies with the accounts. Other tests leave employees that point to a company,
	// so the companies stay and a repeated insert is a no-op.
	e.seedScopeCompanies()
	account("hr-a", roleHR, scopeCompanyA)
	account("hr-ab", roleHR, scopeCompanyA, scopeCompanyB)
	account("group", roleGroup)
	account("u-a", roleT, scopeCompanyA)
	account("u-b", roleT, scopeCompanyB)
	account("u-ab", roleT, scopeCompanyA, scopeCompanyB)
	account("u-none", roleT)
	account("u-all", roleTAll, scopeCompanyA)
	return ids
}

// canActAs reads the flag can_act_as of each row that the list of the caller shows, by target key.
func (e *env) canActAs(ids map[string]string, caller string) map[string]any {
	e.t.Helper()
	rec := e.do(http.MethodGet, base+"?take=100&search=cas", e.token(ids[caller], false, rbac.UserRead), nil)
	byID := map[string]string{}
	for key, id := range ids {
		byID[id] = key
	}
	out := map[string]any{}
	for _, row := range itemsOf(e.t, data(e.t, rec, 200)) {
		if key, ok := byID[row["id"].(string)]; ok {
			out[key] = row["can_act_as"]
		}
	}
	return out
}

// AC13: Given the user list of `hr-a`, when the rows load, then `can_act_as` is true for `u-a` only.
// Another row of the list (u-b, u-ab, u-none, u-all) may be present or hidden by the scope of the list; the flag
// of a row that is present is false.
func TestAC13_CanActAsIsTrueForTheTargetInsideTheActorScopeOnly(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	ids := e.seedCompanyActAsWorld()

	flags := e.canActAs(ids, "hr-a")

	if flags["u-a"] != true {
		t.Fatalf("can_act_as of u-a = %v, want true (flags %v)", flags["u-a"], flags)
	}
	for _, key := range []string{"u-b", "u-ab", "u-none", "u-all"} {
		if got, shown := flags[key]; shown && got != false {
			t.Errorf("can_act_as of %s = %v, want false", key, got)
		}
	}
}

// AC12 (list part): `hr-ab` may act as every target whose list is inside {A, B}; u-none and u-all stay false.
func TestAC12_CanActAsFollowsTheActorListOfTwoCompanies(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	ids := e.seedCompanyActAsWorld()

	flags := e.canActAs(ids, "hr-ab")

	for key, want := range map[string]bool{"u-a": true, "u-b": true, "u-ab": true, "u-none": false, "u-all": false} {
		got, shown := flags[key]
		if key == "u-a" || key == "u-b" || key == "u-ab" {
			if !shown {
				t.Fatalf("the row %s is missing from the list of hr-ab (flags %v)", key, flags)
			}
		}
		if shown && got != want {
			t.Errorf("can_act_as of %s = %v, want %v", key, got, want)
		}
	}
}

// An all-companies actor may act as every target, also one with an empty list or the all key.
func TestCanActAsIsTrueForEveryTargetOfAnAllCompaniesActor(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	ids := e.seedCompanyActAsWorld()

	flags := e.canActAs(ids, "group")

	for _, key := range []string{"u-a", "u-b", "u-ab", "u-none", "u-all"} {
		if flags[key] != true {
			t.Errorf("can_act_as of %s = %v, want true (flags %v)", key, flags[key], flags)
		}
	}
}
