package user_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
)

// Tests of the name tidy-up on the User menu create and profile update (employee README BR74 to BR76, BR79).
// The first value of `name_tidy.rules` is in force: the fixed words bin, binti, van, de, al and the
// short-capitals limit 3.

const nameTidyKey = "name_tidy.rules"

// withoutNameTidyRules deletes every version of the parameter and puts the same rows back, with every column, when the
// test ends, so the loader has no value (BR79) and the history stays as it was. The versions are a shared singleton of
// the package database (L279, L361). `scope_key` is a generated column and PostgreSQL computes it, so the restore lists
// every other column in a fixed text (ntbe-r1-s9-F2, ntbe-r2-s4-F3; no SQL is built by concatenation, D04).
func (e *env) withoutNameTidyRules() {
	e.t.Helper()
	saved := queryOne[string](e, `SELECT COALESCE(jsonb_agg(to_jsonb(v)), '[]'::jsonb)::text FROM settings_parameter_versions v WHERE parameter_key = $1`, nameTidyKey)
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
	e.t.Cleanup(func() {
		e.exec(`INSERT INTO settings_parameter_versions
				(id, parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_kind,
				 employee_type_id, employee_id, value, effective_from, effective_to, cancelled_at, created_at, updated_at)
			SELECT id, parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_kind,
				 employee_type_id, employee_id, value, effective_from, effective_to, cancelled_at, created_at, updated_at
			FROM jsonb_populate_recordset(NULL::settings_parameter_versions, $1::jsonb)`, saved)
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

// AC179: the reply holds both tidy names and the username comes from the full tidy name (BR58). A username from the first
// name alone would be `sit`.
func TestAC179_TheCreateReplyHoldsTheTidyNamesAndTheUsernameComesFromThem(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld()
	body := createBody("tidy-reply@example.test", []string{scopeCompanyA})
	body["first_name"] = " SITI "
	body["last_name"] = " nur'aini "

	// The raw and the tidy names give the same username: the tidy function changes only case and white space, and the
	// username folds case and splits on white space (BR58). So the CreateInput that reaches accountadmin.Create is the
	// only proof that the tidy names form the username source (ntbe-r2-s4-F2, ntbe-r3-s1-F1).
	var fullNames []string
	t.Cleanup(user.ObserveCreateInput(func(in accountadmin.CreateInput) { fullNames = append(fullNames, in.FullName) }))

	created := data(t, e.do(http.MethodPost, base, e.adminToken(ids, "group"), body), 201)

	if len(fullNames) != 1 || fullNames[0] != "Siti Nur'aini" {
		t.Fatalf("full names passed to accountadmin.Create = %q, want exactly Siti Nur'aini", fullNames)
	}
	profile := created["profile"].(map[string]any)
	if profile["first_name"] != "Siti" || profile["last_name"] != "Nur'aini" {
		t.Fatalf("reply profile = %v, want Siti and Nur'aini", profile)
	}
	if created["username"] != "sin" {
		t.Fatalf("reply username = %v, want sin (first letters of Siti and Nur'aini, then the next letter of Siti)", created["username"])
	}
	if got := e.storedNames(created["id"].(string)); got != "Siti|Nur'aini" {
		t.Fatalf("stored names = %q, want Siti|Nur'aini", got)
	}
	if got := queryOne[string](e, `SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME' AND retired_at IS NULL`, created["id"]); got != "sin" {
		t.Fatalf("stored username = %q, want sin", got)
	}
}

func TestBR74_ALastNameThatTidiesToNothingIsStoredAsNull(t *testing.T) {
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
	profile := reply["profile"].(map[string]any)
	if profile["first_name"] != "SITI" || profile["last_name"] != "Aminah" {
		t.Fatalf("reply names = %v and %v, want SITI (not sent, kept) and Aminah (sent, tidied)", profile["first_name"], profile["last_name"])
	}
	if got := e.storedNames(ids["u-a"]); got != "SITI|Aminah" {
		t.Fatalf("stored names = %q, want SITI|Aminah", got)
	}
}

// AC180 (ntqa-r1-s0-F2): a PATCH of first_name alone tidies it and leaves last_name as stored.
func TestAC180_AnUpdateOfTheFirstNameAloneKeepsTheStoredLastName(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	e.exec(`UPDATE users SET last_name = 'aMINAH  bINTI' WHERE account_id = $1`, ids["u-a"])

	rec := e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", e.adminToken(ids, "group"), map[string]any{"first_name": " SITI "})

	reply := data(t, rec, 200)
	profile := reply["profile"].(map[string]any)
	if profile["first_name"] != "Siti" || profile["last_name"] != "aMINAH  bINTI" {
		t.Fatalf("reply names = %v and %v, want Siti (sent, tidied) and aMINAH  bINTI (not sent, kept)", profile["first_name"], profile["last_name"])
	}
	if got := e.storedNames(ids["u-a"]); got != "Siti|aMINAH  bINTI" {
		t.Fatalf("stored names = %q, want Siti|aMINAH  bINTI", got)
	}
}

// AB42 (ntqa-r2-s0-F1, plan T10): the first_name limit is 100 and the check runs on the raw text. A raw name of 101
// characters with inner spaces answers 422 on first_name although its tidy result "Ab Cd" is short; 100 characters
// succeed and store the tidy value. Both User menu routes that take first_name are covered.
func TestAB42_TheFirstNameLimitOf100RunsOnTheRawTextOnCreateAndProfileUpdate(t *testing.T) {
	// 101 and 100 characters: the tidy result of both is "Ab Cd".
	tooLong := "ab" + strings.Repeat(" ", 97) + "cd"
	atLimit := "ab" + strings.Repeat(" ", 96) + "cd"
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	token := e.adminToken(ids, "group")
	path := base + "/" + ids["u-a"] + "/profile"
	accounts := queryOne[int](e, `SELECT count(*)::int FROM accounts`)

	refusedCreate := createBody("tidy-101@example.test", []string{scopeCompanyA})
	refusedCreate["first_name"] = tooLong
	rec := e.do(http.MethodPost, base, token, refusedCreate)
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	if !strings.Contains(rec.Body.String(), "first_name") {
		t.Fatalf("422 does not name first_name: %s", rec.Body.String())
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM accounts`); got != accounts {
		t.Fatalf("%d accounts after the refused create, want %d", got, accounts)
	}

	rec = e.do(http.MethodPatch, path, token, map[string]any{"first_name": tooLong})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	if !strings.Contains(rec.Body.String(), "first_name") {
		t.Fatalf("422 does not name first_name: %s", rec.Body.String())
	}
	if got := e.storedNames(ids["u-a"]); got != "u-a|Scope" {
		t.Fatalf("stored names = %q after the refused PATCH, want them unchanged", got)
	}

	// Positive controls: 100 characters pass and the tidy value is stored.
	okCreate := createBody("tidy-100@example.test", []string{scopeCompanyA})
	okCreate["first_name"] = atLimit
	created := data(t, e.do(http.MethodPost, base, token, okCreate), 201)
	if got := e.storedNames(created["id"].(string)); !strings.HasPrefix(got, "Ab Cd|") {
		t.Fatalf("stored names after the create = %q, want first name Ab Cd", got)
	}
	wantStatus(t, e.do(http.MethodPatch, path, token, map[string]any{"first_name": atLimit}), 200)
	if got := e.storedNames(ids["u-a"]); got != "Ab Cd|Scope" {
		t.Fatalf("stored names after the PATCH = %q, want Ab Cd|Scope", got)
	}
}

// BR75 (ntqa-r1-s0-F8): the User menu path has no valid request without a name field. The handler refuses an empty
// PATCH with 422 before it reads the rules, so the answer stays 422 when the rules have no value (not 500).
func TestBR75_AProfileUpdateWithNoNameFieldReadsNoRules(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	token := e.adminToken(ids, "group")
	e.withoutNameTidyRules()

	rec := e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/profile", token, map[string]any{})

	wantStatus(t, rec, 422)
	if got := e.storedNames(ids["u-a"]); got != "u-a|Scope" {
		t.Fatalf("stored names = %q, want them unchanged", got)
	}
}

func TestAC168_AMissingRulesValueAnswers500AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("u-a")
	token := e.adminToken(ids, "group")
	e.withoutNameTidyRules()
	accounts := queryOne[int](e, `SELECT count(*)::int FROM accounts`)
	profiles := queryOne[int](e, `SELECT count(*)::int FROM users`)
	relations := queryOne[int](e, `SELECT count(*)::int FROM account_companies`)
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
	// AC179 (ntqa-r1-s0-F5): the refused create adds no profile and no company relation either.
	if got := queryOne[int](e, `SELECT count(*)::int FROM users`); got != profiles {
		t.Fatalf("%d profiles after the refused create, want %d", got, profiles)
	}
	if got := queryOne[int](e, `SELECT count(*)::int FROM account_companies`); got != relations {
		t.Fatalf("%d company relations after the refused create, want %d", got, relations)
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
	// The request id differs for each request, so the values are not compared. Both answers must carry one (ntci-r1 F2):
	// a client could tell the two answers apart when only one has it.
	outsideBody, missingBody := decodeMap(t, outside), decodeMap(t, missing)
	for name, body := range map[string]map[string]any{"out of scope": outsideBody, "missing id": missingBody} {
		if id, ok := body["requestId"].(string); !ok || id == "" {
			t.Fatalf("%s answer has no requestId: %v", name, body)
		}
	}
	delete(outsideBody, "requestId")
	delete(missingBody, "requestId")
	if outside.Code != missing.Code || !reflect.DeepEqual(outsideBody, missingBody) {
		t.Fatalf("out of scope = %d %s, missing id = %d %s, want the same answer", outside.Code, outside.Body.String(), missing.Code, missing.Body.String())
	}
	if got := e.storedNames(ids["u-b"]); got != "u-b|Scope" {
		t.Fatalf("stored names = %q, want them unchanged", got)
	}
}
