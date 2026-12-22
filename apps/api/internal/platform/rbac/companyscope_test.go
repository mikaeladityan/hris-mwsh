package rbac_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// seedCompanyAccounts resets the access tables, then seeds one role, accounts, and companies C1 and C2.
// companies is not in ResetAccessData, so the helper empties it first (account_companies goes with accounts).
func seedCompanyAccounts(t *testing.T, accounts ...string) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	if _, err := pool.Exec(context.Background(), `DELETE FROM companies`); err != nil {
		t.Fatal(err)
	}
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedRole(t, pool, "role", "div", "pos", nil)
	for _, id := range accounts {
		dbtest.SeedAccount(t, pool, id, "ACTIVE", "role")
	}
	addCompany(t, "C1")
	addCompany(t, "C2")
}

func addCompany(t *testing.T, id string) {
	t.Helper()
	if _, err := dbtest.Pool(t).Exec(context.Background(),
		`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, id); err != nil {
		t.Fatal(err)
	}
}

func linkCompany(t *testing.T, accountID, companyID string) {
	t.Helper()
	if _, err := dbtest.Pool(t).Exec(context.Background(),
		`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, companyID); err != nil {
		t.Fatal(err)
	}
}

// BR28, AC34: the all-companies key covers every company, also one created after the grant.
func TestCompanyScopeAllKeyCoversALaterCompany(t *testing.T) {
	seedCompanyAccounts(t, "g")
	g := auth.User{ID: "g", Perms: []string{rbac.CompanyAccessAll}}
	ctx := context.Background()

	scope, err := rbac.CompanyScope(ctx, dbtest.Pool(t), g)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.All || !scope.Allows("C1") {
		t.Fatalf("scope = %+v, want all", scope)
	}
	addCompany(t, "C-LATER")
	scope, err = rbac.CompanyScope(ctx, dbtest.Pool(t), g)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.All || !scope.Allows("C-LATER") {
		t.Fatalf("scope after a new company = %+v, want all with C-LATER", scope)
	}
}

// AC7, AC-R1 (helper part): OutsideScope names the ids the actor scope does not allow.
func TestScopeOutsideNamesTheIdsTheScopeDoesNotAllow(t *testing.T) {
	cases := []struct {
		name  string
		scope rbac.Scope
		ids   []string
		want  []string
	}{
		{"list holds all ids", rbac.Scope{IDs: []string{"C1", "C2"}}, []string{"C1", "C2"}, nil},
		{"one id outside", rbac.Scope{IDs: []string{"C1"}}, []string{"C1", "C2"}, []string{"C2"}},
		{"empty list allows nothing", rbac.Scope{IDs: []string{}}, []string{"C1"}, []string{"C1"}},
		{"all scope allows every id", rbac.Scope{All: true}, []string{"C1", "C9"}, nil},
		{"no ids", rbac.Scope{IDs: []string{"C1"}}, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.scope.Outside(c.ids); !slices.Equal(got, c.want) {
				t.Fatalf("Outside(%v) = %v, want %v", c.ids, got, c.want)
			}
		})
	}
}

// ADR 0035 §3: a system account passes the key check, so it holds the all scope.
func TestCompanyScopeSystemAccountIsAll(t *testing.T) {
	seedCompanyAccounts(t, "sys")
	scope, err := rbac.CompanyScope(context.Background(), dbtest.Pool(t), auth.User{ID: "sys", IsSystem: true})
	if err != nil {
		t.Fatal(err)
	}
	if !scope.All {
		t.Fatalf("scope = %+v, want all", scope)
	}
}

// ADR 0035 §2: an empty list sees no company.
func TestCompanyScopeEmptyListIsNoCompany(t *testing.T) {
	seedCompanyAccounts(t, "e")
	scope, err := rbac.CompanyScope(context.Background(), dbtest.Pool(t), auth.User{ID: "e"})
	if err != nil {
		t.Fatal(err)
	}
	if scope.All || len(scope.IDs) != 0 || scope.Allows("C1") {
		t.Fatalf("scope = %+v, want no company", scope)
	}
	if scope.IDs == nil {
		t.Fatal("IDs must be a non-nil empty slice")
	}
}

// ADR 0035 §4: the list is read from Postgres on each call, so a change applies on the next call.
func TestCompanyScopeListIsReadFresh(t *testing.T) {
	seedCompanyAccounts(t, "h")
	ctx := context.Background()
	user := auth.User{ID: "h"}
	linkCompany(t, "h", "C1")
	scope, err := rbac.CompanyScope(ctx, dbtest.Pool(t), user)
	if err != nil {
		t.Fatal(err)
	}
	if scope.All || !slices.Equal(scope.IDs, []string{"C1"}) || !scope.Allows("C1") || scope.Allows("C2") {
		t.Fatalf("scope = %+v, want only C1", scope)
	}
	linkCompany(t, "h", "C2")
	scope, err = rbac.CompanyScope(ctx, dbtest.Pool(t), user)
	if err != nil {
		t.Fatal(err)
	}
	if !scope.Allows("C2") {
		t.Fatalf("scope = %+v, want C2 on the next call", scope)
	}
}

// ADR 0035 §4: an act-as session uses the list of its target. auth.User carries the target in ID.
func TestCompanyScopeActAsUsesTheTarget(t *testing.T) {
	seedCompanyAccounts(t, "actor", "target")
	linkCompany(t, "actor", "C1")
	linkCompany(t, "target", "C2")
	actAs := auth.User{ID: "target", Act: &auth.Actor{ID: "actor"}}
	scope, err := rbac.CompanyScope(context.Background(), dbtest.Pool(t), actAs)
	if err != nil {
		t.Fatal(err)
	}
	if scope.All || !slices.Equal(scope.IDs, []string{"C2"}) {
		t.Fatalf("scope = %+v, want the list of the target", scope)
	}
}

// ADR 0035 §3: the all key of the actor does not reach an act-as session of a target without it.
func TestCompanyScopeActAsIgnoresTheActorKey(t *testing.T) {
	seedCompanyAccounts(t, "actor", "target")
	actAs := auth.User{ID: "target", Perms: nil, Act: &auth.Actor{ID: "actor"}}
	scope, err := rbac.CompanyScope(context.Background(), dbtest.Pool(t), actAs)
	if err != nil {
		t.Fatal(err)
	}
	if scope.All || scope.Allows("C1") {
		t.Fatalf("scope = %+v, want no company", scope)
	}
}
