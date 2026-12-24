package employee_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the selection route, the account_state list filter and column, and the account link fields of the
// detail (plan T14; AA-AC19, AA-AC28; AA-BR18).

const selectionPath = createPath + "/selection"

// selectionData is the data of the selection answer. The spec holds it as an inline schema, so the contract package
// has no named type for it.
type selectionData struct {
	Ids    []string `json:"ids"`
	Total  int      `json:"total"`
	Capped bool     `json:"capped"`
}

// selection reads the answer into the generated response type of the route, with unknown fields refused. When the
// handler type drifts from the spec, this decode fails (aabe-r1-r1-s15-F1).
func (h *httpEnv) selection(token string, query url.Values) selectionData {
	h.t.Helper()
	rec := h.do(http.MethodGet, selectionPath+"?"+query.Encode(), token, nil)
	wantStatus(h.t, rec, http.StatusOK)
	// s3-F1: the three fields are required. A Go decode turns a missing or null field into a zero value, so the raw JSON is
	// checked first: `capped: false` dropped by omitempty, or `ids: null`, fails here.
	var raw struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		h.t.Fatal(err)
	}
	for _, field := range []string{"ids", "total", "capped"} {
		if value, ok := raw.Data[field]; !ok || string(value) == "null" {
			h.t.Fatalf("selection data has no non-null %q (present = %t)", field, ok)
		}
	}
	var generated contract.EmployeeSelection200JSONResponse
	strictData(h.t, rec, &generated.Data)
	out := selectionData{Ids: make([]string, len(generated.Data.Ids)), Total: generated.Data.Total, Capped: generated.Data.Capped}
	for i, id := range generated.Data.Ids {
		out.Ids[i] = string(id)
	}
	return out
}

// seedLink inserts one link row of the account of the employee. kind is live, expired, used, or voided. The row is
// created two days ago, so an expired row can end before now. A live or expired row is unused and unvoided.
func (h *httpEnv) seedLink(employeeID, purpose, kind string) string {
	h.t.Helper()
	expires, used, voided, reason := "now() + interval '1 day'", "NULL", "NULL", "NULL"
	switch kind {
	case "live":
	case "expired":
		expires = "now() - interval '1 day'"
	case "used":
		used = "now() - interval '1 hour'"
	case "voided":
		voided, reason = "now() - interval '1 hour'", "'CANCELLED'"
	default:
		h.t.Fatalf("unknown link kind %q", kind)
	}
	return queryString(h.t, h.pool, fmt.Sprintf(`INSERT INTO account_links
		(id, account_id, purpose, token_hash, created_at, expires_at, used_at, voided_at, void_reason, issued_by_name)
		VALUES (gen_random_uuid()::text, $1, $2, sha256(gen_random_uuid()::text::bytea), now() - interval '2 days',
		        %s, %s, %s, %s, 'Test HR')
		RETURNING id`, expires, used, voided, reason), h.accountOf(employeeID), purpose)
}

// stateFixture makes one employee for each of the four states and the three cases of a latest link that is not live.
type stateFixture struct {
	none, live, expired, used, voided, activatedWithReset string
}

func (h *httpEnv) stateFixture(prefix string) stateFixture {
	h.t.Helper()
	person := func(suffix string) string {
		return h.created(h.bodyOf(prefix+" "+suffix, h.companyMDL, h.locMDL, "2026-12-22")).Id
	}
	f := stateFixture{
		none: person("None"), live: person("Live"), expired: person("Expired"), used: person("Used"),
		voided: person("Voided"), activatedWithReset: person("Reset"),
	}
	h.seedLink(f.live, "ACTIVATE", "live")
	h.seedLink(f.expired, "ACTIVATE", "expired")
	h.seedLink(f.used, "ACTIVATE", "used")
	h.seedLink(f.voided, "ACTIVATE", "voided")
	h.activated(f.activatedWithReset)
	h.seedLink(f.activatedWithReset, "RESET", "live")
	return f
}

func ids(list contract.ResponseEmployeeList) []string {
	out := make([]string, len(list.Items))
	for i, item := range list.Items {
		out[i] = item.Id
	}
	slices.Sort(out)
	return out
}

func sorted(values ...string) []string {
	slices.Sort(values)
	return values
}

func TestAA_AC28_TheListFiltersByEachAccountStateFromTheLatestLinkAndTheFlatStateIsTheOnlyField(t *testing.T) {
	h := newHTTPEnv(t)
	f := h.stateFixture("Statef")
	token := h.readerToken()

	// Used, voided, and no link: the latest link is not live, so the state waits. The expired link is its own state.
	// An activated account with a live RESET link stays ACTIVATED (AA-AC28).
	want := map[string][]string{
		"NOT_ACTIVATED": sorted(f.none, f.used, f.voided),
		"LINK_LIVE":     {f.live},
		"LINK_EXPIRED":  {f.expired},
		"ACTIVATED":     {f.activatedWithReset},
	}
	for state, wantIDs := range want {
		got := h.list(token, url.Values{"search": {"Statef"}, "account_state": {state}})
		if !slices.Equal(ids(got), wantIDs) || got.Total != len(wantIDs) {
			t.Errorf("account_state %s = %v total %d, want %v", state, ids(got), got.Total, wantIDs)
		}
		for _, item := range got.Items {
			if item.AccountState == nil || string(*item.AccountState) != state {
				t.Errorf("row %s has account_state %v, want %s", item.Id, item.AccountState, state)
			}
		}
	}
	if all := h.list(token, url.Values{"search": {"Statef"}}); all.Total != 6 {
		t.Fatalf("the list without the filter has %d rows, want 6", all.Total)
	}
	if rec := h.do(http.MethodGet, createPath+"?account_state=BROKEN", token, nil); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown account_state answered %d, want 400 or 422", rec.Code)
	}
}

// AA-AC28 (aabe-r1-r1-s10-F1): the state comes from the latest link, not the oldest. The account has an old voided
// ACTIVATE link and a newer live one. The list says LINK_LIVE and the detail holds the id of the newer link.
func TestAA_AC28_TheStateAndTheDetailReadTheLatestLinkOfAnAccountWithTwoLinks(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.bodyOf("Twolinks Person", h.companyMDL, h.locMDL, "2026-12-22"))
	older := h.seedLink(e.Id, "ACTIVATE", "voided")
	newer := h.seedLink(e.Id, "ACTIVATE", "live")
	mustExec(t, h.pool, `UPDATE account_links SET created_at = now() - interval '5 days' WHERE id = $1`, older)
	mustExec(t, h.pool, `UPDATE account_links SET created_at = now() - interval '1 day' WHERE id = $1`, newer)
	token := h.readerToken()

	got := h.list(token, url.Values{"search": {"Twolinks"}, "account_state": {"LINK_LIVE"}})
	if !slices.Equal(ids(got), []string{e.Id}) {
		t.Fatalf("LINK_LIVE list = %v, want the account with the newer live link %s", ids(got), e.Id)
	}
	if none := h.list(token, url.Values{"search": {"Twolinks"}, "account_state": {"NOT_ACTIVATED"}}); none.Total != 0 {
		t.Fatalf("NOT_ACTIVATED list has %d rows, want 0: the oldest link was read", none.Total)
	}
	rec := h.do(http.MethodGet, createPath+"/"+e.Id, token, nil)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseEmployee
	strictData(t, rec, &detail)
	if detail.Account == nil || detail.Account.LinkId == nil || *detail.Account.LinkId != newer {
		t.Fatalf("detail link id = %+v, want the newer link %s", detail.Account, newer)
	}
}

// AA-BR18 (aabe-r1-r1-s17-F1): two links with the same created_at, the first voided and the second live. The list, the
// count, and the detail say LINK_LIVE with the id of the live link. A read that sorts by created_at alone takes the first
// row of the tie, the voided one, and answers NOT_ACTIVATED.
func TestAA_BR18_TwoLinksWithTheSameCreatedAtReadAsTheLiveOne(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.bodyOf("Tielink Person", h.companyMDL, h.locMDL, "2026-12-22"))
	voided := h.seedLink(e.Id, "ACTIVATE", "voided")
	live := h.seedLink(e.Id, "ACTIVATE", "live")
	mustExec(t, h.pool, `UPDATE account_links SET created_at = now() - interval '1 day' WHERE id = ANY($1)`, []string{voided, live})
	token := h.readerToken()

	got := h.list(token, url.Values{"search": {"Tielink"}, "account_state": {"LINK_LIVE"}})
	if !slices.Equal(ids(got), []string{e.Id}) || got.Total != 1 {
		t.Fatalf("LINK_LIVE list = %v total %d, want %s alone", ids(got), got.Total, e.Id)
	}
	if none := h.list(token, url.Values{"search": {"Tielink"}, "account_state": {"NOT_ACTIVATED"}}); none.Total != 0 {
		t.Fatalf("NOT_ACTIVATED total = %d, want 0", none.Total)
	}
	managerToken := h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	if sel := h.selection(managerToken, url.Values{"search": {"Tielink"}, "account_state": {"LINK_LIVE"}}); !slices.Equal(sel.Ids, []string{e.Id}) {
		t.Fatalf("LINK_LIVE selection = %v, want %s", sel.Ids, e.Id)
	}
	rec := h.do(http.MethodGet, createPath+"/"+e.Id, token, nil)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseEmployee
	strictData(t, rec, &detail)
	if detail.Account == nil || detail.Account.LinkId == nil || *detail.Account.LinkId != live {
		t.Fatalf("detail link id = %+v, want the live link %s", detail.Account, live)
	}
	// s3-F2: the preview has its own `link_live` query. It must see the live link too: nothing eligible, reason LINK_LIVE.
	out, reasons := h.previewed(managerToken, e.Id)
	if reason := reasons[e.Id]; out.Eligible != 0 || reason == nil || *reason != contract.AccountLinkSkipReasonLINKLIVE {
		t.Fatalf("preview = eligible %d, reason %v, want 0 and LINK_LIVE", out.Eligible, reasons[e.Id])
	}
}

// AA-BR18 (aabe-r2-r2-s5-F1, s3-F2): the latest link by created_at decides. The newer link is voided and an older one is
// open (set by hand). The state is NOT_ACTIVATED in the list, the detail has no link id, and the preview finds the
// employee eligible. A read that puts the open row first says LINK_LIVE and skips the employee.
func TestAA_BR18_AVoidedLatestLinkWinsOverAnOlderOpenOne(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.bodyOf("Latestvoid Person", h.companyMDL, h.locMDL, "2026-12-22"))
	older := h.seedLink(e.Id, "ACTIVATE", "live")
	newer := h.seedLink(e.Id, "ACTIVATE", "voided")
	mustExec(t, h.pool, `UPDATE account_links SET created_at = now() - interval '5 days' WHERE id = $1`, older)
	mustExec(t, h.pool, `UPDATE account_links SET created_at = now() - interval '1 day' WHERE id = $1`, newer)
	token := h.readerToken()

	if got := h.list(token, url.Values{"search": {"Latestvoid"}, "account_state": {"NOT_ACTIVATED"}}); !slices.Equal(ids(got), []string{e.Id}) {
		t.Fatalf("NOT_ACTIVATED list = %v, want %s", ids(got), e.Id)
	}
	if got := h.list(token, url.Values{"search": {"Latestvoid"}, "account_state": {"LINK_LIVE"}}); got.Total != 0 {
		t.Fatalf("LINK_LIVE total = %d, want 0", got.Total)
	}
	rec := h.do(http.MethodGet, createPath+"/"+e.Id, token, nil)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseEmployee
	strictData(t, rec, &detail)
	if detail.Account != nil && detail.Account.LinkId != nil {
		t.Fatalf("detail link id = %s, want none", *detail.Account.LinkId)
	}
	managerToken := h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	out, reasons := h.previewed(managerToken, e.Id)
	if out.Eligible != 1 || reasons[e.Id] != nil {
		t.Fatalf("preview = eligible %d, reason %v, want 1 and none", out.Eligible, reasons[e.Id])
	}
}

// AA-AC28 (aabe-r1-r1-s10-F2): the filter runs before the page limit. The matching employee is second in the order. A
// page of one row holds that employee; a limit that ran first would hold the other employee and an empty page.
func TestAA_AC28_ThePageOfOneRowHoldsTheMatchingEmployeeThatIsSecondInTheOrder(t *testing.T) {
	h := newHTTPEnv(t)
	h.created(h.bodyOf("Pagefilter First", h.companyMDL, h.locMDL, "2026-12-22"))
	match := h.created(h.bodyOf("Pagefilter Second", h.companyMDL, h.locMDL, "2026-12-22"))
	h.seedLink(match.Id, "ACTIVATE", "live")

	got := h.list(h.readerToken(), url.Values{"search": {"Pagefilter"}, "account_state": {"LINK_LIVE"}, "take": {"1"}, "page": {"1"}})
	if !slices.Equal(ids(got), []string{match.Id}) || got.Total != 1 {
		t.Fatalf("page of one = %v total %d, want only %s and total 1", ids(got), got.Total, match.Id)
	}
}

func TestAA_AC28_TheListRowHasNoAccountStateWhenTheEmployeeHasNoAccount(t *testing.T) {
	h := newHTTPEnv(t)
	noAccount := h.created(h.bodyOf("Stateless Person", h.companyMDL, h.locMDL, "2026-12-22"))
	// Only a CANCELLED employee may have no account (employees_account_required_check, BR1).
	mustExec(t, h.pool, `UPDATE employees SET status = 'CANCELLED', account_id = NULL WHERE id = $1`, noAccount.Id)

	got := h.list(h.readerToken(), url.Values{"search": {"Stateless"}})
	if got.Total != 1 || got.Items[0].AccountState != nil {
		t.Fatalf("a row with no account = %+v, want account_state absent", got.Items)
	}
	for state := range map[string]bool{"NOT_ACTIVATED": true, "LINK_LIVE": true, "LINK_EXPIRED": true, "ACTIVATED": true} {
		if got := h.list(h.readerToken(), url.Values{"search": {"Stateless"}, "account_state": {state}}); got.Total != 0 {
			t.Fatalf("filter %s found an employee with no account", state)
		}
	}
}

func TestAA_AC28_AHolderOfEmployeeImportOnlyReadsTheFilterAndTheColumn(t *testing.T) {
	h := newHTTPEnv(t)
	f := h.stateFixture("Importer")
	// employee:import needs employee:read by dependency (permissions.yaml), so the token holds both.
	token := h.token(platformrbac.EmployeeImport, platformrbac.EmployeeRead, platformrbac.CompanyAccessAll)

	got := h.list(token, url.Values{"search": {"Importer"}, "account_state": {"LINK_LIVE"}})
	if !slices.Equal(ids(got), []string{f.live}) || got.Items[0].AccountState == nil || *got.Items[0].AccountState != contract.EmployeeAccountStateLINKLIVE {
		t.Fatalf("import holder list = %+v, want the LINK_LIVE row with its state", got.Items)
	}
	// The selection needs employee:manage; the import holder does not have it.
	wantError(t, h.do(http.MethodGet, selectionPath, token, nil), http.StatusForbidden, "")
}

// explainer runs EXPLAIN for the statement of a store call and returns an empty result to the caller.
type explainer struct {
	tx   pgx.Tx
	plan strings.Builder
}

func (e *explainer) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return e.tx.Exec(ctx, sql, args...)
}

func (e *explainer) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := e.tx.Query(ctx, "EXPLAIN (COSTS OFF) "+sql, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		e.plan.WriteString(line + "\n")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return e.tx.Query(ctx, "SELECT 1 WHERE false")
}

func (e *explainer) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return e.tx.QueryRow(ctx, sql, args...)
}

func TestAA_AC28_TheAccountStateFilterRunsBeforeTheLimitAndReadsTheLinkHistoryIndex(t *testing.T) {
	h := newHTTPEnv(t)
	h.stateFixture("Plan")
	mustExec(t, h.pool, `ANALYZE employees`)
	mustExec(t, h.pool, `ANALYZE account_links`)

	ctx := context.Background()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// A small table makes the planner prefer a scan; the switch shows which index the lateral read can use.
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	ex := &explainer{tx: tx}
	state := "LINK_LIVE"
	_, err = store.New(ex).ListEmployees(ctx, store.ListEmployeesParams{
		TypeCode: placement.PrimaryTypeCode, Today: pgtype.Date{Time: clock(), Valid: true}, ScopeAll: true, CompanyIds: []string{},
		AccountState: pgtype.Text{String: state, Valid: true}, SortBy: "employee_number", SortOrder: "asc", RowLimit: 25,
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := ex.plan.String()
	if !strings.Contains(plan, "account_links_account_id_created_at_idx") {
		t.Fatalf("the plan does not use the link history index:\n%s", plan)
	}
	// The root node is the Limit. A filter line with the state predicate (it reads activated_at) sits below it, so
	// the page holds rows after the filter (data.md → State read).
	limit, filter := strings.Index(plan, "Limit"), strings.Index(plan, "activated_at")
	if limit != 0 || filter < limit {
		t.Fatalf("the filter must sit below the Limit node:\n%s", plan)
	}
}

func TestAA_AC19_TheSelectionAnswers401And403(t *testing.T) {
	h := newHTTPEnv(t)
	wantError(t, h.do(http.MethodGet, selectionPath, "", nil), http.StatusUnauthorized, "")
	// employee:read alone does not select; employee:manage does.
	wantError(t, h.do(http.MethodGet, selectionPath, h.readerToken(), nil), http.StatusForbidden, "")
	wantStatus(t, h.do(http.MethodGet, selectionPath, h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), nil), http.StatusOK)
	// The sort and the state are closed sets of the spec: a wrong value never reaches the query.
	bad := h.do(http.MethodGet, selectionPath+"?sortBy=salary", h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), nil)
	if bad.Code != http.StatusUnprocessableEntity && bad.Code != http.StatusBadRequest {
		t.Fatalf("an unknown sortBy answered %d, want 400 or 422", bad.Code)
	}
}

func TestAA_AC19_TheSelectionHoldsTheFilteredIdsOfTheScopeOnlyInTheListOrder(t *testing.T) {
	h := newHTTPEnv(t)
	first := h.created(h.bodyOf("Pick Charlie", h.companyMDL, h.locMDL, "2026-12-22"))
	second := h.created(h.bodyOf("Pick Alpha", h.companyMDL, h.locMDL, "2026-12-22"))
	outside := h.created(h.bodyOf("Pick Bravo", h.companyFLB, h.locFLB, "2026-12-22"))
	h.seedLink(second.Id, "ACTIVATE", "live")
	token := h.scopedActor("selection-actor", h.companyMDL)

	got := h.selection(token, url.Values{"search": {"Pick"}})
	if !slices.Equal(got.Ids, []string{first.Id, second.Id}) || got.Total != 2 || got.Capped {
		t.Fatalf("selection = %+v, want the two ids of the access list in number order, total 2, not capped", got)
	}
	if slices.Contains(got.Ids, outside.Id) {
		t.Fatal("the selection holds an employee of a company outside the access list")
	}
	// An explicit filter on the company that is out of scope finds nothing: no id and no count leaks.
	if none := h.selection(token, url.Values{"search": {"Pick"}, "company_id": {h.companyFLB}}); len(none.Ids) != 0 || none.Total != 0 || none.Capped {
		t.Fatalf("selection of an out-of-scope company = %+v, want empty", none)
	}
	// The same sort as the list. The default order is the number order (Charlie, Alpha). The two name orders are
	// opposite, so a handler that drops sortBy or sortOrder fails one of them (aabe-r1-r1-s10-F3).
	byNameAsc := h.selection(token, url.Values{"search": {"Pick"}, "sortBy": {"full_name"}, "sortOrder": {"asc"}})
	if !slices.Equal(byNameAsc.Ids, []string{second.Id, first.Id}) {
		t.Fatalf("selection by name asc = %v, want Alpha then Charlie", byNameAsc.Ids)
	}
	byName := h.selection(token, url.Values{"search": {"Pick"}, "sortBy": {"full_name"}, "sortOrder": {"desc"}})
	if !slices.Equal(byName.Ids, []string{first.Id, second.Id}) {
		t.Fatalf("selection by name desc = %v, want Charlie then Alpha", byName.Ids)
	}
	// The account_state filter applies as in the list.
	live := h.selection(token, url.Values{"search": {"Pick"}, "account_state": {"LINK_LIVE"}})
	if !slices.Equal(live.Ids, []string{second.Id}) || live.Total != 1 {
		t.Fatalf("selection LINK_LIVE = %+v, want %s", live, second.Id)
	}
}

// s3-F1: an empty match still carries `ids: []` (not null), `total: 0`, and `capped: false` in the raw JSON.
func TestAA_AC19_AnEmptySelectionCarriesAllThreeFields(t *testing.T) {
	h := newHTTPEnv(t)
	got := h.selection(h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), url.Values{"search": {"Nomatchxyzqq"}})
	if len(got.Ids) != 0 || got.Total != 0 || got.Capped {
		t.Fatalf("empty selection = %+v, want no ids, total 0, not capped", got)
	}
}

func TestAA_AC19_TheSelectionCapsAtTwoHundredIdsAndReportsTheTotal(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
	for i := range 200 {
		h.created(h.bodyOf(fmt.Sprintf("Bulk Person %03d", i), h.companyMDL, h.locMDL, "2026-12-22"))
	}

	// A match of exactly 200 is not capped (aabe-r1-r1-s10-F4): 200 ids, total 200, capped false.
	exact := h.selection(token, url.Values{"search": {"Bulk Person"}})
	if len(exact.Ids) != 200 || exact.Total != 200 || exact.Capped {
		t.Fatalf("selection of exactly 200 = %d ids, total %d, capped %v; want 200 ids, total 200, not capped", len(exact.Ids), exact.Total, exact.Capped)
	}
	if len(slices.Compact(sorted(exact.Ids...))) != 200 {
		t.Fatal("the selection of exactly 200 holds a repeated id")
	}

	for i := 200; i < 203; i++ {
		h.created(h.bodyOf(fmt.Sprintf("Bulk Person %03d", i), h.companyMDL, h.locMDL, "2026-12-22"))
	}
	got := h.selection(token, url.Values{"search": {"Bulk Person"}})
	if len(got.Ids) != 200 || got.Total != 203 || !got.Capped {
		t.Fatalf("selection = %d ids, total %d, capped %v; want 200 ids, total 203, capped", len(got.Ids), got.Total, got.Capped)
	}
	one := h.selection(token, url.Values{"search": {"Bulk Person 202"}})
	if len(one.Ids) != 1 || one.Total != 1 || one.Capped {
		t.Fatalf("selection of one = %+v, want one id and not capped", one)
	}
}

func TestAA_AC28_TheDetailHoldsTheActivationAndTheLiveLinkFields(t *testing.T) {
	h := newHTTPEnv(t)
	f := h.stateFixture("Detail")
	token := h.readerToken()
	get := func(id string) contract.EmployeeAccountSummary {
		rec := h.do(http.MethodGet, createPath+"/"+id, token, nil)
		wantStatus(t, rec, http.StatusOK)
		var out contract.ResponseEmployee
		strictData(t, rec, &out)
		if out.Account == nil {
			t.Fatalf("employee %s has no account summary", id)
		}
		return *out.Account
	}

	live := get(f.live)
	if live.LinkState == nil || *live.LinkState != contract.AccountLinkStateLIVE || live.LinkId == nil || *live.LinkId != h.liveLinkID(f.live) ||
		live.LinkPurpose == nil || *live.LinkPurpose != contract.ACTIVATE || live.LinkExpiresAt == nil || live.ActivatedAt != nil {
		t.Fatalf("live link detail = %+v, want LIVE with id, purpose ACTIVATE, expiry, and no activation", live)
	}
	reset := get(f.activatedWithReset)
	if reset.ActivatedAt == nil || reset.LinkState == nil || *reset.LinkState != contract.AccountLinkStateLIVE ||
		reset.LinkPurpose == nil || *reset.LinkPurpose != contract.RESET || reset.LinkId == nil {
		t.Fatalf("activated account with a RESET link = %+v, want activated_at and the second line", reset)
	}
	for name, id := range map[string]string{"expired": f.expired} {
		got := get(id)
		if got.LinkState == nil || *got.LinkState != contract.AccountLinkStateEXPIRED || got.LinkId != nil || got.LinkPurpose != nil || got.LinkExpiresAt != nil {
			t.Fatalf("%s link detail = %+v, want EXPIRED with no live link field", name, got)
		}
	}
	for name, id := range map[string]string{"none": f.none, "used": f.used, "voided": f.voided} {
		got := get(id)
		if got.LinkState == nil || *got.LinkState != contract.AccountLinkStateNONE || got.LinkId != nil || got.LinkPurpose != nil || got.LinkExpiresAt != nil || got.ActivatedAt != nil {
			t.Fatalf("%s link detail = %+v, want NONE with no field", name, got)
		}
	}
}
