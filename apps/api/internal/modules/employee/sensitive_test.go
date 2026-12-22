package employee_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const sensitivePath = createPath + "/%s/sensitive"

func (h *httpEnv) sensitiveToken() string {
	return h.token(platformrbac.EmployeeRead, platformrbac.EmployeeSensitiveRead, platformrbac.CompanyAccessAll)
}

// editorToken holds employee:manage and employee:sensitive:read, with both companies in its access list.
func (h *httpEnv) editorToken() string {
	h.t.Helper()
	h.seedScoped("editor", h.companyMDL, h.companyFLB)
	return h.tokenFor("editor", platformrbac.EmployeeManage, platformrbac.EmployeeSensitiveRead)
}

func (h *httpEnv) withSensitive() contract.ResponseEmployee {
	h.t.Helper()
	return h.createdAsImport(h.importBody(), employee.CreateExtras{
		NIK: "3201010101010001", AddressIDCard: "Jl. KTP 1", AddressResidential: "Jl. Rumah 2",
	})
}

func (h *httpEnv) reveal(token, id string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodGet, strings.Replace(sensitivePath, "%s", id, 1), token, nil)
}

// AC90 reveal part: 401, 403, 404, then the values and one activity line without a value.
func TestAC90_RevealAnswers401And403And404(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.withSensitive()
	wantError(t, h.reveal("", e.Id), http.StatusUnauthorized, "")
	wantError(t, h.reveal(h.readerToken(), e.Id), http.StatusForbidden, "")
	wantError(t, h.reveal(h.sensitiveToken(), "11111111-1111-4111-8111-111111111111"), http.StatusNotFound, "")

	// Outside the company list: an actor with the key and the access list of FLB only.
	h.seedScoped("flb-only", h.companyFLB)
	scoped := h.tokenFor("flb-only", platformrbac.EmployeeRead, platformrbac.EmployeeSensitiveRead)
	wantError(t, h.reveal(scoped, e.Id), http.StatusNotFound, "")
}

func TestAC90_RevealReturnsTheValuesAndWritesOneLineWithNoValue(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.withSensitive()
	before := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities`)

	rec := h.reveal(h.sensitiveToken(), e.Id)
	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseEmployeeSensitive
	strictData(t, rec, &got)
	if got.Nik == nil || *got.Nik != "3201010101010001" || got.AddressIdCard == nil || *got.AddressIdCard != "Jl. KTP 1" ||
		got.AddressResidential == nil || *got.AddressResidential != "Jl. Rumah 2" {
		t.Fatalf("reveal = %+v", got)
	}
	if after := queryInt(t, h.pool, `SELECT count(*)::int FROM logging_activities`); after != before+1 {
		t.Fatalf("activity lines = %d, want %d", after, before+1)
	}
	line := h.lastActivity()
	for _, want := range []string{e.Id, e.EmployeeNumber, "nik", "address_id_card", "address_residential"} {
		if !strings.Contains(line, want) {
			t.Fatalf("activity line %q lacks %q", line, want)
		}
	}
	for _, leak := range []string{"3201010101010001", "Jl. KTP 1", "Jl. Rumah 2"} {
		if strings.Contains(line, leak) {
			t.Fatalf("activity line %q holds a value", line)
		}
	}
}

// AC91: an edit of a sensitive field needs employee:sensitive:read as well.
func TestAC91_AnEditOfASensitiveFieldWithoutTheKeyAnswers403AndChangesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.withSensitive()
	manager := h.managerToken()
	for _, body := range []string{`{"nik":"3201010101010002"}`, `{"address_id_card":"X"}`, `{"address_residential":"Y"}`, `{"preferred_name":"Bud","nik":null}`} {
		wantError(t, h.patch(manager, e.Id, body), http.StatusForbidden, "")
	}
	if got := queryString(t, h.pool, `SELECT nik FROM employees WHERE id = $1`, e.Id); got != "3201010101010001" {
		t.Fatalf("nik = %q, nothing may change", got)
	}
	if got := queryString(t, h.pool, `SELECT COALESCE(preferred_name, '') FROM employees WHERE id = $1`, e.Id); got != "" {
		t.Fatalf("preferred_name = %q, the whole edit is refused", got)
	}
}

func TestAC91_ABadNIKAnswers422WithoutTheValue(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.withSensitive()
	rec := h.patch(h.editorToken(), e.Id, `{"nik":"12345"}`)
	wantError(t, rec, http.StatusUnprocessableEntity, "")
	if strings.Contains(rec.Body.String(), "12345") {
		t.Fatalf("the error holds the value: %s", rec.Body.String())
	}
}

func TestAC91_AHolderOfBothKeysEditsTheSensitiveAndPersonalFields(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.withSensitive()
	token := h.editorToken()
	body := `{"nik":"3201010101010002","address_id_card":"Jl. Baru 9","birth_place":"Bandung","religion":"HINDU","grade":"G9"}`
	rec := h.patch(token, e.Id, body)
	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseEmployee
	strictData(t, rec, &got)
	if got.NikMasked == nil || *got.NikMasked != "************0002" || got.BirthPlace == nil || *got.BirthPlace != "Bandung" ||
		got.Religion == nil || *got.Religion != contract.Religion("HINDU") || got.Grade == nil || *got.Grade != "G9" {
		t.Fatalf("edited employee = %+v", got)
	}
	if v := queryString(t, h.pool, `SELECT address_id_card FROM employees WHERE id = $1`, e.Id); v != "Jl. Baru 9" {
		t.Fatalf("address_id_card = %q", v)
	}
	line := h.lastActivity()
	if strings.Contains(line, "3201010101010002") || strings.Contains(line, "Jl. Baru 9") || !strings.Contains(line, "nik") {
		t.Fatalf("activity line %q must name the fields and hold no value", line)
	}
}
