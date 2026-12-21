# Template 06 — Tests (`go test`, `dbtest`)

Tests use the real Postgres and Redis through `apps/api/internal/platform/db/dbtest/dbtest.go` (T04). One database clone and
one Redis slot belong to each test package. Copy `apps/api/internal/modules/rbac/helpers_test.go` and
`apps/api/internal/modules/master/master_test.go`. Details: `../../backend-testing/SKILL.md`.

## `main_test.go` and `helpers_test.go`

```go
package employee_test

// Redis slot of this package (list in dbtest.go). Pick the next free slot and add it to that list.
const redisSlot = 13

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "employee")) // the package name: lowercase letters and digits
}

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
	tokens  *auth.Tokens
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	// mount the module as cmd/api does: tokens, the request validator, and the Guard
	tk, _ := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	doc, _ := contract.GetSpec()
	validate, _ := middleware.NewRequestValidator(doc)
	guard := middleware.NewGuard(middleware.GuardOptions{
		DB: pool, Tokens: tk, ActAs: platformrbac.NewActAsStore(dbtest.Redis(t, redisSlot)),
	})
	mux := httpx.NewRouter()
	employee.Register(mux, deps.Deps{Pool: pool, Tokens: tk, Guard: guard, Validate: validate,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now})
	return &env{t: t, pool: pool, handler: httpx.Base(mux), tokens: tk}
}
```

Add `do(method, path, token, body)`, `token(accountID, perms, isSystem)`, and `data`/`wantError` helpers as in
`apps/api/internal/modules/rbac/helpers_test.go`. A token needs a live refresh family:
`dbtest.SeedRefreshToken(...)`.

## Service tests (T01)

```go
func TestCreateEmployeeMapsTheUniqueEmail(t *testing.T) {
	e := newEnv(t)
	svc := employee.NewService(e.pool, slog.Default())
	if _, err := svc.CreateEmployee(ctx, createInput("Ana", "ana@test.local"), "admin@test.local"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.CreateEmployee(ctx, createInput("Ani", "ana@test.local"), "admin@test.local")
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != http.StatusConflict {
		t.Fatalf("want a 409 AppError, got %v", err)
	}
}
```

- Each exported function: the success case and every business error it can return (status and code).
- State the behavior in the test name. Keep tests independent: `ResetAccessData` first, unique fixture values.
- A parallel race: start N goroutines behind a `sync.WaitGroup` start line and assert one winner (T07).

## Route tests (T02)

| Case | Token | Expect |
|---|---|---|
| Success | exactly the needed key, `IsSystem: false` | 200 or 201, response matches the spec shape |
| No token | none | 401 |
| No permission | a token without the key, `IsSystem: false` | 403 |
| Validation | bad body | 422 with `details` |
| Scope | another owner's row | 404 |
| Not found | a missing id | 404 |
| Conflict | a duplicate unique value | 409 |

- A system token bypasses `RequirePerm` and never proves a 403.
- An authenticated-only route under `me/` tests 401 and own-row scope, with no 403 test (S01, T02).
- Each mutation test also reads the activity log row (S02).
- A concurrent-write path gets a race test (T07). An idempotent endpoint gets replay and conflict tests (T08).
- Turn each abuse-case row of `docs/modules/<module>/README.md` into a test (T11).

## Run

```bash
bun run --cwd apps/api test:setup                       # migrate the test template once
cd apps/api && go test -race -count=1 ./internal/modules/employee/...
```
