package user_test

import (
	"net/http"
	"strings"
	"testing"
)

// S2-F2 (user decision 2026-12-21, differs from the TypeScript API on purpose): a non-system actor
// manages an account only when the actor holds every key of the account Role. Before this rule a
// plain `user:update` holder reset the password of a richer account and signed in as it.
// accActor holds user:read, user:create, user:update, activity_log:read. roleRich adds master:user:read.

func TestNonSystemActorCannotManageAnAccountWithKeysItLacks(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	rich := e.account(1, "ACTIVE", roleRich, "Rich")
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"profile", http.MethodPatch, base + "/" + rich + "/profile", map[string]any{"first_name": "X"}},
		{"role", http.MethodPatch, base + "/" + rich + "/role", map[string]any{"role_id": roleRegular}},
		{"status", http.MethodPatch, base + "/" + rich + "/status", map[string]any{"status": "SUSPENDED"}},
		{"reset-password", http.MethodPost, base + "/" + rich + "/reset-password", map[string]any{"password": strongPassword}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := e.do(c.method, c.path, e.actorToken(), c.body)
			wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN", "")
			if msg, _ := decodeMap(t, rec)["message"].(string); !strings.Contains(msg, "master:user:read") {
				t.Fatalf("message = %q, want the missing key named", msg)
			}
		})
	}
	if got := queryOne[string](e, `SELECT status::text FROM accounts WHERE id = $1`, rich); got != "ACTIVE" {
		t.Fatalf("status = %q, nothing may change", got)
	}
	if got := queryOne[string](e, `SELECT role_id FROM accounts WHERE id = $1`, rich); got != roleRich {
		t.Fatalf("role = %q, nothing may change", got)
	}
	if got := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, rich); got != "x" {
		t.Fatalf("the password changed")
	}
	if got := queryOne[string](e, `SELECT first_name FROM users WHERE account_id = $1`, rich); got != "Rich" {
		t.Fatalf("first_name = %q, nothing may change", got)
	}
	if n := e.liveTokens(rich); n != 0 {
		t.Fatalf("live tokens = %d", n)
	}
}

// The rule is a subset test: an account whose keys the actor holds stays manageable, and a system actor is free.
func TestNonSystemActorManagesAnAccountWhoseKeysItHolds(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	same := e.account(1, "ACTIVE", roleRegular, "Same") // activity_log:read only

	wantStatus(t, e.do(http.MethodPatch, base+"/"+same+"/profile", e.actorToken(), map[string]any{"first_name": "A"}), 200)
	wantStatus(t, e.do(http.MethodPatch, base+"/"+same+"/status", e.actorToken(), map[string]any{"status": "SUSPENDED"}), 200)
	wantStatus(t, e.do(http.MethodPost, base+"/"+same+"/reset-password", e.actorToken(), map[string]any{"password": strongPassword}), 200)
	wantStatus(t, e.do(http.MethodPatch, base+"/"+same+"/role", e.actorToken(), map[string]any{"role_id": roleRegular}), 200)
}

func TestSystemActorManagesAnAccountWithAnyKeys(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	rich := e.account(1, "ACTIVE", roleRich, "Rich")

	wantStatus(t, e.do(http.MethodPost, base+"/"+rich+"/reset-password", e.superToken(), map[string]any{"password": strongPassword}), 200)
}
