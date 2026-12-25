package organization_test

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

const contractTypesPath = "/api/app/organization/contract-types"
const contractTypeLookupPath = "/api/app/organization/lookups/contract-types"

// usedContractType inserts a type and a contract row of an employee that uses it, so the type is used (BR16).
func (e *httpEnv) usedContractType(name, category string) string {
	e.t.Helper()
	id := e.contractType(name, category, nil)
	emp := e.employee(e.companyA, "ACTIVE")
	mustExec(e.t, e.pool, `INSERT INTO employee_contracts (employee_id, contract_type_id, category, contract_number, period, updated_at)
		VALUES ($1, $2, $3, 'C-001', daterange('2026-01-01', '2026-12-31', '[]'), now())`, emp, id, category)
	return id
}

func (e *httpEnv) contractType(name, category string, months *int) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO contract_types (name, category, default_months, updated_at)
		VALUES ($1, $2, $3, now()) RETURNING id`, name, category, months)
}

func (e *httpEnv) manageToken() string { return e.token("hr", "master-data:manage") }

// AC166 (employee BR70): a contract type name is not tidied. It is stored as typed. The contract type routes have no
// trim of their own (the AC text assumed one), so the typed name has no edge white space: the test proves "no tidy",
// not a trim.
func TestAC166_AContractTypeNameIsStoredAsTyped(t *testing.T) {
	e := newHTTPEnv(t)

	rec := e.do(http.MethodPost, contractTypesPath, e.manageToken(), map[string]any{"name": "kontrak 1", "category": "FIXED_TERM"})

	created := data[contract.ResponseContractType](t, rec, http.StatusCreated)
	if got := queryString(t, e.pool, `SELECT name FROM contract_types WHERE id = $1`, created.Id); got != "kontrak 1" {
		t.Fatalf("stored name = %q, want kontrak 1", got)
	}
}

// S01: the three write routes answer 401 to an anonymous caller and 403 without master-data:manage. The 403 comes
// before the validator, so an empty body still answers 403.
func TestContractTypeWriteRoutesAnswer401And403(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.contractType("Kontrak", "FIXED_TERM", nil)
	noKey := e.token("hr2", "employee:read", "employee:manage")
	valid := map[string]any{"name": "Magang", "category": "OTHER"}

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, contractTypesPath, valid},
		{http.MethodPatch, contractTypesPath + "/" + id, map[string]any{"active": false}},
		{http.MethodDelete, contractTypesPath + "/" + id, nil},
	} {
		wantError(t, e.do(tc.method, tc.path, "", tc.body), http.StatusUnauthorized, "")
		wantError(t, e.do(tc.method, tc.path, noKey, map[string]any{}), http.StatusForbidden, "")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM contract_types`); n != 1 {
		t.Fatalf("types = %d, want 1: a refused write changes nothing", n)
	}
	if got := queryString(t, e.pool, `SELECT active::text FROM contract_types WHERE id = $1`, id); got != "true" {
		t.Fatalf("active = %s, want true", got)
	}
}

// BR16: create answers 201 with the five fields, stores the default months, and writes one activity log line.
func TestCreateContractTypeAnswers201AndWritesTheLog(t *testing.T) {
	e := newHTTPEnv(t)

	rec := e.do(http.MethodPost, contractTypesPath, e.manageToken(), map[string]any{"name": "Kontrak 12 bulan", "category": "FIXED_TERM", "default_months": 12})
	got := data[contract.ResponseContractType](t, rec, http.StatusCreated)

	if got.Name != "Kontrak 12 bulan" || got.Category != contract.FIXEDTERM || got.DefaultMonths == nil || *got.DefaultMonths != 12 || !got.Active {
		t.Fatalf("created = %+v", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'hr@example.test' AND activity = 'CREATE' AND description LIKE '%Kontrak 12 bulan%'`); n != 1 {
		t.Fatalf("log lines = %d, want 1", n)
	}
}

// O-AC22 (BR16): a second type with the same name in any letter case answers 409.
func TestO_AC22_ADuplicateNameInAnyLetterCaseAnswers409(t *testing.T) {
	e := newHTTPEnv(t)
	e.contractType("Kontrak", "FIXED_TERM", nil)
	other := e.contractType("Tetap", "PERMANENT", nil)

	wantError(t, e.do(http.MethodPost, contractTypesPath, e.manageToken(), map[string]any{"name": "KONTRAK", "category": "FIXED_TERM"}), http.StatusConflict, "")
	wantError(t, e.do(http.MethodPatch, contractTypesPath+"/"+other, e.manageToken(), map[string]any{"name": "kontrak"}), http.StatusConflict, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM contract_types`); n != 2 {
		t.Fatalf("types = %d, want 2", n)
	}
}

// O-AC22 (BR16): the category of a used type cannot change: 409 CONTRACT_TYPE_IN_USE, and the database refuses it too.
// An unused type changes its category, and a used type still changes its name.
func TestO_AC22_TheCategoryOfAUsedTypeIsFrozen(t *testing.T) {
	e := newHTTPEnv(t)
	used := e.usedContractType("Kontrak", "FIXED_TERM")
	free := e.contractType("Lepas", "OTHER", nil)

	wantError(t, e.do(http.MethodPatch, contractTypesPath+"/"+used, e.manageToken(), map[string]any{"category": "PERMANENT"}), http.StatusConflict, "CONTRACT_TYPE_IN_USE")
	if got := queryString(t, e.pool, `SELECT category FROM contract_types WHERE id = $1`, used); got != "FIXED_TERM" {
		t.Fatalf("category = %s, want FIXED_TERM", got)
	}

	// The freeze is a database constraint, not only a service check: a direct UPDATE fails as well.
	if _, err := e.pool.Exec(t.Context(), `UPDATE contract_types SET category = 'PERMANENT' WHERE id = $1`, used); err == nil {
		t.Fatalf("the database accepted a category change of a used type")
	}

	// Same value is not a change, and the name of a used type may change.
	renamed := data[contract.ResponseContractType](t, e.do(http.MethodPatch, contractTypesPath+"/"+used, e.manageToken(),
		map[string]any{"name": "Kontrak PKWT", "category": "FIXED_TERM"}), http.StatusOK)
	if renamed.Name != "Kontrak PKWT" || renamed.Category != contract.FIXEDTERM {
		t.Fatalf("renamed = %+v", renamed)
	}
	moved := data[contract.ResponseContractType](t, e.do(http.MethodPatch, contractTypesPath+"/"+free, e.manageToken(), map[string]any{"category": "PERMANENT"}), http.StatusOK)
	if moved.Category != contract.PERMANENT {
		t.Fatalf("unused type category = %s, want PERMANENT", moved.Category)
	}
}

// O-AC23 (BR16): a used type cannot be deleted (409), deactivate succeeds, and an unused type can be deleted.
func TestO_AC23_AUsedTypeCannotBeDeletedButCanBeDeactivated(t *testing.T) {
	e := newHTTPEnv(t)
	used := e.usedContractType("Kontrak", "FIXED_TERM")
	free := e.contractType("Lepas", "OTHER", nil)

	wantError(t, e.do(http.MethodDelete, contractTypesPath+"/"+used, e.manageToken(), nil), http.StatusConflict, "CONTRACT_TYPE_IN_USE")
	off := data[contract.ResponseContractType](t, e.do(http.MethodPatch, contractTypesPath+"/"+used, e.manageToken(), map[string]any{"active": false}), http.StatusOK)
	if off.Active {
		t.Fatalf("active = true after the deactivate")
	}
	msg := data[contract.MessageResult](t, e.do(http.MethodDelete, contractTypesPath+"/"+free, e.manageToken(), nil), http.StatusOK)
	if msg.Message == "" {
		t.Fatalf("empty message")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM contract_types WHERE id = ANY($1)`, []string{used, free}); n != 1 {
		t.Fatalf("types left = %d, want 1 (the used one)", n)
	}
	wantError(t, e.do(http.MethodDelete, contractTypesPath+"/"+free, e.manageToken(), nil), http.StatusNotFound, "")
}

// O-AC43 (BR24): the lookup needs a session and no key, lists every type (active and inactive) with exactly five
// fields, answers 401 when anonymous, and `GET /contract-types` is not a route.
func TestO_AC43_TheLookupHasFiveFieldsAndNeedsNoKey(t *testing.T) {
	e := newHTTPEnv(t)
	six := 6
	e.contractType("Kontrak", "FIXED_TERM", &six)
	off := e.contractType("Lama", "OTHER", nil)
	mustExec(t, e.pool, `UPDATE contract_types SET active = false WHERE id = $1`, off)
	noKey := e.token("hr2")

	wantError(t, e.do(http.MethodGet, contractTypeLookupPath, "", nil), http.StatusUnauthorized, "")
	rec := e.do(http.MethodGet, contractTypeLookupPath, noKey, nil)
	list := data[contract.ResponseContractTypeList](t, rec, http.StatusOK)
	if list.Total != 2 || len(list.Items) != 2 || list.Page != 1 || list.Take != 50 {
		t.Fatalf("list = %+v, want 2 items on page 1 of 50", list)
	}
	if list.Items[0].Name != "Kontrak" || list.Items[0].DefaultMonths == nil || *list.Items[0].DefaultMonths != 6 || list.Items[1].Active {
		t.Fatalf("items = %+v, want Kontrak (6 months, active) then Lama (inactive)", list.Items)
	}

	var raw struct {
		Data struct {
			Items []map[string]json.RawMessage `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, item := range raw.Data.Items {
		var keys []string
		for k := range item {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if got := strings.Join(keys, ","); got != "active,category,default_months,id,name" {
			t.Fatalf("lookup fields = %s, want active,category,default_months,id,name", got)
		}
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := e.do(method, contractTypesPath, e.manageToken(), nil)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /contract-types = %d, want 404 or 405", method, rec.Code)
		}
	}
}

// The lookup filters by search (case-insensitive, any part of the name) and pages with take and page.
func TestTheLookupFiltersBySearchAndPages(t *testing.T) {
	e := newHTTPEnv(t)
	for _, name := range []string{"Kontrak A", "Kontrak B", "kontrak c", "Tetap"} {
		e.contractType(name, "OTHER", nil)
	}

	search := data[contract.ResponseContractTypeList](t, e.do(http.MethodGet, contractTypeLookupPath+"?search=KONTRAK", e.token("hr2"), nil), http.StatusOK)
	if search.Total != 3 || len(search.Items) != 3 || search.Query["search"] != "KONTRAK" {
		t.Fatalf("search = %+v", search)
	}
	page2 := data[contract.ResponseContractTypeList](t, e.do(http.MethodGet, contractTypeLookupPath+"?take=3&page=2", e.token("hr2"), nil), http.StatusOK)
	if page2.Total != 4 || len(page2.Items) != 1 || page2.Items[0].Name != "Tetap" {
		t.Fatalf("page 2 = %+v, want the last of four", page2)
	}
	wantError(t, e.do(http.MethodGet, contractTypeLookupPath+"?take=101", e.token("hr2"), nil), http.StatusUnprocessableEntity, "")
}

// api.md → Error cases: default months outside 1..1200 and an unknown category answer 422; an unknown id answers 404.
func TestContractTypeErrorPaths(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.contractType("Kontrak", "FIXED_TERM", nil)

	for name, body := range map[string]map[string]any{
		"zero months":  {"name": "A", "category": "FIXED_TERM", "default_months": 0},
		"huge months":  {"name": "B", "category": "FIXED_TERM", "default_months": 1201},
		"bad category": {"name": "C", "category": "TEMPORARY"},
		"empty name":   {"name": "", "category": "OTHER"},
		"no category":  {"name": "D"},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(http.MethodPost, contractTypesPath, e.manageToken(), body), http.StatusUnprocessableEntity, "")
		})
	}
	wantError(t, e.do(http.MethodPatch, contractTypesPath+"/"+id, e.manageToken(), map[string]any{"default_months": 0}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPatch, contractTypesPath+"/"+id, e.manageToken(), map[string]any{}), http.StatusUnprocessableEntity, "")
	missing := "11111111-1111-4111-8111-111111111111"
	wantError(t, e.do(http.MethodPatch, contractTypesPath+"/"+missing, e.manageToken(), map[string]any{"active": false}), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodDelete, contractTypesPath+"/"+missing, e.manageToken(), nil), http.StatusNotFound, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM contract_types`); n != 1 {
		t.Fatalf("types = %d, want 1", n)
	}
}

// A PATCH keeps the fields that it does not send. A null default_months clears the value; an absent one keeps it.
func TestUpdateKeepsAbsentFieldsAndClearsANullDefaultMonths(t *testing.T) {
	e := newHTTPEnv(t)
	twelve := 12
	id := e.contractType("Kontrak 12 bulan", "FIXED_TERM", &twelve)

	kept := data[contract.ResponseContractType](t, e.do(http.MethodPatch, contractTypesPath+"/"+id, e.manageToken(), map[string]any{"name": "Kontrak setahun"}), http.StatusOK)
	if kept.DefaultMonths == nil || *kept.DefaultMonths != 12 || kept.Category != contract.FIXEDTERM || !kept.Active {
		t.Fatalf("kept = %+v", kept)
	}
	cleared := data[contract.ResponseContractType](t, e.do(http.MethodPatch, contractTypesPath+"/"+id, e.manageToken(), `{"default_months": null}`), http.StatusOK)
	if cleared.DefaultMonths != nil || cleared.Name != "Kontrak setahun" {
		t.Fatalf("cleared = %+v", cleared)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'hr@example.test' AND activity = 'UPDATE' AND description LIKE '%Kontrak setahun%'`); n != 2 {
		t.Fatalf("log lines = %d, want 2", n)
	}
}
