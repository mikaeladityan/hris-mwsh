package rbac_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// seedActAsCompanies builds on seedOrg (bossacc: rank 1, all-companies key, grant on div-root; sysacc: system).
// Companies CA and CB. Actors with a grant on div-root and no all-companies key:
//
//	hr-a {CA}, hr-ab {CA, CB}, hr-none (empty list).
//
// Targets, all of rank 9 or 5 inside div-root and its child (rank and Division pass for every actor):
//
//	u-a (lowchild) {CA}, u-b (lowroot) {CB}, u-ab (midacc) {CA, CB}, u-none (empty list),
//	u-all (Role holds company:access:all, list {CA}).
func seedActAsCompanies(t *testing.T) {
	t.Helper()
	seedOrg(t)
	pool := dbtest.Pool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM companies`); err != nil {
		t.Fatal(err)
	}
	addCompany(t, "CA")
	addCompany(t, "CB")

	// A unique index allows one Role per (Division, Position), so each new Role gets its own Position.
	one, nine := 1, 9
	dbtest.SeedPosition(t, pool, "boss-hr", &one, false)
	dbtest.SeedPosition(t, pool, "low-all", &nine, false)
	dbtest.SeedRole(t, pool, "r-hr", "div-root", "boss-hr", []string{"user:read"})
	dbtest.SeedRole(t, pool, "r-low-all", "div-child", "low-all", []string{rbac.CompanyAccessAll})
	for _, id := range []string{"hr-a", "hr-ab", "hr-none"} {
		dbtest.SeedAccount(t, pool, id, "ACTIVE", "r-hr")
		dbtest.SeedActAsGrant(t, pool, id, "div-root")
	}
	dbtest.SeedAccount(t, pool, "u-none", "ACTIVE", "r-low-child")
	dbtest.SeedAccount(t, pool, "u-all", "ACTIVE", "r-low-all")

	linkCompany(t, "hr-a", "CA")
	linkCompany(t, "hr-ab", "CA")
	linkCompany(t, "hr-ab", "CB")
	linkCompany(t, "lowchild", "CA") // u-a
	linkCompany(t, "lowroot", "CB")  // u-b
	linkCompany(t, "midacc", "CA")   // u-ab
	linkCompany(t, "midacc", "CB")
	linkCompany(t, "u-all", "CA")
}

// The target keys of the matrix are the account ids of seedActAsCompanies.
var actAsTargets = map[string]string{"u-a": "lowchild", "u-b": "lowroot", "u-ab": "midacc", "u-none": "u-none", "u-all": "u-all"}

// AC11, AC12 (query part): the company predicate of FindActAsTarget, per actor.
func TestFindActAsTargetCompanyScope(t *testing.T) {
	seedActAsCompanies(t)
	ctx := context.Background()
	q := store.New(dbtest.Pool(t))

	cases := []struct {
		actor string
		want  map[string]bool
	}{
		// AC11: hr-a reaches u-a only; u-b, u-ab (B outside the scope), u-none, and u-all are refused.
		{"hr-a", map[string]bool{"u-a": true, "u-b": false, "u-ab": false, "u-none": false, "u-all": false}},
		// AC12: hr-ab reaches every target whose list is inside {A, B}; u-none and u-all stay refused.
		{"hr-ab", map[string]bool{"u-a": true, "u-b": true, "u-ab": true, "u-none": false, "u-all": false}},
		// An actor with an empty list reaches nobody.
		{"hr-none", map[string]bool{"u-a": false, "u-b": false, "u-ab": false, "u-none": false, "u-all": false}},
		// An actor with the all-companies key passes every company predicate, also for an empty list and u-all.
		{"bossacc", map[string]bool{"u-a": true, "u-b": true, "u-ab": true, "u-none": true, "u-all": true}},
		// A system actor holds the all-companies scope.
		{"sysacc", map[string]bool{"u-a": true, "u-b": true, "u-ab": true, "u-none": true, "u-all": true}},
	}
	for _, tc := range cases {
		actor, err := rbac.ReadActAsActor(ctx, q, tc.actor)
		if err != nil || actor == nil {
			t.Fatalf("actor %s: %+v, %v", tc.actor, actor, err)
		}
		for key, want := range tc.want {
			target, err := rbac.FindActAsTarget(ctx, q, *actor, actAsTargets[key])
			if err != nil {
				t.Fatal(err)
			}
			if (target != nil) != want {
				t.Errorf("%s acts as %s: eligible = %v, want %v", tc.actor, key, target != nil, want)
			}
		}
	}
}

// ReadActAsActor reads the actor own scope: the all-companies case and the list.
func TestReadActAsActorReadsTheOwnCompanyScope(t *testing.T) {
	seedActAsCompanies(t)
	ctx := context.Background()
	q := store.New(dbtest.Pool(t))

	read := func(id string) *rbac.ActAsActor {
		t.Helper()
		a, err := rbac.ReadActAsActor(ctx, q, id)
		if err != nil || a == nil {
			t.Fatalf("actor %s: %+v, %v", id, a, err)
		}
		return a
	}
	if a := read("hr-ab"); a.ScopeAll || !slices.Equal(a.CompanyIDs, []string{"CA", "CB"}) {
		t.Fatalf("hr-ab = all %v list %v, want the list [CA CB]", a.ScopeAll, a.CompanyIDs)
	}
	if a := read("bossacc"); !a.ScopeAll {
		t.Fatalf("an actor with company:access:all must hold the all scope: %+v", a)
	}
	if a := read("sysacc"); !a.ScopeAll {
		t.Fatalf("a system actor must hold the all scope: %+v", a)
	}
	none := read("hr-none")
	all, ids := none.CompanyParams()
	if all || ids == nil || len(ids) != 0 {
		t.Fatalf("hr-none params = %v %#v, want false and a non-nil empty list", all, ids)
	}
}

// The list is read on each call, so a change applies on the next call (user BR6).
func TestFindActAsTargetFollowsAChangeOfTheActorList(t *testing.T) {
	seedActAsCompanies(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	q := store.New(pool)
	eligible := func() bool {
		t.Helper()
		actor, err := rbac.ReadActAsActor(ctx, q, "hr-a")
		if err != nil || actor == nil {
			t.Fatalf("actor: %+v, %v", actor, err)
		}
		target, err := rbac.FindActAsTarget(ctx, q, *actor, "lowchild")
		if err != nil {
			t.Fatal(err)
		}
		return target != nil
	}
	if !eligible() {
		t.Fatal("hr-a must act as u-a before the change")
	}

	if _, err := pool.Exec(ctx, `DELETE FROM account_companies WHERE account_id = 'hr-a'`); err != nil {
		t.Fatal(err)
	}
	linkCompany(t, "hr-a", "CB")

	if eligible() {
		t.Fatal("hr-a with the list {CB} must not act as u-a {CA}")
	}
}

// TargetInCompanyScope is the company part alone: it tells a company refusal from a rank refusal.
func TestTargetInCompanyScope(t *testing.T) {
	seedActAsCompanies(t)
	ctx := context.Background()
	q := store.New(dbtest.Pool(t))

	check := func(actorID, targetID string, want bool) {
		t.Helper()
		actor, err := rbac.ReadActAsActor(ctx, q, actorID)
		if err != nil || actor == nil {
			t.Fatalf("actor %s: %+v, %v", actorID, actor, err)
		}
		got, err := rbac.TargetInCompanyScope(ctx, q, *actor, targetID)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s, target %s: in scope = %v, want %v", actorID, targetID, got, want)
		}
	}
	check("hr-a", "lowchild", true)
	check("hr-a", "lowroot", false)
	check("hr-a", "midacc", false)
	check("hr-a", "u-none", false)
	check("hr-a", "u-all", false)
	check("hr-ab", "midacc", true)
	check("bossacc", "u-none", true)
	check("bossacc", "no-such-account", false)
	// The company part ignores rank and the self rule: hr-a has the list {CA}, so its own account is inside it.
	check("hr-a", "hr-a", true)
}
