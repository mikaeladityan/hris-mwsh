package auth_test

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// R1 s9-F1, SP-AC12, SP-BR12, SP-AB15: the token side of a Role assignment. The assignment (modules/rbac) sets the new
// Role and stamps `sessions_revoked_at`, and the refresh row stays live. The old access token is then rejected with
// 401, one refresh succeeds in the same family, and the new access token carries the new Role. This test writes the
// two account columns that `rbac.AssignRole` writes (the rbac test checks the rows); modules never import each other.
func TestSPAC12_ARoleChangeEndsTheOldAccessTokenAndTheNextRefreshCarriesTheNewRole(t *testing.T) {
	e := newEnv(t)
	rank := 11
	dbtest.SeedPosition(t, e.pool, "staff2", &rank, false)
	dbtest.SeedRole(t, e.pool, "otherrole", "unit", "staff2", nil)
	// The real clock: the stamp must come after the issue time of the old token.
	data := e.login(e.account("acc-role"))
	oldAccess := str(t, data, "accessToken")
	rt := str(t, data, "refreshToken")
	fam := e.familyOf(rt)
	if rec := e.get("/api/auth/me", withBearer(oldAccess)); rec.Code != 200 {
		t.Fatalf("the old access token before the change = %d %s, want 200", rec.Code, rec.Body.String())
	}
	time.Sleep(20 * time.Millisecond)

	mustExec(t, e.pool, `UPDATE accounts SET role_id = 'otherrole', sessions_revoked_at = now() WHERE id = 'acc-role'`)

	wantError(t, e.get("/api/auth/me", withBearer(oldAccess)), 401, "UnauthorizedError", "", "")
	if s := e.session(fam); s.Ended != nil {
		t.Fatalf("the session ended on a Role change: %v", s.Reason)
	}
	rec := e.refresh(rt, attemptX)
	if rec.Code != 200 {
		t.Fatalf("refresh after the Role change = %d %s, want 200", rec.Code, rec.Body.String())
	}
	fresh := dataOf(t, rec)
	claims, err := e.tokens.DecryptAccess(str(t, fresh, "accessToken"))
	if err != nil {
		t.Fatal(err)
	}
	if claims.Role != "otherrole" {
		t.Fatalf("the new access token carries Role %q, want otherrole", claims.Role)
	}
	if rec := e.get("/api/auth/me", withBearer(str(t, fresh, "accessToken"))); rec.Code != 200 {
		t.Fatalf("the new access token = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if e.familyOf(str(t, fresh, "refreshToken")) != fam {
		t.Fatal("the refresh left the family: a Role change must keep the session")
	}
}
