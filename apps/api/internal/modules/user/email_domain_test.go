package user_test

import (
	"net/http"
	"testing"
)

// AC88 User menu part, AB30 (employee BR43): the reserved domain `no-email.invalid` belongs to the placeholder of an
// account with no email. The create refuses a typed address with that domain, the replies show no placeholder email,
// and a real create writes the identifier rows.

func TestAC88_TheCreateRefusesTheReservedDomain(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	for _, address := range []string{"x@no-email.invalid", "X@No-Email.Invalid"} {
		rec := e.do(http.MethodPost, base, e.superToken(), newUserBody(address, roleRegular))
		wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE email LIKE '%no-email.invalid'`); got != 0 {
		t.Fatalf("accounts with the reserved domain = %d, want 0", got)
	}
}

func TestAC88_AValidCreateWritesTheEmailAndUsernameRows(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	d := data(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("New.Person@Example.test", roleRegular)), 201)
	id, _ := d["id"].(string)
	if d["email"] != "new.person@example.test" || d["username"] != "new" {
		t.Fatalf("reply email = %v, username = %v; want the lower-case email and new (the first name)", d["email"], d["username"])
	}
	rows := queryOne[int](e, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND ((kind = 'EMAIL' AND identifier = 'new.person@example.test') OR (kind = 'USERNAME' AND identifier = 'new'))`, id)
	if rows != 2 {
		t.Fatalf("identifier rows = %d, want the EMAIL and the USERNAME row", rows)
	}
}

// The detail and the list show no email for an account whose stored email is the placeholder.
func TestAC88_ThePlaceholderEmailIsNeverShown(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Imported")
	e.exec(`DELETE FROM login_identifiers WHERE account_id = $1`, acc)
	e.exec(`UPDATE accounts SET email = 'co202601050001@no-email.invalid' WHERE id = $1`, acc)

	d := data(t, e.do(http.MethodGet, base+"/"+acc, e.superToken(), nil), 200)
	if v, present := d["email"]; present && v != nil {
		t.Fatalf("detail email = %v, want null", v)
	}
	list := data(t, e.do(http.MethodGet, base+"?search=Imported", e.superToken(), nil), 200)
	item := itemByID(itemsOf(t, list), acc)
	if item == nil {
		t.Fatalf("the account is not in the list: %v", list)
	}
	if v, present := item["email"]; present && v != nil {
		t.Fatalf("list email = %v, want null", v)
	}
}
