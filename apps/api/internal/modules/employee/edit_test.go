package employee_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func decodeInto(t testing.TB, raw []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("body is not JSON: %q", raw)
	}
}

// patch sends a raw JSON body, so a test can tell a missing key from a null one.
func (h *httpEnv) patch(token, id, body string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPatch, createPath+"/"+id, token, json.RawMessage(body))
}

// lastActivity is the description of the newest activity log row.
func (h *httpEnv) lastActivity() string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT description FROM logging_activities ORDER BY id DESC LIMIT 1`)
}

func TestE_AC_TheEditAnswers401And403And404(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	const body = `{"preferred_name":"Bud"}`
	wantError(t, h.patch("", e.Id, body), http.StatusUnauthorized, "")
	wantError(t, h.patch(h.token(platformrbac.EmployeeRead), e.Id, body), http.StatusForbidden, "")
	wantError(t, h.patch(h.managerToken(), missingID, body), http.StatusNotFound, "")
	if got := h.detail(h.readerToken(), e.Id); got.PreferredName != nil {
		t.Fatalf("preferred name = %v after refused edits, want none", *got.PreferredName)
	}
}

func TestE_AC33_AnActiveEmployeeAcceptsAnEditOfThePreferredName(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	if e.Status != contract.EmployeeStatus("ACTIVE") {
		t.Fatalf("status = %s, want ACTIVE", e.Status)
	}

	rec := h.patch(h.managerToken(), e.Id, `{"preferred_name":"Bud"}`)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(t, rec, &out)
	if out.PreferredName == nil || *out.PreferredName != "Bud" || out.EmployeeNumber != e.EmployeeNumber || out.FullName != e.FullName {
		t.Fatalf("edited = %+v, want preferred name Bud and the rest unchanged", out)
	}
	if got := queryString(t, h.pool, `SELECT preferred_name FROM employees WHERE id = $1`, e.Id); got != "Bud" {
		t.Fatalf("stored preferred name = %q, want Bud", got)
	}
}

func TestE_AC10_AFinalEmployeeAnswers409AndNothingChanges(t *testing.T) {
	for _, status := range []string{"INACTIVE", "CANCELLED"} {
		t.Run(status, func(t *testing.T) {
			h := newHTTPEnv(t)
			e := h.created(h.body())
			mustExec(t, h.pool, `UPDATE employees SET status = $2::employee_status WHERE id = $1`, e.Id, status)
			activity := h.rows().activity

			wantError(t, h.patch(h.managerToken(), e.Id, `{"full_name":"Nama Baru"}`), http.StatusConflict, "")
			if got := queryString(t, h.pool, `SELECT full_name FROM employees WHERE id = $1`, e.Id); got != e.FullName {
				t.Fatalf("full name = %q, want %q", got, e.FullName)
			}
			if got := h.rows().activity; got != activity {
				t.Fatalf("activity rows = %d, want %d: a refused edit writes no log line", got, activity)
			}
		})
	}
}

func TestE_AC6_ABodyWithACompanyOrAFieldOfTheRecordAnswers422AndTheCompanyStays(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()
	for _, body := range []string{
		`{"company_id":"` + h.companyFLB + `"}`,
		`{"employee_number":"MDL-1"}`,
		`{"join_date":"2020-01-01"}`,
		`{"status":"ACTIVE"}`,
		`{"nik":"3201010101010001"}`,
		`{"bank_account":"1234567"}`,
		`{"full_name":"Ok","id":"x"}`,
		`{}`,
		`{"full_name":"   "}`,
		`{"personal_email":"not-an-email"}`,
	} {
		wantError(t, h.patch(token, e.Id, body), http.StatusUnprocessableEntity, "")
	}
	if got := queryString(t, h.pool, `SELECT company_id FROM employees WHERE id = $1`, e.Id); got != h.companyMDL {
		t.Fatalf("company = %s, want %s", got, h.companyMDL)
	}
	if got := queryString(t, h.pool, `SELECT full_name FROM employees WHERE id = $1`, e.Id); got != e.FullName {
		t.Fatalf("full name = %q, want %q after refused edits", got, e.FullName)
	}
}

func TestE_AC_AMissingKeyKeepsTheValueAndANullClearsAnOptionalField(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()

	wantStatus(t, h.patch(token, e.Id, `{"preferred_name":"Bud"}`), http.StatusOK)
	rec := h.patch(token, e.Id, `{"preferred_name":null,"gender":"MALE"}`)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(t, rec, &out)
	if out.PreferredName != nil {
		t.Fatalf("preferred name = %v, want cleared", *out.PreferredName)
	}
	if out.Phone == nil {
		t.Fatal("phone = nil, want it kept: the key was missing")
	}
	if out.Gender == nil || string(*out.Gender) != "MALE" {
		t.Fatalf("gender = %v, want MALE", out.Gender)
	}
	if out.BirthDate == nil || out.PersonalEmail == nil {
		t.Fatalf("birth date %v and personal email %v, want both kept", out.BirthDate, out.PersonalEmail)
	}
}

func TestE_AC_AnEditOfTheFullNameKeepsTheProfileOfTheAccountInStep(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	wantStatus(t, h.patch(h.managerToken(), e.Id, `{"full_name":"  Siti Aminah Putri "}`), http.StatusOK)

	if got := queryString(t, h.pool, `SELECT full_name FROM employees WHERE id = $1`, e.Id); got != "Siti Aminah Putri" {
		t.Fatalf("full name = %q, want it trimmed", got)
	}
	first := queryString(t, h.pool, `SELECT u.first_name FROM users u JOIN employees e ON e.account_id = u.account_id WHERE e.id = $1`, e.Id)
	last := queryString(t, h.pool, `SELECT COALESCE(u.last_name, '') FROM users u JOIN employees e ON e.account_id = u.account_id WHERE e.id = $1`, e.Id)
	if first != "Siti" || last != "Aminah Putri" {
		t.Fatalf("profile name = %q %q, want Siti and Aminah Putri", first, last)
	}
}

func TestE_AC28_TheActivityLineOfAnEditNamesTheFieldsAndHoldsNoValue(t *testing.T) {
	h := newHTTPEnv(t)
	in := h.body()
	e := h.created(in)
	wantStatus(t, h.patch(h.managerToken(), e.Id, `{"birth_date":"1991-02-03","personal_email":"private.person@test.local"}`), http.StatusOK)

	line := h.lastActivity()
	for _, want := range []string{e.EmployeeNumber, e.Id, "birth_date", "personal_email"} {
		if !strings.Contains(line, want) {
			t.Fatalf("activity line %q lacks %q", line, want)
		}
	}
	for _, banned := range []string{"1991-02-03", "1990-05-01", "private.person", string(*in.Email), "test.local"} {
		if strings.Contains(line, banned) {
			t.Fatalf("activity line %q holds the value %q", line, banned)
		}
	}
}

func TestE_AC24_AnEditOfAnEmployeeOutsideTheCompanyListAnswers404AndChangesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	other := h.created(h.bodyOf("Citra", h.companyFLB, h.locFLB, "2026-12-22"))
	token := h.scopedActor("scoped", h.companyMDL)
	activity := h.rows().activity

	wantError(t, h.patch(token, other.Id, `{"preferred_name":"X"}`), http.StatusNotFound, "")
	if got := queryString(t, h.pool, `SELECT COALESCE(preferred_name, '') FROM employees WHERE id = $1`, other.Id); got != "" {
		t.Fatalf("preferred name = %q, want it unchanged", got)
	}
	if got := h.rows().activity; got != activity {
		t.Fatalf("activity rows = %d, want %d", got, activity)
	}
}
