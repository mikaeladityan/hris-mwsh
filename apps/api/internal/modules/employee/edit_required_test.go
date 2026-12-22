package employee_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// issueFields returns the first path element of each issue in the details of a 422 body.
func issueFields(t testing.TB, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var body struct {
		Details []struct {
			Path []any `json:"path"`
		} `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	var out []string
	for _, issue := range body.Details {
		if len(issue.Path) > 0 {
			out = append(out, fmt.Sprint(issue.Path[0]))
		}
	}
	return out
}

// storedPersonal reads the six personal fields as one text, to prove that a refused edit changed nothing.
func (h *httpEnv) storedPersonal(id string) string {
	h.t.Helper()
	return queryString(h.t, h.pool, `SELECT concat_ws('|', full_name, preferred_name, birth_date::text, gender::text, phone, personal_email,
		updated_at::text) FROM employees WHERE id = $1`, id)
}

// BR9 intent: the minimum data stays. An edit never clears a field of employee.required_fields.
func TestE_AC14_AnEditThatClearsAFieldOfTheSettingsRequiredListAnswers422NamesTheFieldAndChangesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body()) // the seeded list: birth_date, phone, personal_email; all three are set
	token := h.managerToken()
	before, activity := h.storedPersonal(e.Id), h.rows().activity

	for _, tc := range []struct{ body, field string }{
		{`{"phone":null}`, "phone"},
		{`{"phone":""}`, "phone"},
		{`{"birth_date":null}`, "birth_date"},
		{`{"personal_email":null}`, "personal_email"},
		{`{"preferred_name":"Bud","phone":null}`, "phone"}, // one valid key does not hide the cleared one
	} {
		rec := h.patch(token, e.Id, tc.body)
		wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if got := issueFields(t, rec); !slices.Equal(got, []string{tc.field}) {
			t.Fatalf("%s: issue fields = %v, want [%s]", tc.body, got, tc.field)
		}
	}
	if got := h.storedPersonal(e.Id); got != before {
		t.Fatalf("stored data = %q, want %q after refused edits", got, before)
	}
	if got := h.rows().activity; got != activity {
		t.Fatalf("activity rows = %d, want %d: a refused edit writes no log line", got, activity)
	}

	// A value that replaces the old one is not a clear.
	wantStatus(t, h.patch(token, e.Id, `{"phone":"081111111111"}`), http.StatusOK)
}

func TestE_AC14_TheEditFollowsTheSettingsListNotTheCode(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	token := h.managerToken()

	// gender is not in the seeded list, so a null clears it.
	wantStatus(t, h.patch(token, e.Id, `{"gender":"MALE"}`), http.StatusOK)
	wantStatus(t, h.patch(token, e.Id, `{"gender":null}`), http.StatusOK)

	h.setSetting("employee.required_fields", `{"fields":["gender"]}`)
	wantStatus(t, h.patch(token, e.Id, `{"gender":"FEMALE"}`), http.StatusOK)
	rec := h.patch(token, e.Id, `{"gender":null}`)
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if got := issueFields(t, rec); !slices.Equal(got, []string{"gender"}) {
		t.Fatalf("issue fields = %v, want [gender]", got)
	}
	// phone left the list, so a null clears it now.
	wantStatus(t, h.patch(token, e.Id, `{"phone":null}`), http.StatusOK)
}

// A legacy employee may lack a required field. An edit of another field must still work: only a clear is refused.
func TestE_AC14_AnEditOfAnotherFieldPassesWhenARequiredFieldIsAlreadyEmpty(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	h.setSetting("employee.required_fields", `{"fields":["gender"]}`) // the employee has no gender
	wantStatus(t, h.patch(h.managerToken(), e.Id, `{"preferred_name":"Bud"}`), http.StatusOK)
}

// The always-required field of the edit is the full name: a blank value answers 422 and names it.
func TestE_AC14_AnEditThatBlanksTheFullNameAnswers422AndNamesTheField(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.created(h.body())
	before := h.storedPersonal(e.Id)
	rec := h.patch(h.managerToken(), e.Id, `{"full_name":"   "}`)
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if got := issueFields(t, rec); !slices.Equal(got, []string{"full_name"}) {
		t.Fatalf("issue fields = %v, want [full_name]", got)
	}
	if got := h.storedPersonal(e.Id); got != before {
		t.Fatalf("stored data = %q, want %q", got, before)
	}
}
