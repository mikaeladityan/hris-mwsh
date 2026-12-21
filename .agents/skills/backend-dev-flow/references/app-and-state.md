# `internal/app` — Global Middleware, Mounts, Contract Types

HRIS has no application state object. Process singletons live in `cmd/*` and
`apps/api/internal/platform/*` (A06). A module receives them in one `deps.Deps`.
Request-scoped values live in the request context (`auth.UserFrom(ctx)`,
`middleware.ClientIPFrom(ctx)`, `httpx.RequestIDFrom(ctx)`).

## `apps/api/internal/app/app.go` — the handler of the API

`app.NewHandler(ProcessDeps)` builds the handler. `cmd/api` owns the process; this package owns the
routing, so a test (`apps/api/internal/parity`) can boot the real handler.

It builds `deps.Deps` (tokens, the OpenAPI request validator, the `Guard`, the clock), mounts every
module on one `httpx.NewRouter()` with `Register`, then wraps the router.

Order of the global chain (`httpx.Chain`, the first listed runs first):

| # | Middleware | Purpose |
|---|---|---|
| 1 | `httpx.RequestID` (in `httpx.Base`) | Sets the request id; the error body returns it |
| 2 | `httpx.Recover` (in `httpx.Base`) | Turns a panic into a 500 |
| 3 | `middleware.BFFCredential(cfg.BFFSecret)` | Refuses a call without the shared secret with 401 (constant-time compare) before any other work (BR3) |
| 4 | `middleware.ClientIP()` | Reads `X-Client-IP` only after the BFF credential passed (BR7) |
| 5 | `middleware.Timeout(60s)` | Puts a 60 s deadline on the request context |
| 6 | `middleware.Sanitize()` | Refuses a NUL byte or a value over 2,000 characters in the query (400 `INVALID_INPUT`) and an unsupported content type (415) |
| 7 | `middleware.RateLimit(globalLimit)` | Per account or client IP; high limits in development and test (S15) |
| 8 | `middleware.DefaultBodyLimit(1 MiB, …, uploadPaths...)` | Caps every body; the upload paths keep their own larger limit (S06) |

`GET /health` sits outside this chain on the root mux: a local probe has no secret. It checks Postgres and Redis.
The API sets no CORS, compression, or browser security headers (S07): only the BFF calls it.

Unknown paths and wrong methods answer `404 NOT_FOUND` from `httpx.WriteNotFound` (the catch-all `"/"` pattern of `httpx.NewRouter`).

- Never mount an application route in `app.go` itself. Add `<module>.Register(router, d)` to `NewHandler`.
- A test that needs the whole handler uses `app.NewHandler`. A module test mounts only its module (T02).
- Importing the app opens no connection: the process (`cmd/api`) creates the pool, Redis client, and River client.

## Module mounts and the route chain

A module's `Register(mux, d)` builds its routes. Every protected route has this chain, in this order:

```go
httpx.Chain(httpx.Handler(fn),
    d.Guard.Authenticate,      // 401 without a valid access token; puts auth.User in the context
    d.Guard.RequireActive,     // 401 account missing, 403 not ACTIVE; one query per request
    middleware.RequirePerm(k), // 403 without the key (is_system bypasses)
    /* extra guards */         // RequireSystem, ForbidActAs, d.Guard.RequireActAsCapability
    d.Validate,                // the OpenAPI request validator: 400 malformed JSON, 422 schema violation
)
```

401 comes before 403, and 403 before 422 (T02). `apps/api/internal/modules/user/routes.go` is the reference.
A new top-level module adds one `Register` call in `NewHandler`. A sub-feature registers in its parent's `Register`.
Go's `ServeMux` picks the most specific pattern, so registration order does not matter; a conflicting pair stops the process at start.

## Contract types for the frontend

The Go API exports no route types. The contract is the OpenAPI spec (`packages/contract/openapi/`);
`apps/web` imports generated types from `@hris/contract` through `apps/web/src/lib/contract-types.ts`, and calls the API
only from server functions through `apps/web/src/lib/api.server.ts` (ADR 0032, ADR 0033).
A route that the spec does not list is a drift: `apps/api/internal/parity` (route table test) and the contract gate catch it.
