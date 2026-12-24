package me

import (
	"net/http"
	"strings"
	"testing"
)

// Tests of the name tidy-up on the own profile update (employee README BR74 to BR76, BR79). The first value of
// `name_tidy.rules` is in force: the fixed words bin, binti, van, de, al and the short-capitals limit 3.

const nameTidyKey = "name_tidy.rules"

// withoutNameTidyRules deletes the global versions of the parameter and puts them back when the test ends, so the
// loader has no value (BR79). The versions are a shared singleton of the package database (L279, L361).
func withoutNameTidyRules(t *testing.T, e *env) {
	t.Helper()
	value := queryOne(t, e.pool, `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL`, nameTidyKey)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
	t.Cleanup(func() {
		mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, nameTidyKey, value)
	})
}

func TestAC153_TheOwnProfileUpdateTidiesEachSentNameByItself(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": "  BUDI  ", "last_name": " sANTOSO   wIBOWO "})

	wantStatus(t, rec, 200)
	profile := get[map[string]any](t, objectOf(t, rec), "profile")
	if profile["first_name"] != "Budi" || profile["last_name"] != "Santoso Wibowo" {
		t.Fatalf("profile = %v, want Budi and Santoso Wibowo", profile)
	}
	if got := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'a1'`); got != "Budi|Santoso Wibowo" {
		t.Fatalf("stored names = %q, want Budi|Santoso Wibowo", got)
	}
}

func TestAC177_AnOwnProfileSaveOfAStoredTidyNameChangesNoColumn(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	body := map[string]any{"first_name": "Ahmad", "last_name": "bin ANI"}

	wantStatus(t, e.as(tok, http.MethodPatch, "/api/app/me", body), 200)
	first := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'a1'`)
	wantStatus(t, e.as(tok, http.MethodPatch, "/api/app/me", map[string]any{"first_name": "Ahmad", "last_name": "bin Ani"}), 200)

	if got := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'a1'`); got != first || got != "Ahmad|bin Ani" {
		t.Fatalf("columns = %q after the second save (first save %q), want Ahmad|bin Ani both times", got, first)
	}
}

func TestAC157_AC178_AnUpdateWithNoNameFieldReadsNoRules(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET first_name = 'SITI', last_name = 'AMINAH' WHERE account_id = 'a1'`)
	withoutNameTidyRules(t, e)

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"phone": "0811"})

	wantStatus(t, rec, 200)
	if got := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'a1'`); got != "SITI|AMINAH" {
		t.Fatalf("stored names = %q after a PATCH of phone, want them unchanged", got)
	}
}

func TestAC168_AMissingRulesValueAnswers500AndChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET first_name = 'Lama' WHERE account_id = 'a1'`)
	withoutNameTidyRules(t, e)

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": "RAHASIA"})

	wantStatus(t, rec, 500)
	if strings.Contains(rec.Body.String(), "RAHASIA") || strings.Contains(rec.Body.String(), "name_tidy") {
		t.Fatalf("the reply %q leaks the name or the key", rec.Body.String())
	}
	if got := queryOne(t, e.pool, `SELECT first_name FROM users WHERE account_id = 'a1'`); got != "Lama" {
		t.Fatalf("first name = %q after the 500, want Lama", got)
	}
}

func TestAC159_AFirstNameThatTidiesToNothingAnswers422(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET first_name = 'Lama' WHERE account_id = 'a1'`)

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": " \u00a0 \u2003 "})

	wantStatus(t, rec, 422)
	if got := queryOne(t, e.pool, `SELECT first_name FROM users WHERE account_id = 'a1'`); got != "Lama" {
		t.Fatalf("first name = %q, want Lama", got)
	}
}

func TestS05_TheOwnProfileUpdateTidiesTheRowOfTheActorOnly(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	mustExec(t, e.pool, `UPDATE users SET first_name = 'BUDI', last_name = 'SANTOSO' WHERE account_id = 'b1'`)

	wantStatus(t, e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": "ADI"}), 200)

	if got := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'b1'`); got != "BUDI|SANTOSO" {
		t.Fatalf("names of another account = %q, want them unchanged", got)
	}
}
