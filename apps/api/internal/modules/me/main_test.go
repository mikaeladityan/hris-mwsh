package me

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package. Slots 0 to 2 belong to platform/redis, 3 to platform/rbac, 4 to the
// middleware package, 5 to auth.
const redisSlot = 6

const (
	testSecret = "test-bff-secret-of-at-least-32-chars"
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	password   = "Password1!"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "me"))
}

var (
	hashOnce sync.Once
	hashed   string
)

// passwordHash hashes the test password once: argon2id is slow on purpose.
func passwordHash(t testing.TB) string {
	t.Helper()
	hashOnce.Do(func() {
		var err error
		if hashed, err = platformauth.HashPassword(password); err != nil {
			t.Fatal(err)
		}
	})
	return hashed
}

// fakeStorage is the object storage of a test: it keeps the objects in memory and records the calls.
// A test sets the *Err fields to make one kind of call fail.
type fakeStorage struct {
	mu         sync.Mutex
	objects    map[string][]byte
	types      map[string]string
	puts       []string
	deletes    []string
	putErr     error
	deleteErr  error
	presignErr error
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{objects: map[string][]byte{}, types: map[string]string{}}
}

func (f *fakeStorage) Put(_ context.Context, key string, body []byte, contentType string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putErr != nil {
		return f.putErr
	}
	f.objects[key] = append([]byte(nil), body...)
	f.types[key] = contentType
	f.puts = append(f.puts, key)
	return nil
}

func (f *fakeStorage) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes = append(f.deletes, key)
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.objects, key)
	return nil
}

func (f *fakeStorage) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.presignErr != nil {
		return "", f.presignErr
	}
	return fmt.Sprintf("https://cdn.example.com/%s?ttl=%d", key, int(ttl/time.Second)), nil
}

func (f *fakeStorage) putCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.puts)
}

func (f *fakeStorage) deleted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deletes...)
}

func (f *fakeStorage) lastPut() (key string, body []byte, contentType string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key = f.puts[len(f.puts)-1]
	return key, f.objects[key], f.types[key]
}

// env is one module under test: the handler chain of cmd/api (BFF credential, client IP, request ID,
// recover) around a mux that holds the me routes.
type env struct {
	t      *testing.T
	h      http.Handler
	pool   *pgxpool.Pool
	rdb    *goredis.Client
	tokens *platformauth.Tokens
	d      deps.Deps
	store  *fakeStorage
	clk    *testClock
}

// testClock is the clock of the service and of the guard. It follows the real time until a test sets it. The step-up
// window (5 minutes, inclusive) is checked against it to the millisecond (SP-AC15).
type testClock struct {
	mu    sync.Mutex
	fixed *time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fixed != nil {
		return *c.fixed
	}
	return time.Now()
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fixed = &t
}

// newEnv resets the access data, seeds the base division, position, and role, and mounts the module.
// A pool option replaces the pool of the module and the guard (a test counts the statements with it).
func newEnv(t *testing.T, pool ...*pgxpool.Pool) *env {
	t.Helper()
	p := dbtest.Pool(t)
	if len(pool) > 0 {
		p = pool[0]
	}
	reset := dbtest.Pool(t)
	dbtest.ResetAccessData(t, reset)
	dbtest.SeedNameTidyRules(t, reset) // the reset removed the catalog seed; a profile update reads it
	mustExec(t, reset, `TRUNCATE logging_activities, notifications, addresses, user_signatures, users CASCADE`)

	rank := 10
	dbtest.SeedDivision(t, reset, "unit", "")
	dbtest.SeedPosition(t, reset, "staff", &rank, false)
	dbtest.SeedRole(t, reset, "staffrole", "unit", "staff", nil)

	cfg := config.Config{
		Env:                "test",
		RefreshCookieName:  "REFRESH-TOKEN",
		AccessTokenTTLSec:  900,
		RefreshTokenTTLSec: 2592000,
		BFFSecret:          testSecret,
		S3PresignedTTLSec:  3600,
	}
	tokens, err := platformauth.NewTokens(testKeyHex, time.Duration(cfg.AccessTokenTTLSec)*time.Second, time.Duration(cfg.RefreshTokenTTLSec)*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	rdb := dbtest.Redis(t, redisSlot)
	validate, err := middleware.NewRequestValidator(dbtest.Spec(t))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeStorage()
	clk := &testClock{}
	d := deps.Deps{
		Pool:    p,
		Redis:   rdb,
		Config:  cfg,
		Logger:  log,
		Storage: store,
		Tokens:  tokens,
		Guard: middleware.NewGuard(middleware.GuardOptions{
			DB: p, Tokens: tokens, ActAs: rbac.NewActAsStore(rdb), Activity: activity.New(p, log), Now: clk.Now,
		}),
		Validate: validate,
		Now:      clk.Now,
	}
	mux := httpx.NewRouter()
	Register(mux, d)
	h := dbtest.ValidateResponses(t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	return &env{t: t, h: h, pool: p, rdb: rdb, tokens: tokens, d: d, store: store, clk: clk}
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func scanOne[T any](t testing.TB, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return v
}

// account seeds an ACTIVE account of the base role and its profile row (users.id is "u-<id>").
// Its email is <id>@example.test.
func (e *env) account(id string) string {
	e.t.Helper()
	return e.accountWith(id, "ACTIVE", "staffrole")
}

func (e *env) accountWith(id, status, roleID string) string {
	e.t.Helper()
	dbtest.SeedAccount(e.t, e.pool, id, status, roleID)
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES ($1, $2, $3, now())`, "u-"+id, id, "First "+id)
	return id + "@example.test"
}

// accountNoProfile seeds an ACTIVE account with no users row.
func (e *env) accountNoProfile(id string) {
	e.t.Helper()
	dbtest.SeedAccount(e.t, e.pool, id, "ACTIVE", "staffrole")
}

func equalJSON(a, b any) bool { return reflect.DeepEqual(a, b) }

func (e *env) setPassword(id string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE accounts SET password = $2 WHERE id = $1`, id, passwordHash(e.t))
}

// token mints an access token of the account, issued at `at` (now when zero).
func (e *env) token(id string, at ...time.Time) string {
	e.t.Helper()
	opt := platformauth.IssueOptions{}
	if len(at) > 0 {
		opt.IssuedAt = at[0]
	}
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: id, Role: "staffrole", Email: id + "@example.test",
	}, opt)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

type reqOpt func(*http.Request)

func withBearer(tok string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func withHeader(key, value string) reqOpt {
	return func(r *http.Request) { r.Header.Set(key, value) }
}

// do sends one request through the handler chain. A non-nil body is sent as JSON.
func (e *env) do(method, path string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, reader)
	e.prepare(r, body != nil)
	for _, opt := range opts {
		opt(r)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func (e *env) prepare(r *http.Request, json bool) {
	r.Header.Set("X-BFF-Secret", testSecret)
	r.Header.Set("X-Client-IP", "127.0.0.1")
	r.Header.Set("User-Agent", "go-test/1.0")
	if json {
		r.Header.Set("Content-Type", "application/json")
	}
}

// as sends a request with the bearer token.
func (e *env) as(tok, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(method, path, body, withBearer(tok))
}

// part is one part of a multipart body.
type part struct {
	field       string
	filename    string // empty: a plain text field
	contentType string
	data        []byte
}

// filePart is a file part named "file".
func filePart(filename, contentType string, data []byte) part {
	return part{field: "file", filename: filename, contentType: contentType, data: data}
}

// upload sends a multipart body. The content type of a part is the one the test names.
func (e *env) upload(tok, path string, parts ...part) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		h := textproto.MIMEHeader{}
		if p.filename == "" {
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q`, p.field))
		} else {
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, p.field, p.filename))
			h.Set("Content-Type", p.contentType)
		}
		pw, err := w.CreatePart(h)
		if err != nil {
			e.t.Fatal(err)
		}
		if _, err := pw.Write(p.data); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, path, &buf)
	e.prepare(r, false)
	r.Header.Set("Content-Type", w.FormDataContentType())
	if tok != "" {
		withBearer(tok)(r)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func decode(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON (status %d): %q", rec.Code, rec.Body.String())
	}
	return body
}

// dataOf returns the `data` of a success envelope as any (an object, an array, or nil).
func dataOf(t testing.TB, rec *httptest.ResponseRecorder) any {
	t.Helper()
	body := decode(t, rec)
	if body["status"] != "success" {
		t.Fatalf("status %d, body %s: want a success envelope", rec.Code, rec.Body.String())
	}
	return body["data"]
}

func objectOf(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	obj, ok := dataOf(t, rec).(map[string]any)
	if !ok {
		t.Fatalf("data is not an object: %s", rec.Body.String())
	}
	return obj
}

// wantStatus fails the test unless the answer has the status.
func wantStatus(t testing.TB, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
}

// wantError checks the status, the error class, and (when not "") the code of an error body.
func wantError(t testing.TB, rec *httptest.ResponseRecorder, status int, class, code string) {
	t.Helper()
	body := decode(t, rec)
	if rec.Code != status || body["error"] != class || body["success"] != false {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), status, class)
	}
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s (%s)", body["code"], code, rec.Body.String())
	}
}

func get[T any](t testing.TB, m map[string]any, key string) T {
	t.Helper()
	v, ok := m[key].(T)
	if !ok {
		t.Fatalf("%s is %T in %v", key, m[key], m)
	}
	return v
}

// logged is one row of the activity log.
type logged struct{ Email, Activity, Description string }

func (e *env) activities() []logged {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := e.pool.Query(ctx, `SELECT email, activity::text, description FROM logging_activities ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []logged
	for rows.Next() {
		var l logged
		if err := rows.Scan(&l.Email, &l.Activity, &l.Description); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// wantActivity checks that the log holds exactly one entry and returns it for a closer look.
func (e *env) wantActivity(email, activity, description string) {
	e.t.Helper()
	got := e.activities()
	if len(got) != 1 || got[0] != (logged{email, activity, description}) {
		e.t.Fatalf("activity log = %+v, want one entry %s %s %q", got, email, activity, description)
	}
}

// activitiesEnd checks the activity and the description of the newest entry.
func (e *env) activitiesEnd(t *testing.T, activity, description string) {
	t.Helper()
	got := e.activities()
	if len(got) == 0 {
		t.Fatalf("the activity log is empty, want a %s entry %q", activity, description)
	}
	if last := got[len(got)-1]; last.Activity != activity || last.Description != description {
		t.Fatalf("newest entry = %+v, want %s %q", last, activity, description)
	}
}

// errBoom is the error that a fake returns.
var errBoom = errors.New("boom")
