package employee_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// tokenFor is a token of an account other than "acc". The account must exist (see scopedActor).
func (h *httpEnv) tokenFor(accountID string, perms ...string) string {
	h.t.Helper()
	family := strings.ReplaceAll(accountID, "-", "") // refresh_tokens.family_id is varchar(32)
	dbtest.SeedRefreshToken(h.t, h.pool, "rt-"+accountID, accountID, family, time.Hour, false)
	tok, err := h.tokens.EncryptAccess(
		auth.AccessClaims{Sub: accountID, Role: "role", Perms: perms, IsSystem: false, Email: accountID + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

// scopedActor is an account that holds employee:read and employee:manage and the access list of the given
// companies only (no company:access:all).
func (h *httpEnv) scopedActor(id string, companyIDs ...string) string {
	h.t.Helper()
	h.seedScoped(id, companyIDs...)
	return h.tokenFor(id, platformrbac.EmployeeRead, platformrbac.EmployeeManage)
}

// seedScoped inserts an active account with the given company access list.
func (h *httpEnv) seedScoped(id string, companyIDs ...string) {
	h.t.Helper()
	dbtest.SeedAccount(h.t, h.pool, id, "ACTIVE", "role")
	for _, company := range companyIDs {
		mustExec(h.t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, company)
	}
}

func (h *httpEnv) readerToken() string {
	return h.token(platformrbac.EmployeeRead, platformrbac.CompanyAccessAll)
}

// bodyOf is a create request with the given name, in the company of the given location.
func (h *httpEnv) bodyOf(name, companyID, locationID, joinDate string) contract.RequestEmployeeCreate {
	in := h.body()
	in.FullName, in.CompanyId, in.LocationId, in.JoinDate = name, companyID, locationID, date(joinDate)
	return in
}

func (h *httpEnv) list(token string, query url.Values) contract.ResponseEmployeeList {
	h.t.Helper()
	rec := h.do(http.MethodGet, createPath+"?"+query.Encode(), token, nil)
	wantStatus(h.t, rec, http.StatusOK)
	var out contract.ResponseEmployeeList
	strictData(h.t, rec, &out)
	return out
}

func numbers(list contract.ResponseEmployeeList) []string {
	out := make([]string, len(list.Items))
	for i, item := range list.Items {
		out[i] = item.EmployeeNumber
	}
	return out
}

func TestE_AC_TheListAnswers401And403(t *testing.T) {
	h := newHTTPEnv(t)
	wantError(t, h.do(http.MethodGet, createPath, "", nil), http.StatusUnauthorized, "")
	// employee:manage alone does not read the list; employee:read does.
	wantError(t, h.do(http.MethodGet, createPath, h.token(platformrbac.EmployeeManage), nil), http.StatusForbidden, "")
	wantStatus(t, h.do(http.MethodGet, createPath, h.readerToken(), nil), http.StatusOK)
}

func TestE_AC34_TheListFiltersByCompanyStateAndSearchAndEchoesTheFilters(t *testing.T) {
	h := newHTTPEnv(t)
	active := h.created(h.bodyOf("Budi Santoso", h.companyMDL, h.locMDL, "2026-12-22"))
	h.created(h.bodyOf("Budi Hartono", h.companyMDL, h.locMDL, "2027-01-05")) // PRE_ONBOARDING
	h.created(h.bodyOf("Budi Santoso", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.readerToken()

	got := h.list(token, url.Values{"company_id": {h.companyMDL}, "status": {"ACTIVE"}, "search": {active.EmployeeNumber}})
	if !slices.Equal(numbers(got), []string{active.EmployeeNumber}) || got.Total != 1 {
		t.Fatalf("filtered list = %v total %d, want only %s", numbers(got), got.Total, active.EmployeeNumber)
	}
	for key, want := range map[string]any{"company_id": h.companyMDL, "status": "ACTIVE", "search": active.EmployeeNumber} {
		if got.Query[key] != want {
			t.Fatalf("query echo %q = %v, want %v; echo %v", key, got.Query[key], want, got.Query)
		}
	}

	// A name search is a substring match and ignores the case.
	byName := h.list(token, url.Values{"search": {"santoso"}})
	if byName.Total != 2 {
		t.Fatalf("search santoso total = %d, want 2 (%v)", byName.Total, numbers(byName))
	}
	// A search with a LIKE wildcard matches nothing; it is not a pattern.
	if got := h.list(token, url.Values{"search": {"%"}}); got.Total != 0 {
		t.Fatalf("search %% total = %d, want 0", got.Total)
	}
	if got := h.list(token, url.Values{"status": {"PRE_ONBOARDING"}}); got.Total != 1 || got.Items[0].FullName != "Budi Hartono" {
		t.Fatalf("PRE_ONBOARDING list = %+v, want Budi Hartono only", got.Items)
	}
}

func TestE_AC_TheListHoldsTheEffectivePrimaryAssignmentAndFiltersByItsDivisionAndLocation(t *testing.T) {
	h := newHTTPEnv(t)
	mdl := h.created(h.bodyOf("Ani Wijaya", h.companyMDL, h.locMDL, "2026-12-22"))
	h.created(h.bodyOf("Ani Wijaya", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.readerToken()

	got := h.list(token, url.Values{"location_id": {h.locMDL}})
	if got.Total != 1 || got.Items[0].Id != mdl.Id {
		t.Fatalf("location filter = %v, want only %s", numbers(got), mdl.EmployeeNumber)
	}
	item := got.Items[0]
	if item.Division == nil || item.Division.Id != h.division || item.Position == nil || item.Position.Id != h.position ||
		item.Location == nil || item.Location.Id != h.locMDL {
		t.Fatalf("assignment refs = %+v %+v %+v, want the division, position, and location of the first assignment", item.Division, item.Position, item.Location)
	}
	if got := h.list(token, url.Values{"division_id": {h.division}}); got.Total != 2 {
		t.Fatalf("division filter total = %d, want 2", got.Total)
	}
	if got := h.list(token, url.Values{"division_id": {"11111111-1111-4111-8111-111111111111"}}); got.Total != 0 {
		t.Fatalf("unknown division total = %d, want 0", got.Total)
	}
}

func TestE_AC25_AnActorWithTheAllCompaniesKeyListsEveryCompanyAlsoALaterOne(t *testing.T) {
	h := newHTTPEnv(t)
	h.created(h.bodyOf("Budi", h.companyMDL, h.locMDL, "2026-12-22"))
	h.created(h.bodyOf("Citra", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.readerToken()
	if got := h.list(token, url.Values{}); got.Total != 2 {
		t.Fatalf("total = %d, want 2", got.Total)
	}

	later := h.company("LTR")
	laterLoc := h.location(later, "LLTR", queryString(t, h.pool, `SELECT id FROM reference_list_items WHERE kind = 'location_type' AND code = 'TEST_LT'`))
	h.created(h.bodyOf("Dewi", later, laterLoc, "2026-12-22"))
	if got := h.list(token, url.Values{}); got.Total != 3 {
		t.Fatalf("total after a new company = %d, want 3 with no new grant", got.Total)
	}
}

func TestE_AC24_TheListOfAnActorWithOneCompanyLeavesTheOtherCompanyOut(t *testing.T) {
	h := newHTTPEnv(t)
	own := h.created(h.bodyOf("Budi", h.companyMDL, h.locMDL, "2026-12-22"))
	h.created(h.bodyOf("Citra", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.scopedActor("scoped", h.companyMDL)

	got := h.list(token, url.Values{})
	if !slices.Equal(numbers(got), []string{own.EmployeeNumber}) || got.Total != 1 {
		t.Fatalf("list = %v total %d, want only %s", numbers(got), got.Total, own.EmployeeNumber)
	}
	// A filter on the other company does not open it.
	if got := h.list(token, url.Values{"company_id": {h.companyFLB}}); got.Total != 0 {
		t.Fatalf("list of the other company total = %d, want 0", got.Total)
	}
	// An actor with an empty list sees no company.
	if got := h.list(h.scopedActor("nobody"), url.Values{}); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("list of an actor without a company = %v, want empty", numbers(got))
	}
}

func TestD10_TheListPagesInAStableOrderAndKeepsTheWindow(t *testing.T) {
	h := newHTTPEnv(t)
	for range 3 {
		h.created(h.bodyOf("Same Name", h.companyMDL, h.locMDL, "2026-12-22"))
	}
	token := h.readerToken()
	page1 := h.list(token, url.Values{"sortBy": {"full_name"}, "take": {"2"}, "page": {"1"}})
	page2 := h.list(token, url.Values{"sortBy": {"full_name"}, "take": {"2"}, "page": {"2"}})
	if page1.Total != 3 || len(page1.Items) != 2 || len(page2.Items) != 1 || page1.Page != 1 || page2.Page != 2 || page1.Take != 2 {
		t.Fatalf("pages = %d+%d items, total %d, want 2+1 of 3", len(page1.Items), len(page2.Items), page1.Total)
	}
	seen := append(numbers(page1), numbers(page2)...)
	slices.Sort(seen)
	if len(slices.Compact(slices.Clone(seen))) != 3 {
		t.Fatalf("pages repeat or drop a row: %v", seen)
	}
	// The default order is the number, ascending; descending reverses it.
	asc := numbers(h.list(token, url.Values{}))
	desc := numbers(h.list(token, url.Values{"sortOrder": {"desc"}}))
	slices.Reverse(desc)
	if !slices.IsSorted(asc) || !slices.Equal(asc, desc) {
		t.Fatalf("asc = %v, desc reversed = %v, want the same sorted list", asc, desc)
	}
	// Every sort key and direction runs and keeps the three rows (the fixed CASE branches of the query).
	for _, key := range []string{"employee_number", "full_name", "join_date", "status"} {
		for _, order := range []string{"asc", "desc"} {
			got := h.list(token, url.Values{"sortBy": {key}, "sortOrder": {order}})
			if got.Total != 3 || len(got.Items) != 3 {
				t.Fatalf("sort %s %s = %d items of %d, want 3 of 3", key, order, len(got.Items), got.Total)
			}
		}
	}
	// page × take above 10,000 answers 422 on page (D10).
	wantError(t, h.do(http.MethodGet, createPath+"?page=101&take=100", token, nil), http.StatusUnprocessableEntity, "")
	wantError(t, h.do(http.MethodGet, createPath+"?take=101", token, nil), http.StatusUnprocessableEntity, "")
	wantError(t, h.do(http.MethodGet, createPath+"?sortBy=password", token, nil), http.StatusUnprocessableEntity, "")
	if strings.Contains(h.do(http.MethodGet, createPath, token, nil).Body.String(), defaultPassword) {
		t.Fatal("the list holds the default password")
	}
}
