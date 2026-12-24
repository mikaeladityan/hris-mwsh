package user_test

import (
	"net/http"
	"strings"
	"testing"
)

// Tests of the name tidy-up on the User menu create and profile update (employee README BR74 to BR76, BR79).
// The first value of `name_tidy.rules` is in force: the fixed words bin, binti, van, de, al and the
// short-capitals limit 3.

const nameTidyKey = "name_tidy.rules"

// withoutNameTidyRules deletes the global versions of the parameter and puts them back when the test ends, so the
// loader has no value (BR79). The versions are a shared singleton of the package database (L279, L361).
func (e *env) withoutNameTidyRules() {
	e.t.Helper()
	value := queryOne[string](e, `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL`, nameTidyKey)
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
	e.t.Cleanup(func() {
		e.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, nameTidyKey, value)
	})
}

func (e *env) storedNames(accountID string) string {
	e.t.Helper()
	return queryOne[string](e, `SELECT first_name || '|' || COALESCE(last_name, '') FROM users WHERE account_id = $1`, accountID)
}

func TestAC153_TheCreateTidiesTheFirstAndTheLastNameByThemselves(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld()
	body := createBody("tidy-create@example.test", []string{scopeCompanyA})
	body["first_name"] = "  BUDI  "
	body["last_name"] = " sANTOSO   wIBOWO "

	created := data(t, e.do(http.MethodPost, base, e.adminToken(ids, "group"), body), 201)

	if got := e.storedNames(created["id"].(string)); got != "Budi|Santoso Wibowo" {
		t.Fatalf("stored names = %q, want Budi|Santoso Wibowo", got)
	}
}

func TestAC159_ALastNameThatTidiesToNothingIsStoredAsNull(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld()
	body := createBody("tidy-empty-last@example.test", []string{scopeCompanyA})
	body["last_name"] = " \u00a0 \u2003 "

	created := data(t, e.do(http.MethodPost, base, e.adminToken(ids, "group"), body), 201)

	if n := queryOne[int](e, `SELECT count(*)::int FROM users WHERE account_id = $1 AND last_name IS NULL`, created["id"]); n != 1 {
		t.Fatalf("%d profile rows with a null last name, want 1", n)
	}
}

func TestAC153_TheProfileUpdateTidiesEachSentName(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")

	wantStatus(t, e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", e.adminToken(ids, "group"),
		map[string]any{"first_name": " sITI ", "last_name": "  aMINAH   bINTI  aLI "}), 200)

	// "binti" is a fixed word; "aLI" has lower-case evidence and is not short capitals.
	if got := e.storedNames(ids["u-a"]); got != "Siti|Aminah binti Ali" {
		t.Fatalf("stored names = %q, want Siti|Aminah binti Ali", got)
	}
}

func TestAC177_AProfileSaveOfAStoredTidyNameChangesNoColumn(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	token := e.adminToken(ids, "group")
	path := base + "/" + ids["u-a"] + "/profile"

	wantStatus(t, e.do(http.MethodPatch, path, token, map[string]any{"first_name": "Ahmad", "last_name": "bin ANI"}), 200)
	first := e.storedNames(ids["u-a"])
	wantStatus(t, e.do(http.MethodPatch, path, token, map[string]any{"first_name": "Ahmad", "last_name": "bin Ani"}), 200)

	if got := e.storedNames(ids["u-a"]); got != first || got != "Ahmad|bin Ani" {
		t.Fatalf("columns = %q after the second save (first save %q), want Ahmad|bin Ani both times", got, first)
	}
}

func TestAC180_AnUpdateOfTheLastNameKeepsTheStoredFirstNameAsItIs(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	e.exec(`UPDATE users SET first_name = 'SITI' WHERE account_id = $1`, ids["u-a"])

	rec := e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", e.adminToken(ids, "group"), map[string]any{"last_name": "aMINAH"})

	reply := data(t, rec, 200)
	if got := reply["profile"].(map[string]any)["first_name"]; got != "SITI" {
		t.Fatalf("reply first_name = %v, want SITI (the field was not sent)", got)
	}
	if got := e.storedNames(ids["u-a"]); got != "SITI|Aminah" {
		t.Fatalf("stored names = %q, want SITI|Aminah", got)
	}
}

func TestAC168_AMissingRulesValueAnswers500AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	token := e.adminToken(ids, "group")
	e.withoutNameTidyRules()
	accounts := queryOne[int](e, `SELECT count(*)::int FROM accounts`)
	body := createBody("tidy-500@example.test", []string{scopeCompanyA})
	body["first_name"] = "RAHASIA"

	for name, rec := range map[string]func() (int, string){
		"create": func() (int, string) {
			r := e.do(http.MethodPost, base, token, body)
			return r.Code, r.Body.String()
		},
		"profile": func() (int, string) {
			r := e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", token, map[string]any{"first_name": "RAHASIA"})
			return r.Code, r.Body.String()
		},
	} {
		status, reply := rec()
		if status != http.StatusInternalServerError {
			t.Fatalf("%s status = %d, want 500", name, status)
		}
		if strings.Contains(reply, "RAHASIA") || strings.Contains(reply, nameTidyKey) {
			t.Fatalf("%s reply %q leaks the name or the key", name, reply)
		}
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM accounts`); got != accounts {
		t.Fatalf("%d accounts after the refused create, want %d", got, accounts)
	}
	if got := e.storedNames(ids["u-a"]); got != "u-a|Scope" {
		t.Fatalf("stored names = %q after the 500, want u-a|Scope", got)
	}
}

func TestACS05_AProfileUpdateOutsideTheScopeAnswersLikeAMissingIdAndChangesNoName(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-b")
	token := e.adminToken(ids, "hr-a") // company A only; u-b is in company B
	body := map[string]any{"first_name": "BARU", "last_name": "NAMA"}

	outside := e.do(http.MethodPatch, base+"/"+ids["u-b"]+"/profile", token, body)
	missing := e.do(http.MethodPatch, base+"/"+gid(9999)+"/profile", token, body)

	wantError(t, outside, 404, "NotFoundError", "NOT_FOUND", "")
	if outside.Code != missing.Code || outside.Body.String() != missing.Body.String() {
		t.Fatalf("out of scope = %d %s, missing id = %d %s, want the same answer", outside.Code, outside.Body.String(), missing.Code, missing.Body.String())
	}
	if got := e.storedNames(ids["u-b"]); got != "u-b|Scope" {
		t.Fatalf("stored names = %q, want them unchanged", got)
	}
}
