package me

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Tests of the name tidy-up on the own profile update (employee README BR74 to BR76, BR79). The first value of
// `name_tidy.rules` is in force: the fixed words bin, binti, van, de, al and the short-capitals limit 3.

const nameTidyKey = "name_tidy.rules"

// inForceVersion selects the global version that the loader reads on the business date $2: it started on or before
// that date, it has no end or ends after it, and it is not cancelled. A version that starts later is not selected, so
// a scheduled next version stays (ntbe-r2-s3-F2).
const inForceVersion = `parameter_key = $1 AND scope_level = 'global' AND cancelled_at IS NULL
	AND effective_from <= $2::date AND (effective_to IS NULL OR $2::date < effective_to)`

// withoutNameTidyRules deletes the version of the parameter that is in force on the business date of the service and
// puts back the same row, with every column, when the test ends, so the loader has no value during the test (BR79).
// The other versions stay. The versions are a shared singleton of the package database (L279, L361). `scope_key` is a
// generated column, so the restore lists the columns that are not generated.
func withoutNameTidyRules(t *testing.T, e *env) {
	t.Helper()
	day := businessDay(e.clk.Now(), pushZone(e.d.Config.BusinessTimeZone)).Format(time.DateOnly)
	saved := queryOne(t, e.pool, `SELECT to_jsonb(v)::text FROM settings_parameter_versions v WHERE `+inForceVersion, nameTidyKey, day)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE `+inForceVersion, nameTidyKey, day)
	t.Cleanup(func() {
		mustExec(t, e.pool, `INSERT INTO settings_parameter_versions
				(id, parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_kind,
				 employee_type_id, employee_id, value, effective_from, effective_to, cancelled_at, created_at, updated_at)
			SELECT id, parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_kind,
				 employee_type_id, employee_id, value, effective_from, effective_to, cancelled_at, created_at, updated_at
			FROM jsonb_populate_record(NULL::settings_parameter_versions, $1::jsonb)`, saved)
	})
}

// AC159 (BR74, BR76): the own profile tidies each of the two names by itself, with the input of the AC text.
func TestAC159_TheOwnProfileUpdateTidiesEachSentNameByItself(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": "SITI", "last_name": "nur'aini"})

	wantStatus(t, rec, 200)
	profile := get[map[string]any](t, objectOf(t, rec), "profile")
	if profile["first_name"] != "Siti" || profile["last_name"] != "Nur'aini" {
		t.Fatalf("profile = %v, want Siti and Nur'aini", profile)
	}
	if got := queryOne(t, e.pool, `SELECT first_name || '|' || last_name FROM users WHERE account_id = 'a1'`); got != "Siti|Nur'aini" {
		t.Fatalf("stored names = %q, want Siti|Nur'aini", got)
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

func TestBR74_AFirstNameThatTidiesToNothingAnswers422(t *testing.T) {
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
