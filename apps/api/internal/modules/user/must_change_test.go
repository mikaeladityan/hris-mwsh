package user_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// UA-AC1, UA-BR1, AA-AC24: the User-menu create keeps the typed password and sets the flag "must change password".
// The new account is ACTIVE, so its 30-day period starts. With the flag, the real guard answers 403
// PASSWORD_CHANGE_REQUIRED on a route that is not on the allowlist.
func TestUAAC1_CreateSetsTheFlagAndTheNewAccountReachesOnlyTheAllowlist(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()

	d := data(t, e.do(http.MethodPost, base, e.actorToken(), newUserBody("flagged@t.com", roleRegular)), 201)
	id := d["id"].(string)

	if !queryOne[bool](e, `SELECT must_change_password FROM accounts WHERE id = $1`, id) {
		t.Fatal("the new account has no must_change_password flag")
	}
	if !queryOne[bool](e, `SELECT default_password_since IS NOT NULL FROM accounts WHERE id = $1`, id) {
		t.Fatal("the password period did not start for an ACTIVE flagged account (BR37)")
	}

	// s22-F1: the login of the new account works with the typed password. The user module cannot import the auth module
	// (A04), so the test applies the two checks of the login to the stored row: an ACTIVE status and an argon2id hash of
	// the typed password. A create that stores another password, or none, fails here while the 403 checks below pass.
	stored := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, id)
	if ok, err := auth.VerifyPassword(stored, strongPassword); err != nil || !ok {
		t.Fatalf("the typed password does not verify against the stored hash (%v, %v)", ok, err)
	}
	if status := queryOne[string](e, `SELECT status::text FROM accounts WHERE id = $1`, id); status != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", status)
	}

	// A token of the new account, with the permission that the route needs: only the flag stops the request.
	token := e.token(id, false, "user:read")
	wantError(t, e.do(http.MethodGet, base, token, nil), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED", "")
	wantError(t, e.do(http.MethodGet, base+"/"+id, token, nil), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED", "")
}

// UA-AC7 (status part), UA-BR1: an account that the deadline job locked (SUSPENDED with the mark) comes back with
// the User-menu status change to ACTIVE. The mark clears and a new period starts. The flag stays. Without the call
// to the shared Reactivate, the status would stay SUSPENDED.
func TestUAAC7_StatusActiveReactivatesAnAccountLockedByTheDeadline(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "SUSPENDED", roleRegular, "Locked")
	e.exec(`UPDATE accounts SET must_change_password = true, default_password_since = NULL, locked_for_default_password_at = now() WHERE id = $1`, acc)
	e.refreshToken(acc, "fam-locked")

	d := data(t, e.do(http.MethodPatch, base+"/"+acc+"/status", e.superToken(), map[string]any{"status": "ACTIVE"}), 200)

	if d["status"] != "ACTIVE" {
		t.Fatalf("status = %v, want ACTIVE", d["status"])
	}
	if queryOne[bool](e, `SELECT locked_for_default_password_at IS NOT NULL FROM accounts WHERE id = $1`, acc) {
		t.Fatal("the deadline mark was not cleared")
	}
	if !queryOne[bool](e, `SELECT default_password_since IS NOT NULL FROM accounts WHERE id = $1`, acc) {
		t.Fatal("the period did not restart")
	}
	if !queryOne[bool](e, `SELECT must_change_password FROM accounts WHERE id = $1`, acc) {
		t.Fatal("the flag was cleared; only a password change may clear it")
	}
	rows := e.activityRows()
	if len(rows) != 1 || rows[0] != email(accSuper)+"|UPDATE|User status changed: "+acc+" → ACTIVE" {
		t.Fatalf("activity = %q", rows)
	}
}

// A repeated ACTIVE on a flagged account keeps its period, and an unmarked SUSPENDED account activates as before.
func TestUAAC7_StatusActiveKeepsARunningPeriodAndActivatesAnUnmarkedAccount(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	running := e.account(2, "ACTIVE", roleRegular, "Running")
	e.exec(`UPDATE accounts SET must_change_password = true, default_password_since = now() - interval '10 days' WHERE id = $1`, running)
	before := queryOne[string](e, `SELECT default_password_since::text FROM accounts WHERE id = $1`, running)

	wantStatus(t, e.do(http.MethodPatch, base+"/"+running+"/status", e.superToken(), map[string]any{"status": "ACTIVE"}), 200)

	if after := queryOne[string](e, `SELECT default_password_since::text FROM accounts WHERE id = $1`, running); after != before {
		t.Fatalf("a repeated ACTIVE moved the period from %s to %s", before, after)
	}

	plain := e.account(3, "SUSPENDED", roleRegular, "Plain")
	d := data(t, e.do(http.MethodPatch, base+"/"+plain+"/status", e.superToken(), map[string]any{"status": "ACTIVE"}), 200)
	if d["status"] != "ACTIVE" {
		t.Fatalf("status = %v, want ACTIVE", d["status"])
	}
}
