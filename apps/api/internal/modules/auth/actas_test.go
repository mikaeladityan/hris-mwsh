package auth_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func equalJSON(a, b any) bool { return reflect.DeepEqual(a, b) }

// actAsFixture seeds a system actor and a staff target, and starts the act-as session in Redis (ADR 0007).
func actAsFixture(t *testing.T, e *env) (actorEmail, targetEmail string, session *rbac.ActAsSession) {
	t.Helper()
	dbtest.SeedPosition(t, e.pool, "boss", nil, true)
	dbtest.SeedRole(t, e.pool, "bossrole", "unit", "boss", nil)
	actorEmail = e.accountWithRole("bossacc", "bossrole")
	targetEmail = e.account("target")
	s, _, err := rbac.NewActAsStore(e.rdb).Start(context.Background(), "bossacc", "target", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return actorEmail, targetEmail, s
}

func (e *env) actAsToken(t *testing.T, actorEmail, targetEmail, sid string) string {
	t.Helper()
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: "target", Role: "forged", Email: targetEmail, Perms: []string{"system:settings:manage"}, IsSystem: true,
		Act: &platformauth.ActClaim{Sub: "bossacc", Email: actorEmail, SID: sid},
	}, platformauth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// ADR 0007: with an act-as token `me` answers for the target account, with the role of the database.
func TestMeAnswersForTheTargetOfAnActAsToken(t *testing.T) {
	e := newEnv(t)
	actor, target, s := actAsFixture(t, e)

	rec := e.get("/api/auth/me", withBearer(e.actAsToken(t, actor, target, s.SID)))

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	account := dataOf(t, rec)["account"].(map[string]any)
	if account["id"] != "target" || account["email"] != target || account["role"] != "staffrole" {
		t.Fatalf("account = %v", account)
	}
}

func TestMeRefusesAnActAsTokenOfAnEndedSession(t *testing.T) {
	e := newEnv(t)
	actor, target, s := actAsFixture(t, e)
	tok := e.actAsToken(t, actor, target, s.SID)
	if _, err := rbac.NewActAsStore(e.rdb).End(context.Background(), "bossacc", s.SID); err != nil {
		t.Fatal(err)
	}

	wantError(t, e.get("/api/auth/me", withBearer(tok)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
}

// An act-as token ends when the revocation time of the actor passes its `iat` (AC9).
func TestAnActAsTokenEndsWhenTheActorIsRevoked(t *testing.T) {
	e := newEnv(t)
	actor, target, s := actAsFixture(t, e)
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: "target", Role: "x", Email: target,
		Act: &platformauth.ActClaim{Sub: "bossacc", Email: actor, SID: s.SID},
	}, platformauth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if rec := e.get("/api/auth/me", withBearer(tok)); rec.Code != 200 {
		t.Fatalf("before the revocation: %d %s", rec.Code, rec.Body.String())
	}

	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = clock_timestamp() WHERE id = 'bossacc'`)

	wantError(t, e.get("/api/auth/me", withBearer(tok)), 401, "UnauthorizedError", "UNAUTHORIZED", "")
}
