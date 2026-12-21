package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

const seededEmail = "superadmin@hris.local"

func signIn(h http.Handler, email, password string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func seedSuperAdmin(t *testing.T, password string) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	opts := seed.Options{Target: "app", Email: seededEmail, Password: password}
	var out bytes.Buffer
	if err := seed.Run(ctx, pool, &out, opts); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

// AC10, BR9: the Super Admin that the seed program creates signs in on the real handler of cmd/api.
// A wrong password fails.
func TestSeededSuperAdminSignsIn(t *testing.T) {
	seedSuperAdmin(t, "Seeded-Pass-1")
	h := testHandler(t, nil)

	ok := signIn(h, seededEmail, "Seeded-Pass-1")
	if ok.Code != http.StatusOK {
		t.Fatalf("sign-in with the seeded password = %d %s; want 200", ok.Code, ok.Body.String())
	}
	var body struct {
		Data struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ok.Body.Bytes(), &body); err != nil || body.Data.AccessToken == "" {
		t.Fatalf("sign-in body has no access token: %s", ok.Body.String())
	}

	bad := signIn(h, seededEmail, "Wrong-Pass-9")
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("sign-in with a wrong password = %d %s; want 401", bad.Code, bad.Body.String())
	}
}

// AC10: the hash that the current TypeScript API wrote (Bun.password argon2id) signs in on the Go API
// through the same seeded account. The fixture is the one of platform/auth.
func TestSeededSuperAdminWithAHashFromTheCurrentAPISignsIn(t *testing.T) {
	seedSuperAdmin(t, "Seeded-Pass-1")
	raw, err := os.ReadFile("../platform/auth/testdata/current-api.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Password, Hash string }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fixture.Hash, "$argon2id$") {
		t.Fatalf("fixture hash %q is not argon2id", fixture.Hash)
	}
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(context.Background(), `UPDATE accounts SET password = $1 WHERE email = $2`, fixture.Hash, seededEmail); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t, nil)

	if rec := signIn(h, seededEmail, fixture.Password); rec.Code != http.StatusOK {
		t.Fatalf("sign-in with the TypeScript hash = %d %s; want 200", rec.Code, rec.Body.String())
	}
	if rec := signIn(h, seededEmail, fixture.Password+"x"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sign-in with a wrong password = %d; want 401", rec.Code)
	}
}
