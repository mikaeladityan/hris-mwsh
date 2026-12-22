package me

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// T42, AC129, AB36, AB37 (employee BR58, BR59): the self-service change of a username.

const usernamePath = "/api/app/me/username"

// seedUsernameInterval writes the Settings parameter of the self-change interval with one global version. Other tests
// of this package empty the Settings tables, so each test that reads the interval seeds it again.
func seedUsernameInterval(t *testing.T, e *env, days string) {
	t.Helper()
	clean := func() {
		for _, stmt := range []string{`DELETE FROM settings_parameter_versions`, `DELETE FROM settings_parameters`} {
			mustExec(t, e.pool, stmt)
		}
	}
	clean()
	t.Cleanup(clean)
	mustExec(t, e.pool,
		`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, sensitive, scope_levels, updated_at)
		 VALUES ('employee.username.self_change_interval_days', 'employee', 'Username interval', 'integer', '{"type":"integer"}'::jsonb, false, '{global}'::settings_scope_level[], now())`)
	mustExec(t, e.pool,
		`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		 VALUES ('employee.username.self_change_interval_days', 'global', $1::jsonb, '2026-01-01', now())`, days)
}

func (e *env) addUsername(accountID, username string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ($1, 'USERNAME', $2)`, username, accountID)
}

// sessionToken seeds a live refresh token family of the account and returns an access token of that family, as a
// real session holds. A second family "other" is the session of another device.
func (e *env) sessionToken(accountID string) string {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-mine-"+accountID, accountID, "mine-"+accountID, time.Hour, false)
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-other-"+accountID, accountID, "other-"+accountID, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: accountID, Role: "staffrole", Email: accountID + "@example.test", Fid: "mine-" + accountID,
	}, platformauth.IssueOptions{})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *env) familyRevoked(family string) bool {
	e.t.Helper()
	return scanOne[bool](e.t, e.pool, `SELECT bool_and(revoked_at IS NOT NULL) FROM refresh_tokens WHERE family_id = $1`, family)
}

func (e *env) activeUsername(accountID string) string {
	e.t.Helper()
	return scanOne[string](e.t, e.pool, `SELECT COALESCE((SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME' AND retired_at IS NULL), '')`, accountID)
}

func (e *env) putUsername(tok, username string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.as(tok, http.MethodPut, usernamePath, map[string]string{"username": username})
}

// AC129: the owner sets a new name. The old row is retired, the new one is active, one activity line exists and it
// holds no name. A second change inside the interval answers 409 with next_allowed_at; with the interval at 0 it succeeds.
func TestAC129_SelfChangeRetiresTheOldNameAndLimitsTheNext(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "90")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "budi")
	tok := e.sessionToken("budi")

	rec := e.putUsername(tok, " BUDI01 ")
	wantStatus(t, rec, http.StatusOK)
	// BR59 item 4: the session of the caller stays, every other session of the account ends.
	if e.familyRevoked("mine-budi") || !e.familyRevoked("other-budi") {
		t.Fatalf("sessions: own family revoked = %v, other family revoked = %v; want false and true", e.familyRevoked("mine-budi"), e.familyRevoked("other-budi"))
	}
	account := get[map[string]any](t, objectOf(t, rec), "account")
	if account["username"] != "budi01" {
		t.Fatalf("reply username = %v, want budi01", account["username"])
	}
	if e.activeUsername("budi") != "budi01" {
		t.Fatalf("active username = %q", e.activeUsername("budi"))
	}
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE identifier = 'budi' AND retired_at IS NOT NULL`) != 1 {
		t.Fatal("the old username was not retired")
	}
	lines := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Changed own username%'`)
	if lines != 1 {
		t.Fatalf("activity lines = %d, want 1", lines)
	}
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description ILIKE '%budi%'`) != 0 {
		t.Fatal("the activity line holds a username")
	}

	// The profile shows the username and the time of the next free change.
	profile := e.as(tok, http.MethodGet, "/api/app/me", nil)
	wantStatus(t, profile, http.StatusOK)
	shown := get[map[string]any](t, objectOf(t, profile), "account")
	if shown["username"] != "budi01" || shown["username_next_change_at"] == nil {
		t.Fatalf("profile = %v, want the username and username_next_change_at", shown)
	}

	// Inside the interval.
	rec = e.putUsername(tok, "budi02")
	wantError(t, rec, http.StatusConflict, "ConflictError", "USERNAME_CHANGE_TOO_SOON")
	details := get[map[string]any](t, decode(t, rec), "details")
	if next, _ := details["next_allowed_at"].(string); next == "" {
		t.Fatalf("details = %v, want next_allowed_at", details)
	}
	if e.activeUsername("budi") != "budi01" {
		t.Fatal("a refused change moved the username")
	}

	// The interval 0 turns the limit off.
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	wantStatus(t, e.putUsername(tok, "budi02"), http.StatusOK)
	if e.activeUsername("budi") != "budi02" {
		t.Fatalf("active username = %q, want budi02", e.activeUsername("budi"))
	}
}

// BR59 item 5: a retired name is never reused, not even by its first owner.
func TestAC129_ARetiredNameCannotBeTakenAgain(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "budi")
	tok := e.sessionToken("budi")
	wantStatus(t, e.putUsername(tok, "budi01"), http.StatusOK)
	wantError(t, e.putUsername(tok, "budi"), http.StatusConflict, "ConflictError", "USERNAME_TAKEN")
	if e.activeUsername("budi") != "budi01" {
		t.Fatal("a refused change moved the username")
	}
}

// BR59 item 3: the same value as the current one is 200 and no change: no activity line, the interval clock stays.
func TestAC129_TheSameValueChangesNothing(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "90")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "budi")
	wantStatus(t, e.putUsername(e.token("budi"), "BUDI"), http.StatusOK)
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Changed own username%'`) != 0 {
		t.Fatal("an unchanged name wrote an activity line")
	}
	if scanOne[bool](t, e.pool, `SELECT username_changed_at IS NULL FROM accounts WHERE id = 'budi'`) != true {
		t.Fatal("an unchanged name moved username_changed_at")
	}
}

// AC130 self part, AB36: a taken name, a wrong format, and the 401. A refused change leaves username_changed_at null.
func TestAC129_RefusalsLeaveNothingBehind(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "90")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "budi")
	e.account("andi")
	e.addUsername("andi", "andi")
	tok := e.token("budi")

	wantError(t, e.putUsername(tok, "ANDI"), http.StatusConflict, "ConflictError", "USERNAME_TAKEN")
	for _, bad := range []string{"ab", "9abc", "a@b", "a_b_c", "abc def", strings.Repeat("a", 31)} {
		wantError(t, e.putUsername(tok, bad), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR")
	}
	if scanOne[bool](t, e.pool, `SELECT username_changed_at IS NULL FROM accounts WHERE id = 'budi'`) != true {
		t.Fatal("a refused change moved username_changed_at")
	}
	if e.activeUsername("budi") != "budi" {
		t.Fatal("a refused change moved the username")
	}
	wantError(t, e.do(http.MethodPut, usernamePath, map[string]string{"username": "budi01"}), http.StatusUnauthorized, "UnauthorizedError", "")
}

// A name that has the shape of a generated employee number is refused with 422 (AC127).
func TestAC127_AGeneratedNumberShapeIsRefused(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	mustExec(t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('MDL', 'Mandalika', now()) ON CONFLICT (code) DO NOTHING`)
	e.account("budi")
	for _, shape := range []string{"mdl202612220001", "MDL202612220001", "mdl20261222" + "1"} {
		wantError(t, e.putUsername(e.token("budi"), shape), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR")
	}
	// Month 13 is no date: the value is not a generated shape and passes.
	wantStatus(t, e.putUsername(e.token("budi"), "mdl202613220001"), http.StatusOK)
}

// AC130 self part: an act-as token answers 403 ACT_AS_BLOCKED and changes nothing.
func TestAC130_AnActAsTokenCannotChangeTheTargetUsername(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	actAsFixture(e)
	e.addUsername(aid("sari"), "sari")
	token := actAsTokenOf(t, e.startAs("budi", "sari"))
	wantError(t, e.putUsername(token, "sari01"), http.StatusForbidden, "ForbiddenError", "ACT_AS_BLOCKED")
	if e.activeUsername(aid("sari")) != "sari" {
		t.Fatal("an act-as token changed the username")
	}
}

// S05: the route has no target in the request, so it changes only the row of the token account.
func TestAC129_OnlyTheTokenAccountChanges(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "budi")
	e.account("andi")
	e.addUsername("andi", "andi")
	rec := e.as(e.token("budi"), http.MethodPut, usernamePath, map[string]any{"username": "budi01", "account_id": "andi"})
	if rec.Code != http.StatusOK && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if e.activeUsername("andi") != "andi" {
		t.Fatal("the change reached another account")
	}
}

// AB37: two accounts take one name at once. One gets 200 and one gets 409, and one row exists.
func TestAB37_TwoParallelChangesOfOneNameGiveOneWinner(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.account("andi")
	tokens := map[string]string{"budi": e.token("budi"), "andi": e.token("andi")}

	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, id := range []string{"budi", "andi"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- e.putUsername(tokens[id], "samename").Code
		}()
	}
	wg.Wait()
	close(codes)
	var ok, conflict int
	for code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("status = %d, want 200 or 409", code)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("200s = %d, 409s = %d, want one of each", ok, conflict)
	}
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE identifier = 'samename'`) != 1 {
		t.Fatal("the name has more than one row")
	}
}
