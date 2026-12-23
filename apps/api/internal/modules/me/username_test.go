package me

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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

// ownSession returns an access token of the live session "fam-<id>" of the account. It seeds the session once: the
// guard refuses a token whose family has no live session row.
func (e *env) ownSession(accountID string) string {
	e.t.Helper()
	family := "fam-" + accountID
	if scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = $1`, family) == 0 {
		e.seedSession(accountID, family)
	}
	return e.sessionToken(accountID, family)
}

// usernameSession seeds two live device sessions of the account (families "mine-<id>" and "other-<id>") and returns
// an access token of the first one, as a real session holds.
func (e *env) usernameSession(accountID string) string {
	e.t.Helper()
	e.seedSession(accountID, "mine-"+accountID)
	e.seedSession(accountID, "other-"+accountID)
	return e.sessionToken(accountID, "mine-"+accountID)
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
	e.addUsername("budi", "bud")
	tok := e.usernameSession("budi")

	rec := e.putUsername(tok, "bux")
	wantStatus(t, rec, http.StatusOK)
	// BR59 item 4: the session of the caller stays, every other session of the account ends.
	if e.familyRevoked("mine-budi") || !e.familyRevoked("other-budi") {
		t.Fatalf("sessions: own family revoked = %v, other family revoked = %v; want false and true", e.familyRevoked("mine-budi"), e.familyRevoked("other-budi"))
	}
	account := get[map[string]any](t, objectOf(t, rec), "account")
	if account["username"] != "bux" {
		t.Fatalf("reply username = %v, want budi01", account["username"])
	}
	if e.activeUsername("budi") != "bux" {
		t.Fatalf("active username = %q", e.activeUsername("budi"))
	}
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE identifier = 'bud' AND retired_at IS NOT NULL`) != 1 {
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
	if shown["username"] != "bux" || shown["username_next_change_at"] == nil {
		t.Fatalf("profile = %v, want the username and username_next_change_at", shown)
	}

	// Inside the interval.
	rec = e.putUsername(tok, "buy")
	wantError(t, rec, http.StatusConflict, "ConflictError", "USERNAME_CHANGE_TOO_SOON")
	details := get[map[string]any](t, decode(t, rec), "details")
	if next, _ := details["next_allowed_at"].(string); next == "" {
		t.Fatalf("details = %v, want next_allowed_at", details)
	}
	if e.activeUsername("budi") != "bux" {
		t.Fatal("a refused change moved the username")
	}

	// The interval 0 turns the limit off.
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	wantStatus(t, e.putUsername(tok, "buy"), http.StatusOK)
	if e.activeUsername("budi") != "buy" {
		t.Fatalf("active username = %q, want budi02", e.activeUsername("budi"))
	}
}

// BR59 item 5: a retired name is never reused, not even by its first owner.
func TestAC129_ARetiredNameCannotBeTakenAgain(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "bud")
	tok := e.usernameSession("budi")
	wantStatus(t, e.putUsername(tok, "bux"), http.StatusOK)
	wantError(t, e.putUsername(tok, "bud"), http.StatusConflict, "ConflictError", "USERNAME_TAKEN")
	if e.activeUsername("budi") != "bux" {
		t.Fatal("a refused change moved the username")
	}
}

// BR59 item 3: the same value as the current one is 200 and no change: no activity line, the interval clock stays.
func TestAC129_TheSameValueChangesNothing(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "90")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "bud")
	wantStatus(t, e.putUsername(e.ownSession("budi"), "bud"), http.StatusOK)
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
	e.addUsername("budi", "bud")
	e.account("andi")
	e.addUsername("andi", "and")
	tok := e.ownSession("budi")

	wantError(t, e.putUsername(tok, "and"), http.StatusConflict, "ConflictError", "USERNAME_TAKEN")
	for _, bad := range []string{"ab", "abcd", "9ab", "ab1", "a@b", "a_b", "abc def", strings.Repeat("a", 31)} {
		wantError(t, e.putUsername(tok, bad), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR")
	}
	if scanOne[bool](t, e.pool, `SELECT username_changed_at IS NULL FROM accounts WHERE id = 'budi'`) != true {
		t.Fatal("a refused change moved username_changed_at")
	}
	if e.activeUsername("budi") != "bud" {
		t.Fatal("a refused change moved the username")
	}
	wantError(t, e.do(http.MethodPut, usernamePath, map[string]string{"username": "bux"}), http.StatusUnauthorized, "UnauthorizedError", "")
}

// R1: a token with no session family cannot make a self change: 401, no change, and no session of the account ends.
func TestAC129_ATokenWithoutASessionFamilyChangesNothing(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "bud")
	e.usernameSession("budi")

	wantError(t, e.putUsername(e.sessionToken("budi", ""), "bux"), http.StatusUnauthorized, "UnauthorizedError", "")
	if e.activeUsername("budi") != "bud" {
		t.Fatal("the change moved the username")
	}
	if e.familyRevoked("mine-budi") || e.familyRevoked("other-budi") {
		t.Fatal("a refused change ended a session")
	}
}

// BR58 (rule of 2026-12-23): exactly 3 letters. A value with 2 or 4 letters, or with a digit, is refused with 422,
// an uppercase letter, or a space, so a generated employee number can never be a username. Three lowercase letters pass.
func TestAC127_OnlyThreeLettersAreAccepted(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	for _, bad := range []string{"mdl202612220001", "MDL202612220001", "md", "mdla", "md1", "123", "MdL", " mdl "} {
		wantError(t, e.putUsername(e.ownSession("budi"), bad), http.StatusUnprocessableEntity, "ValidationError", "VALIDATION_ERROR")
	}
	wantStatus(t, e.putUsername(e.ownSession("budi"), "mdl"), http.StatusOK)
	if e.activeUsername("budi") != "mdl" {
		t.Fatalf("active username = %q, want mdl", e.activeUsername("budi"))
	}
}

// AC130 self part: an act-as token answers 403 ACT_AS_BLOCKED and changes nothing.
func TestAC130_AnActAsTokenCannotChangeTheTargetUsername(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	actAsFixture(e)
	e.addUsername(aid("sari"), "sar")
	token := actAsTokenOf(t, e.startAs("budi", "sari"))
	wantError(t, e.putUsername(token, "sax"), http.StatusForbidden, "ForbiddenError", "ACT_AS_BLOCKED")
	if e.activeUsername(aid("sari")) != "sar" {
		t.Fatal("an act-as token changed the username")
	}
}

// S05: the route has no target in the request, so it changes only the row of the token account.
func TestAC129_OnlyTheTokenAccountChanges(t *testing.T) {
	e := newEnv(t)
	seedUsernameInterval(t, e, "0")
	e = e.pushEnv(nil)
	e.account("budi")
	e.addUsername("budi", "bud")
	e.account("andi")
	e.addUsername("andi", "and")
	rec := e.as(e.ownSession("budi"), http.MethodPut, usernamePath, map[string]any{"username": "bux", "account_id": "andi"})
	if rec.Code != http.StatusOK && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if e.activeUsername("andi") != "and" {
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
	tokens := map[string]string{"budi": e.ownSession("budi"), "andi": e.ownSession("andi")}

	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, id := range []string{"budi", "andi"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- e.putUsername(tokens[id], "sam").Code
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
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE identifier = 'sam'`) != 1 {
		t.Fatal("the name has more than one row")
	}
}
