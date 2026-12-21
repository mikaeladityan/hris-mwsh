package auth_test

import (
	"slices"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// Ported from the "Role claims (#109)" block of auth.service.test.ts, auth.family-claim.test.ts,
// and the BR4b block of auth.revocation-time.test.ts.

func TestLoginKeepsTheSessionShapeOfAStaffAccount(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")

	data := e.login(email)

	user := data["user"].(map[string]any)
	if user["role"] != "staffrole" || user["is_system"] != false || len(user["permissions"].([]any)) != 0 {
		t.Fatalf("user = %v", user)
	}
	if user["position"].(map[string]any)["slug"] != "staff" || user["division"].(map[string]any)["slug"] != "unit" {
		t.Fatalf("position or division = %v / %v", user["position"], user["division"])
	}
	if user["profile"].(map[string]any)["first_name"] != "First acc" {
		t.Fatalf("profile = %v", user["profile"])
	}
	claims, err := e.tokens.DecryptAccess(str(t, data, "accessToken"))
	if err != nil {
		t.Fatal(err)
	}
	if claims.Role != "staffrole" || claims.IsSystem || len(claims.Perms) != 0 || claims.Email != email || claims.Sub != "acc" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestIsSystemComesFromThePositionOfTheRole(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "boss", nil, true)
	dbtest.SeedRole(t, e.pool, "bossrole", "unit", "boss", nil)
	email := e.accountWithRole("sysacc", "bossrole")

	data := e.login(email)

	if data["user"].(map[string]any)["is_system"] != true {
		t.Fatalf("user = %v", data["user"])
	}
	claims, err := e.tokens.DecryptAccess(str(t, data, "accessToken"))
	if err != nil || !claims.IsSystem || claims.Role != "bossrole" {
		t.Fatalf("claims = %+v, err = %v", claims, err)
	}
}

// BR9 of the contract: the same session shape as before, so the web app keeps working.
func TestMeReturnsTheSameSessionShapeAsLogin(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	data := e.login(email)

	rec := e.get("/api/auth/me", withBearer(str(t, data, "accessToken")))

	account := dataOf(t, rec)["account"].(map[string]any)
	user := data["user"].(map[string]any)
	for _, key := range []string{"id", "email", "status", "role", "position", "division", "is_system", "profile"} {
		if !equalJSON(account[key], user[key]) {
			t.Fatalf("%s: me = %v, login = %v", key, account[key], user[key])
		}
	}
}

func TestRefreshReadsTheCurrentRoleKeys(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['activity_log:read','warehouse:read:ab7']::text[] WHERE id = 'staffrole'`)
	email := e.account("acc")
	first := e.login(email)
	claims, _ := e.tokens.DecryptAccess(str(t, first, "accessToken"))
	if !slices.Contains(claims.Perms, "warehouse:read:ab7") {
		t.Fatalf("login perms = %v", claims.Perms)
	}

	// AB7: the Role loses a key; refresh drops it. The old token keeps its claim until it expires.
	mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['activity_log:read']::text[] WHERE id = 'staffrole'`)
	next := dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": str(t, first, "refreshToken")}))

	nextClaims, err := e.tokens.DecryptAccess(str(t, next, "accessToken"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(nextClaims.Perms, []string{"activity_log:read"}) {
		t.Fatalf("refreshed perms = %v", nextClaims.Perms)
	}
	oldClaims, _ := e.tokens.DecryptAccess(str(t, first, "accessToken"))
	if !slices.Contains(oldClaims.Perms, "warehouse:read:ab7") {
		t.Fatalf("old token perms = %v", oldClaims.Perms)
	}
}

// auth.family-claim.test.ts: the access token names the family of its refresh token, before and after rotation.
func TestAccessTokenCarriesTheFamilyOfTheRefreshToken(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	first := e.login(email)
	access, _ := e.tokens.DecryptAccess(str(t, first, "accessToken"))
	refresh, err := e.tokens.DecryptRefresh(str(t, first, "refreshToken"))
	if err != nil {
		t.Fatal(err)
	}
	if access.Fid == "" || access.Fid != refresh.FID {
		t.Fatalf("login fid = %q, refresh fid = %q", access.Fid, refresh.FID)
	}

	second := dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": str(t, first, "refreshToken")}))

	access2, _ := e.tokens.DecryptAccess(str(t, second, "accessToken"))
	refresh2, _ := e.tokens.DecryptRefresh(str(t, second, "refreshToken"))
	if access2.Fid != refresh.FID || refresh2.FID != refresh.FID {
		t.Fatalf("rotated fid = %q / %q, want %q", access2.Fid, refresh2.FID, refresh.FID)
	}
}

// BR4b, AC26: login and refresh issue `iat` at least 1 ms after the account revocation time, even when the
// revocation time is ahead of the host clock (a skewed Postgres clock).
func TestLoginIssuesALaterIatThanTheRevocationTime(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	revokedAt := reviseRevocationAhead(t, e, "acc")

	data := e.login(email)

	time.Sleep(90 * time.Millisecond) // the revocation time is now in the past
	claims, err := e.tokens.DecryptAccess(str(t, data, "accessToken"))
	if err != nil || claims.IssuedAt == nil {
		t.Fatalf("claims = %+v, err = %v", claims, err)
	}
	if claims.IssuedAt.Before(revokedAt.Add(time.Millisecond)) {
		t.Fatalf("iat %s is not after the revocation time %s", claims.IssuedAt, revokedAt)
	}
	if rec := e.get("/api/auth/me", withBearer(str(t, data, "accessToken"))); rec.Code != 200 {
		t.Fatalf("me = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRefreshIssuesALaterIatThanTheRevocationTime(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	first := e.login(email)
	revokedAt := reviseRevocationAhead(t, e, "acc")

	rotated := dataOf(t, e.post("/api/auth/refresh", map[string]string{"refreshToken": str(t, first, "refreshToken")}))

	time.Sleep(90 * time.Millisecond)
	claims, err := e.tokens.DecryptAccess(str(t, rotated, "accessToken"))
	if err != nil || claims.IssuedAt == nil {
		t.Fatalf("claims = %+v, err = %v", claims, err)
	}
	if claims.IssuedAt.Before(revokedAt.Add(time.Millisecond)) {
		t.Fatalf("iat %s is not after the revocation time %s", claims.IssuedAt, revokedAt)
	}
	if rec := e.get("/api/auth/me", withBearer(str(t, rotated, "accessToken"))); rec.Code != 200 {
		t.Fatalf("me = %d %s", rec.Code, rec.Body.String())
	}
}

// reviseRevocationAhead sets the revocation time 50 ms ahead of the database clock and returns it.
func reviseRevocationAhead(t *testing.T, e *env, accountID string) time.Time {
	t.Helper()
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = clock_timestamp() + interval '50 milliseconds' WHERE id = $1`, accountID)
	ms := scanOne[float64](t, e.pool, `SELECT (extract(epoch FROM sessions_revoked_at) * 1000)::float8 FROM accounts WHERE id = $1`, accountID)
	return time.UnixMilli(int64(ms))
}

// An old access token (issued at or before the revocation) ends; a later one works (AC8).
func TestAnAccessTokenIssuedBeforeTheRevocationEnds(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	older := e.issue(t, "acc", email, time.Now().Add(-time.Minute), nil)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = clock_timestamp() WHERE id = 'acc'`)
	time.Sleep(10 * time.Millisecond)
	newer := e.issue(t, "acc", email, time.Now(), nil)

	if rec := e.get("/api/auth/me", withBearer(older)); rec.Code != 401 {
		t.Fatalf("older token = %d", rec.Code)
	}
	if rec := e.get("/api/auth/me", withBearer(newer)); rec.Code != 200 {
		t.Fatalf("newer token = %d %s", rec.Code, rec.Body.String())
	}
}

// issue signs an access token for the account with the given `iat` and an optional act-as claim.
func (e *env) issue(t *testing.T, id, email string, iat time.Time, act *platformauth.ActClaim) string {
	t.Helper()
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{Sub: id, Role: "staffrole", Email: email, Act: act}, platformauth.IssueOptions{IssuedAt: iat})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
