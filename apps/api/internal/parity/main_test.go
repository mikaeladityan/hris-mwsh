package parity

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 12

const (
	testSecret = "test-bff-secret-of-at-least-32-chars"
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "parity"))
}

// operation is one method and path of the contract with the extensions that the route table test reads.
type operation struct {
	Method, Path string
	// Public is true for an operation with `security: []`.
	Public bool
	// Perms is x-permission: empty for "-", one key, or a list (any one opens the route).
	Perms []string
	// Also is x-permission-also: a second key that the route needs after Perms (ADR 0035), or "".
	Also   string
	Guards []string
}

func (o operation) String() string { return o.Method + " " + o.Path }

func (o operation) has(guard string) bool {
	for _, g := range o.Guards {
		if g == guard {
			return true
		}
	}
	return false
}

// concrete is the path with a stand-in for each parameter. A request with it never reaches a row.
func (o operation) concrete() string {
	out := o.Path
	for {
		start := strings.IndexByte(out, '{')
		if start < 0 {
			return out
		}
		end := strings.IndexByte(out[start:], '}')
		out = out[:start] + "x" + out[start+end+1:]
	}
}

// extension reads an `x-` extension of an operation as plain JSON values.
func extension(t testing.TB, op *openapi3.Operation, key string) any {
	t.Helper()
	raw, ok := op.Extensions[key]
	if !ok {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("extension %s: %v", key, err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("extension %s: %v", key, err)
	}
	return out
}

// operations lists every operation of the bundled contract, in a stable order.
func operations(t testing.TB) []operation {
	t.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var out []operation
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			o := operation{Method: method, Path: path, Public: op.Security != nil && len(*op.Security) == 0}
			switch perm := extension(t, op, "x-permission").(type) {
			case string:
				if perm != "-" {
					o.Perms = []string{perm}
				}
			case []any:
				for _, p := range perm {
					o.Perms = append(o.Perms, p.(string))
				}
			default:
				t.Fatalf("%s %s has no readable x-permission (S01): %v", method, path, perm)
			}
			if also, ok := extension(t, op, "x-permission-also").(string); ok {
				o.Also = also
			}
			if guards, ok := extension(t, op, "x-guards").([]any); ok {
				for _, g := range guards {
					o.Guards = append(o.Guards, g.(string))
				}
			}
			out = append(out, o)
		}
	}
	sortOperations(out)
	if len(out) < 50 {
		t.Fatalf("only %d operations in the contract: the walk is broken", len(out))
	}
	return out
}

func sortOperations(ops []operation) {
	for i := 1; i < len(ops); i++ {
		for j := i; j > 0 && ops[j].String() < ops[j-1].String(); j-- {
			ops[j], ops[j-1] = ops[j-1], ops[j]
		}
	}
}

// The ids are UUIDs, as the API generates them: the response validator checks the id pattern of the spec.
const (
	fixtureDivision       = "00000000-0000-4000-8000-000000000001"
	fixtureStaff          = "00000000-0000-4000-8000-000000000002"
	fixtureSystemPosition = "00000000-0000-4000-8000-000000000003"
	fixturePlainRole      = "00000000-0000-4000-8000-000000000004"
	fixtureSystemRole     = "00000000-0000-4000-8000-000000000005"
	fixtureTarget         = "00000000-0000-4000-8000-000000000006"
	fixtureActor          = "00000000-0000-4000-8000-000000000007"
)

// rig is the real handler of the API (internal/app, not a copy of its routes) on the test database
// and Redis, with the accounts that the route table test needs.
type rig struct {
	t       *testing.T
	handler http.Handler
	tokens  *platformauth.Tokens
	// actAsToken is the access token of an act-as session: system actor "actor" acts as "target".
	actAsToken string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	pool := dbtest.Pool(t)
	rdb := dbtest.Redis(t, redisSlot)
	jobClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := app.NewHandler(app.ProcessDeps{
		Config: config.Config{
			Env: "test", BFFSecret: testSecret, PasetoLocalKey: testKeyHex,
			AccessTokenTTLSec: 900, RefreshTokenTTLSec: 2592000, RefreshCookieName: "REFRESH-TOKEN",
			RefreshTokenRetentionDays: 30, S3PresignedTTLSec: 3600,
		},
		Pool: pool, Redis: rdb, Jobs: jobClient, Storage: dbtest.NopStorage{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Started: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := platformauth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// One Division, a plain Position and Role with no permission, a system Position and Role, and an
	// ACTIVE account on each. "actor" acts as "target".
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, fixtureDivision, "")
	dbtest.SeedPosition(t, pool, fixtureStaff, &rank, false)
	dbtest.SeedPosition(t, pool, fixtureSystemPosition, nil, true)
	dbtest.SeedRole(t, pool, fixturePlainRole, fixtureDivision, fixtureStaff, nil)
	dbtest.SeedRole(t, pool, fixtureSystemRole, fixtureDivision, fixtureSystemPosition, nil)
	dbtest.SeedAccount(t, pool, fixtureTarget, "ACTIVE", fixturePlainRole)
	dbtest.SeedAccount(t, pool, fixtureActor, "ACTIVE", fixtureSystemRole)

	r := &rig{t: t, handler: dbtest.ValidateResponses(t, handler), tokens: tokens}
	session, _, err := platformrbac.NewActAsStore(rdb).Start(context.Background(), fixtureActor, fixtureTarget, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r.actAsToken = r.token(platformauth.AccessClaims{
		Sub: fixtureTarget, Role: fixturePlainRole, Email: fixtureTarget + "@example.test",
		Act: &platformauth.ActClaim{Sub: fixtureActor, Email: fixtureActor + "@example.test", SID: session.SID},
	})
	return r
}

func (r *rig) token(claims platformauth.AccessClaims) string {
	r.t.Helper()
	tok, err := r.tokens.EncryptAccess(claims, platformauth.IssueOptions{})
	if err != nil {
		r.t.Fatal(err)
	}
	return tok
}

// userToken is the access token of the ACTIVE account "target" with the given permission keys.
func (r *rig) userToken(isSystem bool, perms ...string) string {
	return r.token(platformauth.AccessClaims{
		Sub: fixtureTarget, Role: fixturePlainRole, Email: fixtureTarget + "@example.test", Perms: perms, IsSystem: isSystem,
	})
}

// send sends a request with no body. secret "" sends no BFF credential; token "" sends no bearer token.
func (r *rig) send(method, path, secret, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	if secret != "" {
		req.Header.Set("X-BFF-Secret", secret)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, req)
	return rec
}

// errorBody is the error envelope of the TypeScript errorHandler.
type errorBody struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

func readError(t testing.TB, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("status %d: the body is not the error envelope: %q", rec.Code, rec.Body.String())
	}
	return body
}
