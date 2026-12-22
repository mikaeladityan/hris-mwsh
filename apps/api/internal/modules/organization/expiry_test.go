package organization_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The tests of the contract expiry job and the worklist (T28, BR21, BR22). A job run takes a fixed clock. The
// window W comes from the policy fake: 30 days. Clock of newEnv: 2026-12-22, so a contract with the last day
// 2027-01-21 ends in 30 days.

func (e *env) expiryAt(day string) *organization.ContractExpiry {
	return organization.NewContractExpiry(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), defaultPolicy(),
		func() time.Time { return date(day).Add(12 * time.Hour) }, "UTC")
}

func (e *env) runExpiry(day string) organization.ExpiryResult {
	e.t.Helper()
	res, err := e.expiryAt(day).Run(context.Background())
	if err != nil {
		e.t.Fatalf("expiry run on %s: %v", day, err)
	}
	return res
}

// contractEnding gives an employee of the company one fixed-term contract with the last day.
func (e *env) contractEnding(companyID, last string) (employeeID, contractID string) {
	e.t.Helper()
	employeeID = e.employee(companyID, "ACTIVE")
	fixed := e.contractTypeRow("PKWT-"+last, "FIXED_TERM", nil)
	contractID = e.mustAddContract(employeeID, contractIn(fixed, "2026-01-01", ptr(last)))
	return employeeID, contractID
}

// covers gives the HR account access to the company.
func (e *env) covers(accountID, companyID string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, companyID)
}

func (e *env) noticeCount(contractID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM contract_expiry_notices WHERE contract_id = $1`, contractID)
}

func TestO_AC30_AnEndedContractLeavesTheEmployeeUnchanged(t *testing.T) {
	e := newEnv(t)
	e.covers("hr", e.companyA)
	employeeID, contractID := e.contractEnding(e.companyA, "2026-12-21") // ended yesterday
	soon, _ := e.contractEnding(e.companyA, "2027-01-05")

	e.runExpiry("2026-12-22")

	for _, id := range []string{employeeID, soon} {
		if got := queryString(t, e.pool, `SELECT status::text FROM employees WHERE id = $1`, id); got != "ACTIVE" {
			t.Fatalf("O-AC30: employee state = %s, want ACTIVE", got)
		}
	}
	if e.noticeCount(contractID) != 0 {
		t.Fatal("O-AC30: a contract that ended yesterday got a notice")
	}
}

func TestO_AC31_TwoRunsSendOneNotificationPerEligibleAccount(t *testing.T) {
	e := newEnv(t)
	e.covers("hr", e.companyA)
	e.covers("hr2", e.companyA)
	_, in30 := e.contractEnding(e.companyA, "2027-01-21") // 30 days
	_, in31 := e.contractEnding(e.companyA, "2027-01-22") // 31 days

	first := e.runExpiry("2026-12-22")
	second := e.runExpiry("2026-12-22")

	for _, acc := range []string{"hr", "hr2"} {
		if got := e.notificationsOf(acc); got != 1 {
			t.Fatalf("O-AC31: notifications of %s = %d, want 1", acc, got)
		}
		// The link opens the worklist of the web app.
		if got := queryString(t, e.pool, `SELECT link FROM notifications WHERE account_id = $1`, acc); got != "/organization/contracts/expiring" {
			t.Fatalf("O-AC31: notification link of %s = %q, want the worklist path", acc, got)
		}
	}
	if e.noticeCount(in30) != 2 || e.noticeCount(in31) != 0 {
		t.Fatalf("O-AC31: notice rows = %d and %d, want 2 and 0", e.noticeCount(in30), e.noticeCount(in31))
	}
	if first.Notified != 2 || second.Notified != 0 {
		t.Fatalf("O-AC31: sent = %d then %d, want 2 then 0", first.Notified, second.Notified)
	}
}

func TestO_AC32_OnlyTheAccountOfTheEmployeeCompanyIsNotified(t *testing.T) {
	e := newEnv(t)
	e.covers("hr", e.companyA)
	e.covers("hr2", e.companyB)
	e.contractEnding(e.companyA, "2027-01-01") // 10 days

	e.runExpiry("2026-12-22")

	if e.notificationsOf("hr") != 1 || e.notificationsOf("hr2") != 0 {
		t.Fatalf("O-AC32: notifications = %d and %d, want 1 and 0", e.notificationsOf("hr"), e.notificationsOf("hr2"))
	}
}

// A system-wide scope key covers every company.
func TestTheExpiryJobNotifiesAnAccountWithTheAllCompaniesKey(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['employee:read','employee:manage','company:access:all'] WHERE id = 'hrrole'`)
	e.contractEnding(e.companyB, "2027-01-01")
	e.runExpiry("2026-12-22")
	if e.notificationsOf("hr") != 1 || e.notificationsOf("hr2") != 1 {
		t.Fatalf("notifications = %d and %d, want 1 and 1", e.notificationsOf("hr"), e.notificationsOf("hr2"))
	}
}

// T07: two runs at the same time still send one notification per account (the unique key of the notice).
func TestTwoParallelExpiryRunsSendOneNotificationPerAccount(t *testing.T) {
	e := newEnv(t)
	e.covers("hr", e.companyA)
	e.covers("hr2", e.companyA)
	e.contractEnding(e.companyA, "2027-01-01")

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.expiryAt("2026-12-22").Run(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if e.notificationsOf("hr") != 1 || e.notificationsOf("hr2") != 1 {
		t.Fatalf("notifications = %d and %d, want 1 and 1", e.notificationsOf("hr"), e.notificationsOf("hr2"))
	}
}

func TestTheExpiryJobSkipsAnAccountWithoutTheManageKey(t *testing.T) {
	e := newEnv(t)
	dbtestAccountReadOnly(t, e)
	e.covers("ro", e.companyA)
	e.contractEnding(e.companyA, "2027-01-01")
	e.runExpiry("2026-12-22")
	if e.notificationsOf("ro") != 0 {
		t.Fatal("an account with employee:read only got a notification")
	}
}

func dbtestAccountReadOnly(t *testing.T, e *env) {
	t.Helper()
	dbtest.SeedRole(t, e.pool, "rorole", div2ID, pos2ID, []string{"employee:read"})
	dbtest.SeedAccount(t, e.pool, "ro", "ACTIVE", "rorole")
}

// ── worklist ──────────────────────────────────────────────────────────────────

func (e *env) expiring(ctx context.Context, q organization.ExpiringQuery) contract.ResponseExpiringContractList {
	e.t.Helper()
	out, err := e.svc.ListExpiringContracts(ctx, q)
	if err != nil {
		e.t.Fatalf("list expiring %+v: %v", q, err)
	}
	return out
}

func TestTheWorklistListsTheContractsOfTheCompanyScopeOnly(t *testing.T) {
	e := newEnv(t)
	_, inA := e.contractEnding(e.companyA, "2027-01-01")
	_, inB := e.contractEnding(e.companyB, "2027-01-02")

	all := e.expiring(e.hr(), organization.ExpiringQuery{Page: 1, Take: 25})
	if all.Total != 2 || len(all.Items) != 2 || all.Items[0].Id != inA || all.Items[1].Id != inB {
		t.Fatalf("all scope = %+v, want A then B ordered by the last day", all)
	}
	if all.Items[0].DaysLeft != 10 || all.Items[0].LastDay.Format(time.DateOnly) != "2027-01-01" {
		t.Fatalf("days left = %d last day = %s, want 10 and 2027-01-01", all.Items[0].DaysLeft, all.Items[0].LastDay)
	}

	// An actor with the list of company A does not see company B (BR23, ADR 0035).
	scoped := e.expiring(e.hrOf("hr2", e.companyA), organization.ExpiringQuery{Page: 1, Take: 25})
	if scoped.Total != 1 || len(scoped.Items) != 1 || scoped.Items[0].Id != inA {
		t.Fatalf("company A scope = %+v, want only the contract of A", scoped)
	}
	// A company filter outside the scope leaves the list empty and never shows the other company.
	dbtest.SeedAccount(t, e.pool, "hr3x", "ACTIVE", "hrrole")
	other := e.expiring(e.hrOf("hr3x", e.companyA), organization.ExpiringQuery{Page: 1, Take: 25, CompanyID: &e.companyB})
	if other.Total != 0 || len(other.Items) != 0 {
		t.Fatalf("filter outside the scope = %+v, want an empty page", other)
	}
}

// An actor with no company on its list sees nothing. A nil list in the query would mean the all scope (S05).
func TestTheWorklistIsEmptyForAnActorWithNoCompany(t *testing.T) {
	e := newEnv(t)
	e.contractEnding(e.companyA, "2027-01-01")
	got := e.expiring(actorCtx("hr2"), organization.ExpiringQuery{Page: 1, Take: 25})
	if got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("list = %+v, want an empty page for an actor with no company", got)
	}
}

func TestTheWorklistFiltersByWindowCompanyAndPage(t *testing.T) {
	e := newEnv(t)
	e.contractEnding(e.companyA, "2026-12-21") // ended: never listed
	_, c10 := e.contractEnding(e.companyA, "2027-01-01")
	_, c30 := e.contractEnding(e.companyA, "2027-01-21")
	e.contractEnding(e.companyA, "2027-01-22") // 31 days: outside the default window
	e.contractEnding(e.companyB, "2027-01-02")

	def := e.expiring(e.hr(), organization.ExpiringQuery{Page: 1, Take: 25, CompanyID: &e.companyA})
	if def.Total != 2 || def.Items[0].Id != c10 || def.Items[1].Id != c30 {
		t.Fatalf("default window = %+v, want the contracts of 10 and 30 days", def)
	}
	five := 5
	if got := e.expiring(e.hr(), organization.ExpiringQuery{Page: 1, Take: 25, WithinDays: &five}); got.Total != 0 {
		t.Fatalf("within 5 days total = %d, want 0", got.Total)
	}
	page2 := e.expiring(e.hr(), organization.ExpiringQuery{Page: 2, Take: 1, CompanyID: &e.companyA})
	if page2.Total != 2 || len(page2.Items) != 1 || page2.Items[0].Id != c30 {
		t.Fatalf("page 2 of size 1 = %+v, want the contract of 30 days", page2)
	}
}

func TestTheWorklistLeavesOutACancelledContract(t *testing.T) {
	e := newEnv(t)
	_, id := e.contractEnding(e.companyA, "2027-01-01")
	if _, err := e.svc.CancelContract(e.hr(), id, "wrong date"); err != nil {
		t.Fatal(err)
	}
	if got := e.expiring(e.hr(), organization.ExpiringQuery{Page: 1, Take: 25}); got.Total != 0 {
		t.Fatalf("total = %d, want 0 after the cancel", got.Total)
	}
	e.covers("hr", e.companyA)
	e.runExpiry("2026-12-22")
	if e.notificationsOf("hr") != 0 {
		t.Fatal("a cancelled contract got a notification")
	}
}

// ── route ─────────────────────────────────────────────────────────────────────

const expiringPath = "/api/app/organization/contracts/expiring"

func TestTheExpiringRouteAnswers401And403(t *testing.T) {
	e := newHTTPEnv(t)
	wantError(t, e.do(http.MethodGet, expiringPath, "", nil), http.StatusUnauthorized, "")
	wantError(t, e.do(http.MethodGet, expiringPath, e.token("hr", "employee:manage"), nil), http.StatusForbidden, "")
}

func TestTheExpiringRouteListsTheContractsInTheCompanyScope(t *testing.T) {
	e := newHTTPEnv(t)
	_, inA := e.contractEnding(e.companyA, "2027-01-01")
	e.contractEnding(e.companyB, "2027-01-02")
	e.covers("hr", e.companyA)

	list := data[contract.ResponseExpiringContractList](t, e.do(http.MethodGet, expiringPath+"?page_size=10", e.token("hr", "employee:read"), nil), http.StatusOK)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != inA || list.Take != 10 {
		t.Fatalf("list = %+v, want only the contract of company A with take 10", list)
	}
}

func TestTheExpiringRouteAnswers422ForABadQuery(t *testing.T) {
	e := newHTTPEnv(t)
	token := e.token("hr", "employee:read", "company:access:all")
	for _, q := range []string{"?within_days=0", "?within_days=366", "?page_size=101", "?page=0", "?company_id=not-a-guid", "?page=101&page_size=100"} {
		if rec := e.do(http.MethodGet, expiringPath+q, token, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("query %s answered %d, want 422; body %s", q, rec.Code, rec.Body.String())
		}
	}
}
