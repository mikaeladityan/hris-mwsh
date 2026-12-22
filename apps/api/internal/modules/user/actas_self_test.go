package user_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// S2-F1: in an act-as session the token subject is the target account, so a check "the target of this
// write is not the actor" compared with the target, not with the real actor. These tests start a real
// session: accReal (a lower-rank, non-system account) acts as accActor, then writes to accReal.

var (
	posTop  = gid(13)
	roleTop = gid(29)
	accReal = gid(34)
)

// actAsWorld seeds accReal with a grant over divActor, and returns the act-as token of its session on accActor.
func (e *env) actAsWorld() string {
	e.t.Helper()
	e.seedWorld()
	rank := 1
	dbtest.SeedPosition(e.t, e.pool, posTop, &rank, false)
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1::text, $1::text, $2, $3, ARRAY['company:access:all']::text[], now())`, roleTop, divFin, posTop)
	dbtest.SeedAccount(e.t, e.pool, accReal, "ACTIVE", roleTop)
	e.profile(accReal, "Real", "Actor")
	dbtest.SeedActAsGrant(e.t, e.pool, accReal, divActor)
	// accActor holds every key the five routes need.
	e.exec(`UPDATE roles SET permissions = $2::text[] WHERE id = $1`, roleActor,
		[]string{rbac.UserRead, rbac.UserCreate, rbac.UserUpdate, rbac.UserDelete, rbac.ActivityLogRead, rbac.CompanyAccessAll})

	session, _, err := rbac.NewActAsStore(dbtest.Redis(e.t, redisSlot)).Start(context.Background(), accReal, accActor, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: accActor, Role: "r", Email: email(accActor),
		Act: &auth.ActClaim{Sub: accReal, Email: email(accReal), SID: session.SID},
	}, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func TestActAsTokenCannotManageTheRealActorAccount(t *testing.T) {
	e := newEnv(t)
	tok := e.actAsWorld()
	own := base + "/" + accReal
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"profile", http.MethodPatch, own + "/profile", map[string]any{"first_name": "X"}},
		{"role", http.MethodPatch, own + "/role", map[string]any{"role_id": roleRegular}},
		{"status", http.MethodPatch, own + "/status", map[string]any{"status": "SUSPENDED"}},
		{"reset-password", http.MethodPost, own + "/reset-password", map[string]any{"password": strongPassword}},
		{"hard delete", http.MethodDelete, own + "/hard", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, e.do(c.method, c.path, tok, c.body), 403, "ForbiddenError", "FORBIDDEN", "Tidak dapat mengelola akun sendiri")
		})
	}
	if got := queryOne[string](e, `SELECT role_id FROM accounts WHERE id = $1`, accReal); got != roleTop {
		t.Fatalf("the real actor Role = %q, nothing may change", got)
	}
	if got := queryOne[string](e, `SELECT status::text FROM accounts WHERE id = $1`, accReal); got != "ACTIVE" {
		t.Fatalf("the real actor status = %q, nothing may change", got)
	}
}

// The act-as token still manages other accounts as the target does: the new check is only the real actor.
func TestActAsTokenStillManagesAnotherAccount(t *testing.T) {
	e := newEnv(t)
	tok := e.actAsWorld()
	other := e.account(1, "ACTIVE", roleRegular, "Other")

	wantStatus(t, e.do(http.MethodPatch, base+"/"+other+"/profile", tok, map[string]any{"first_name": "Changed"}), 200)
}
