package employee_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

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

// AC80 (detail part): the account object holds the due date of the password change and the lock flag (BR37, BR39).
func TestE_AC80_TheDetailShowsThePasswordChangeDueDateAndTheLockFlag(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.readerToken()
	account := h.accountOf(e.Id)

	// A running period: the due date is the day of (period start + deadline days) in the business zone.
	var since time.Time
	if err := h.pool.QueryRow(context.Background(), `SELECT default_password_since FROM accounts WHERE id = $1`, account).Scan(&since); err != nil {
		t.Fatalf("the created ACTIVE account has no period: %v", err)
	}
	want := since.In(jakarta).AddDate(0, 0, 30).Format(time.DateOnly)
	got := h.detail(token, e.Id).Account
	if got == nil || got.PasswordChangeDueAt == nil || got.PasswordChangeDueAt.Format(time.DateOnly) != want {
		t.Fatalf("password_change_due_at = %+v, want %s", got, want)
	}
	if got.LockedForDefaultPassword == nil || *got.LockedForDefaultPassword {
		t.Fatalf("locked_for_default_password = %v, want false", got.LockedForDefaultPassword)
	}

	// A locked account: no period runs, the flag is true.
	mustExec(t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL WHERE id = $1`, account)
	got = h.detail(token, e.Id).Account
	if got == nil || got.PasswordChangeDueAt != nil || got.LockedForDefaultPassword == nil || !*got.LockedForDefaultPassword {
		t.Fatalf("locked account = %+v, want no due date and locked true", got)
	}

	// An account that changed its password: no period, no lock.
	mustExec(t, h.pool, `UPDATE accounts SET status = 'ACTIVE', locked_for_default_password_at = NULL, must_change_password = false WHERE id = $1`, account)
	got = h.detail(token, e.Id).Account
	if got == nil || got.PasswordChangeDueAt != nil || got.LockedForDefaultPassword == nil || *got.LockedForDefaultPassword {
		t.Fatalf("changed account = %+v, want no due date and locked false", got)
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
