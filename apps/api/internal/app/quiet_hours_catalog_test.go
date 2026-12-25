package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

const quietHoursKey = "notification.quiet_hours"

// AC86, BR2, BR10: the first sync seeds the initial version (`enabled` false). A maker with `settings:manage`
// and `company:access:all` saves a valid window: the initial version ends at the new start date, the new version
// is scheduled, one history row exists for the save, and no pending change exists (the key is not sensitive).
func TestAMakerSavesAQuietHoursVersionThroughTheRealCatalog(t *testing.T) { // AC86
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	// The history table refuses DELETE by trigger (BR20) but not TRUNCATE. No other test of this package reads
	// these two tables, so the test empties them before and after.
	clear := func() {
		t.Helper()
		for _, stmt := range []string{`TRUNCATE settings_history`, `DELETE FROM settings_requests`} {
			if _, err := pool.Exec(context.Background(), stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	clear()
	t.Cleanup(clear)
	perms := []string{"settings:manage", "company:access:all"}
	dbtest.ResetAccessData(t, pool)
	// The account id is a GUID: the response holds it in `created_by.id`, and the spec requires that form.
	// This is `SeedBase` with a GUID account instead of "acc".
	const makerID = "44444444-4444-4444-8444-444444444444"
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedRole(t, pool, "role", "div", "pos", perms)
	dbtest.SeedAccount(t, pool, makerID, "ACTIVE", "role")
	dbtest.SeedRefreshToken(t, pool, "rt-maker", makerID, "famaker", time.Hour, false)
	// The sync runs after the account seed: `ResetAccessData` truncates `accounts` with CASCADE, which empties the
	// settings tables that point at an account. A sync before it would lose the first value.
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := tokens.EncryptAccess(
		auth.AccessClaims{Sub: makerID, Role: "r", Perms: perms, Email: makerID + "@example.test", Fid: "famaker"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	h := testHandler(t, nil)
	start := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	body := `{"scope_level":"global","scope_id":null,"value":{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"},` +
		`"effective_from":"` + start + `","reason":"Jam tenang malam hari","idempotency_key":"33333333-3333-4333-8333-333333333333"}`
	req := httptest.NewRequest(http.MethodPost, "/api/app/settings/parameters/"+quietHoursKey+"/versions", strings.NewReader(body))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Data.Status != "scheduled" {
		t.Fatalf("response status = %q (%v), want scheduled: %s", out.Data.Status, err, rec.Body.String())
	}
	var initialEnabled bool
	var initialTo time.Time
	err = pool.QueryRow(context.Background(),
		`SELECT (value->>'enabled')::boolean, effective_to FROM settings_parameter_versions
		 WHERE parameter_key = $1 AND effective_from = $2`, quietHoursKey, catalogToday).Scan(&initialEnabled, &initialTo)
	if err != nil {
		t.Fatalf("the initial version: %v", err)
	}
	if initialEnabled || initialTo.Format("2006-01-02") != start {
		t.Fatalf("initial version: enabled %v, effective_to %s; want false and %s (Settings BR10)", initialEnabled, initialTo.Format("2006-01-02"), start)
	}
	var newEnabled bool
	err = pool.QueryRow(context.Background(),
		`SELECT (value->>'enabled')::boolean FROM settings_parameter_versions
		 WHERE parameter_key = $1 AND effective_from = $2 AND cancelled_at IS NULL`, quietHoursKey, start).Scan(&newEnabled)
	if err != nil || !newEnabled {
		t.Fatalf("the new version: enabled %v (%v), want true", newEnabled, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_history WHERE target_key = $1`, quietHoursKey); n != 1 {
		t.Fatalf("history rows = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_changes WHERE target_key = $1`, quietHoursKey); n != 0 {
		t.Fatalf("pending changes = %d, want 0 (the key is not sensitive)", n)
	}
}
