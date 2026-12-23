package user_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const strongPassword = "Password123!"

func newUserBody(email string, roleID string) map[string]any {
	return map[string]any{"email": email, "password": strongPassword, "role_id": roleID, "first_name": "New"}
}

// ── 401 and 403 on every route (BR1) ─────────────────────────────────────────

func TestEveryRouteAnswers401And403(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	target := e.account(1, "ACTIVE", roleRegular, "Target")
	routes := []struct {
		method, path string
		body         any
		key          string
	}{
		{"GET", base, nil, "user:read"},
		{"GET", base + "/role-options", nil, "user:read"},
		{"GET", base + "/" + target, nil, "user:read"},
		{"POST", base, newUserBody("x@t.com", roleRegular), "user:create"},
		{"PATCH", base + "/" + target + "/profile", map[string]any{"first_name": "X"}, "user:update"},
		{"PATCH", base + "/" + target + "/role", map[string]any{"role_id": roleOther}, "user:update"},
		{"PATCH", base + "/" + target + "/status", map[string]any{"status": "SUSPENDED"}, "user:update"},
		{"POST", base + "/" + target + "/reset-password", map[string]any{"password": strongPassword}, "user:update"},
		{"POST", base + "/" + target + "/username", map[string]any{"username": "abc01"}, "user:update"},
		{"DELETE", base + "/" + target + "/hard", nil, "user:delete"},
		{"GET", base + "/" + target + "/act-as-grant", nil, "user:read"},
		{"PUT", base + "/" + target + "/act-as-grant", map[string]any{"division_ids": []string{divFin}}, "user:update"},
		{"DELETE", base + "/" + target + "/act-as-grant", nil, "user:update"},
	}
	for _, r := range routes {
		t.Run(r.method+" "+strings.TrimPrefix(r.path, base)+" 401", func(t *testing.T) {
			wantError(t, e.do(r.method, r.path, "", r.body), 401, "UnauthorizedError", "UNAUTHORIZED", "")
		})
		t.Run(r.method+" "+strings.TrimPrefix(r.path, base)+" 403", func(t *testing.T) {
			rec := e.do(r.method, r.path, e.noPermToken(), r.body)
			wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN", "")
			if !strings.Contains(decodeMap(t, rec)["message"].(string), r.key) && !strings.Contains(r.path, "act-as-grant") {
				t.Fatalf("message %v does not name %s", decodeMap(t, rec)["message"], r.key)
			}
		})
	}
	// A suspended account with a valid token is refused by requireActive.
	susp := e.account(2, "SUSPENDED", roleRegular, "Susp")
	wantError(t, e.do(http.MethodGet, base, e.token(susp, true, "user:read"), nil), 403, "ForbiddenError", "FORBIDDEN", "Account is not active")
	// The old path /:id/position is gone.
	wantStatus(t, e.do(http.MethodPatch, base+"/"+target+"/position", e.superToken(), map[string]any{"position_id": roleRegular}), 404)
}

// ── GET /users/:id ───────────────────────────────────────────────────────────

func TestGetUser(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Alice")
	susp := e.account(2, "SUSPENDED", roleRegular, "Sus")

	d := data(t, e.do(http.MethodGet, base+"/"+acc, e.superToken(), nil), 200)
	if d["id"] != acc || d["email"] != email(acc) || d["role"].(map[string]any)["id"] != roleRegular {
		t.Fatalf("detail = %v", d)
	}
	if d["profile"].(map[string]any)["first_name"] != "Alice" {
		t.Fatalf("profile = %v", d["profile"])
	}
	if data(t, e.do(http.MethodGet, base+"/"+susp, e.superToken(), nil), 200)["status"] != "SUSPENDED" {
		t.Fatal("a suspended account must still be readable")
	}
	wantError(t, e.do(http.MethodGet, base+"/"+missing, e.superToken(), nil), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
	wantStatus(t, e.do(http.MethodGet, base+"/not-a-uuid", e.superToken(), nil), 422)
}

// ── POST /users ──────────────────────────────────────────────────────────────

func TestCreateUser(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()

	t.Run("201 for a Role inside the actor's access, and the activity log entry", func(t *testing.T) {
		rec := e.do(http.MethodPost, base, e.actorToken(), map[string]any{
			"email": "New.One@T.com", "password": strongPassword, "role_id": roleRegular, "first_name": "  John ", "last_name": " Doe ",
		})
		d := data(t, rec, 201)
		if d["email"] != "new.one@t.com" || d["status"] != "ACTIVE" || d["is_restricted"] != false {
			t.Fatalf("created = %v", d)
		}
		profile := d["profile"].(map[string]any)
		if profile["first_name"] != "John" || profile["last_name"] != "Doe" {
			t.Fatalf("profile = %v (trim)", profile)
		}
		hash := queryOne[string](e, `SELECT password FROM accounts WHERE email = 'new.one@t.com'`)
		if ok, err := auth.VerifyPassword(hash, strongPassword); err != nil || !ok {
			t.Fatalf("stored password does not verify: %v", err)
		}
		rows := e.activityRows()
		want := email(accActor) + "|CREATE|User created: new.one@t.com (" + nameRegular + ")"
		if len(rows) != 1 || rows[0] != want {
			t.Fatalf("activity = %q, want %q", rows, want)
		}
	})
	t.Run("an empty last_name is stored as null", func(t *testing.T) {
		body := newUserBody("empty.last@t.com", roleRegular)
		body["last_name"] = "  "
		d := data(t, e.do(http.MethodPost, base, e.actorToken(), body), 201)
		if d["profile"].(map[string]any)["last_name"] != nil {
			t.Fatalf("profile = %v", d["profile"])
		}
	})
	t.Run("422 for the old position_id field, a weak password, a blank first name", func(t *testing.T) {
		old := map[string]any{"email": "old@t.com", "password": strongPassword, "position_id": roleRegular, "first_name": "X"}
		wantStatus(t, e.do(http.MethodPost, base, e.actorToken(), old), 422)
		weak := newUserBody("weak@t.com", roleRegular)
		weak["password"] = "password"
		wantStatus(t, e.do(http.MethodPost, base, e.actorToken(), weak), 422)
		blank := newUserBody("blank@t.com", roleRegular)
		blank["first_name"] = "   "
		wantStatus(t, e.do(http.MethodPost, base, e.actorToken(), blank), 422)
		if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE email IN ('old@t.com','weak@t.com','blank@t.com')`); n != 0 {
			t.Fatalf("%d accounts were created by a refused request", n)
		}
	})
	t.Run("403 delegation names the missing key", func(t *testing.T) {
		rec := e.do(http.MethodPost, base, e.actorToken(), newUserBody("rich@t.com", roleRich))
		wantStatus(t, rec, 403)
		if !strings.Contains(decodeMap(t, rec)["message"].(string), "master:user:read") {
			t.Fatalf("message = %v", decodeMap(t, rec)["message"])
		}
	})
	t.Run("403 for a system Role, also for a system actor", func(t *testing.T) {
		wantError(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("sys@t.com", roleProtected)), 403, "ForbiddenError", "FORBIDDEN", "")
	})
	t.Run("409 ROLE_DIVISION_HIDDEN for a Role in a hidden Division", func(t *testing.T) {
		wantError(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("hid@t.com", roleHidden)), 409, "ConflictError", "ROLE_DIVISION_HIDDEN", "")
	})
	t.Run("409 on a duplicate email", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("dup@t.com", roleRegular)), 201)
		wantError(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("DUP@t.com", roleRegular)), 409, "ConflictError", "CONFLICT", "Email sudah digunakan")
	})
	t.Run("404 for an unknown role_id", func(t *testing.T) {
		wantError(t, e.do(http.MethodPost, base, e.superToken(), newUserBody("norole@t.com", missing)), 404, "NotFoundError", "NOT_FOUND", "Jabatan tidak ditemukan")
	})
}

// ── PATCH /users/:id/profile ─────────────────────────────────────────────────

func TestUpdateProfile(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Before")
	path := func(id string) string { return base + "/" + id + "/profile" }

	t.Run("200 updates both names and writes the activity log", func(t *testing.T) {
		d := data(t, e.do(http.MethodPatch, path(acc), e.superToken(), map[string]any{"first_name": "After", "last_name": "Smith"}), 200)
		profile := d["profile"].(map[string]any)
		if profile["first_name"] != "After" || profile["last_name"] != "Smith" {
			t.Fatalf("profile = %v", profile)
		}
		rows := e.activityRows()
		if len(rows) != 1 || rows[0] != email(accSuper)+"|UPDATE|User profile updated: "+acc {
			t.Fatalf("activity = %q", rows)
		}
	})
	t.Run("an absent field stays; an explicit null clears last_name", func(t *testing.T) {
		d := data(t, e.do(http.MethodPatch, path(acc), e.superToken(), map[string]any{"last_name": nil}), 200)
		profile := d["profile"].(map[string]any)
		if profile["first_name"] != "After" || profile["last_name"] != nil {
			t.Fatalf("profile = %v", profile)
		}
		d = data(t, e.do(http.MethodPatch, path(acc), e.superToken(), map[string]any{"first_name": "Third"}), 200)
		if d["profile"].(map[string]any)["first_name"] != "Third" {
			t.Fatalf("profile = %v", d["profile"])
		}
	})
	t.Run("422 for an empty body and for a blank first name", func(t *testing.T) {
		rec := e.do(http.MethodPatch, path(acc), e.superToken(), map[string]any{})
		wantStatus(t, rec, 422)
		if !strings.Contains(rec.Body.String(), "Minimal satu field harus diisi") {
			t.Fatalf("body = %s", rec.Body.String())
		}
		wantStatus(t, e.do(http.MethodPatch, path(acc), e.superToken(), map[string]any{"first_name": "  "}), 422)
	})
	t.Run("403 for a protected target and for the own account", func(t *testing.T) {
		prot := e.account(2, "ACTIVE", roleProtected, "Prot")
		wantError(t, e.do(http.MethodPatch, path(prot), e.superToken(), map[string]any{"first_name": "X"}), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodPatch, path(accSuper), e.superToken(), map[string]any{"first_name": "X"}), 403, "ForbiddenError", "FORBIDDEN", "Tidak dapat mengelola akun sendiri")
	})
	t.Run("404 for an unknown id", func(t *testing.T) {
		wantError(t, e.do(http.MethodPatch, path(missing), e.superToken(), map[string]any{"first_name": "X"}), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
	})
	t.Run("an account without a profile row gets one", func(t *testing.T) {
		bare := gid(190)
		e.exec(`INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ($1, 'bare@t.com', 'x', 'ACTIVE', $2, now())`, bare, roleRegular)
		data(t, e.do(http.MethodPatch, path(bare), e.superToken(), map[string]any{"first_name": "Made"}), 200)
		if n := queryOne[int](e, `SELECT count(*)::int FROM users WHERE account_id = $1 AND first_name = 'Made'`, bare); n != 1 {
			t.Fatalf("profile rows = %d", n)
		}
	})
}

// ── PATCH /users/:id/role ────────────────────────────────────────────────────

func TestChangeRole(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	path := func(id string) string { return base + "/" + id + "/role" }
	body := func(roleID string) map[string]any { return map[string]any{"role_id": roleID} }

	t.Run("200 changes the Role, keeps the session, stamps the revocation time", func(t *testing.T) {
		acc := e.account(1, "ACTIVE", roleRegular, "A")
		e.deviceSession(acc, "fam-1")
		d := data(t, e.do(http.MethodPatch, path(acc), e.superToken(), body(roleOther)), 200)
		if d["role"].(map[string]any)["id"] != roleOther {
			t.Fatalf("role = %v", d["role"])
		}
		// SP-AC12, SP-BR12: the person stays signed in; only the access tokens end through the stamp.
		if e.liveTokens(acc) != 1 {
			t.Fatal("a Role change must keep the refresh token live")
		}
		if queryOne[int](e, `SELECT count(*)::int FROM auth_sessions WHERE account_id = $1 AND ended_at IS NULL`, acc) != 1 {
			t.Fatal("a Role change must keep the session row live (ended_at null)")
		}
		if !queryOne[bool](e, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = $1`, acc) {
			t.Fatal("sessions_revoked_at is not set (BR3)")
		}
		rows := e.activityRows()
		if len(rows) != 1 || !strings.HasPrefix(rows[0], email(accSuper)+"|UPDATE|User role changed: "+acc+" → ") {
			t.Fatalf("activity = %q", rows)
		}
	})
	t.Run("a non-system actor changes a Role inside its access", func(t *testing.T) {
		// The target Role holds only keys of the actor. The TypeScript test used a richer target (roleRich);
		// S2-F2 refuses that on purpose (delegation_test.go).
		acc := e.account(2, "ACTIVE", roleOther, "B")
		d := data(t, e.do(http.MethodPatch, path(acc), e.actorToken(), body(roleRegular)), 200)
		if d["role"].(map[string]any)["id"] != roleRegular {
			t.Fatalf("role = %v", d["role"])
		}
	})
	t.Run("403 and 409 leave the Role unchanged", func(t *testing.T) {
		acc := e.account(3, "ACTIVE", roleRegular, "C")
		rec := e.do(http.MethodPatch, path(acc), e.actorToken(), body(roleRich))
		wantStatus(t, rec, 403)
		if !strings.Contains(decodeMap(t, rec)["message"].(string), "master:user:read") {
			t.Fatalf("message = %v", decodeMap(t, rec)["message"])
		}
		wantStatus(t, e.do(http.MethodPatch, path(acc), e.superToken(), body(roleProtected)), 403)
		wantError(t, e.do(http.MethodPatch, path(accActor), e.actorToken(), body(roleRegular)), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodPatch, path(acc), e.superToken(), body(roleHidden)), 409, "ConflictError", "ROLE_DIVISION_HIDDEN", "")
		if got := queryOne[string](e, `SELECT role_id FROM accounts WHERE id = $1`, acc); got != roleRegular {
			t.Fatalf("role_id = %s, want %s", got, roleRegular)
		}
	})
	t.Run("403 for a protected target", func(t *testing.T) {
		prot := e.account(4, "ACTIVE", roleProtected, "P")
		wantStatus(t, e.do(http.MethodPatch, path(prot), e.superToken(), body(roleRegular)), 403)
	})
	t.Run("404 for an unknown target and for an unknown new role_id", func(t *testing.T) {
		acc := e.account(5, "ACTIVE", roleRegular, "D")
		wantError(t, e.do(http.MethodPatch, path(missing), e.superToken(), body(roleOther)), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
		wantError(t, e.do(http.MethodPatch, path(acc), e.superToken(), body(missing)), 404, "NotFoundError", "NOT_FOUND", "Jabatan tidak ditemukan")
	})
}

// ── PATCH /users/:id/status ──────────────────────────────────────────────────

func TestChangeStatus(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	path := func(id string) string { return base + "/" + id + "/status" }
	set := func(status string) map[string]any { return map[string]any{"status": status} }

	t.Run("200 suspends, revokes the tokens, and writes the activity log", func(t *testing.T) {
		acc := e.account(1, "ACTIVE", roleRegular, "A")
		e.refreshToken(acc, "fam-s")
		d := data(t, e.do(http.MethodPatch, path(acc), e.superToken(), set("SUSPENDED")), 200)
		if d["status"] != "SUSPENDED" || e.liveTokens(acc) != 0 {
			t.Fatalf("status = %v, live tokens = %d", d["status"], e.liveTokens(acc))
		}
		if !queryOne[bool](e, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = $1`, acc) {
			t.Fatal("sessions_revoked_at is not set (BR3)")
		}
		rows := e.activityRows()
		if len(rows) != 1 || rows[0] != email(accSuper)+"|UPDATE|User status changed: "+acc+" → SUSPENDED" {
			t.Fatalf("activity = %q", rows)
		}
	})
	t.Run("200 activates without revoking the tokens, and is idempotent", func(t *testing.T) {
		acc := e.account(2, "SUSPENDED", roleRegular, "B")
		e.refreshToken(acc, "fam-a")
		wantStatus(t, e.do(http.MethodPatch, path(acc), e.superToken(), set("ACTIVE")), 200)
		wantStatus(t, e.do(http.MethodPatch, path(acc), e.superToken(), set("ACTIVE")), 200)
		if e.liveTokens(acc) != 1 {
			t.Fatal("an unsuspend must keep the refresh tokens")
		}
		if queryOne[bool](e, `SELECT sessions_revoked_at IS NOT NULL FROM accounts WHERE id = $1`, acc) {
			t.Fatal("an unsuspend must not stamp the revocation time")
		}
	})
	t.Run("403 protected, 404 unknown, 422 invalid status", func(t *testing.T) {
		prot := e.account(3, "ACTIVE", roleProtected, "P")
		wantStatus(t, e.do(http.MethodPatch, path(prot), e.superToken(), set("SUSPENDED")), 403)
		wantError(t, e.do(http.MethodPatch, path(missing), e.superToken(), set("ACTIVE")), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
		wantStatus(t, e.do(http.MethodPatch, path(prot), e.superToken(), set("GONE")), 422)
	})
	t.Run("a well-formed non-RFC guid is 404, a malformed id is 422", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPatch, path("bbbbbbbb-0000-0000-0000-000000000099"), e.superToken(), set("SUSPENDED")), 404)
		wantStatus(t, e.do(http.MethodPatch, path("not-a-uuid"), e.superToken(), set("SUSPENDED")), 422)
	})
}

// SP-AC11, SP-BR11: given an account with 3 sessions, when an administrator suspends it, all 3 end with
// ACCOUNT_INACTIVE and each session answers 401 at once. The access tokens below are issued after the stamp, so the
// only reason for the 401 is that their family is no longer live.
func TestSPAC11_SuspendEndsEveryDeviceSession(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "A")
	other := e.account(2, "ACTIVE", roleRegular, "B")
	families := []string{"fam-a", "fam-b", "fam-c"}
	for _, family := range families {
		e.deviceSession(acc, family)
	}
	e.deviceSession(other, "fam-other")

	wantStatus(t, e.do(http.MethodPatch, base+"/"+acc+"/status", e.superToken(), map[string]any{"status": "SUSPENDED"}), 200)

	for _, family := range families {
		if got := queryOne[string](e, `SELECT end_reason FROM auth_sessions WHERE family_id = $1`, family); got != "ACCOUNT_INACTIVE" {
			t.Fatalf("session %s end_reason = %q, want ACCOUNT_INACTIVE", family, got)
		}
		tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
			Sub: acc, Role: "r", Email: email(acc), Perms: []string{rbac.UserRead, rbac.CompanyAccessAll}, Fid: family,
		}, auth.IssueOptions{IssuedAt: time.Now().Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, e.do(http.MethodGet, base, tok, nil), 401)
	}
	if queryOne[int](e, `SELECT count(*)::int FROM auth_sessions WHERE account_id = $1 AND ended_at IS NULL`, other) != 1 || e.liveTokens(other) != 1 {
		t.Fatal("the sessions of another account changed")
	}
}

// ── POST /users/:id/reset-password ───────────────────────────────────────────

func TestResetPassword(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	path := func(id string) string { return base + "/" + id + "/reset-password" }
	acc := e.account(1, "ACTIVE", roleRegular, "A")
	e.deviceSession(acc, "fam-r")

	d := data(t, e.do(http.MethodPost, path(acc), e.superToken(), map[string]any{"password": "Adm1n$etPass!"}), 200)
	if d["success"] != true || len(d) != 1 {
		t.Fatalf("data = %v, want only success:true (no password echoed back)", d)
	}
	if e.liveTokens(acc) != 0 {
		t.Fatal("refresh tokens stay live after a password reset")
	}
	// SP-BR11: the session row ends with ADMIN_RESET in the same transaction.
	if got := queryOne[string](e, `SELECT end_reason FROM auth_sessions WHERE family_id = 'fam-r'`); got != "ADMIN_RESET" {
		t.Fatalf("end_reason = %q, want ADMIN_RESET", got)
	}
	hash := queryOne[string](e, `SELECT password FROM accounts WHERE id = $1`, acc)
	if hash == "x" {
		t.Fatal("the password did not change")
	}
	if ok, err := auth.VerifyPassword(hash, "Adm1n$etPass!"); err != nil || !ok {
		t.Fatalf("the stored password is not the admin-supplied one: %v", err)
	}
	rows := e.activityRows()
	if len(rows) != 1 || rows[0] != email(accSuper)+"|UPDATE|User password reset: "+acc {
		t.Fatalf("activity = %q", rows)
	}
	if strings.Contains(strings.Join(rows, " "), "Adm1n") {
		t.Fatal("the activity log holds the password")
	}
	prot := e.account(2, "ACTIVE", roleProtected, "P")
	wantStatus(t, e.do(http.MethodPost, path(prot), e.superToken(), map[string]any{"password": "Adm1n$etPass!"}), 403)
	wantStatus(t, e.do(http.MethodPost, path(missing), e.superToken(), map[string]any{"password": "Adm1n$etPass!"}), 404)
	wantStatus(t, e.do(http.MethodPost, path(acc), e.superToken(), map[string]any{"password": "weak"}), 422)
	// The four character rules: each missing class is one issue (the OpenAPI schema checks the length only).
	rec := e.do(http.MethodPost, path(acc), e.superToken(), map[string]any{"password": "alllowercase"})
	wantStatus(t, rec, 422)
	if got := len(decodeMap(t, rec)["details"].([]any)); got != 3 {
		t.Fatalf("issues = %d, want 3 (upper-case, digit, special): %s", got, rec.Body.String())
	}
}

// ── DELETE /users/:id/hard ───────────────────────────────────────────────────

func TestHardDelete(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	path := func(id string) string { return base + "/" + id + "/hard" }

	t.Run("200 deletes a suspended user and cascades the profile and the signatures", func(t *testing.T) {
		acc := e.account(1, "SUSPENDED", roleRegular, "A")
		e.exec(`INSERT INTO user_signatures (id, user_id, file_key) SELECT gen_random_uuid()::text, id, 'signatures/x/old.webp' FROM users WHERE account_id = $1`, acc)
		d := data(t, e.do(http.MethodDelete, path(acc), e.superToken(), nil), 200)
		if d["message"] != "User permanently deleted" {
			t.Fatalf("data = %v", d)
		}
		if n := queryOne[int](e, `SELECT (SELECT count(*) FROM accounts WHERE id = $1) + (SELECT count(*) FROM users WHERE account_id = $1) + (SELECT count(*) FROM user_signatures)::int`, acc); n != 0 {
			t.Fatalf("%d rows left", n)
		}
		rows := e.activityRows()
		if len(rows) != 1 || rows[0] != email(accSuper)+"|CLEAN|User hard-deleted: "+acc {
			t.Fatalf("activity = %q", rows)
		}
	})
	t.Run("409 for a live user, 403 protected, 404 unknown, 403 own account", func(t *testing.T) {
		live := e.account(2, "ACTIVE", roleRegular, "B")
		wantError(t, e.do(http.MethodDelete, path(live), e.superToken(), nil), 409, "ConflictError", "CONFLICT", "User harus di-suspend terlebih dahulu")
		prot := e.account(3, "SUSPENDED", roleProtected, "P")
		wantStatus(t, e.do(http.MethodDelete, path(prot), e.superToken(), nil), 403)
		wantError(t, e.do(http.MethodDelete, path(missing), e.superToken(), nil), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
		wantError(t, e.do(http.MethodDelete, path(accSuper), e.superToken(), nil), 403, "ForbiddenError", "FORBIDDEN", "Tidak dapat mengelola akun sendiri")
		if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id IN ($1, $2)`, live, prot); n != 2 {
			t.Fatalf("a refused delete removed rows: %d left", n)
		}
	})
	// Attendance plan T9 (L290): the RESTRICT keys of the attendance tables block the delete. The foreign key
	// violation (23503) answers 409 ACCOUNT_HAS_HISTORY (plan N11), not a 500, and nothing is deleted.
	t.Run("409 ACCOUNT_HAS_HISTORY when the account has an attendance device", func(t *testing.T) {
		acc := e.account(4, "SUSPENDED", roleRegular, "Dev")
		e.exec(`INSERT INTO attendance_devices (account_id, device_hash) VALUES ($1, decode(repeat('ab', 32), 'hex'))`, acc)
		before := len(e.activityRows())
		wantError(t, e.do(http.MethodDelete, path(acc), e.superToken(), nil), 409, "ConflictError", "ACCOUNT_HAS_HISTORY", "")
		if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id = $1`, acc); n != 1 {
			t.Fatalf("the account was deleted despite its attendance rows: %d", n)
		}
		if rows := e.activityRows(); len(rows) != before {
			t.Fatalf("a refused delete left an activity row: %q", rows)
		}
	})
}

// ── #133: the protected-Role check holds under RBAC_GRANT ────────────────────

// A holder transaction takes the RBAC_GRANT lock and moves the target to a protected Role. The call
// reads the committed, unprotected Role, passes its pre-check, waits on the lock, reads again, and refuses.
func TestProtectedRoleIsRecheckedUnderTheGrantLock(t *testing.T) {
	const waitFor = 300 * time.Millisecond
	cases := []struct {
		name, method, suffix string
		status               string
		body                 any
		unchanged            string
	}{
		{"changeStatus", http.MethodPatch, "/status", "ACTIVE", map[string]any{"status": "SUSPENDED"}, `SELECT status::text FROM accounts WHERE id = $1`},
		{"resetPassword", http.MethodPost, "/reset-password", "ACTIVE", map[string]any{"password": "Adm1n$etPass!"}, `SELECT password FROM accounts WHERE id = $1`},
		{"hardDelete", http.MethodDelete, "/hard", "SUSPENDED", nil, `SELECT status::text FROM accounts WHERE id = $1`},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.seedWorld()
			acc := e.account(i+1, c.status, roleRegular, "Race")
			before := queryOne[string](e, c.unchanged, acc)

			ctx := context.Background()
			tx, err := e.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7301003::bigint)`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `UPDATE accounts SET role_id = $1 WHERE id = $2`, roleProtected, acc); err != nil {
				t.Fatal(err)
			}
			done := make(chan int, 1)
			go func() { done <- e.do(c.method, base+"/"+acc+c.suffix, e.superToken(), c.body).Code }()
			select {
			case code := <-done:
				_ = tx.Rollback(ctx)
				t.Fatalf("the call answered %d while the lock was held", code)
			case <-time.After(waitFor):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if code := <-done; code != 403 {
				t.Fatalf("status = %d, want 403 for a target that became protected", code)
			}
			if after := queryOne[string](e, c.unchanged, acc); after != before {
				t.Fatalf("the row changed: %q → %q", before, after)
			}
		})
	}
}
