package master_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/master"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 10

const (
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	path       = "/api/app/master/users"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "master"))
}

func gid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

var (
	divA, posReg, posSys = gid(1), gid(2), gid(3)
	roleStaff, roleSys   = gid(11), gid(12)
	roleDev              = gid(13)
	accSuper, accStaff   = gid(21), gid(22)
	anna, bob, sysUser   = gid(31), gid(32), gid(33)
	devUser, carol       = gid(34), gid(35)
	noProfile            = gid(36)
)

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	tokens  *auth.Tokens
	handler http.Handler
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rdb := dbtest.Redis(t, redisSlot)
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tokens, ActAs: rbac.NewActAsStore(rdb)})
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	master.Register(mux, deps.Deps{
		Pool: pool, Redis: rdb, Logger: slog.New(slog.DiscardHandler),
		Tokens: tokens, Guard: guard, Validate: validate, Now: time.Now,
	})
	e := &env{t: t, pool: pool, tokens: tokens, handler: dbtest.ValidateResponses(t, httpx.Base(mux))}
	e.seed()
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

// seed ports the fixtures of the TS service test: Anna appears; Bob is suspended; a system account, a
// developer-slug account, and an account without a profile are left out.
func (e *env) seed() {
	e.t.Helper()
	dbtest.ResetAccessData(e.t, e.pool)
	rank := 10
	dbtest.SeedDivision(e.t, e.pool, divA, "")
	dbtest.SeedPosition(e.t, e.pool, posReg, &rank, false)
	dbtest.SeedPosition(e.t, e.pool, posSys, nil, true)
	dbtest.SeedRole(e.t, e.pool, roleStaff, divA, posReg, nil)
	dbtest.SeedRole(e.t, e.pool, roleSys, divA, posSys, nil)
	e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, 'dev', $1::text, now())`, gid(2001))
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1::text, 'developer', $2::text, $3::text, '{}', now())`, roleDev, gid(2001), posReg)
	for _, a := range []struct{ id, status, role, first, last string }{
		{accSuper, "ACTIVE", roleSys, "Super", ""},
		{accStaff, "ACTIVE", roleStaff, "Staff", ""},
		{anna, "ACTIVE", roleStaff, "Anna", "Smith"},
		{bob, "SUSPENDED", roleStaff, "Bob", "Jones"},
		{sysUser, "ACTIVE", roleSys, "Sysuser", ""},
		{devUser, "ACTIVE", roleDev, "Devon", ""},
		{carol, "ACTIVE", roleStaff, "Carol", "White"},
	} {
		dbtest.SeedAccount(e.t, e.pool, a.id, a.status, a.role)
		var last *string
		if a.last != "" {
			last = &a.last
		}
		e.exec(`INSERT INTO users (id, account_id, first_name, last_name, updated_at) VALUES (gen_random_uuid()::text, $1::text, $2::text, $3::text, now())`, a.id, a.first, last)
	}
	dbtest.SeedAccount(e.t, e.pool, noProfile, "ACTIVE", roleStaff) // no users row: left out
}

func (e *env) token(id string, system bool, perms ...string) string {
	e.t.Helper()
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{Sub: id, Role: "r", Email: id + "@example.test", Perms: perms, IsSystem: system},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *env) get(target, token string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, io.NopCloser(bytes.NewReader(nil)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return out
}

func status(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
}

func items(t *testing.T, rec *httptest.ResponseRecorder) (map[string]any, []map[string]any) {
	t.Helper()
	status(t, rec, 200)
	body := decode(t, rec)
	if body["status"] != "success" {
		t.Fatalf("envelope = %v", body)
	}
	d := body["data"].(map[string]any)
	var out []map[string]any
	for _, v := range d["items"].([]any) {
		out = append(out, v.(map[string]any))
	}
	return d, out
}

func find(list []map[string]any, id string) map[string]any {
	for _, it := range list {
		if it["id"] == id {
			return it
		}
	}
	return nil
}

func TestMasterUserListRequiresAuthAndPermission(t *testing.T) {
	e := newEnv(t)

	rec := e.get(path, "")
	status(t, rec, 401)
	if b := decode(t, rec); b["code"] != "UNAUTHORIZED" || b["error"] != "UnauthorizedError" {
		t.Fatalf("401 body = %v", b)
	}
	rec = e.get(path, e.token(accStaff, false))
	status(t, rec, 403)
	if b := decode(t, rec); b["code"] != "FORBIDDEN" || b["error"] != "ForbiddenError" || b["message"] != "Permission required: master:user:read" {
		t.Fatalf("403 body = %v", b)
	}
	// The key master:user:read is enough; user:read is not.
	status(t, e.get(path, e.token(accStaff, false, rbac.UserRead)), 403)
	status(t, e.get(path, e.token(accStaff, false, rbac.MasterUserRead)), 200)
}

func TestMasterUserListOnlyActiveNonSystemNonDeveloperWithAProfile(t *testing.T) {
	e := newEnv(t)
	_, list := items(t, e.get(path+"?take=100", e.token(accSuper, true)))

	if find(list, anna) == nil {
		t.Fatal("Anna is missing")
	}
	for name, id := range map[string]string{"suspended Bob": bob, "system account": sysUser, "developer": devUser, "no profile": noProfile} {
		if find(list, id) != nil {
			t.Errorf("%s is in the list", name)
		}
	}
}

func TestMasterUserListThinShapeAndSearch(t *testing.T) {
	e := newEnv(t)
	token := e.token(accSuper, true)

	d, list := items(t, e.get(path+"?search="+anna, token)) // by email
	if len(list) != 1 {
		t.Fatalf("items = %v", list)
	}
	u := list[0]
	if len(u) != 4 || u["email"] != anna+"@example.test" || u["first_name"] != "Anna" || u["last_name"] != "Smith" || u["id"] != anna {
		t.Fatalf("thin shape = %v", u)
	}
	if q := d["query"].(map[string]any); q["search"] != anna {
		t.Fatalf("query echo = %v", q)
	}
	_, list = items(t, e.get(path+"?search=anna", token))
	if find(list, anna) == nil {
		t.Fatal("search on first_name misses Anna")
	}
	_, list = items(t, e.get(path+"?search=white", token))
	if find(list, carol) == nil || len(list) != 1 {
		t.Fatalf("search on last_name = %v", list)
	}
	_, list = items(t, e.get(path+"?search=%25", token))
	if len(list) != 0 {
		t.Fatalf("a %%25 search matched %d rows", len(list))
	}
	_, list = items(t, e.get(path+"?search=%20%20anna%20", token)) // the API trims it
	if find(list, anna) == nil {
		t.Fatal("search is not trimmed")
	}
}

func TestMasterUserListOrderAndPaging(t *testing.T) {
	e := newEnv(t)
	token := e.token(accSuper, true)

	d, list := items(t, e.get(path+"?page=1&take=2", token))
	if d["take"].(float64) != 2 || d["page"].(float64) != 1 || len(list) != 2 {
		t.Fatalf("paging = %v, %d items", d, len(list))
	}
	if d["total"].(float64) != 3 { // Anna, Carol, Staff
		t.Fatalf("total = %v, want 3", d["total"])
	}
	if list[0]["first_name"] != "Anna" || list[1]["first_name"] != "Carol" {
		t.Fatalf("order = %v, %v (first_name, then email)", list[0]["first_name"], list[1]["first_name"])
	}
	_, page2 := items(t, e.get(path+"?page=2&take=2", token))
	if len(page2) != 1 || page2[0]["first_name"] != "Staff" {
		t.Fatalf("page 2 = %v", page2)
	}
	d, _ = items(t, e.get(path, token))
	if d["take"].(float64) != 20 {
		t.Fatalf("default take = %v, want 20", d["take"])
	}
}

func TestMasterUserListValidation(t *testing.T) {
	e := newEnv(t)
	token := e.token(accSuper, true)

	status(t, e.get(path+"?take=999", token), 422)
	status(t, e.get(path+"?take=0", token), 422)
	status(t, e.get(path+"?page=0", token), 422)
	rec := e.get(path+"?page=501&take=20", token) // 10020 > 10000: ADR 0013 list window
	status(t, rec, 422)
	issue := decode(t, rec)["details"].([]any)[0].(map[string]any)
	if p := issue["path"].([]any); len(p) != 1 || p[0] != "page" || issue["message"] != "Halaman melebihi batas data" {
		t.Fatalf("window issue = %v", issue)
	}
	status(t, e.get(path+"?page=500&take=20", token), 200)
	// The window check runs after the permission check.
	status(t, e.get(path+"?page=501&take=20", e.token(accStaff, false)), 403)
}

// S2-F5 (T23): the contract bounds the search at 100 characters; a longer one answers 422.
func TestMasterUserListRefusesSearchOver100Characters(t *testing.T) {
	e := newEnv(t)
	token := e.token(accSuper, true)

	status(t, e.get(path+"?search="+strings.Repeat("a", 100), token), 200)
	rec := e.get(path+"?search="+strings.Repeat("a", 101), token)
	status(t, rec, 422)
	body := decode(t, rec)
	if body["error"] != "ValidationError" || body["code"] != "VALIDATION_ERROR" {
		t.Fatalf("error body = %v", body)
	}
	details, _ := body["details"].([]any)
	if len(details) != 1 || details[0].(map[string]any)["code"] != "too_big" {
		t.Fatalf("details = %v", body["details"])
	}
}
