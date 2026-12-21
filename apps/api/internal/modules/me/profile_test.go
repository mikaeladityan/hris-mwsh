package me

import (
	"net/http"
	"strings"
	"testing"
)

// Ported from src/test/me/me.route.test.ts and me.service.test.ts (getProfile, updateProfile).
// S01, S05: /me has no requirePerm; every query reads the rows of the token account.

func TestGetProfileReturnsTheFullProfile(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET last_name = 'User', phone = '08111', whatsapp = '08222' WHERE account_id = 'a1'`)

	rec := e.as(e.token("a1"), http.MethodGet, "/api/app/me", nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	account := get[map[string]any](t, data, "account")
	if account["id"] != "a1" || account["email"] != "a1@example.test" || account["status"] != "ACTIVE" {
		t.Fatalf("account = %v", account)
	}
	if _, ok := account["created_at"].(string); !ok {
		t.Fatalf("created_at = %v, want an ISO string", account["created_at"])
	}
	role := get[map[string]any](t, account, "role")
	wantRole := map[string]any{
		"slug":     "staffrole",
		"name":     "unit · staff",
		"division": map[string]any{"name": "unit", "slug": "unit"},
		"position": map[string]any{"name": "staff", "slug": "staff"},
	}
	if !equalJSON(role, wantRole) {
		t.Fatalf("role = %v, want %v", role, wantRole)
	}
	profile := get[map[string]any](t, data, "profile")
	wantProfile := map[string]any{"first_name": "First a1", "last_name": "User", "photo": nil, "phone": "08111", "whatsapp": "08222"}
	if !equalJSON(profile, wantProfile) {
		t.Fatalf("profile = %v, want %v", profile, wantProfile)
	}
}

func TestGetProfileSignsThePhotoKeyWithTheConfiguredTTL(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/key.webp' WHERE account_id = 'a1'`)

	rec := e.as(e.token("a1"), http.MethodGet, "/api/app/me", nil)

	wantStatus(t, rec, 200)
	photo := get[string](t, get[map[string]any](t, objectOf(t, rec), "profile"), "photo")
	if photo != "https://cdn.example.com/accounts/a1/key.webp?ttl=3600" {
		t.Fatalf("photo = %q", photo)
	}
}

func TestGetProfileRefusesAPresignFailureWith502(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/key.webp' WHERE account_id = 'a1'`)
	e.store.presignErr = errBoom

	wantError(t, e.as(e.token("a1"), http.MethodGet, "/api/app/me", nil), 502, "StorageError", "S3_PRESIGN_ERROR")
}

func TestGetProfileNeedsATokenAndAnActiveAccount(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.accountWith("s1", "SUSPENDED", "staffrole")

	wantError(t, e.do(http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "")
	wantError(t, e.as(e.token("s1"), http.MethodGet, "/api/app/me", nil), 403, "ForbiddenError", "")
}

func TestGetProfileOfAnAccountWithoutAProfileRowIs401(t *testing.T) {
	e := newEnv(t)
	e.accountNoProfile("np")

	wantError(t, e.as(e.token("np"), http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "")
}

func TestGetProfileReadsOnlyTheRowsOfTheTokenAccount(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")

	data := objectOf(t, e.as(e.token("b1"), http.MethodGet, "/api/app/me", nil))

	if get[map[string]any](t, data, "account")["id"] != "b1" || get[map[string]any](t, data, "profile")["first_name"] != "First b1" {
		t.Fatalf("data = %v, want the profile of b1", data)
	}
}

func TestUpdateProfileChangesOnlyTheNamedFields(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET last_name = 'Old', phone = '0811' WHERE account_id = 'a1'`)
	tok := e.token("a1")

	rec := e.as(tok, http.MethodPatch, "/api/app/me", map[string]any{"first_name": "Updated"})

	wantStatus(t, rec, 200)
	profile := get[map[string]any](t, objectOf(t, rec), "profile")
	if profile["first_name"] != "Updated" || profile["last_name"] != "Old" || profile["phone"] != "0811" {
		t.Fatalf("an absent field changed: %v", profile)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Updated profile")
}

func TestUpdateProfileClearsANullableFieldWithNull(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET last_name = 'Old', phone = '0811', whatsapp = '0822' WHERE account_id = 'a1'`)

	rec := e.as(e.token("a1"), http.MethodPatch, "/api/app/me", map[string]any{"last_name": nil, "phone": nil})

	wantStatus(t, rec, 200)
	profile := get[map[string]any](t, objectOf(t, rec), "profile")
	if profile["last_name"] != nil || profile["phone"] != nil || profile["whatsapp"] != "0822" {
		t.Fatalf("profile = %v, want last_name and phone cleared, whatsapp kept", profile)
	}
}

func TestUpdateProfileRefusesABadBodyWith422AndLogsNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")

	for _, body := range []map[string]any{
		{"first_name": ""},
		{"first_name": strings.Repeat("x", 101)},
		{"phone": strings.Repeat("1", 21)},
	} {
		wantError(t, e.as(tok, http.MethodPatch, "/api/app/me", body), 422, "ValidationError", "VALIDATION_ERROR")
	}
	if got := e.activities(); len(got) != 0 {
		t.Fatalf("activity log = %+v, want none", got)
	}
}

func TestUpdateProfileNeedsAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.do(http.MethodPatch, "/api/app/me", map[string]any{"first_name": "X"}), 401, "UnauthorizedError", "")
}
