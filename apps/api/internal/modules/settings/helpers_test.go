package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 13

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const missingID = "11111111-1111-4111-8111-111111111111"

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "settingsmodule"))
}

// env is one test setup: a clean database, the module on a test mux, and the Guard.
type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
	tokens  *auth.Tokens
	actAs   *platformrbac.ActAsStore
	seq     *atomic.Int64
	roleID  string
	// deps is what the module got; a job test builds the workers from it.
	deps deps.Deps
}

// newEnv resets the access tables and the master data this package writes, then mounts the module as
// cmd/api does (chain order of internal/modules/doc.go). The clock is the real one.
func newEnv(t *testing.T) *env { return newEnvAt(t, time.Now) }

// newEnvAt is newEnv with a fixed clock for the service (AC14, AC15, AC17).
func newEnvAt(t *testing.T, now func() time.Time) *env {
	t.Helper()
	return newEnvConfig(t, now, config.Config{})
}

// newEnvConfig is newEnvAt with a Config for the module (the approval limiter numbers, AB9).
func newEnvConfig(t *testing.T, now func() time.Time, cfg config.Config) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	// The package shares one database clone. The versions, locations, companies, and items of earlier
	// tests go first (foreign keys RESTRICT), then the fixture catalog rows. The history table refuses
	// DELETE by trigger (BR20) but not TRUNCATE, so the reset empties it that way.
	for _, sql := range []string{
		`TRUNCATE settings_history`,
		`DELETE FROM settings_parameter_versions`,
		// The access reset above already emptied settings_changes (it references accounts), so the
		// workflow and template versions of earlier tests can go. Each test seeds its own.
		`DELETE FROM workflow_versions`,
		`DELETE FROM template_versions`,
		// The template database holds the templates of the production catalog sync (announcement). A test
		// counts only its own fixtures, so the catalog templates go too.
		`DELETE FROM templates`,
		`DELETE FROM locations`,
		`DELETE FROM companies`,
		`DELETE FROM reference_list_items`,
		`DELETE FROM settings_parameters WHERE key LIKE 'test.%'`,
		`TRUNCATE logging_activities`,
	} {
		mustExec(t, pool, sql)
	}

	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	redis := dbtest.Redis(t, redisSlot)
	actAs := platformrbac.NewActAsStore(redis)
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tk, ActAs: actAs})
	mux := httpx.NewRouter()
	// The insert-only client is the one of cmd/api: a submit commits its escalation job with the change (J02).
	insertClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	d := deps.Deps{
		Pool: pool, Redis: redis, Config: cfg, Tokens: tk, Guard: guard, Validate: validate, Jobs: insertClient,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: now,
		// The registry carries the Check hook of a fixture key (service_version_check_test.go).
		Catalog: checkCatalog(),
	}
	settings.Register(mux, d)
	e := &env{t: t, pool: pool, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk, actAs: actAs, seq: new(atomic.Int64), deps: d}

	division := queryString(t, pool, `INSERT INTO divisions (id, name, slug, updated_at)
		VALUES (gen_random_uuid()::text, 'Test Division', 'test-division', now()) RETURNING id`)
	position := queryString(t, pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, 'Test Position', 'test-position', NULL, true, now()) RETURNING id`)
	e.roleID = queryString(t, pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'test-role', $1, $2, '{}'::text[], now()) RETURNING id`, division, position)
	return e
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func queryString(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func queryInt(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

// actor is an account with a token. Its claims carry perms and IsSystem false, so a missing key is a real 403.
type actor struct {
	ID    string
	Email string
	Token string
}

// staff inserts an active account and returns it with a token whose claims carry perms.
func (e *env) staff(perms ...string) actor {
	e.t.Helper()
	n := e.seq.Add(1)
	email := "staff" + strconv.FormatInt(n, 10) + "@test.local"
	id := queryString(e.t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'x', 'ACTIVE'::"STATUS", $2, now()) RETURNING id`, email, e.roleID)
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'Staff', now())`, id)
	// refresh_tokens.family_id is varchar(32): the account UUID without dashes fits exactly.
	family := strings.ReplaceAll(id, "-", "")
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+id, id, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: id, Role: "r", Perms: perms, IsSystem: false, Email: email, Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return actor{ID: id, Email: email, Token: tok}
}

// roleStaff is staff on its own non-system Position and Role. The Role holds exactly perms, so the company scope that
// the database gives the account follows perms and the access list. The shared test Role belongs to a system Position
// and so gives every account the all-companies scope.
func (e *env) roleStaff(perms ...string) actor {
	e.t.Helper()
	n := strconv.FormatInt(e.seq.Add(1), 10)
	division := queryString(e.t, e.pool, `SELECT division_id FROM roles WHERE id = $1`, e.roleID)
	position := queryString(e.t, e.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, 'Scoped Position '||$1, 'scoped-position-'||$1, 1000, false, now()) RETURNING id`, n)
	role := queryString(e.t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'scoped-role-'||$1, $2, $3, $4::text[], now()) RETURNING id`, n, division, position, perms)
	a := e.staff(perms...)
	mustExec(e.t, e.pool, `UPDATE accounts SET role_id = $1 WHERE id = $2`, role, a.ID)
	return a
}

// grantCompanies puts the companies on the access list of the account.
func (e *env) grantCompanies(accountID string, companyIDs ...string) {
	e.t.Helper()
	for _, id := range companyIDs {
		mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, id)
	}
}

// company inserts a company and returns its id.
func (e *env) company(code, name string, active bool) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO companies (code, legal_name, active, updated_at)
		VALUES ($1, $2, $3, now()) RETURNING id`, code, name, active)
}

// item inserts a reference list item and returns its id.
func (e *env) item(kind, code, name string, active bool) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ($1, $2, $3, $4, now()) RETURNING id`, kind, code, name, active)
}

// location inserts a location and returns its id.
func (e *env) location(companyID, typeID, code, name string, active bool) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, active, updated_at)
		VALUES ($1, $2, $3, $4, 'Asia/Jakarta', $5, now()) RETURNING id`, companyID, code, name, typeID, active)
}

// useLocation makes a version of a fixture parameter name the location, so the foreign key refuses its delete.
func (e *env) useLocation(locationID string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('test.t11_usage', 'test', 'Fixture', 'integer', '{"type":"integer"}'::jsonb, ARRAY['location']::settings_scope_level[], now())
		ON CONFLICT (key) DO NOTHING`)
	mustExec(e.t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, location_id, value, effective_from, updated_at)
		VALUES ('test.t11_usage', 'location', $1, '1'::jsonb, current_date, now())`, locationID)
}

// do sends a request through the Base chain. body may be nil, a string (sent as is), or a value (sent as JSON).
func (e *env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	return doOn(e.t, e.handler, method, path, token, body)
}

func doOn(t testing.TB, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

// data returns the `data` of a success body.
func data(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	d, ok := decode(t, rec)["data"].(map[string]any)
	if !ok {
		t.Fatalf("no object in data: %s", rec.Body.String())
	}
	return d
}

// strictData decodes `data` into the contract type and fails on a field that the contract does not name.
func strictData(t testing.TB, rec *httptest.ResponseRecorder, out any) {
	t.Helper()
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Status != "success" {
		t.Fatalf("status field = %q, want success; body %s", envelope.Status, rec.Body.String())
	}
	dec := json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		t.Fatalf("data does not match the contract: %v\n%s", err, envelope.Data)
	}
}

func wantStatus(t testing.TB, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
}

// wantError checks the status and the code of an error body. A "" code is not checked.
func wantError(t testing.TB, rec *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	wantStatus(t, rec, status)
	body := decode(t, rec)
	if body["success"] != false {
		t.Fatalf("success = %v, want false", body["success"])
	}
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s; body %s", body["code"], code, rec.Body.String())
	}
	return body
}

// activityLog returns the activity and description of each log row, oldest first.
func (e *env) activityLog() []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT activity::text || ' ' || description FROM logging_activities ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// requestLockNamespace is the first key of the idempotency lock (the same number as requestLockNamespace in idempotency.go).
const requestLockNamespace int32 = 7_303_001

// holdRequestLock takes the idempotency lock of the account and key in a separate transaction and
// returns the function that commits it. The caller starts the request, waits, then calls release.
func (e *env) holdRequestLock(accountID, key string) (release func()) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	// A test that fails before release must not leave the transaction open.
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`, requestLockNamespace, accountID+":"+strings.ToLower(key)); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// waitForLockWaiter blocks until one session of this database waits on an advisory lock.
func (e *env) waitForLockWaiter() {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted
			  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("no session waits on the advisory lock")
}

// newKey returns a fresh idempotency key.
func (e *env) newKey() string {
	return queryString(e.t, e.pool, `SELECT gen_random_uuid()::text`)
}
