package employee_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the bulk run and the preview of account links (plan T13; AA-AC17, AA-AC19, AA-AC20, AA-AC21, AA-AC35,
// AA-AC37, AA-AC38; AA-BR10, AA-BR11, AA-BR14; AA-AB8). They run in CI only.

const (
	bulkPath    = "/api/app/employee/account-links/bulk"
	previewPath = "/api/app/employee/account-links/preview"
)

func idsBody(ids ...string) map[string]any { return map[string]any{"employee_ids": ids} }

func (h *httpEnv) bulk(token string, ids ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, bulkPath, token, idsBody(ids...))
}

func (h *httpEnv) preview(token string, ids ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, previewPath, token, idsBody(ids...))
}

// bulked sends a bulk run that must answer 200 and returns the items by employee id.
func (h *httpEnv) bulked(token string, ids ...string) (contract.ResponseAccountLinkBulk, map[string]contract.ResponseAccountLinkBulkItem) {
	h.t.Helper()
	rec := h.bulk(token, ids...)
	wantStatus(h.t, rec, http.StatusOK)
	var out contract.ResponseAccountLinkBulk
	strictData(h.t, rec, &out)
	return out, bulkItemsByID(out)
}

func bulkItemsByID(out contract.ResponseAccountLinkBulk) map[string]contract.ResponseAccountLinkBulkItem {
	items := map[string]contract.ResponseAccountLinkBulkItem{}
	for _, item := range out.Items {
		items[item.EmployeeId] = item
	}
	return items
}

func (h *httpEnv) previewed(token string, ids ...string) (contract.ResponseAccountLinkPreview, map[string]*contract.AccountLinkSkipReason) {
	h.t.Helper()
	rec := h.preview(token, ids...)
	wantStatus(h.t, rec, http.StatusOK)
	var out contract.ResponseAccountLinkPreview
	strictData(h.t, rec, &out)
	items := map[string]*contract.AccountLinkSkipReason{}
	for _, item := range out.Items {
		items[item.EmployeeId] = item.SkipReason
	}
	return out, items
}

// asyncBulk runs a bulk request in a goroutine and returns a function that waits for its answer.
func (h *httpEnv) asyncBulk(token string, ids ...string) func() *httptest.ResponseRecorder {
	var (
		wg  sync.WaitGroup
		rec *httptest.ResponseRecorder
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec = h.bulk(token, ids...)
	}()
	return func() *httptest.ResponseRecorder {
		wg.Wait()
		return rec
	}
}

func wantReason(t testing.TB, label string, got *contract.AccountLinkSkipReason, want contract.AccountLinkSkipReason) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s: skip_reason = %v, want %s", label, got, want)
	}
}

// linkFixture is the mixed selection of the skip rules: one id per reason. The actor is a manager of company MDL only,
// so the employee of company FLB is out of scope.
type linkFixture struct {
	eligible, outOfScope, noAccount, resigned, inactive string
	suspended, activated, live, unknown                 string
	actor                                               string
}

func (h *httpEnv) linkFixture() linkFixture {
	h.t.Helper()
	employee := func(name, company, location string) string {
		return h.created(h.bodyOf(name, company, location, "2026-01-05")).Id
	}
	f := linkFixture{
		eligible:   employee("Eligible", h.companyMDL, h.locMDL),
		outOfScope: employee("Outside", h.companyFLB, h.locFLB),
		noAccount:  employee("Noaccount", h.companyMDL, h.locMDL),
		resigned:   employee("Resigned", h.companyMDL, h.locMDL),
		inactive:   employee("Inactive", h.companyMDL, h.locMDL),
		suspended:  employee("Suspended", h.companyMDL, h.locMDL),
		activated:  employee("Activated", h.companyMDL, h.locMDL),
		live:       employee("Live", h.companyMDL, h.locMDL),
		unknown:    missingID,
	}
	// Only a CANCELLED employee may have no account (employees_account_required_check, BR1).
	mustExec(h.t, h.pool, `UPDATE employees SET status = 'CANCELLED', account_id = NULL WHERE id = $1`, f.noAccount)
	mustExec(h.t, h.pool, `UPDATE employees SET status = 'INACTIVE', resign_date = '2026-12-01' WHERE id = $1`, f.resigned)
	mustExec(h.t, h.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, f.inactive)
	mustExec(h.t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL
		WHERE id = $1`, h.accountOf(f.suspended))
	h.activated(f.activated)
	h.issued(h.managerToken(), f.live, nil)
	f.actor = h.scopedActor("scoped-mdl", h.companyMDL)
	return f
}

func (f linkFixture) ids() []string {
	return []string{f.eligible, f.outOfScope, f.noAccount, f.resigned, f.inactive, f.suspended, f.activated, f.live, f.unknown}
}

func (f linkFixture) wantReasons() map[string]contract.AccountLinkSkipReason {
	return map[string]contract.AccountLinkSkipReason{
		f.outOfScope: contract.AccountLinkSkipReasonOUTOFSCOPE, f.unknown: contract.AccountLinkSkipReasonOUTOFSCOPE,
		f.noAccount: contract.AccountLinkSkipReasonNOACCOUNT, f.resigned: contract.AccountLinkSkipReasonRESIGNDATESET,
		f.inactive: contract.AccountLinkSkipReasonEMPLOYEEINACTIVE, f.suspended: contract.AccountLinkSkipReasonACCOUNTSUSPENDED,
		f.activated: contract.AccountLinkSkipReasonALREADYACTIVE, f.live: contract.AccountLinkSkipReasonLINKLIVE,
	}
}

// AA-AC19: the chain gives 401, 403, and ACT_AS_BLOCKED; 201 ids give 422 and 200 ids run.
func TestAA_AC19_TheBulkAndPreviewAnswer401And403And422AndRunTwoHundredIds(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	manager := h.managerToken()
	actAs := h.actAsToken(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	reader := h.token(platformrbac.EmployeeRead, platformrbac.CompanyAccessAll)
	for _, send := range []func(string, ...string) *httptest.ResponseRecorder{h.bulk, h.preview} {
		wantError(t, send("", e.Id), http.StatusUnauthorized, "")
		wantError(t, send(reader, e.Id), http.StatusForbidden, "")
		wantError(t, send(actAs, e.Id), http.StatusForbidden, "ACT_AS_BLOCKED")
		// Zero ids, a repeated id, a non-GUID, and one id too many.
		wantError(t, send(manager), http.StatusUnprocessableEntity, "")                // employee_ids: null
		wantError(t, send(manager, []string{}...), http.StatusUnprocessableEntity, "") // employee_ids: []
		wantError(t, send(manager, e.Id, e.Id), http.StatusUnprocessableEntity, "")
		wantError(t, send(manager, "not-a-guid"), http.StatusUnprocessableEntity, "")
		wantError(t, send(manager, distinctIDs(201)...), http.StatusUnprocessableEntity, "")
	}
	if got := h.linkRows(e.Id); got != 0 {
		t.Fatalf("link rows = %d after the refusals, want 0", got)
	}

	_, items := h.bulked(manager, distinctIDs(200)...)
	if len(items) != 200 {
		t.Fatalf("a run of 200 ids gave %d items, want 200", len(items))
	}
}

// distinctIDs makes n GUIDs that name no employee.
func distinctIDs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("22222222-2222-4222-8222-%012d", i+1)
	}
	return out
}

// AA-AC20, AA-AB8, AA-BR14, S09: one item per id in the request order; the reasons; OUT_OF_SCOPE has no personal data.
func TestAA_AC20_TheBulkRunGivesOneItemPerIdWithTheSkipReasonAndNoPersonalDataOutOfScope(t *testing.T) {
	h := newHTTPEnv(t)
	f := h.linkFixture()
	outsideBefore := h.linkRows(f.outOfScope)
	rec := h.bulk(f.actor, f.ids()...)
	wantStatus(t, rec, http.StatusOK)
	if got := h.linkRows(f.outOfScope); got != outsideBefore {
		t.Fatalf("link rows of the out-of-scope id = %d, want %d: a cross-company run made a link", got, outsideBefore)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var out contract.ResponseAccountLinkBulk
	strictData(t, rec, &out)

	if len(out.Items) != len(f.ids()) {
		t.Fatalf("items = %d, want %d", len(out.Items), len(f.ids()))
	}
	for i, id := range f.ids() {
		if out.Items[i].EmployeeId != id {
			t.Fatalf("item %d is %s, want %s: the request order", i, out.Items[i].EmployeeId, id)
		}
	}
	items := bulkItemsByID(out)
	for id, want := range f.wantReasons() {
		item := items[id]
		if item.Result != contract.ResponseAccountLinkBulkItemResultSKIPPED {
			t.Fatalf("%s: result = %s, want SKIPPED", want, item.Result)
		}
		wantReason(t, string(want), item.SkipReason, want)
		if item.Token != nil {
			t.Fatalf("%s: a skipped item holds a token", want)
		}
	}
	for _, id := range []string{f.outOfScope, f.unknown} {
		item := items[id]
		if item.FullName != nil || item.EmployeeNumber != nil || item.DivisionName != nil || item.Phone != nil || item.WhatsappNumber != nil {
			t.Fatalf("an OUT_OF_SCOPE item holds personal data: %+v", item)
		}
	}
	created := items[f.eligible]
	if created.Result != contract.ResponseAccountLinkBulkItemResultCREATED || created.SkipReason != nil || created.Token == nil || len(*created.Token) != 43 {
		t.Fatalf("eligible item = %+v, want CREATED with a 43 character token", created)
	}
	if created.Purpose == nil || *created.Purpose != contract.ACTIVATE || created.ExpiresAt == nil {
		t.Fatalf("eligible item purpose and expiry = %v %v, want ACTIVATE and an expiry", created.Purpose, created.ExpiresAt)
	}
	if created.FullName == nil || *created.FullName != "Eligible" || created.EmployeeNumber == nil || created.DivisionName == nil {
		t.Fatalf("eligible item holds no name, number, or division: %+v", created)
	}
	if out.Counts.Selected != 9 || out.Counts.Created != 1 || out.Counts.Skipped != 8 || out.Counts.Failed != 0 {
		t.Fatalf("counts = %+v, want selected 9, created 1, skipped 8, failed 0", out.Counts)
	}
	if got := h.linkRows(f.eligible); got != 1 {
		t.Fatalf("link rows of the eligible id = %d, want 1", got)
	}
	// A skipped id makes no new row: only the live one keeps its single row.
	if got := h.linkRows(f.live); got != 1 {
		t.Fatalf("link rows of the live id = %d, want 1", got)
	}
	if strings.Contains(h.logs.String(), *created.Token) {
		t.Fatal("a log line holds the token")
	}
}

// AA-AC20: when several reasons apply, the first of the fixed order wins; OWN_ACCOUNT stands before the state reasons.
func TestAA_AC20_TheFirstReasonOfTheFixedOrderWins(t *testing.T) {
	h := newHTTPEnv(t)
	manager := h.managerToken()

	// OUT_OF_SCOPE before RESIGN_DATE_SET: no fact of an out-of-scope row leaks.
	outside := h.created(h.bodyOf("Outside", h.companyFLB, h.locFLB, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE', resign_date = '2026-12-01' WHERE id = $1`, outside.Id)
	_, items := h.bulked(h.scopedActor("scoped-mdl", h.companyMDL), outside.Id)
	wantReason(t, "out of scope and resigned", items[outside.Id].SkipReason, contract.AccountLinkSkipReasonOUTOFSCOPE)

	// RESIGN_DATE_SET before EMPLOYEE_INACTIVE and ACCOUNT_SUSPENDED.
	resigned := h.created(h.bodyOf("Resigned", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE', resign_date = '2026-12-01' WHERE id = $1`, resigned.Id)
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, h.accountOf(resigned.Id))
	// EMPLOYEE_INACTIVE before ACCOUNT_SUSPENDED.
	inactive := h.created(h.bodyOf("Inactive", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, inactive.Id)
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, h.accountOf(inactive.Id))
	// ACCOUNT_SUSPENDED before ALREADY_ACTIVE.
	suspended := h.created(h.bodyOf("Suspended", h.companyMDL, h.locMDL, "2026-01-05"))
	h.activated(suspended.Id)
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, h.accountOf(suspended.Id))
	// ALREADY_ACTIVE before LINK_LIVE.
	activatedLive := h.created(h.bodyOf("Activelive", h.companyMDL, h.locMDL, "2026-01-05"))
	h.issued(manager, activatedLive.Id, nil)
	h.activated(activatedLive.Id)

	_, items = h.bulked(manager, resigned.Id, inactive.Id, suspended.Id, activatedLive.Id)
	wantReason(t, "resigned, inactive, suspended", items[resigned.Id].SkipReason, contract.AccountLinkSkipReasonRESIGNDATESET)
	wantReason(t, "inactive and suspended", items[inactive.Id].SkipReason, contract.AccountLinkSkipReasonEMPLOYEEINACTIVE)
	wantReason(t, "suspended and activated", items[suspended.Id].SkipReason, contract.AccountLinkSkipReasonACCOUNTSUSPENDED)
	wantReason(t, "activated with a live link", items[activatedLive.Id].SkipReason, contract.AccountLinkSkipReasonALREADYACTIVE)
}

// AA-AC20: the own account is a skip with the own reason, and it stands before the state reasons.
func TestAA_AC20_TheOwnAccountOfTheActorIsASkipOwnAccount(t *testing.T) {
	h := newHTTPEnv(t)
	own := h.created(h.body())
	mustExec(t, h.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, own.Id)
	other := h.created(h.bodyOf("Other", h.companyMDL, h.locMDL, "2026-01-05"))
	h.activated(own.Id) // a new account holds the default password: the flag would answer 403 PASSWORD_CHANGE_REQUIRED
	actor := h.tokenFor(h.accountOf(own.Id), platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)

	out, items := h.bulked(actor, own.Id, other.Id)
	wantReason(t, "own account", items[own.Id].SkipReason, contract.AccountLinkSkipReasonOWNACCOUNT)
	if items[other.Id].Result != contract.ResponseAccountLinkBulkItemResultCREATED {
		t.Fatalf("the other employee = %s, want CREATED: the own account does not stop the run", items[other.Id].Result)
	}
	if out.Counts.Skipped != 1 || out.Counts.Created != 1 {
		t.Fatalf("counts = %+v, want one skipped and one created", out.Counts)
	}
	if got := h.linkRows(own.Id); got != 0 {
		t.Fatalf("link rows of the own account = %d, want 0", got)
	}
}

// failLinkInsert makes the insert of a link for one account fail, so that item gives FAILED.
func (h *httpEnv) failLinkInsert(account string) {
	h.t.Helper()
	mustExec(h.t, h.pool, `CREATE FUNCTION test_fail_link_insert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.account_id = '`+account+`' THEN RAISE EXCEPTION 'test: link insert refused'; END IF;
			RETURN NEW;
		END $$`)
	mustExec(h.t, h.pool, `CREATE TRIGGER test_fail_link_insert BEFORE INSERT ON account_links
		FOR EACH ROW EXECUTE FUNCTION test_fail_link_insert()`)
	h.t.Cleanup(func() {
		mustExec(h.t, h.pool, `DROP TRIGGER IF EXISTS test_fail_link_insert ON account_links`)
		mustExec(h.t, h.pool, `DROP FUNCTION IF EXISTS test_fail_link_insert()`)
	})
}

// AA-AC21: one failed item does not stop the run, and the failed item leaves no row.
func TestAA_AC21_OneFailedItemDoesNotStopTheRun(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.created(h.body())
	broken := h.created(h.bodyOf("Broken", h.companyMDL, h.locMDL, "2026-01-05"))
	last := h.created(h.bodyOf("Last", h.companyMDL, h.locMDL, "2026-01-05"))
	h.failLinkInsert(h.accountOf(broken.Id))

	out, items := h.bulked(h.managerToken(), first.Id, broken.Id, last.Id)
	if items[broken.Id].Result != contract.ResponseAccountLinkBulkItemResultFAILED || items[broken.Id].Token != nil {
		t.Fatalf("the broken item = %+v, want FAILED with no token", items[broken.Id])
	}
	// S09 (aabe-r1-r1-s19-F1): the scope of a FAILED item is not confirmed under the lock, so it holds no personal data.
	if failed := items[broken.Id]; failed.EmployeeNumber != nil || failed.FullName != nil || failed.DivisionName != nil || failed.Phone != nil || failed.WhatsappNumber != nil {
		t.Fatalf("the FAILED item holds personal data: %+v", failed)
	}
	for _, id := range []string{first.Id, last.Id} {
		if items[id].Result != contract.ResponseAccountLinkBulkItemResultCREATED {
			t.Fatalf("item %s = %s, want CREATED: a failure must not stop the run", id, items[id].Result)
		}
	}
	if out.Counts.Created != 2 || out.Counts.Failed != 1 || out.Counts.Skipped != 0 || out.Counts.Selected != 3 {
		t.Fatalf("counts = %+v, want created 2, failed 1, selected 3", out.Counts)
	}
	if got := h.linkRows(broken.Id); got != 0 {
		t.Fatalf("link rows of the failed item = %d, want 0 (its transaction rolled back)", got)
	}
}

// failActivityInsert makes the activity row of an issue fail for one employee number. The link row is already saved in
// the transaction at that point, so the test proves the rollback of a saved link.
func (h *httpEnv) failActivityInsert(employeeNumber string) {
	h.t.Helper()
	// s2-F1 (D04): the number is a bound value in a fixture table, and the constant trigger matches it with strpos, so
	// a `_` or `%` in the value stays literal.
	mustExec(h.t, h.pool, `CREATE TABLE test_fail_activity_number (number text NOT NULL)`)
	mustExec(h.t, h.pool, `INSERT INTO test_fail_activity_number (number) VALUES ($1)`, employeeNumber)
	mustExec(h.t, h.pool, `CREATE FUNCTION test_fail_activity_insert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM test_fail_activity_number t WHERE strpos(NEW.description, t.number) > 0) THEN
				RAISE EXCEPTION 'test: activity insert refused';
			END IF;
			RETURN NEW;
		END $$`)
	mustExec(h.t, h.pool, `CREATE TRIGGER test_fail_activity_insert BEFORE INSERT ON logging_activities
		FOR EACH ROW EXECUTE FUNCTION test_fail_activity_insert()`)
	h.t.Cleanup(func() {
		mustExec(h.t, h.pool, `DROP TRIGGER IF EXISTS test_fail_activity_insert ON logging_activities`)
		mustExec(h.t, h.pool, `DROP FUNCTION IF EXISTS test_fail_activity_insert()`)
		mustExec(h.t, h.pool, `DROP TABLE IF EXISTS test_fail_activity_number`)
	})
}

// AA-AC21 (aabe-r1-r1-s6-F1): the audit write fails after the link is saved. The item is FAILED, its link is gone, and
// the other two items keep their links.
func TestAA_AC21_AFailedAuditWriteRollsBackTheSavedLinkOfThatItemOnly(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.created(h.body())
	broken := h.created(h.bodyOf("Broken", h.companyMDL, h.locMDL, "2026-01-05"))
	last := h.created(h.bodyOf("Last", h.companyMDL, h.locMDL, "2026-01-05"))
	h.failActivityInsert(broken.EmployeeNumber)

	out, items := h.bulked(h.managerToken(), first.Id, broken.Id, last.Id)
	if items[broken.Id].Result != contract.ResponseAccountLinkBulkItemResultFAILED || items[broken.Id].Token != nil {
		t.Fatalf("the broken item = %+v, want FAILED with no token", items[broken.Id])
	}
	if got := h.linkRows(broken.Id); got != 0 {
		t.Fatalf("link rows of the failed item = %d, want 0: the saved link must roll back with the audit write", got)
	}
	for _, id := range []string{first.Id, last.Id} {
		if items[id].Result != contract.ResponseAccountLinkBulkItemResultCREATED || h.linkRows(id) != 1 {
			t.Fatalf("item %s = %s with %d link rows, want CREATED with 1", id, items[id].Result, h.linkRows(id))
		}
	}
	if out.Counts.Created != 2 || out.Counts.Failed != 1 {
		t.Fatalf("counts = %+v, want created 2 and failed 1", out.Counts)
	}
}

// AA-AC38 and S09: the preview gives the same reasons as the bulk run for the same ids, counts the own account as a
// skip, writes nothing, and an item holds only employee_id and skip_reason.
func TestAA_AC38_ThePreviewEqualsTheBulkRunAndHoldsNoPersonalData(t *testing.T) {
	h := newHTTPEnv(t)
	f := h.linkFixture()
	rows := h.rows()
	links := queryInt(t, h.pool, `SELECT count(*)::int FROM account_links`)

	rec := h.preview(f.actor, f.ids()...)
	wantStatus(t, rec, http.StatusOK)
	var raw struct {
		Data struct {
			Eligible int              `json:"eligible"`
			Items    []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Data.Items) != len(f.ids()) {
		t.Fatalf("preview items = %d, want %d", len(raw.Data.Items), len(f.ids()))
	}
	for i, item := range raw.Data.Items {
		if len(item) != 2 || item["employee_id"] != f.ids()[i] {
			t.Fatalf("preview item %d = %v, want exactly employee_id and skip_reason in the request order", i, item)
		}
		if _, ok := item["skip_reason"]; !ok {
			t.Fatalf("preview item %d has no skip_reason key: %v", i, item)
		}
	}
	if raw.Data.Eligible != 1 {
		t.Fatalf("eligible = %d, want 1", raw.Data.Eligible)
	}
	if h.rows() != rows || queryInt(t, h.pool, `SELECT count(*)::int FROM account_links`) != links {
		t.Fatal("the preview wrote a row")
	}
	if got := rec.Header().Get("Cache-Control"); strings.Contains(got, "public") {
		t.Fatalf("Cache-Control = %q on a preview", got)
	}

	_, preview := h.previewed(f.actor, f.ids()...)
	_, bulk := h.bulked(f.actor, f.ids()...)
	// Every id is in both answers. The eligible id is CREATED and has no preview reason; each other id is SKIPPED with
	// the reason of the preview. A FAILED item or a missing id fails the test (aabe-r1-r1-s7-F3).
	for _, id := range f.ids() {
		item, inBulk := bulk[id]
		reason, inPreview := preview[id]
		if !inBulk || !inPreview {
			t.Fatalf("%s: in the bulk answer %v, in the preview answer %v, want both", id, inBulk, inPreview)
		}
		if id == f.eligible {
			if item.Result != contract.ResponseAccountLinkBulkItemResultCREATED || reason != nil {
				t.Fatalf("eligible: bulk result %s, preview reason %v, want CREATED and no reason", item.Result, reason)
			}
			continue
		}
		if item.Result != contract.ResponseAccountLinkBulkItemResultSKIPPED || item.SkipReason == nil {
			t.Fatalf("%s: bulk result %s, want SKIPPED with a reason", id, item.Result)
		}
		wantReason(t, "preview of "+id, reason, *item.SkipReason)
	}

	// The own account counts as a skip in the preview, as in the bulk run.
	own := h.created(h.bodyOf("Self", h.companyMDL, h.locMDL, "2026-01-05"))
	h.activated(own.Id) // a new account holds the default password: the flag would answer 403 PASSWORD_CHANGE_REQUIRED
	actor := h.tokenFor(h.accountOf(own.Id), platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	out, own1 := h.previewed(actor, own.Id)
	wantReason(t, "own account preview", own1[own.Id], contract.AccountLinkSkipReasonOWNACCOUNT)
	if out.Eligible != 0 {
		t.Fatalf("eligible = %d for the own account, want 0", out.Eligible)
	}
}

// AA-BR11, AA-AC17: one audit row per target company and per created link, with the same link id for one issue.
func TestAA_AC17_TheBulkRunWritesOneAuditRowPerCompanyAndPerLink(t *testing.T) {
	h := newHTTPEnv(t)
	two := h.created(h.body())
	one := h.created(h.bodyOf("One", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, h.accountOf(two.Id), h.companyFLB)
	mustExec(t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, h.accountOf(two.Id), h.companyMDL)
	mustExec(t, h.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, h.accountOf(one.Id), h.companyMDL)
	before := h.rows().activity

	out, items := h.bulked(h.managerToken(), two.Id, one.Id)
	if out.Counts.Created != 2 {
		t.Fatalf("created = %d, want 2", out.Counts.Created)
	}
	if got := h.rows().activity - before; got != 3 {
		t.Fatalf("activity rows = %d, want 3 (two companies and one company)", got)
	}
	twoLink, oneLink := h.liveLinkID(two.Id), h.liveLinkID(one.Id)
	// Each expected (link id, company) pair appears exactly once, and no other row names a link id (aabe-r1-r1-s7-F2).
	for _, pair := range []struct{ link, company, label string }{
		{twoLink, h.companyMDL, "first target, MDL"}, {twoLink, h.companyFLB, "first target, FLB"}, {oneLink, h.companyMDL, "second target, MDL"},
	} {
		if got := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%' || $1 || '%' AND company_id = $2`, pair.link, pair.company); got != 1 {
			t.Fatalf("rows for the %s pair = %d, want 1", pair.label, got)
		}
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%' || $1 || '%' OR description LIKE '%' || $2 || '%'`, twoLink, oneLink); got != 3 {
		t.Fatalf("rows that name a link id = %d, want 3", got)
	}
	for _, text := range []string{queryString(t, h.pool, `SELECT COALESCE(string_agg(description, ' '), '') FROM logging_activities`)} {
		for _, item := range items {
			if item.Token != nil && strings.Contains(text, *item.Token) {
				t.Fatal("the activity log holds a token")
			}
		}
	}
}

// AA-AC37: a bulk call counts 1 against the actor limit; the preview counts none; 429 and 503 make no row.
func TestAA_AC37_ABulkCallCountsOneAndTheLimitAndADeadRedisMakeNoRow(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.created(h.body())
	second := h.created(h.bodyOf("Second", h.companyMDL, h.locMDL, "2026-01-05"))
	third := h.created(h.bodyOf("Third", h.companyMDL, h.locMDL, "2026-01-05"))
	token := h.managerToken()

	h.bulked(token, first.Id, second.Id, third.Id)
	key := "link_issue:acct:acc"
	if got := h.redis.Get(context.Background(), key).Val(); got != "1" {
		t.Fatalf("limiter count after a bulk call of 3 ids = %q, want 1", got)
	}
	h.previewed(token, first.Id, second.Id)
	if got := h.redis.Get(context.Background(), key).Val(); got != "1" {
		t.Fatalf("limiter count after a preview = %q, want 1", got)
	}

	if err := h.redis.Set(context.Background(), key, accountlink.IssueLimit, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	fresh := h.created(h.bodyOf("Fresh", h.companyMDL, h.locMDL, "2026-01-05"))
	wantError(t, h.bulk(token, fresh.Id), http.StatusTooManyRequests, "")
	if got := h.linkRows(fresh.Id); got != 0 {
		t.Fatalf("a limited bulk call made %d rows, want 0", got)
	}

	if err := h.redis.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, h.bulk(token, fresh.Id), http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE")
	if got := h.linkRows(fresh.Id); got != 0 {
		t.Fatalf("a bulk call with a dead limiter made %d rows, want 0", got)
	}
}

// AA-AC35 (held lock): the scope is revoked while one item waits for the account lock. That item is OUT_OF_SCOPE; the
// item before it keeps its link.
func TestAA_AC35_AScopeRevokedWhileOneBulkItemWaitsGivesASkipForThatIdOnly(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.created(h.body())
	waiting := h.created(h.bodyOf("Waiting", h.companyMDL, h.locMDL, "2026-01-05"))
	mustExec(t, h.pool, `UPDATE employees SET phone = '08123456789' WHERE id = $1`, waiting.Id)
	actor := h.scopedActor("scoped-mdl", h.companyMDL)

	release := h.holdAccountLock(h.accountOf(waiting.Id))
	wait := h.asyncBulk(actor, first.Id, waiting.Id)
	h.waitForLockWait()
	mustExec(t, h.pool, `DELETE FROM account_companies WHERE account_id = 'scoped-mdl'`)
	release()

	rec := wait()
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseAccountLinkBulk
	strictData(t, rec, &out)
	items := bulkItemsByID(out)
	if items[first.Id].Result != contract.ResponseAccountLinkBulkItemResultCREATED {
		t.Fatalf("the item before the wait = %s, want CREATED", items[first.Id].Result)
	}
	wantReason(t, "the waiting item", items[waiting.Id].SkipReason, contract.AccountLinkSkipReasonOUTOFSCOPE)
	// The fixture employee has a number, a name, a division, and a phone, so each column can leak (aabe-r1-r1-s7-F1).
	if w := items[waiting.Id]; w.EmployeeNumber != nil || w.FullName != nil || w.DivisionName != nil || w.Phone != nil || w.WhatsappNumber != nil {
		t.Fatalf("the OUT_OF_SCOPE item holds personal data: %+v", w)
	}
	if got := h.linkRows(waiting.Id); got != 0 {
		t.Fatalf("link rows of the waiting item = %d, want 0", got)
	}
}
