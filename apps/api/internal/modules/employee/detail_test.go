package employee_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const missingID = "11111111-1111-4111-8111-111111111111"

func (h *httpEnv) detail(token, id string) *contract.ResponseEmployee {
	h.t.Helper()
	rec := h.do(http.MethodGet, createPath+"/"+id, token, nil)
	wantStatus(h.t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(h.t, rec, &out)
	return &out
}

func TestE_AC_TheDetailAnswers401And403And404(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	path := createPath + "/" + e.Id
	wantError(t, h.do(http.MethodGet, path, "", nil), http.StatusUnauthorized, "")
	wantError(t, h.do(http.MethodGet, path, h.token(platformrbac.EmployeeManage), nil), http.StatusForbidden, "")
	wantError(t, h.do(http.MethodGet, createPath+"/"+missingID, h.readerToken(), nil), http.StatusNotFound, "")
}

func TestE_AC11_TheDetailHoldsTheAccountSummaryAndTheEffectivePrimaryAssignment(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.body()
	e := h.created(in)

	rec := h.do(http.MethodGet, createPath+"/"+e.Id, h.readerToken(), nil)
	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseEmployee
	strictData(t, rec, &got)
	if got.Id != e.Id || got.EmployeeNumber != e.EmployeeNumber || got.Status != contract.EmployeeStatus("ACTIVE") || got.FullName != in.FullName {
		t.Fatalf("detail = %+v, want the created employee %s", got, e.EmployeeNumber)
	}
	if got.Account == nil || got.Account.Email == nil || *got.Account.Email != strings.ToLower(string(*in.Email)) || got.Account.Status != contract.Status("ACTIVE") {
		t.Fatalf("account summary = %+v, want the login email and ACTIVE", got.Account)
	}
	pa := got.PrimaryAssignment
	if pa == nil || pa.Division.Id != h.division || pa.Position.Id != h.position || pa.Location.Id != h.locMDL ||
		pa.EmployeeType.Id != h.employeeType || pa.WorkArrangement.Id != h.workArrangement {
		t.Fatalf("primary assignment = %+v, want the refs of the create request", pa)
	}
	// password_change_due_at is a date of the deadline (BR37); a password value or hash must never show.
	if body := strings.ToLower(rec.Body.String()); strings.Contains(rec.Body.String(), defaultPassword) || strings.Contains(body, `"password"`) || strings.Contains(body, "password_hash") {
		t.Fatalf("the detail names a password: %s", rec.Body.String())
	}
}

func TestE_AC24_TheDetailOfAnEmployeeOutsideTheCompanyListAnswers404(t *testing.T) {
	h := newHTTPEnv(t)
	own := h.created(h.bodyOf("Budi", h.companyMDL, h.locMDL, "2026-12-22"))
	other := h.created(h.bodyOf("Citra", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.scopedActor("scoped", h.companyMDL)

	if got := h.detail(token, own.Id); got.Id != own.Id {
		t.Fatalf("own detail id = %s, want %s", got.Id, own.Id)
	}
	rec := h.do(http.MethodGet, createPath+"/"+other.Id, token, nil)
	wantError(t, rec, http.StatusNotFound, "")
	// The reply of an outside employee equals the reply of an unknown one: no existence leak.
	unknown := h.do(http.MethodGet, createPath+"/"+missingID, token, nil)
	var a, b map[string]any
	decodeInto(t, rec.Body.Bytes(), &a)
	decodeInto(t, unknown.Body.Bytes(), &b)
	if a["message"] != b["message"] || a["code"] != b["code"] {
		t.Fatalf("outside = %v, unknown = %v, want the same message and code", a, b)
	}
}
