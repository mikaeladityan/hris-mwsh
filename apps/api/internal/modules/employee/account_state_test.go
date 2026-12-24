package employee_test

import (
	"context"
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

func (h *httpEnv) selection(token string, query url.Values) selectionData {
	h.t.Helper()
	rec := h.do(http.MethodGet, selectionPath+"?"+query.Encode(), token, nil)
	wantStatus(h.t, rec, http.StatusOK)
	var out selectionData
	strictData(h.t, rec, &out)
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

func TestAA_AC28_TheListRowHasNoAccountStateWhenTheEmployeeHasNoAccount(t *testing.T) {
	h := newHTTPEnv(t)
	noAccount := h.created(h.bodyOf("Stateless Person", h.companyMDL, h.locMDL, "2026-12-22"))
	mustExec(t, h.pool, `UPDATE employees SET account_id = NULL WHERE id = $1`, noAccount.Id)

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
	// The same sort as the list: full name descending.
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

func TestAA_AC19_TheSelectionCapsAtTwoHundredIdsAndReportsTheTotal(t *testing.T) {
	h := newHTTPEnv(t)
	for i := range 203 {
		h.created(h.bodyOf(fmt.Sprintf("Bulk Person %03d", i), h.companyMDL, h.locMDL, "2026-12-22"))
	}
	token := h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)

	got := h.selection(token, url.Values{"search": {"Bulk Person"}})
	if len(got.Ids) != 200 || got.Total != 203 || !got.Capped {
		t.Fatalf("selection = %d ids, total %d, capped %v; want 200 ids, total 203, capped", len(got.Ids), got.Total, got.Capped)
	}
	// A match of exactly 200 is not capped.
	exact := h.selection(token, url.Values{"search": {"Bulk Person"}, "status": {"ACTIVE"}, "sortBy": {"full_name"}})
	if exact.Total != 203 {
		t.Fatalf("status filter total = %d, want 203 active rows", exact.Total)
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
