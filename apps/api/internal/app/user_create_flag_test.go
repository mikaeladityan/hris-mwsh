package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// accessTokenOf reads the access token of a login answer.
func accessTokenOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Data struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.AccessToken == "" {
		t.Fatalf("login body has no access token: %s", rec.Body.String())
	}
	return body.Data.AccessToken
}

func withToken(h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// UA-AC1, AA-AC24, UA-BR1: an administrator creates an account in the User menu with a typed password. The
// person logs in with that password (200), and every route but the allowlist answers 403 PASSWORD_CHANGE_REQUIRED.
// The change-password route (an allowlist entry) is not refused by the flag.
func TestUAAC1_AUserMenuAccountLogsInAndReachesOnlyTheChangePasswordStep(t *testing.T) {
	seedSuperAdmin(t, "Seeded-Pass-1")
	pool := dbtest.Pool(t)
	dbtest.SeedNameTidyRules(t, pool) // the create reads the tidy rules (BR71); seedSuperAdmin's reset removed the seed
	dbtest.SeedDivision(t, pool, "ua1-div", "")
	dbtest.SeedPosition(t, pool, "ua1-pos", nil, false)
	const roleID = "00000000-0000-4000-8000-0000000ca1a1" // a GUID: the create request checks role_id against the spec
	dbtest.SeedRole(t, pool, roleID, "ua1-div", "ua1-pos", nil)
	h := testHandler(t, nil)

	admin := accessTokenOf(t, signIn(h, seededEmail, "Seeded-Pass-1"))
	created := withToken(h, http.MethodPost, "/api/app/users", admin, map[string]any{
		"email": "ua1.person@example.test", "password": "Aa1!aaaa", "role_id": roleID, "first_name": "Person",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s; want 201", created.Code, created.Body.String())
	}

	login := signIn(h, "ua1.person@example.test", "Aa1!aaaa")
	if login.Code != http.StatusOK {
		t.Fatalf("login of the new account = %d %s; want 200", login.Code, login.Body.String())
	}
	token := accessTokenOf(t, login)

	var flag bool
	if err := pool.QueryRow(context.Background(), `SELECT must_change_password FROM accounts WHERE email = 'ua1.person@example.test'`).Scan(&flag); err != nil || !flag {
		t.Fatalf("flag = %v, err = %v; want true", flag, err)
	}

	refused := withToken(h, http.MethodGet, "/api/app/users", token, nil)
	if refused.Code != http.StatusForbidden || bodyOf(t, refused)["code"] != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("GET /api/app/users = %d %s; want 403 PASSWORD_CHANGE_REQUIRED", refused.Code, refused.Body.String())
	}
	// aabe-r1-r1-s2-F2: the allowlist routes answer 200, not only "not refused by the flag".
	if rec := withToken(h, http.MethodGet, "/api/app/me", token, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /api/app/me = %d %s; want 200: it is on the allowlist", rec.Code, rec.Body.String())
	}
	// The flag must not block the change itself: a valid change succeeds and clears the flag.
	changed := withToken(h, http.MethodPatch, "/api/app/me/password", token, map[string]string{
		"current_password": "Aa1!aaaa", "new_password": "NewPerson#Pw2",
	})
	if changed.Code != http.StatusOK {
		t.Fatalf("PATCH /api/app/me/password = %d %s; want 200: the flag must allow the change", changed.Code, changed.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `SELECT must_change_password FROM accounts WHERE email = 'ua1.person@example.test'`).Scan(&flag); err != nil || flag {
		t.Fatalf("flag after the change = %v, err = %v; want false", flag, err)
	}
	// After the change the person signs in with the new password, and the flag no longer refuses a route.
	again := signIn(h, "ua1.person@example.test", "NewPerson#Pw2")
	if again.Code != http.StatusOK {
		t.Fatalf("login with the new password = %d %s; want 200", again.Code, again.Body.String())
	}
	// s0-F1: the role holds no permission key, so the flag no longer stops the request and RBAC does: exactly 403
	// FORBIDDEN. A 401 or any other code would mean the new token is refused for another reason.
	rec := withToken(h, http.MethodGet, "/api/app/users", accessTokenOf(t, again), nil)
	if code := bodyOf(t, rec)["code"]; rec.Code != http.StatusForbidden || code != "FORBIDDEN" {
		t.Fatalf("GET /api/app/users after the change = %d, code %v; want 403 FORBIDDEN from RBAC (not the flag)", rec.Code, code)
	}
}
