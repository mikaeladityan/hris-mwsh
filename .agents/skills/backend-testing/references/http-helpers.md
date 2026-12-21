# Route Test Helpers — Tokens, `httptest`, Fixtures

HRIS has no shared HTTP test helper package. Each module test package builds its env, tokens, and
request helpers in `helpers_test.go` from the pieces below. The reference is
`apps/api/internal/modules/rbac/helpers_test.go`. Copy it; do not invent a new token helper.

## Building blocks

| Piece | Source | Use |
|---|---|---|
| `dbtest.Run`, `dbtest.Pool`, `dbtest.Redis` | `apps/api/internal/platform/db/dbtest/dbtest.go` | The clone database and the Redis slot of the package |
| `dbtest.ResetAccessData`, `Seed*` | `apps/api/internal/platform/db/dbtest/seed.go` | Division, Position, Role, Account, act-as grant, refresh token rows |
| `auth.NewTokens`, `Tokens.EncryptAccess` | `apps/api/internal/platform/auth/tokens.go` | Mints a real PASETO access token |
| `middleware.NewGuard`, `middleware.NewRequestValidator` | `apps/api/internal/platform/httpx/middleware/` | The same Authenticate, RequireActive, and spec validation that `cmd/api` uses |
| `contract.GetSpec()` | `apps/api/internal/contract/` | The spec for the request validator |
| `httpx.NewRouter()`, `httpx.Base(mux)` | `apps/api/internal/platform/httpx/router.go` | The mux and the base chain (request ID, recover) |
| `deps.Deps` | `apps/api/internal/platform/deps/deps.go` | What `<module>.Register` needs |

## Env and tokens

```go
func newEnv(t *testing.T) *env {
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	tk, _ := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour) // a 64-hex-character test key
	doc, _ := contract.GetSpec()
	validate, _ := middleware.NewRequestValidator(doc)
	guard := middleware.NewGuard(middleware.GuardOptions{
		DB: pool, Tokens: tk, ActAs: platformrbac.NewActAsStore(dbtest.Redis(t, redisSlot)),
	})
	mux := httpx.NewRouter()
	rbac.Register(mux, deps.Deps{Pool: pool, Tokens: tk, Guard: guard, Validate: validate, Logger: discardLogger, Now: time.Now})
	return &env{pool: pool, handler: httpx.Base(mux), tokens: tk}
}

// token issues an access token for a seeded account. The refresh token family must be live (SeedRefreshToken).
tok, _ := e.tokens.EncryptAccess(
	auth.AccessClaims{Sub: accountID, Role: "r", Perms: perms, IsSystem: false, Email: email, Fid: family},
	auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
)
```

- `Sub` must be a seeded account id. An arbitrary string fails `Authenticate` with 401.
- `Perms` and `IsSystem` in the token decide `RequirePerm`; the database role does not (until the next login). Security code
  that re-reads access from the database (role assignment) needs a real role on the account: seed it with `SeedRole`.
- A 403 test always uses `IsSystem: false` (T02).
- The `Email` claim becomes the actor email of the activity log; give each token a distinct email when the test asserts who acted.
- Seed a refresh family with `dbtest.SeedRefreshToken` and put its id in `Fid`. `Authenticate` checks that the family is live (ADR 0010).

## Requests

```go
func (e *env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, reader(body))
	if token != "" { req.Header.Set("Authorization", "Bearer "+token) }
	if body != nil { req.Header.Set("Content-Type", "application/json") }
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}
```

A test mounts the module without the global chain, so the BFF credential and the global limiter are not active. The
wiring test of `apps/api/internal/app/` covers the chain (`chain_test.go`). Do not assert 429 through the global limiter.

Multipart upload: build the body with `mime/multipart`, set the `Content-Type` of the writer, and post to the route
(`apps/api/internal/modules/me/photo_test.go`).

## Envelopes

```go
// success: { "status": "success", "data": ... }
rec := e.do("POST", "/api/app/rbac/divisions", token, payload)
wantStatus(t, rec, http.StatusCreated)
var out contract.ResponseDivision
strictData(t, rec, &out) // decodes data with DisallowUnknownFields

// error: the contract ErrorBody
wantError(t, rec, http.StatusConflict, "ConflictError", "STALE_VERSION")
```

Always assert the status explicitly, not only the body.

## Pattern for one endpoint

| Case | Assertion |
|---|---|
| Happy path | Status, envelope, decoded response type, persisted state, activity-log row for a mutation |
| Missing or invalid input | 422 with `details`, or 400 for a module rule; no side effect |
| No token | 401, no side effect |
| Token without the key | 403, no data in the body |
| Missing resource | 404 |
| State or version conflict | 409 with the module's code; the row unchanged |
| Race or unique constraint | Two parallel requests: one success, one expected error |
| Idempotency | Exact retry → no second effect; another payload with the same key → 409 |

Source: `docs/testing/api-integration.md`.

## Faking inside a route test

A route test may swap an external dependency of `deps.Deps` (storage) for a fake to force an error path
the data cannot reach, or to observe the call. See `external-io.md`. Never replace a package-level function of
shared code with a global variable in a test: parallel tests in the package see it.
