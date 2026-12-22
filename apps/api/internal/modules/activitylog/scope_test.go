package activitylog

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The company scope world of the activity log (docs/modules/activity-log/README.md → Acceptance criteria). Companies
// A and B (codes CA and CB). Readers:
//
//	hr-a   activity_log:read, list {A}      group  activity_log:read and company:access:all
//	u-b    activity_log:read, list {B} (the target of the act-as example; `group` holds the grant)
//
// Log rows: r-a (company A), r-b (company B), r-none (no company).
const (
	scopeCompanyA = "CA"
	scopeCompanyB = "CB"
	scopeHR       = "hr-a"
	scopeGroup    = "group"
	scopeUserB    = "u-b"
)

// newScopeEnv is newEnv plus the two companies, the three reader accounts, and the act-as grant of `group`.
func newScopeEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	for _, c := range []string{scopeCompanyA, scopeCompanyB} {
		if _, err := e.pool.Exec(context.Background(),
			`INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $1::text, $1::text, now()) ON CONFLICT (id) DO NOTHING`, c); err != nil {
			t.Fatal(err)
		}
	}
	rank := 20
	dbtest.SeedPosition(t, e.pool, "pos-scope-hr", &rank, false)
	dbtest.SeedPosition(t, e.pool, "pos-scope-group", &rank, false)
	// An act-as target needs a rank larger than the rank of the actor (act-as BR4).
	targetRank := 30
	dbtest.SeedPosition(t, e.pool, "pos-scope-u", &targetRank, false)
	dbtest.SeedRole(t, e.pool, "r-scope-hr", "div", "pos-scope-hr", []string{rbac.ActivityLogRead})
	dbtest.SeedRole(t, e.pool, "r-scope-group", "div", "pos-scope-group", []string{rbac.ActivityLogRead, rbac.CompanyAccessAll})
	dbtest.SeedRole(t, e.pool, "r-scope-u", "div", "pos-scope-u", []string{rbac.ActivityLogRead})
	for _, a := range []struct{ id, role, company string }{
		{scopeHR, "r-scope-hr", scopeCompanyA}, {scopeGroup, "r-scope-group", ""}, {scopeUserB, "r-scope-u", scopeCompanyB},
	} {
		dbtest.SeedAccount(t, e.pool, a.id, "ACTIVE", a.role)
		dbtest.SeedRefreshToken(t, e.pool, "rt-"+a.id, a.id, "fam-"+a.id, time.Hour, false)
		if a.company != "" {
			if _, err := e.pool.Exec(context.Background(),
				`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, a.id, a.company); err != nil {
				t.Fatal(err)
			}
		}
	}
	dbtest.SeedActAsGrant(t, e.pool, scopeGroup, "div")
	return e
}

// scopedToken is a token with exactly the keys given. The company scope of a reader without the all key comes
// from its list in the database, never from the token.
func (e *env) scopedToken(t *testing.T, id string, perms ...string) string {
	t.Helper()
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: id, Role: "r", Email: id + "@example.test", Fid: "fam-" + id, Perms: perms,
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (e *env) hrToken(t *testing.T) string {
	return e.scopedToken(t, scopeHR, rbac.ActivityLogRead)
}

func (e *env) groupToken(t *testing.T) string {
	return e.scopedToken(t, scopeGroup, rbac.ActivityLogRead, rbac.CompanyAccessAll)
}

// seedTagged inserts one row with a company; an empty company is an untagged row.
func seedTagged(t testing.TB, pool *pgxpool.Pool, company, activity, description string, at time.Time) {
	t.Helper()
	var tag *string
	if company != "" {
		tag = &company
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO logging_activities (email, activity, description, created_at, company_id) VALUES ('seed@test.local', $1::"LogActivities", $2, $3, $4)`,
		activity, description, at.UTC(), tag); err != nil {
		t.Fatal(err)
	}
}

// seedRowsOfCompany inserts count rows of one company with one description prefix and an optional untagged twin set.
func seedRowsOfCompany(t testing.TB, pool *pgxpool.Pool, company, descPrefix string, count int, newest time.Time) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO logging_activities (email, activity, description, created_at, company_id)
		 SELECT 'bulk@test.local', 'UPDATE'::"LogActivities", $1 || ' ' || g, $2::timestamp - (g * 1000) * interval '1 microsecond', $3
		 FROM generate_series(0, $4::int - 1) AS g`,
		descPrefix, newest.UTC(), company, count); err != nil {
		t.Fatal(err)
	}
}

// listItems sends GET /activity-logs and returns the data object and the descriptions of the items.
func (e *env) listItems(t *testing.T, token, query string) (map[string]any, []string) {
	t.Helper()
	d := dataOf(t, wantStatus(t, e.call("GET", listPath+query, token, ""), 200, ""))
	var out []string
	for _, it := range d["items"].([]any) {
		out = append(out, it.(map[string]any)["description"].(string))
	}
	return d, out
}

func seedThreeRows(t *testing.T, e *env) {
	t.Helper()
	now := time.Now()
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "r-a", now.Add(-3*time.Minute))
	seedTagged(t, e.pool, scopeCompanyB, "UPDATE", "r-b", now.Add(-2*time.Minute))
	seedTagged(t, e.pool, "", "UPDATE", "r-none", now.Add(-1*time.Minute))
}

// AC-L2, AB-L2: Given `r-a`, `r-b`, and `r-none`, when `hr-a` lists, then only `r-a` appears and `total` is 1.
func TestACL2_AScopedReaderSeesOnlyTheRowsOfItsCompany(t *testing.T) {
	e := newScopeEnv(t)
	seedThreeRows(t, e)

	d, got := e.listItems(t, e.hrToken(t), "")

	if !slices.Equal(got, []string{"r-a"}) || d["total"] != float64(1) || d["total_capped"] != false {
		t.Fatalf("items = %v, total = %v, capped = %v", got, d["total"], d["total_capped"])
	}
}

// AC-L3: Given the same rows, when `group` lists, then all three appear.
func TestACL3_TheAllScopeReaderSeesEveryRow(t *testing.T) {
	e := newScopeEnv(t)
	seedThreeRows(t, e)

	d, got := e.listItems(t, e.groupToken(t), "")

	slices.Sort(got)
	if !slices.Equal(got, []string{"r-a", "r-b", "r-none"}) || d["total"] != float64(3) {
		t.Fatalf("items = %v, total = %v", got, d["total"])
	}
}

// AC-L4: Given a login by `hr-a`, when `hr-a` lists, then the login row is absent; `group` sees it.
func TestACL4_AnUntaggedLoginRowIsForTheAllScopeOnly(t *testing.T) {
	e := newScopeEnv(t)
	seedTagged(t, e.pool, "", "LOGIN", "login of hr-a", time.Now())
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "r-a", time.Now().Add(-time.Minute))

	_, hr := e.listItems(t, e.hrToken(t), "")
	_, group := e.listItems(t, e.groupToken(t), "")

	if !slices.Equal(hr, []string{"r-a"}) {
		t.Fatalf("hr-a items = %v", hr)
	}
	if !slices.Contains(group, "login of hr-a") {
		t.Fatalf("group items = %v, want the login row", group)
	}
	// The activity filter does not open the untagged row either.
	if _, got := e.listItems(t, e.hrToken(t), "?activity=LOGIN"); len(got) != 0 {
		t.Fatalf("activity filter items = %v", got)
	}
}

// AC-L5, AB-L1: Given 30 rows of company B with `needle-b` and none of company A, when `hr-a` lists with
// search = needle-b, then `items` is empty, `total` is 0, and `total_capped` is false. The email filter and a date
// filter give no sign of a hidden row either. `group` finds all 30.
func TestACL5_ATextSearchNeverLeaksARowOfAnotherCompany(t *testing.T) {
	e := newScopeEnv(t)
	seedRowsOfCompany(t, e.pool, scopeCompanyB, "needle-b", 30, time.Now())
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "a normal row", time.Now().Add(-time.Hour))

	for _, query := range []string{"?search=needle-b", "?email=bulk@test.local", "?search=needle-b&activity=UPDATE", "?search=needle-b&date_from=2000-01-01"} {
		d, got := e.listItems(t, e.hrToken(t), query)
		if len(got) != 0 || d["total"] != float64(0) || d["total_capped"] != false {
			t.Fatalf("%s: items = %v, total = %v, capped = %v", query, got, d["total"], d["total_capped"])
		}
	}
	d, _ := e.listItems(t, e.groupToken(t), "?search=needle-b")
	if d["total"] != float64(30) {
		t.Fatalf("group total = %v, want 30", d["total"])
	}
}

// AC-L6, AB-L6: Given 10,001 rows of company A and 50,000 of company B, when `hr-a` lists with no text filter, then
// `total` is 10,000 and `total_capped` is true. The count reads visible rows only, so the 50,000 rows of B do not
// move it.
func TestACL6_TheScopedCountIsCappedOverVisibleRows(t *testing.T) {
	e := newScopeEnv(t)
	seedRowsOfCompany(t, e.pool, scopeCompanyA, "a-row", 10_001, time.Now())
	seedRowsOfCompany(t, e.pool, scopeCompanyB, "b-row", 50_000, time.Now())

	d, got := e.listItems(t, e.hrToken(t), "?take=5")

	if d["total"] != float64(10_000) || d["total_capped"] != true || len(got) != 5 {
		t.Fatalf("total = %v, capped = %v, items = %d", d["total"], d["total_capped"], len(got))
	}
	for _, desc := range got {
		if desc[:5] != "a-row" {
			t.Fatalf("a row of another company is on the page: %q", desc)
		}
	}
	// Fewer visible rows than the cap: an exact total, not capped.
	seedRowsOfCompany(t, e.pool, scopeCompanyB, "b-extra", 20, time.Now())
	d, _ = e.listItems(t, e.scopedToken(t, scopeUserB, rbac.ActivityLogRead), "?search=b-extra")
	if d["total"] != float64(20) || d["total_capped"] != false {
		t.Fatalf("u-b total = %v, capped = %v", d["total"], d["total_capped"])
	}
}

// AC-L6: the page of a scoped reader merges the rows of its companies in one order, and a page boundary never
// repeats or skips a row (BR7).
func TestACL6_TheScopedPagesMergeTwoCompaniesInOrder(t *testing.T) {
	e := newScopeEnv(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, scopeHR, scopeCompanyB); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 6; i++ {
		company := scopeCompanyA
		if i%2 == 1 {
			company = scopeCompanyB
		}
		seedTagged(t, e.pool, company, "UPDATE", "m"+string(rune('0'+i)), now.Add(-time.Duration(i)*time.Minute))
	}
	seedTagged(t, e.pool, "", "UPDATE", "untagged", now)

	_, p1 := e.listItems(t, e.hrToken(t), "?take=4&page=1")
	_, p2 := e.listItems(t, e.hrToken(t), "?take=4&page=2")

	if !slices.Equal(append(p1, p2...), []string{"m0", "m1", "m2", "m3", "m4", "m5"}) {
		t.Fatalf("pages = %v and %v", p1, p2)
	}
}

// AC-L7: Given `group` in an act-as session as `u-b` (list {B}), when it lists, then `r-b` appears; `r-a` and
// `r-none` do not. The scope is the one of the target.
func TestACL7_AnActAsSessionReadsWithTheScopeOfTheTarget(t *testing.T) {
	e := newScopeEnv(t)
	seedThreeRows(t, e)
	session, _, err := rbac.NewActAsStore(dbtest.Redis(t, redisSlot)).Start(context.Background(), scopeGroup, scopeUserB, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: scopeUserB, Role: "r", Email: scopeUserB + "@example.test",
		Act: &auth.ActClaim{Sub: scopeGroup, Email: scopeGroup + "@example.test", SID: session.SID},
	}, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	d, got := e.listItems(t, tok, "")

	if !slices.Equal(got, []string{"r-b"}) || d["total"] != float64(1) {
		t.Fatalf("items = %v, total = %v", got, d["total"])
	}
}

// AC-L11: Given rows written before the release (no company), when `hr-a` lists after it, then none of them appears.
func TestACL11_RowsWrittenBeforeTheReleaseAreHiddenFromAScopedReader(t *testing.T) {
	e := newScopeEnv(t)
	now := time.Now()
	for i, activity := range []string{"LOGIN", "LOGOUT", "CREATE", "UPDATE", "DELETE", "CLEAN"} {
		seedTagged(t, e.pool, "", activity, "old "+activity, now.Add(-time.Duration(i+1)*24*time.Hour))
	}

	d, got := e.listItems(t, e.hrToken(t), "")

	if len(got) != 0 || d["total"] != float64(0) {
		t.Fatalf("items = %v, total = %v", got, d["total"])
	}
	if _, all := e.listItems(t, e.groupToken(t), ""); len(all) != 6 {
		t.Fatalf("group items = %v, want the 6 old rows", all)
	}
}

// A reader with an empty list sees no row, and not even an untagged one.
func TestACL2_AReaderWithoutACompanySeesNothing(t *testing.T) {
	e := newScopeEnv(t)
	seedThreeRows(t, e)
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM account_companies WHERE account_id = $1`, scopeHR); err != nil {
		t.Fatal(err)
	}

	d, got := e.listItems(t, e.hrToken(t), "")

	if len(got) != 0 || d["total"] != float64(0) || d["total_capped"] != false {
		t.Fatalf("items = %v, total = %v", got, d["total"])
	}
}

// AC-L14 (API part): the item carries `company_code`: the code of the company of the row, and null for an untagged row.
func TestACL14_TheItemCarriesTheCodeOfItsCompany(t *testing.T) {
	e := newScopeEnv(t)
	now := time.Now()
	seedTagged(t, e.pool, scopeCompanyA, "UPDATE", "r-a", now.Add(-2*time.Minute))
	seedTagged(t, e.pool, "", "UPDATE", "r-none", now.Add(-time.Minute))

	for name, token := range map[string]string{"group": e.groupToken(t), "super": e.token(t, userSuper)} {
		d := dataOf(t, wantStatus(t, e.call("GET", listPath, token, ""), 200, ""))
		codes := map[string]any{}
		for _, it := range d["items"].([]any) {
			m := it.(map[string]any)
			codes[m["description"].(string)] = m["company_code"]
		}
		if codes["r-a"] != scopeCompanyA {
			t.Fatalf("%s: company_code of r-a = %v, want %s", name, codes["r-a"], scopeCompanyA)
		}
		if v, ok := codes["r-none"]; !ok || v != nil {
			t.Fatalf("%s: company_code of r-none = %v, want null", name, v)
		}
	}
	d, _ := e.listItems(t, e.hrToken(t), "")
	if it := d["items"].([]any)[0].(map[string]any); it["company_code"] != scopeCompanyA {
		t.Fatalf("hr-a item = %v", it)
	}
}

// AC-L9, AB-L3: Given a holder of `activity_log:clean` without the all-companies key, when it sends the clean or
// reads its status, then 403; with the key and `days: 365`, then 202.
func TestACL9_TheCleanNeedsTheAllCompaniesKey(t *testing.T) {
	e := newScopeEnv(t)
	withoutAll := e.scopedToken(t, userCleaner, rbac.ActivityLogClean)

	wantStatus(t, e.call("POST", cleanPath, withoutAll, cleanBody(365)), 403, "FORBIDDEN")
	wantStatus(t, e.call("GET", cleanPath+"/1", withoutAll, ""), 403, "FORBIDDEN")
	wantStatus(t, e.call("POST", cleanPath, "", cleanBody(365)), 401, "")
	if n := queuedJobs(t, e); n != 0 {
		t.Fatalf("a refused clean queued %d jobs", n)
	}

	// The all key alone is not enough: the first key still decides.
	wantStatus(t, e.call("POST", cleanPath, e.scopedToken(t, userPlain, rbac.CompanyAccessAll), cleanBody(365)), 403, "FORBIDDEN")
	wantStatus(t, e.call("POST", cleanPath, e.token(t, userCleaner), cleanBody(365)), 202, "")
}

// BR-L6: the row of the clean itself is untagged: only the all-companies reader sees it.
func TestACL9_TheCleanRowIsUntagged(t *testing.T) {
	e := newScopeEnv(t)

	wantStatus(t, e.call("POST", cleanPath, e.token(t, userCleaner), cleanBody(365)), 202, "")

	if n := countRows(t, e.pool, `activity = 'CLEAN' AND company_id IS NULL`); n != 1 {
		t.Fatalf("untagged clean rows = %d, want 1", n)
	}
}
