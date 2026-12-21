# 0031 Go API on the standard library router

Status: Accepted (2026-12-21; proposed 2026-12-21, branch `refactor/be-golang-bff`). It supersedes the `apps/api` part of ADR 0001, ADR 0005,
and ADR 0011. Plan: `docs/plans/2026-12-21-be-golang-bff.md`.

## Context

HRIS has one API in `apps/api`: Bun, Hono 4, Prisma 7, BullMQ, PASETO v3.local (ADR 0001). The user
wants the API in Go for performance and resources, one binary for deploy, team skill, and type
safety (plan → Discovery → Clarifications Q1). The user chose these limits:

- No web framework. The router is `net/http` `ServeMux` with method and path patterns (Go 1.22+).
- Supporting libraries are allowed: `pgx` v5, `sqlc`, `goose`, `go-paseto`, `argon2id`, River (Q2, Q8).
- The API stays a modular monolith by feature, in a production-standard layout (Q11 of design).
- Full replacement on this branch; HRIS has no production data (Q7, ASSUMPTION A3).

## Decision

1. **Module and toolchain.** `apps/api` holds one Go module, pinned to the 1.27.x release line in
   `go.mod` (`toolchain` line; ASSUMPTION A4). `apps/api/package.json` keeps the script names
   (`gate`, `test`, `build`, `dev`) and runs `go` commands, so Turborepo and CI keep one entry point.
2. **Layout** (Go "Organizing a Go module", <https://go.dev/doc/modules/layout>: `cmd/` for
   binaries, `internal/` for code no other module may import):

   ```text
   apps/api/
     cmd/api/          # HTTP server binary
     cmd/worker/       # River worker binary (ADR 0034)
     cmd/migrate/      # goose runner, migrations embedded
     migrations/       # goose SQL files with Up and Down
     sqlc.yaml
     internal/
       platform/       # module-free: config, db, httpx, auth, rbac, redis, storage, jobs, logging
       contract/       # oapi-codegen output (ADR 0032), generated and committed
       modules/<module>/
         routes.go     # registers the module's patterns and middleware
         handler.go    # decodes the request, calls the service, writes the envelope
         service.go    # business logic and data access through store/
         queries.sql   # sqlc input
         store/        # sqlc output, generated and committed
         *_test.go
   ```

   The modules are the current ones: `auth`, `me` (with address, signature, notification, act-as),
   `user`, `rbac` (division, position, role, account assignment), `master` (user lookup), and
   `activity-log`.
3. **Dependency direction.** `cmd` → `modules` → `platform`. `platform` never imports `modules`. A
   module never imports another module; shared code moves to `platform`. Inside a module:
   `routes` → `handler` → `service` → `store`. `golangci-lint` `depguard` rules and one Go arch test
   (`go list -deps`) enforce it. This keeps the rules of ADR 0005 in Go form.

   ```mermaid
   flowchart LR
       cmd["cmd/api, cmd/worker, cmd/migrate"] --> modules
       subgraph modules["internal/modules/&lt;module&gt;"]
           routes --> handler --> service --> store["store (sqlc)"]
       end
       handler --> contract["internal/contract (oapi-codegen)"]
       modules --> platform["internal/platform"]
       platform -.->|never| modules
   ```
4. **No repository layer.** The service is the data-access layer, as in ADR 0005. A service function
   takes `store.DBTX` (a pool or a transaction). The caller opens the transaction with one
   `platform/db.InTx` helper and passes the transaction to every call. An interface exists only for
   external IO (object storage, clock), defined where it is used.
5. **Database.** `pgxpool` with one pool per process; `sqlc` with the `pgx/v5` driver reads
   `migrations/` as its schema. Prisma leaves the repo. The first goose migration recreates the
   current schema, the `pg_trgm` extension, and the trigger `accounts_sessions_revoked_at_monotonic`
   (ASSUMPTION A3). Raw SQL lives only in `queries.sql` files; no string-built SQL.
6. **HTTP.** `platform/httpx` holds the router setup, the middleware (BFF credential, client IP,
   authenticate, requireActive, requirePerm, rate limit, body limit, request ID, recover), the
   response envelope `{"status":"success","data":…}` of today's `sendSuccess`, and the error
   envelope of today's `errorHandler`. Every route names its permission key; a test proves 401 and
   403 per endpoint, as today (BR1).
7. **Auth.** PASETO v3.local stays, through `aidanwoods.dev/go-paseto`; a probe on 2026-12-21
   decrypted a token from the current API. Passwords stay argon2id PHC strings, verified with
   `alexedwards/argon2id` (BR9). Act-as (ADR 0007), durable revocation (ADR 0010), refresh
   rotation with reuse detection, and logout that revokes the whole refresh family under the account
   session lock keep their behavior.
8. **BFF only.** The server binds to `127.0.0.1` (ASSUMPTION A2). The `BFFCredential` middleware
   refuses a call without the shared secret header (constant-time compare) before any other work
   (BR3). The client IP header is read only after that check (BR7).
9. **Config and logs.** Environment variables parsed at start with `caarlos0/env`; a missing value
   stops the process. Logs use `log/slog` JSON; no token, password, or cookie appears in a log.
10. **Gates.** `gofmt`, `go vet`, `golangci-lint` v2 (with `depguard`), `govulncheck`, `sqlc diff`, the
    contract drift check (ADR 0032), and `go test -race` against the real test Postgres and Redis.
    Each test package gets its own database cloned from a migrated template and its own Redis index,
    replacing the Bun worker clones of ADR 0011.
11. **Parity.** Each TypeScript route test is ported to a Go test first (Q10). The TypeScript API is
    deleted only when every ported test passes (BR13).

## Consequences

- The ts-morph conventions script, the archunit tests, `prisma`, and `check-parity.ts` Prisma checks
  leave `apps/api`. Their rules move to `golangci-lint`, the Go arch test, and the drift checks.
- The `backend-*` skills and `backend-dev-flow/references/rules.md` need a Go rewrite (a build track).
- Developers need Go 1.27.x and `sqlc`, `goose`, `golangci-lint`, `govulncheck`, `oapi-codegen` pinned
  through `go tool` entries in `go.mod`, so no global install is needed.

## Revisit when

- A second backend service appears (the module boundary may become a service boundary).
- A route needs streaming or WebSockets beyond what `net/http` gives directly.
