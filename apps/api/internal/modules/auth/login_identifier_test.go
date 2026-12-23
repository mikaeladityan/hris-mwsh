package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// The login identifier tests (employee BR43, BR58, BR54): one lookup through login_identifiers for an email, an
// employee number, and a username, in any case.

// loginBy posts a login with the `identifier` field.
func (e *env) loginBy(identifier, pass string, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.post("/api/auth/login", map[string]string{"identifier": identifier, "password": pass}, opts...)
}

// addIdentifier writes one identifier row of an account.
func (e *env) addIdentifier(identifier, kind, accountID string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ($1, $2::login_identifier_kind, $3)`, identifier, kind, accountID)
}

func userIDOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", rec.Code, rec.Body.String())
	}
	return dataOf(t, rec)["user"].(map[string]any)["id"].(string)
}

// AC89, AC127: four spellings of an email and a number, and three spellings of a username, reach one account.
func TestAC89_EverySpellingOfAnIdentifierReachesOneAccount(t *testing.T) {
	e := newEnv(t)
	email := e.account("idacc") // idacc@example.test
	e.addIdentifier("mdl202612220001", "EMPLOYEE_NUMBER", "idacc")
	e.addIdentifier("budi01", "USERNAME", "idacc")
	other := e.account("otheracc")

	spellings := []string{
		email, strings.ToUpper(email), "IdAcc@Example.Test", " " + email + " ",
		"mdl202612220001", "MDL202612220001", "Mdl202612220001",
		"budi01", "BUDI01", "BuDi01",
	}
	for _, s := range spellings {
		if got := userIDOf(t, e.loginBy(s, password)); got != "idacc" {
			t.Fatalf("login with %q reached %q, want idacc", s, got)
		}
	}
	// The deprecated alias `email` still works for an email and for a number.
	if got := userIDOf(t, e.post("/api/auth/login", map[string]string{"email": "MDL202612220001", "password": password})); got != "idacc" {
		t.Fatalf("alias email reached %q", got)
	}
	if got := userIDOf(t, e.loginBy(other, password)); got != "otheracc" {
		t.Fatalf("other account reached %q", got)
	}
}

// AC89: a second account cannot take an identifier that exists, whatever its kind (the primary key of the table).
func TestAC89_ASecondAccountCannotTakeAnIdentifier(t *testing.T) {
	e := newEnv(t)
	e.account("first")
	e.account("second")
	e.addIdentifier("mdl202612220001", "EMPLOYEE_NUMBER", "first")
	for id, kind := range map[string]string{"mdl202612220001": "EMPLOYEE_NUMBER", "first@example.test": "EMAIL"} {
		_, err := e.pool.Exec(t.Context(), `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ($1, $2::login_identifier_kind, 'second')`, id, kind)
		var pgErr *pgconn.PgError
		if err == nil || !asPgError(err, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("insert of %q for another account: %v, want unique violation 23505", id, err)
		}
	}
}

func asPgError(err error, target **pgconn.PgError) bool {
	pe, ok := err.(*pgconn.PgError) //nolint:errorlint // pgx returns the type directly here
	if ok {
		*target = pe
	}
	return ok
}

// AC89, AB35: an unknown identifier and a known identifier with a wrong password give the same status and body,
// and each does exactly one password check (the dummy hash).
func TestAC89_UnknownAndWrongPasswordAreIndistinguishable(t *testing.T) {
	e := newEnv(t)
	e.account("known")
	e.addIdentifier("budi01", "USERNAME", "known")

	checks := 0
	restore := auth.SetVerifyPassword(func(hash, plain string) (bool, error) {
		checks++
		return platformauth.VerifyPassword(hash, plain)
	})
	defer restore()

	var replies []*httptest.ResponseRecorder
	for _, c := range [][2]string{{"nobody", password}, {"nobody@example.test", password}, {"budi01", "WrongPass2@"}, {"known@example.test", "WrongPass2@"}} {
		checks = 0
		rec := e.loginBy(c[0], c[1], withIP("10.89.0.1"))
		if checks != 1 {
			t.Fatalf("login %q did %d password checks, want 1", c[0], checks)
		}
		wantError(t, rec, 401, "UnauthorizedError", "", "Invalid credentials")
		replies = append(replies, rec)
	}
	first := replies[0].Body.String()
	for i, rec := range replies[1:] {
		if stripVolatile(rec.Body.String()) != stripVolatile(first) {
			t.Fatalf("reply %d differs: %s vs %s", i+1, rec.Body.String(), first)
		}
	}
}

// stripVolatile drops the fields that differ per request (time, request id).
func stripVolatile(body string) string {
	out := body
	for _, key := range []string{`"timestamp":"`, `"requestId":"`, `"request_id":"`} {
		if i := strings.Index(out, key); i >= 0 {
			j := strings.Index(out[i+len(key):], `"`)
			out = out[:i] + out[i+len(key)+j+1:]
		}
	}
	return out
}

// AC106 (unit level, L190): the rate-limit key holds the lower-case identifier, so every spelling shares one counter.
func TestAC106_SpellingsShareOneRateLimitCounter(t *testing.T) {
	e := newEnv(t)
	ip := "10.106.0.1"
	spellings := []string{"MDL202612220001", "mdl202612220001", "Mdl202612220001", " MDL202612220001 "}
	for i := range 10 {
		wantError(t, e.loginBy(spellings[i%len(spellings)], "WrongPass2@", withIP(ip)), 401, "UnauthorizedError", "", "Invalid credentials")
	}
	e.wantCounter(pairKey("mdl202612220001", ip), "10")
	rec := e.loginBy("MDL202612220001", "WrongPass2@", withIP(ip))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th attempt = %d, want 429", rec.Code)
	}
}

// AC108, AC114 (API part), AB26: an imported-style account has its own random password and the flag. The login by
// number works and the reply holds the flag. The shared default password fails like any wrong password.
func TestAC108_ImportedAccountLogsInByNumberWithItsOwnPassword(t *testing.T) {
	e := newEnv(t)
	e.account("imported")
	// Placeholder email: no EMAIL identifier row (BR43).
	mustExec(t, e.pool, `UPDATE accounts SET email = 'mdl202612220002@no-email.invalid', must_change_password = true WHERE id = 'imported'`)
	mustExec(t, e.pool, `DELETE FROM login_identifiers WHERE account_id = 'imported'`)
	e.addIdentifier("mdl202612220002", "EMPLOYEE_NUMBER", "imported")

	session := dataOf(t, e.loginBy("MDL202612220002", password))
	if flag, ok := session["user"].(map[string]any)["must_change_password"]; !ok || flag != true {
		t.Fatalf("must_change_password = %v (present %v), want true", flag, ok)
	}
	wantError(t, e.loginBy("MDL202612220002", "DefaultPass1!"), 401, "UnauthorizedError", "", "Invalid credentials")
	// The placeholder email has no identifier row: it logs nobody in.
	wantError(t, e.loginBy("mdl202612220002@no-email.invalid", password), 401, "UnauthorizedError", "", "Invalid credentials")
}

// BR59: a retired username is ignored by the login, like a wrong password. The new name works.
func TestAC89_ARetiredUsernameIsIgnored(t *testing.T) {
	e := newEnv(t)
	e.account("renamed")
	e.addIdentifier("oldname", "USERNAME", "renamed")
	mustExec(t, e.pool, `UPDATE login_identifiers SET retired_at = now() WHERE identifier = 'oldname'`)
	e.addIdentifier("newname", "USERNAME", "renamed")

	wantError(t, e.loginBy("oldname", password), 401, "UnauthorizedError", "", "Invalid credentials")
	if got := userIDOf(t, e.loginBy("NewName", password)); got != "renamed" {
		t.Fatalf("new name reached %q", got)
	}
}

// A suspended account does not log in by any identifier.
func TestAC89_ASuspendedAccountDoesNotLogIn(t *testing.T) {
	e := newEnv(t)
	e.account("gone")
	e.addIdentifier("gone01", "USERNAME", "gone")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'gone'`)
	wantError(t, e.loginBy("gone01", password), 401, "UnauthorizedError", "", "Invalid credentials")
}
