package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// D03, S11: the settings routes and the company access route of rbac write one table, `settings_requests`,
// under two lock namespaces. One account that sends one key to both at the same time must get one success
// and one 409, never a 500 from the primary key.
func TestOneKeyOnASettingsRouteAndTheRbacRouteInParallelAnswers409NotAnError(t *testing.T) {
	seedSuperAdmin(t, "Seeded-Pass-1")
	h := testHandler(t, nil)

	rec := signIn(h, seededEmail, "Seeded-Pass-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body.String())
	}
	var login struct {
		Data struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil || login.Data.AccessToken == "" {
		t.Fatalf("no access token: %s", rec.Body.String())
	}
	// The target is another account. When the actor is the target, the row lock of the rbac route and the
	// foreign key lock of the settings insert can deadlock (a separate, narrower case).
	pool := dbtest.Pool(t)
	var roleID string
	if err := pool.QueryRow(t.Context(), `SELECT role_id FROM accounts WHERE email = $1`, seededEmail).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	const accountID = "5a1b2c3d-0000-4000-8000-00000000c0de"
	dbtest.SeedAccount(t, pool, accountID, "ACTIVE", roleID)

	send := func(method, path string, body map[string]any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Error(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("X-BFF-Secret", testSecret)
		req.Header.Set("Authorization", "Bearer "+login.Data.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}

	// One round is a race of two statements; many rounds make the collision certain.
	for round := range 40 {
		key := fmt.Sprintf("11111111-2222-4333-8444-%012d", round)
		var recs [2]*httptest.ResponseRecorder
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			recs[0] = send(http.MethodPost, "/api/app/settings/companies",
				map[string]any{"code": fmt.Sprintf("K%02d", round), "legal_name": "Cross Key Co", "idempotency_key": key})
		}()
		go func() {
			defer wg.Done()
			<-start
			recs[1] = send(http.MethodPut, "/api/app/rbac/accounts/"+accountID+"/companies",
				map[string]any{"company_ids": []string{}, "idempotency_key": key})
		}()
		close(start)
		wg.Wait()

		ok, conflicts := 0, 0
		for _, r := range recs {
			switch {
			case r.Code >= 200 && r.Code < 300:
				ok++
			case r.Code == http.StatusConflict && bodyOf(t, r)["code"] == "IDEMPOTENCY_KEY_REUSED":
				conflicts++
			default:
				t.Fatalf("round %d: status %d, want 2xx or 409 IDEMPOTENCY_KEY_REUSED: %s", round, r.Code, r.Body.String())
			}
		}
		if ok != 1 || conflicts != 1 {
			t.Fatalf("round %d: %d successes and %d conflicts, want 1 and 1", round, ok, conflicts)
		}
	}
}

// S11, D14: the actor is also the target account of the company access route. The rbac route holds a row
// lock on that account and the settings insert needs a foreign key share lock on it, so the two paths
// must take the locks in one order. No round answers 500 and each key has exactly one effect.
func TestOneKeyOnASettingsRouteAndTheRbacRouteForTheActorOwnAccountNeverDeadlocks(t *testing.T) {
	seedSuperAdmin(t, "Seeded-Pass-1")
	h := testHandler(t, nil)

	rec := signIn(h, seededEmail, "Seeded-Pass-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body.String())
	}
	var login struct {
		Data struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil || login.Data.AccessToken == "" {
		t.Fatalf("no access token: %s", rec.Body.String())
	}
	pool := dbtest.Pool(t)
	var ownID string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM accounts WHERE email = $1`, seededEmail).Scan(&ownID); err != nil {
		t.Fatal(err)
	}

	send := func(method, path string, body map[string]any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Error(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("X-BFF-Secret", testSecret)
		req.Header.Set("Authorization", "Bearer "+login.Data.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}

	for round := range 50 {
		key := fmt.Sprintf("22222222-3333-4444-8555-%012d", round)
		var recs [2]*httptest.ResponseRecorder
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			recs[0] = send(http.MethodPost, "/api/app/settings/companies",
				map[string]any{"code": fmt.Sprintf("D%02d", round), "legal_name": "Own Account Co", "idempotency_key": key})
		}()
		go func() {
			defer wg.Done()
			<-start
			recs[1] = send(http.MethodPut, "/api/app/rbac/accounts/"+ownID+"/companies",
				map[string]any{"company_ids": []string{}, "idempotency_key": key})
		}()
		close(start)
		wg.Wait()

		for _, r := range recs {
			if r.Code >= 500 {
				t.Fatalf("round %d: status %d, want no 5xx: %s", round, r.Code, r.Body.String())
			}
		}
		var rows int
		if err := pool.QueryRow(t.Context(),
			`SELECT count(*) FROM settings_requests WHERE account_id = $1 AND idempotency_key = $2`, ownID, key).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != 1 {
			t.Fatalf("round %d: %d stored requests for the key, want exactly 1 (statuses %d and %d)", round, rows, recs[0].Code, recs[1].Code)
		}
	}
}
