package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Ported from apps/api/src/test/auth/auth.route.test.ts and auth.service.test.ts.

// POST /api/auth/register (removed): 404.
func TestRegisterEndpointIsGone(t *testing.T) {
	e := newEnv(t)
	rec := e.post("/api/auth/register", map[string]string{"email": "gone@example.com", "password": password, "first_name": "Gone"})
	wantError(t, rec, 404, "Not Found", "NOT_FOUND", "")
}

func TestLoginReturnsTokensAndRefreshCookie(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password})

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	if !strings.HasPrefix(str(t, data, "accessToken"), "v3.local.") || !strings.HasPrefix(str(t, data, "refreshToken"), "v3.local.") {
		t.Fatalf("tokens = %v", data)
	}
	// The access token lives the config value. The refresh token lives the idle limit (7 days) and the session the
	// absolute limit (90 days): the code defaults while the Settings keys have no version (SP-BR1, SP-BR2).
	if data["accessTokenExpiresIn"] != float64(900) || data["refreshTokenExpiresIn"] != float64(604800) || data["sessionExpiresIn"] != float64(7776000) {
		t.Fatalf("expires = %v / %v / %v", data["accessTokenExpiresIn"], data["refreshTokenExpiresIn"], data["sessionExpiresIn"])
	}
	user := data["user"].(map[string]any)
	if user["email"] != email || user["status"] != "ACTIVE" {
		t.Fatalf("user = %v", user)
	}
	c := cookieOf(rec, "REFRESH-TOKEN")
	if c == nil || c.Value != data["refreshToken"] || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/auth" || c.MaxAge != 604800 {
		t.Fatalf("cookie = %+v", c)
	}
	if c.Secure {
		t.Fatal("the cookie is Secure outside production")
	}
}

// T49 (N13): the body holds `identifier` and no `email`; the reader takes `identifier` first.
func TestLoginAcceptsAnIdentifierWithoutEmail(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	rec := e.post("/api/auth/login", map[string]string{"identifier": email, "password": password})

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	user := dataOf(t, rec)["user"].(map[string]any)
	if user["email"] != email {
		t.Fatalf("user = %v", user)
	}
}

// T49 (N13): exactly one of `identifier` and `email`; the service answers 422 for none or both.
func TestLoginNeedsExactlyOneOfIdentifierAndEmail(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	none := e.post("/api/auth/login", map[string]string{"password": password})
	wantError(t, none, 422, "ValidationError", "VALIDATION_ERROR", "")

	both := e.post("/api/auth/login", map[string]string{"identifier": email, "email": email, "password": password})
	wantError(t, both, 422, "ValidationError", "VALIDATION_ERROR", "")
}

// A form-style request must not be accepted as login input (CSRF-shaped login).
func TestLoginRejectsAFormBody(t *testing.T) {
	e := newEnv(t)
	e.account("acc")
	r, _ := http.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("email=acc@example.test&password=Password1%21"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-BFF-Secret", testSecret)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
}

func TestLoginBoundsAnOversizedUserAgent(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password}, withHeader("User-Agent", strings.Repeat("u", 600)))

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if n := scanOne[int](t, e.pool, `SELECT length(user_agent) FROM refresh_tokens WHERE account_id = 'acc'`); n != 500 {
		t.Fatalf("stored user agent length = %d, want 500", n)
	}
}

func TestLoginStoresTheClientIPOfTheBFF(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	e.login(email, withIP("203.0.113.9"))
	if ip := scanOne[string](t, e.pool, `SELECT ip FROM refresh_tokens WHERE account_id = 'acc'`); ip != "203.0.113.9" {
		t.Fatalf("stored ip = %q", ip)
	}
}

func TestLoginRefusesBadCredentialsWithOneMessage(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	e.account("susp")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'susp'`)

	cases := map[string]map[string]string{
		"wrong password":    {"email": email, "password": "WrongPass2@"},
		"unknown email":     {"email": "nobody@example.test", "password": password},
		"suspended account": {"email": "susp@example.test", "password": password},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.post("/api/auth/login", body), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid credentials")
		})
	}
	if n := countTokens(t, e.pool, `true`); n != 0 {
		t.Fatalf("%d refresh rows after failed logins", n)
	}
}

func TestLoginLowerCasesTheEmail(t *testing.T) {
	e := newEnv(t)
	e.account("acc")
	rec := e.post("/api/auth/login", map[string]string{"email": "ACC@Example.Test", "password": password})
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLoginValidatesTheBody(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.post("/api/auth/login", map[string]string{}), 422, "ValidationError", "VALIDATION_ERROR", "")
	// T49 removed the email format check: "bad" is a valid identifier (a username shape), so it passes the
	// request check and gets the same 401 as any unknown identifier.
	wantError(t, e.post("/api/auth/login", map[string]string{"email": "bad", "password": "x"}), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid credentials")
	wantError(t, e.post("/api/auth/login", map[string]string{"identifier": "", "password": "x"}), 422, "ValidationError", "", "")
	wantError(t, e.post("/api/auth/login", map[string]string{"identifier": "a", "email": "b", "password": "x"}), 422, "ValidationError", "", "")
	wantError(t, e.post("/api/auth/login", map[string]string{"email": "a@example.test", "password": ""}), 422, "ValidationError", "", "")
}

func TestLoginWritesTheActivityLog(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	e.login(email)
	n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND activity = 'LOGIN' AND description = 'User logged in'`, email)
	if n != 1 {
		t.Fatalf("LOGIN entries = %d, want 1", n)
	}
}

func TestRefreshRotatesTheTokenPair(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	first := e.login(email)
	rt1 := str(t, first, "refreshToken")

	rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt1})

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	if !strings.HasPrefix(str(t, data, "accessToken"), "v3.local.") || str(t, data, "refreshToken") == rt1 {
		t.Fatalf("data = %v", data)
	}
	if c := cookieOf(rec, "REFRESH-TOKEN"); c == nil || c.Value != data["refreshToken"] {
		t.Fatalf("cookie = %+v", c)
	}
	// The old row is rotated, not deleted, and points to the new one.
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NOT NULL AND replaced_by_id IS NOT NULL`); n != 1 {
		t.Fatalf("rotated rows = %d", n)
	}
}

// s04-F1: the answer names the account of the refresh cookie.
func TestRefreshAnswersTheAccountIDOfTheCookieAccount(t *testing.T) {
	e := newEnv(t)
	for _, id := range []string{"acca", "accb"} {
		email := e.account(id)
		rt := str(t, e.login(email), "refreshToken")

		rec := e.post("/api/auth/refresh", map[string]string{}, withCookie("REFRESH-TOKEN", rt))

		if rec.Code != 200 {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		if got := dataOf(t, rec)["user"].(map[string]any)["id"]; got != id {
			t.Fatalf("user.id = %v, want %s", got, id)
		}
	}
}

// The locked contract wins: the data of a refresh is exactly AuthSession, with no other key.
func TestRefreshAnswersExactlyAuthSession(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")

	data := dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}))

	allowed := map[string]bool{"user": true, "accessToken": true, "refreshToken": true, "accessTokenExpiresIn": true, "refreshTokenExpiresIn": true, "sessionExpiresIn": true}
	for key := range data {
		if !allowed[key] {
			t.Fatalf("key %q is outside AuthSession: %v", key, data)
		}
	}
	for key := range allowed {
		if _, has := data[key]; !has {
			t.Fatalf("AuthSession key %q is missing", key)
		}
	}
	if user := data["user"].(map[string]any); user["id"] != "acc" || user["email"] != email {
		t.Fatalf("user = %v", user)
	}
}

func TestRefreshWithoutATokenIs401(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.post("/api/auth/refresh", map[string]string{}), 401, "UnauthorizedError", "UNAUTHORIZED", "Refresh token required")
}

func TestRefreshRefusesATokenItCannotRead(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": "v3.local.garbage"}), 401, "UnauthorizedError", "", "Invalid refresh token")
}

// An access token is not a refresh token.
func TestRefreshRefusesAnAccessToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	access := str(t, e.login(email), "accessToken")
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": access}), 401, "UnauthorizedError", "", "Invalid refresh token")
}

func TestRefreshRefusesAnEmptyRefreshTokenField(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": ""}), 422, "ValidationError", "", "")
}

// SR-BR4: a readable token whose row is gone answers SESSION_ENDED (SR-AC8).
func TestRefreshWithAnUnknownRowAnswersSessionEnded(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM refresh_tokens`)
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}), 401, "UnauthorizedError", "SESSION_ENDED", "Refresh token not recognized")
}

// Reuse detection: a rotated token used again revokes the whole family, and the live token too.
func TestRefreshReuseRevokesTheFamily(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt1 := str(t, e.login(email), "refreshToken")
	rt2 := str(t, dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt1})), "refreshToken")

	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt1}), 401, "UnauthorizedError", "", "Refresh token reuse detected")

	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("%d live rows after reuse", n)
	}
	if rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": rt2}); rec.Code != 401 {
		t.Fatalf("the live token still refreshes: %d", rec.Code)
	}
}

func TestRefreshRefusesAnExpiredRow(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = (now() AT TIME ZONE 'UTC') - interval '1 second'`)
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}), 401, "UnauthorizedError", "", "Refresh token expired")
}

func TestRefreshOfASuspendedAccountRevokesTheFamily(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`)

	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}), 401, "UnauthorizedError", "", "Invalid credentials")

	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("%d live rows for a suspended account", n)
	}
}

func TestRefreshOfADeletedAccountIsNotRecognized(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM accounts WHERE id = 'acc'`)
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}), 401, "UnauthorizedError", "", "Refresh token not recognized")
}

func TestLogoutRevokesTheFamilyAndClearsTheCookie(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")

	rec := e.post("/api/auth/logout", map[string]string{"refreshToken": rt})

	if rec.Code != 200 || dataOf(t, rec)["ok"] != true {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body.String())
	}
	if c := cookieOf(rec, "REFRESH-TOKEN"); c == nil || c.MaxAge >= 0 || c.Value != "" || c.Path != "/api/auth" {
		t.Fatalf("cleared cookie = %+v", c)
	}
	// A token of the revoked family only triggers reuse detection.
	wantError(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": rt}), 401, "UnauthorizedError", "", "")
	if n := countTokens(t, e.pool, `account_id = 'acc' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("%d live rows after logout", n)
	}
}

func TestLogoutWritesTheActivityLogOnce(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	e.post("/api/auth/logout", map[string]string{"refreshToken": rt})
	e.post("/api/auth/logout", map[string]string{"refreshToken": rt})
	n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1 AND activity = 'LOGOUT' AND description = 'User logged out'`, email)
	if n != 1 {
		t.Fatalf("LOGOUT entries = %d, want 1 (the second call changes nothing)", n)
	}
}

func TestLogoutIsIdempotent(t *testing.T) {
	e := newEnv(t)
	for name, body := range map[string]map[string]string{
		"no token":      {},
		"garbage token": {"refreshToken": "v3.local.garbage"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := e.post("/api/auth/logout", body)
			if rec.Code != 200 || dataOf(t, rec)["ok"] != true {
				t.Fatalf("logout = %d %s", rec.Code, rec.Body.String())
			}
			if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities`); n != 0 {
				t.Fatalf("%d activity rows for a no-op logout", n)
			}
		})
	}
}

// A stale rotated token of a live family must not end the live session (r5-g1-F1).
func TestLogoutWithAStaleRotatedTokenChangesNothing(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	old := str(t, e.login(email), "refreshToken")
	current := str(t, dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": old})), "refreshToken")

	if rec := e.post("/api/auth/logout", map[string]string{"refreshToken": old}); rec.Code != 200 {
		t.Fatalf("logout = %d", rec.Code)
	}

	if rec := e.post("/api/auth/refresh", map[string]string{"refreshToken": current}); rec.Code != 200 {
		t.Fatalf("the live token no longer refreshes: %d %s", rec.Code, rec.Body.String())
	}
}

// BR8: logout ends the session on the server. Another family of the same account keeps working.
func TestLogoutEndsOnlyItsOwnFamily(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	first := e.login(email)
	second := e.login(email)

	e.post("/api/auth/logout", map[string]string{"refreshToken": str(t, first, "refreshToken")})

	if rec := e.get("/api/auth/me", withBearer(str(t, first, "accessToken"))); rec.Code != 401 {
		t.Fatalf("access token of the logged-out family: %d", rec.Code)
	}
	if rec := e.get("/api/auth/me", withBearer(str(t, second, "accessToken"))); rec.Code != 200 {
		t.Fatalf("access token of the other family: %d %s", rec.Code, rec.Body.String())
	}
}

// AC18, BR8: the access token ends at once with its family.
func TestAccessTokenEndsWithItsFamilyAfterLogout(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	s := e.login(email)
	access := str(t, s, "accessToken")
	if rec := e.get("/api/auth/me", withBearer(access)); rec.Code != 200 {
		t.Fatalf("before logout: %d", rec.Code)
	}

	e.post("/api/auth/logout", map[string]string{"refreshToken": str(t, s, "refreshToken")})

	wantError(t, e.get("/api/auth/me", withBearer(access)), 401, "UnauthorizedError", "", "")
}

func TestReuseDetectionEndsTheAccessTokensOfTheFamily(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	s := e.login(email)
	rt := str(t, s, "refreshToken")
	e.post("/api/auth/refresh", map[string]string{}, withCookie("REFRESH-TOKEN", rt))

	if rec := e.post("/api/auth/refresh", map[string]string{}, withCookie("REFRESH-TOKEN", rt)); rec.Code != 401 {
		t.Fatalf("reuse = %d", rec.Code)
	}

	if rec := e.get("/api/auth/me", withBearer(str(t, s, "accessToken"))); rec.Code != 401 {
		t.Fatalf("access token of a revoked family: %d", rec.Code)
	}
}

// AC19: a rotated access token of the same family answers 200.
func TestRotatedAccessTokenWorks(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	rt := str(t, e.login(email), "refreshToken")
	rec := e.post("/api/auth/refresh", map[string]string{}, withCookie("REFRESH-TOKEN", rt))
	access := str(t, dataOf(t, rec), "accessToken")

	if me := e.get("/api/auth/me", withBearer(access)); me.Code != 200 {
		t.Fatalf("me = %d %s", me.Code, me.Body.String())
	}
}

func TestMeReturnsTheAccount(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	access := str(t, e.login(email), "accessToken")

	rec := e.get("/api/auth/me", withBearer(access))

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	account := dataOf(t, rec)["account"].(map[string]any)
	if account["email"] != email || account["id"] != "acc" {
		t.Fatalf("account = %v", account)
	}
	if account["position"].(map[string]any)["slug"] != "staff" || account["division"].(map[string]any)["slug"] != "unit" {
		t.Fatalf("position or division = %v / %v", account["position"], account["division"])
	}
	if account["profile"].(map[string]any)["first_name"] != "First acc" {
		t.Fatalf("profile = %v", account["profile"])
	}
	// The response carries no removed-module feature flag.
	if _, has := account["features"]; has {
		t.Fatal("features is present")
	}
	if created := str(t, account, "created_at"); !strings.HasSuffix(created, "Z") || len(created) != 24 {
		t.Fatalf("created_at = %q, want a JavaScript ISO string", created)
	}
}

func TestMeNeedsAValidAccessToken(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.get("/api/auth/me"), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, e.get("/api/auth/me", withBearer("v3.local.invalid")), 401, "UnauthorizedError", "", "")
}

// Without the BFF secret nothing answers (BR3).
func TestEveryRouteNeedsTheBFFCredential(t *testing.T) {
	e := newEnv(t)
	for _, route := range [][2]string{{"POST", "/api/auth/login"}, {"POST", "/api/auth/refresh"}, {"POST", "/api/auth/logout"}, {"GET", "/api/auth/me"}} {
		rec := e.do(route[0], route[1], map[string]string{}, withHeader("X-BFF-Secret", ""))
		wantError(t, rec, 401, "UnauthorizedError", "", "BFF credential required")
	}
}
