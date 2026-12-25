package parity

import (
	"net/http"
	"strings"
	"testing"
)

// publicAnswers is the answer of each public operation (`security: []`) to a request that has the BFF
// credential and nothing else. A public operation has no bearer check, so it answers for itself. A new
// public operation in the contract fails the test until a line is added here.
var publicAnswers = map[string]struct {
	status int
	code   string
}{
	"POST /api/auth/login":   {http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
	"POST /api/auth/refresh": {http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
	"POST /api/auth/logout":  {http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
	// The redeem route has no token and no password in the probe: the validator answers before the link lookup.
	"POST /api/auth/link/redeem": {http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
}

// BR3, AC4: no operation answers without the BFF credential.
func TestEveryOperationNeedsTheBFFCredential(t *testing.T) {
	r := newRig(t)
	for _, op := range operations(t) {
		for name, secret := range map[string]string{"missing": "", "wrong": "wrong-secret"} {
			t.Run(op.String()+" "+name, func(t *testing.T) {
				rec := r.send(op.Method, op.concrete(), secret, r.userToken(true))

				body := readError(t, rec)
				if rec.Code != http.StatusUnauthorized || body.Message != "BFF credential required" {
					t.Fatalf("status = %d %+v, want 401 BFF credential required", rec.Code, body)
				}
			})
		}
	}
}

// BR1, AC4: with the credential and no bearer token, every operation answers 401 Bearer token required.
// A public operation answers for itself.
func TestEveryOperationAnswers401WithoutAToken(t *testing.T) {
	r := newRig(t)
	for _, op := range operations(t) {
		if skipsRuntimeWalk(op) {
			continue // no route yet, or the module is not mounted yet (timeOffPendingOperations, timeOffUnmountedPrefixes)
		}
		t.Run(op.String(), func(t *testing.T) {
			rec := r.send(op.Method, op.concrete(), testSecret, "")

			body := readError(t, rec)
			if op.Public {
				want, ok := publicAnswers[op.String()]
				if !ok {
					t.Fatalf("%s is public and has no line in publicAnswers (status %d %+v)", op, rec.Code, body)
				}
				if rec.Code != want.status || body.Code != want.code {
					t.Fatalf("status = %d %+v, want %d %s", rec.Code, body, want.status, want.code)
				}
				return
			}
			if rec.Code != http.StatusUnauthorized || body.Code != "UNAUTHORIZED" || body.Message != "Bearer token required" {
				t.Fatalf("status = %d %+v, want 401 UNAUTHORIZED Bearer token required", rec.Code, body)
			}
		})
	}
}

// permissionMessage is the 403 message of requirePerm (one key) and requireAnyPerm (a list) in src/middleware/permission.ts.
func permissionMessage(perms []string) string {
	if len(perms) == 1 {
		return "Permission required: " + perms[0]
	}
	return "One permission required: " + strings.Join(perms, ", ")
}

// AC1, BR1: an ACTIVE account without the key of x-permission gets 403 FORBIDDEN with the message of the
// TypeScript check. An account with only one key of the list passes the permission check; a system
// account passes too. The request has no valid input, so a pass ends in the validator or the handler,
// never in a 403 of the permission check.
func TestEveryPermissionKeyIsEnforced(t *testing.T) {
	r := newRig(t)
	checked := 0
	for _, op := range operations(t) {
		if len(op.Perms) == 0 || skipsRuntimeWalk(op) {
			continue
		}
		checked++
		t.Run(op.String(), func(t *testing.T) {
			rec := r.send(op.Method, op.concrete(), testSecret, r.userToken(false))
			body := readError(t, rec)
			if rec.Code != http.StatusForbidden || body.Code != "FORBIDDEN" || body.Message != permissionMessage(op.Perms) {
				t.Fatalf("no key: status = %d %+v, want 403 FORBIDDEN %q", rec.Code, body, permissionMessage(op.Perms))
			}

			for _, key := range op.Perms {
				keys := []string{key}
				if op.Also != "" {
					// The route chains a second RequirePerm: the first key alone answers 403 with the second key.
					rec := r.send(op.Method, op.concrete(), testSecret, r.userToken(false, key))
					body := readError(t, rec)
					if rec.Code != http.StatusForbidden || body.Message != permissionMessage([]string{op.Also}) {
						t.Errorf("with key %s only: status = %d %+v, want 403 %q", key, rec.Code, body, permissionMessage([]string{op.Also}))
					}
					keys = append(keys, op.Also)
				}
				// system-only routes refuse a plain account even with the key; see TestGuards.
				rec := r.send(op.Method, op.concrete(), testSecret, r.userToken(op.has("system-only"), keys...))
				if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
					t.Errorf("with keys %v: status = %d %s, want the permission check to pass", keys, rec.Code, rec.Body.String())
				}
			}

			if rec := r.send(op.Method, op.concrete(), testSecret, r.userToken(true)); rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
				t.Errorf("system account: status = %d %s, want the permission check to pass", rec.Code, rec.Body.String())
			}
		})
	}
	if checked < 25 {
		t.Fatalf("only %d operations with a permission key: the contract walk is broken", checked)
	}
}

// BR1: the extra guards of x-guards.
//   - system-only: an account that holds the keys but is not a system account gets 403.
//   - forbid-act-as and act-as-capability: an act-as token gets 403 ACT_AS_BLOCKED.
//
// The `origin` guard is tested in modules/auth (origin_test.go): it needs an Origin header.
// The `step-up` guard is tested in modules/me (step-up tests of the sessions routes): it needs a session row and a reauth time.
// Every step-up route also has forbid-act-as, so the act-as case above covers its order (ForbidActAs runs first).
func TestGuards(t *testing.T) {
	r := newRig(t)
	seen := map[string]int{}
	for _, op := range operations(t) {
		if skipsRuntimeWalk(op) {
			continue
		}
		for _, guard := range op.Guards {
			seen[guard]++
			t.Run(op.String()+" "+guard, func(t *testing.T) {
				switch guard {
				case "origin":
					return
				case "step-up":
					if !op.has("forbid-act-as") && !op.has("act-as-capability") {
						t.Fatalf("a step-up route must also forbid act-as: the order is ForbidActAs, then RequireRecentAuth")
					}
				case "system-only":
					rec := r.send(op.Method, op.concrete(), testSecret, r.userToken(false, op.Perms...))
					body := readError(t, rec)
					if rec.Code != http.StatusForbidden || body.Code != "FORBIDDEN" {
						t.Fatalf("status = %d %+v, want 403 FORBIDDEN", rec.Code, body)
					}
				case "forbid-act-as", "act-as-capability":
					rec := r.send(op.Method, op.concrete(), testSecret, r.actAsToken)
					body := readError(t, rec)
					if rec.Code != http.StatusForbidden || body.Code != "ACT_AS_BLOCKED" {
						t.Fatalf("status = %d %+v, want 403 ACT_AS_BLOCKED", rec.Code, body)
					}
				default:
					t.Fatalf("guard %q has no check here: add one", guard)
				}
			})
		}
	}
	for _, guard := range []string{"origin", "forbid-act-as", "act-as-capability", "system-only", "step-up"} {
		if seen[guard] == 0 {
			t.Errorf("no operation uses guard %q: the contract walk is broken", guard)
		}
	}
}
