package rbac_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 7

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// The advisory lock keys of the module (the same numbers as the TypeScript lib/rbac/locks.ts).
const (
	lockDivisionTree  = 7_301_001
	lockPositionOrder = 7_301_002
	lockRbacGrant     = 7_301_003
)

const missingID = "11111111-1111-4111-8111-111111111111"

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "rbacmodule"))
}

// env is one test setup: a clean database, the module on a test mux, and the Guard.
type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
	tokens  *auth.Tokens
	seq     *atomic.Int64
	// Token of the system account, seeded by newEnv.
	superToken string
	superID    string
}

// newEnv resets the access tables, seeds the System Division, the system Positions and Roles, and one
// system account, and mounts the module as cmd/api does (chain order of internal/modules/doc.go).
func newEnv(t *testing.T) *env { return newEnvAt(t, time.Now, "") }

// newEnvAt is newEnv with the clock and the business time zone of the module (an empty zone means UTC).
func newEnvAt(t *testing.T, now func() time.Time, zone string) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	mustExec(t, pool, `TRUNCATE logging_activities`)
	setNameTidyRules(t, pool, nameTidyFirstValue)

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
	guard := middleware.NewGuard(middleware.GuardOptions{
		DB: pool, Tokens: tk, ActAs: platformrbac.NewActAsStore(dbtest.Redis(t, redisSlot)),
	})
	mux := httpx.NewRouter()
	rbac.Register(mux, deps.Deps{
		Pool: pool, Tokens: tk, Guard: guard, Validate: validate,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: now,
		Config: config.Config{BusinessTimeZone: zone},
	})
	e := &env{t: t, pool: pool, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk, seq: new(atomic.Int64)}

	system := e.division("System", "system", "", false)
	superPos := e.position("Super Admin", "superadmin", nil, true)
	devPos := e.position("Developer", "developer", nil, true)
	superRole := e.role(system, superPos, "superadmin", nil)
	e.role(system, devPos, "developer", nil)
	e.superID = e.account("superadmin@test.local", "ACTIVE", superRole, "Super")
	e.superToken = e.token(e.superID, nil, true)
	return e
}

// withT returns the env bound to a subtest, so its cleanups run when the subtest ends.
func (e *env) withT(t *testing.T) *env {
	c := *e
	c.t = t
	return &c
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

// division inserts a Division and returns its ID. parentID "" is a root. A hidden Division has deleted_at set.
func (e *env) division(name, slug, parentID string, hidden bool) string {
	e.t.Helper()
	var parent *string
	if parentID != "" {
		parent = &parentID
	}
	return queryString(e.t, e.pool, `INSERT INTO divisions (id, name, slug, parent_id, deleted_at, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, $3, CASE WHEN $4::boolean THEN now() AT TIME ZONE 'UTC' END, now() AT TIME ZONE 'UTC')
		RETURNING id`, name, slug, parent, hidden)
}

// position inserts a Position. rank nil means no rank.
func (e *env) position(name, slug string, rank *int, system bool) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, $3::int, $4, now() AT TIME ZONE 'UTC') RETURNING id`, name, slug, rank, system)
}

// role inserts a Role.
func (e *env) role(divisionID, positionID, slug string, perms []string) string {
	e.t.Helper()
	if perms == nil {
		perms = []string{}
	}
	return queryString(e.t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4::text[], now() AT TIME ZONE 'UTC') RETURNING id`, slug, divisionID, positionID, perms)
}

// account inserts an Account with a profile (users row). The first name is the profile name.
func (e *env) account(email, status, roleID, firstName string) string {
	e.t.Helper()
	id := queryString(e.t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'x', $2::"STATUS", $3, now() AT TIME ZONE 'UTC') RETURNING id`, email, status, roleID)
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, now() AT TIME ZONE 'UTC')`, id, firstName)
	return id
}

// fixture is a Role with its own Division and Position (createRoleFixture of the TypeScript tests).
type fixture struct{ DivisionID, PositionID, RoleID string }

type fixtureOptions struct {
	perms    []string
	system   bool
	division string // an existing Division ID
	hidden   bool   // a hidden Division
}

func (e *env) fixture(key string, opt fixtureOptions) fixture {
	e.t.Helper()
	n := int(e.seq.Add(1))
	divisionID := opt.division
	if divisionID == "" {
		divisionID = e.division(key+" Divisi", key+"-div", "", opt.hidden)
	}
	var rank *int
	if !opt.system {
		r := 10_000 + n
		rank = &r
	}
	positionID := e.position(key+" Posisi", key+"-pos", rank, opt.system)
	return fixture{DivisionID: divisionID, PositionID: positionID, RoleID: e.role(divisionID, positionID, key, opt.perms)}
}

// token issues an access token for the account. The claims carry perms and is_system; the refresh
// token family is live, so Authenticate passes.
func (e *env) token(accountID string, perms []string, isSystem bool) string {
	e.t.Helper()
	email := queryString(e.t, e.pool, `SELECT email FROM accounts WHERE id = $1`, accountID)
	// refresh_tokens.family_id is varchar(32): the account UUID without dashes fits exactly.
	family := strings.ReplaceAll(accountID, "-", "")
	if queryInt(e.t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE family_id = $1`, family) == 0 {
		dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+accountID, accountID, family, time.Hour, false)
	}
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: accountID, Role: "r", Perms: perms, IsSystem: isSystem, Email: email, Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// staff returns a token of a fresh active account whose Role holds no keys; the token claims carry perms.
// The Position is a system Position, so a staff account never joins the ranked set of the Position tests.
func (e *env) staff(perms ...string) string {
	e.t.Helper()
	n := e.seq.Add(1)
	f := e.fixture("staff"+itoa(n), fixtureOptions{system: true})
	id := e.account("staff"+itoa(n)+"@test.local", "ACTIVE", f.RoleID, "Staff")
	return e.token(id, perms, false)
}

// staffAll is staff with company:access:all in the token. The write routes of Division, Position, and Role need
// it after the manage key (BR-R4); a test of the refusal uses staff without it.
func (e *env) staffAll(perms ...string) string {
	e.t.Helper()
	return e.staff(append(append([]string{}, perms...), platformrbac.CompanyAccessAll)...)
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// do sends a request through the Base chain. body may be nil, a string (sent as is), or a value (sent as JSON).
func (e *env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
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
	e.handler.ServeHTTP(rec, req)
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
	body := decode(t, rec)
	d, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("no object in data: %s", rec.Body.String())
	}
	return d
}

func dataList(t testing.TB, rec *httptest.ResponseRecorder) []any {
	t.Helper()
	body := decode(t, rec)
	d, ok := body["data"].([]any)
	if !ok {
		t.Fatalf("no array in data: %s", rec.Body.String())
	}
	return d
}

func items(t testing.TB, rec *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	raw, _ := data(t, rec)["items"].([]any)
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i], _ = r.(map[string]any)
	}
	return out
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
		t.Fatalf("status field = %q, want success", envelope.Status)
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

// wantError checks the status, the error class, and the code of an error body. A "" class or code is not checked.
func wantError(t testing.TB, rec *httptest.ResponseRecorder, status int, class, code string) map[string]any {
	t.Helper()
	wantStatus(t, rec, status)
	body := decode(t, rec)
	if body["success"] != false {
		t.Fatalf("success = %v, want false", body["success"])
	}
	if class != "" && body["error"] != class {
		t.Fatalf("error = %v, want %s; body %s", body["error"], class, rec.Body.String())
	}
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s; body %s", body["code"], code, rec.Body.String())
	}
	return body
}

func wantMessageContains(t testing.TB, body map[string]any, part string) {
	t.Helper()
	msg, _ := body["message"].(string)
	if !strings.Contains(msg, part) {
		t.Fatalf("message = %q, want it to contain %q", msg, part)
	}
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// activityLog returns the descriptions in logging_activities, oldest first, with the activity and email.
func (e *env) activityLog() []activityRow {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT email, activity::text, description FROM logging_activities ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []activityRow
	for rows.Next() {
		var r activityRow
		if err := rows.Scan(&r.Email, &r.Activity, &r.Description); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

type activityRow struct{ Email, Activity, Description string }

func (e *env) lastActivity() activityRow {
	e.t.Helper()
	log := e.activityLog()
	if len(log) == 0 {
		e.t.Fatal("no activity log entry")
	}
	return log[len(log)-1]
}

// holdLock takes a transaction-scoped advisory lock in a separate transaction and returns the
// function that commits it. The caller starts the request, waits, then calls release.
func (e *env) holdLock(keys ...int64) (release func()) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	// A test that fails before release must not leave the transaction open: it would block the next TRUNCATE.
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	for _, key := range keys {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::bigint)`, key); err != nil {
			e.t.Fatal(err)
		}
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// holdTx opens a transaction, runs fn in it, and returns the commit function.
func (e *env) holdTx(fn func(exec func(sql string, args ...any))) (release func()) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	fn(func(sql string, args ...any) {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			e.t.Fatal(err)
		}
	})
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// sendAsync starts a request in a goroutine and returns the channel of its response.
func (e *env) sendAsync(method, path, token string, body any) <-chan *httptest.ResponseRecorder {
	ch := make(chan *httptest.ResponseRecorder, 1)
	go func() { ch <- e.do(method, path, token, body) }()
	return ch
}

const lockWait = 300 * time.Millisecond

// wantPending fails when the request already answered: it must wait for the lock.
func wantPending(t testing.TB, ch <-chan *httptest.ResponseRecorder) {
	t.Helper()
	select {
	case rec := <-ch:
		t.Fatalf("request answered %d while the lock was held; body %s", rec.Code, rec.Body.String())
	case <-time.After(lockWait):
	}
}

func await(t testing.TB, ch <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case rec := <-ch:
		return rec
	case <-time.After(10 * time.Second):
		t.Fatal("request did not finish after the lock was released")
		return nil
	}
}
