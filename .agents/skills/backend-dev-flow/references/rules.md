# Backend SOP — Rule Index

This is the binding rule catalog for the Go API in `apps/api` and the wire contract in
`packages/contract`. Every rule has an ID. Skills, plans, and reviews cite the ID (for example
"violates D04"). The stack is Go, `net/http`, pgx, sqlc, goose, and River (ADR 0031–0034).

- **MUST** / **MUST NOT** — hard rule. A violation is a Critical review finding.
- **SHOULD** / **SHOULD NOT** — default. Deviate only with a code comment that gives the reason.
- **Enforced by** — the check that fails when the rule breaks:
  - `compiler` — `go build ./...` (the `typecheck` script) and `go vet`.
  - `fmt` — `bun run --cwd apps/api fmt:check` (`gofmt`).
  - `lint` — `bun run --cwd apps/api lint` (`golangci-lint`, `apps/api/.golangci.yml`). `depguard:<rule>` names a
    rule of that file.
  - `sqlc` — `bun run --cwd apps/api sqlc:diff` (committed `store/` code equals the generated code).
  - `arch` — `bun run --cwd apps/api check:arch` (`apps/api/internal/archtest/archtest.go`).
  - `contract` — `bun run --cwd packages/contract gate` (lint, bundle, generate, drift check, typecheck).
  - `sec` — `bun run check:security` (`scripts/check-security-quality.ts`, BSEC001–BSEC004).
  - `parity` — `bun scripts/check-parity.ts --strict` (enum parity and module parity).
  - `test` — a test in `go test -race -count=1 -timeout 30m ./...`.
  - `verify` — a `backend-verify` step.
  - `review` — human or agent review. The old check has no Go form yet; the rule stays binding.
- The gate is `bun run --cwd apps/api gate`: `go vet`, `fmt`, `lint`, `sqlc`, `arch`.

## Checker codes

The TypeScript checks (R-rules of `check-conventions.ts`, the archunit tests L1–L3, D1, B1, C1–C2,
N1–N2b, S1, P1, Q1–Q4) no longer exist. This table maps each one to its Go check or marks it
`manual review`. Write the new check name in a finding: `D03 (review)`, `A04 (arch:module-never-imports-module)`.

| Old check | Go check | Rule |
|---|---|---|
| R001 no explicit `any` | manual review (no linter enabled) | G01 |
| R002 mutation handler logs the activity | manual review + route test | S02 |
| R003, R011 two writes need one transaction, `tx` everywhere | manual review + test | D03 |
| R004 response through the envelope helper | manual review (`httpx.WriteSuccess`) | H05 |
| R005, R014 wire schema only in `@hris/shared`, list shape | `contract` (one spec, generated types) | H01 |
| R006 route file default export | retired: Go `Register` function (A01) | A01 |
| R007 single write has error mapping | manual review | E03 |
| R008 exported function returns `unknown` | manual review | G02 |
| R009 no `z.coerce.*` | retired for the API; `apps/web` keeps F007 | H02 |
| R010 raw SQL writes UTC time | manual review of `queries.sql` | D07 |
| R012 floating promise | `lint` (`errcheck`) + review of goroutines | G06 |
| R013 no float rounding in modules | manual review | D07, S12 |
| L1, L2, L3, D1 layer direction | `arch` (`store-is-lowest-layer`) + review | A04 |
| B1 lib never imports modules | `arch:platform-never-imports-modules` + `depguard:platform-never-imports-modules` | A08 |
| C1, C2 no import cycles | `compiler` (Go forbids cycles) | A03 |
| N1, N2, N2b file suffixes, no repository layer | manual review (+ `depguard:no-database-sql` for ORMs) | A01, A05 |
| S1 no cross-feature import | `arch:module-never-imports-module` | A02 |
| module-folders, `internal/` baseline | retired: ADR 0031 has no baseline | A01 |
| prisma-client, single client | retired: one `pgxpool` per process (A06) | A06 |
| P1 pure calculation files | manual review | A09 |
| Q1–Q4 queue files use `bullConnection` | retired: River on Postgres (ADR 0034) | J07 |
| BSEC001 explicit permission on every module route | `sec` | S01 |
| BSEC002 handler reads the body | `sec` now checks that a route file uses `Validate` | H02 |
| BSEC003 unsafe raw SQL | `sec` (`fmt.Sprintf` SQL) + `depguard:no-database-sql` | D04 |
| BSEC004 credential field in a schema | `sec` (credential `json` tag in a module type) | H04 |
| BSEC005 worker validates `job.data` | retired: manual review | J06 |
| enum-parity, module-parity | `parity` (spec enums equal SQL enums) | G12, D06 |
| drift of generated code | `sqlc` and `contract` | H01, D06 |
| `nothing-imports-cmd`, `no-http-framework` | `arch` + `depguard` | A04, A06 |

Read the detail file for the reasons, examples, and the correct pattern.

## G — Go code (detail: `rules/go-code.md`)

| ID | Rule | Enforced by |
|---|---|---|
| G01 | MUST NOT use `any`, `interface{}`, or `map[string]any` for domain data. Use a concrete or generated type. `any` is allowed only at a JSON edge (`AppError.Details`) | review |
| G02 | MUST NOT return `any` from an exported function. Return the concrete or generated type | review |
| G03 | MUST log with `log/slog`; MUST NOT use `log`, `fmt.Print*`, or `println` in production code | `lint` (`depguard:no-std-log`) + review for `fmt.Print*` |
| G04 | MUST NOT use `unsafe`. MUST use the comma-ok form of a type assertion. Put an unavoidable conversion in a `platform` helper with a reason comment | `lint` (`gosec`) + review |
| G05 | MUST NOT silence a check: no `//nolint` without the linter name and a reason, no weaker `.golangci.yml`, no `//go:build ignore` to skip code | review |
| G06 | MUST handle every error. MUST NOT start a goroutine that has no owner: it needs a context, a wait, and a recovered panic. `_ =` needs a reason for a best-effort call | `lint` (`errcheck`, `staticcheck`) + review |
| G07 | SHOULD NOT ignore the `ok` of a map read, a type assertion, or an index. Check `err` and `nil` before use. Return `NotFound` for a missing row | review |
| G08 | MUST format with `gofmt` and keep imports in three groups: standard library, third party, module path | `fmt` |
| G09 | MUST NOT use a boolean parameter for a behavior switch. Use a named string type with constants, or an options struct | review |
| G10 | Retired (ADR 0031): Go has no barrel files; the package is the unit, and a package never re-exports another package. | — |
| G11 | SHOULD keep a function at 50 lines or less and 4 parameters or less after `ctx`. Split it, or pass a struct | review |
| G12 | MUST make illegal states unrepresentable: a Postgres `enum` + the same enum in the OpenAPI spec + the typed constants that sqlc and oapi-codegen generate. Never a free-text status | `parity` + review |
| G13 | MUST pass `go build ./...` and `go vet ./...` with no new error | `compiler` + verify |
| G14 | MUST write comments in English that explain **why**. Every exported identifier has a doc comment that starts with its name | review |
| G15 | MUST add a Go module only to `apps/api/go.mod`, commit `go.sum`, and give the reason in the PR. Pin a build tool with a `tool` line. Run `govulncheck` after a change | verify (`vulncheck`) + review |

## C — Concurrency and cost (detail: `rules/go-code.md`)

| ID | Rule | Enforced by |
|---|---|---|
| C01 | MUST NOT run unbounded CPU or memory work in a request (a large XLSX, an image decode). Cap the input, or move the work to a River job | review |
| C02 | MUST NOT keep request state in a package variable. A package variable holds only a constant, a compiled `regexp`, or a read-only table | review |
| C03 | MUST NOT start a detached goroutine for work that must succeed. Use a River job. A best-effort side effect needs a recovery path | review |
| C04 | MUST set a deadline on every outbound call: a request context, `http.Client.Timeout`, or `context.WithTimeout`. MUST build each HTTP request with a context | `lint` (`noctx`) + review |
| C05 | MUST bound parallel work: a fixed worker count or a channel semaphore, never one goroutine per row. Set `MaxWorkers` of every River queue | review |

## A — Architecture (detail: `rules/architecture.md`)

| ID | Rule | Enforced by |
|---|---|---|
| A01 | MUST follow the module layout of `apps/api/internal/modules/<module>/`: `routes.go` with `Register`, `handler*.go`, `service*.go`, `errors.go`, `queries.sql`, `store/` (sqlc output), `*_test.go`. No `shared/` folder. A new module also needs its own `sqlc.yaml` entry. A module is one flat package by default. A sub-feature with its own job, cache, or state machine, or a module above about 25 source files or 4,000 source lines, may become `modules/<module>/<sub>/` (never `<module>/internal/<sub>/`; ADR 0038). A sub-package imports only the module `core/` and `store/`, never the module root or a sibling. Nothing outside the module imports it. One `store/` per module. A sub-package with DB tests gets its own `dbtest` slot | review + `sqlc` + `arch` (`subpackage-imports-core-and-store-only`, `subpackage-is-private-to-module`) |
| A02 | MUST NOT import another module. Shared code moves to `apps/api/internal/platform/<pkg>` | `arch:module-never-imports-module` |
| A03 | MUST keep imports acyclic | `compiler` |
| A04 | MUST keep the layers: `cmd` → `modules` → `platform`; inside a module `routes` → `handler` → `service` → `store`. `store` imports no other package of its module. `platform` and `internal/contract` never import a module. Nothing imports `cmd`. A handler runs no SQL | `arch` (`platform-never-imports-modules`, `store-is-lowest-layer`, `nothing-imports-cmd`) + `depguard` + review |
| A05 | MUST keep data access in the service through `store` (sqlc), with no repository layer. A function that may join a transaction takes the `store.DBTX` of its caller | `depguard:no-database-sql` + review |
| A06 | MUST create singletons (`pgxpool`, Redis client, River client, storage, config, logger) only in `cmd/*` and `apps/api/internal/platform/*`, and hand them to modules through `deps.Deps`. Mount a module only in `apps/api/internal/app/app.go`. No DI container, no HTTP framework | `arch:no-http-framework` + `depguard:no-http-framework` + review |
| A07 | MUST NOT define an interface with one implementation. An interface exists for external IO (`deps.Storage`) and sits where it is used. Tests pass a fake | review |
| A08 | MUST keep `apps/api/internal/platform/**` free of module imports. It may hold domain code that two or more modules need, when the caller passes `store.DBTX` | `arch:platform-never-imports-modules` + `depguard:platform-never-imports-modules` |
| A09 | MUST keep a pure calculation function free of I/O and of clock reads. Pass `now time.Time` and values as arguments | review |

## E — Errors (detail: `rules/architecture.md`)

| ID | Rule | Enforced by |
|---|---|---|
| E01 | MUST return an `*httpx.AppError` with a stable `UPPER_SNAKE` code for every client-visible failure. Only `httpx.WriteError` renders | review |
| E02 | MUST NOT map every database error to one business error. Map the SQLSTATE or the sentinel you expect and return the rest with `%w` | review |
| E03 | MUST map constraint violations (23505 unique, 23503 foreign key, `pgx.ErrNoRows`) to business errors with `errors.As` and `errors.Is`. Never pre-check with a read (TOCTOU) | review + test |
| E04 | MUST NOT return internal error text to the client, and MUST NOT build a 500 by hand. `WriteError` logs once and returns a generic message | review |
| E05 | MUST NOT return a plain `error` for a client-visible case in a service. A plain wrapped error becomes a 500; use it for bugs, start-up, and workers | review |

## D — Data, SQL, and migrations (detail: `rules/data.md`)

| ID | Rule | Enforced by |
|---|---|---|
| D01 | MUST write each schema change as one goose file in `apps/api/migrations/` with `Up` and `Down`, one logical change each. MUST NOT edit a merged migration; a fix is a new one | `sqlc` + verify (`migrate`) + review |
| D02 | MUST index every foreign key and every column in `WHERE`, `ORDER BY`, or `JOIN` of a frequent query (B-tree, partial, GIN trigram for `ILIKE '%x%'`) | review |
| D03 | MUST wrap two or more writes that belong together in `db.InTx` and pass the `pgx.Tx` to every call | review + test |
| D04 | MUST write SQL only as a constant in a `queries.sql` file that sqlc compiles. MUST NOT build SQL with `fmt.Sprintf` or string concatenation. MUST NOT use an ORM or `database/sql` | `sec` (BSEC003) + `depguard:no-database-sql` + `sqlc` |
| D05 | MUST take a dynamic sort column from an OpenAPI `enum` and map it to a fixed `ORDER BY` branch in SQL, never from raw input | review |
| D06 | MUST keep the committed `store/` code equal to the generated code, and keep SQL enums equal to the spec enums | `sqlc` + `parity` |
| D07 | MUST store money and rates as `numeric(p,s)`, whole-unit counts as `integer`, calendar dates as `date`, and timestamps as `timestamp(3)` written with `now() AT TIME ZONE 'UTC'`. MUST NOT use float arithmetic or float rounding on money | review |
| D08 | MUST update counters and balances atomically (`SET x = x - $n WHERE x >= $n`, check the affected rows), never read-modify-write | test + review |
| D09 | MUST NOT run a query inside a loop over rows (N+1). Batch with `= ANY(@ids::type[])`, `unnest`, a join, or `pgx.Batch`. In a chunk or bulk writer, never loop a per-row shared helper; write one batched statement (L145) | review |
| D10 | MUST paginate lists with a hard `maximum` for `take` in the spec, `httpx.CheckListWindow` (`page × take` ≤ 10,000, ADR 0013), a stable tie-break order, and the paged list shape of `components/` | test + review |
| D11 | MUST choose the delete strategy per table: never (posted records), hard, soft (`deleted_at` + trash), or status. A NEW soft-delete table also has a partial index on active rows and a retention River job (archive after 90 days, delete the archive after 365 days) | review + test |
| D12 | MUST write a state transition as one conditional `UPDATE … WHERE status = … AND version = …` and check the affected rows, or as a locked check-then-act (D14). Wrong state → 409; stale version → 409 `STALE_VERSION` | test (T07) + review |
| D13 | MUST back every business invariant with a database constraint as well as the service check: `UNIQUE`, partial unique index, named `CHECK` | test (T07) + review |
| D14 | MUST do check-then-act in one transaction with the row locked (`SELECT … FOR UPDATE`) or a transaction-scoped advisory lock (`pg_advisory_xact_lock`). Take locks in the documented fixed order | test (T07) + review |

## H — HTTP and API contract (detail: `rules/api.md`)

| ID | Rule | Enforced by |
|---|---|---|
| H01 | MUST define every wire schema once, in `packages/contract/openapi/`. The Go types (`apps/api/internal/contract/api.gen.go`) and the TypeScript types (`packages/contract/src/api.gen.ts`) are generated and committed. A form schema in `packages/shared` declares the generated request type with `satisfies`. No hand-written copy of a wire type | `contract` + review |
| H02 | MUST validate every request body, query, and path against the spec: chain `d.Validate` (the request validator) after `RequirePerm` on every route, then decode into the generated type. MUST NOT read an unvalidated body | `sec` (BSEC002) + test |
| H03 | MUST declare path and query parameters in the spec with types and bounds, and read them with `r.PathValue` and `r.URL.Query()` only after `d.Validate` ran | review |
| H04 | MUST return generated contract types mapped from store rows, never a raw store row. No credential or token field in a module type | `sec` (BSEC004) + review |
| H05 | MUST return through `httpx.WriteSuccess(w, status, data)` and return an `*httpx.AppError` for a failure. Status codes: 200 read/update, 201 create, 202 job inserted, 4xx from `AppError` | review + test |
| H06 | MUST NOT make a breaking contract change without telling the user and updating `apps/web` in the same change. Never add a key to a response that a deployed client parses strictly (L034) | `contract` + verify (web gate) |
| H07 | MUST commit the migration (when the schema changes), the spec, `permissions.yaml`, and the generated files as the contract lock before consumers start. Register a route only with its real handler | `contract` + `parity` + review |

## S — Security (detail: `rules/security.md`)

| ID | Rule | Enforced by |
|---|---|---|
| S01 | MUST put `middleware.RequirePerm(key)` (or `RequireAnyPerm`) on every module route, after `Authenticate` and `RequireActive`, before `d.Validate`. The spec names the key in `x-permission`. Exceptions: the self-service routes of `apps/api/internal/modules/me/` (`x-permission: "-"`), the public routes of `auth`, and the three Settings lookup routes `GET /api/app/settings/lookups/...` (`Authenticate` and `RequireActive`, no key; ADR 0036 §8), and the organization lookups `GET /api/app/organization/lookups/...` (`Authenticate` and `RequireActive`, no key; BR24 of `organization`), and the eight named self-service routes of `attendance` under `/api/app/attendance/me/` (`x-permission: "-"`; each handler takes the employee from the token only, never from the request, and has an own-row test, 404 for another employee's row; the list is exact in `scripts/check-security-quality.ts`, a new route needs a rule change reviewed by another model family), and the 14 exact `/me/` routes of `permohonan`, `leave`, and `overtime` (the exact list is in `rules/security.md` → S01; the checker holds the same list) | `sec` (BSEC001) + test (T02) + review |
| S02 | MUST write the activity log on every mutating handler after the service succeeds (`activity.Writer`). A document with history also writes its change row in the same transaction | review + test |
| S03 | MUST NOT log secrets, tokens, passwords, cookies, or a request body. Log ids, counts, and outcomes as `slog` attributes | review |
| S04 | MUST read secrets from the environment through `config.Load()` only. Never commit `.env*` files with values | review |
| S05 | MUST check row ownership or scope in the service when a permission alone is not enough (IDOR). Out of scope → 404 | test + review |
| S06 | MUST bound every request body: the global `DefaultBodyLimit`, and `BodyLimit` or an upload exemption with its own larger limit. Check upload size before parsing | test + review |
| S07 | MUST NOT add CORS headers or browser headers to the API. The API listens on `127.0.0.1` and only the BFF calls it | review |
| S08 | MUST commit `go.sum`, run `govulncheck` (`vulncheck`) after a Go dependency change, and `bun run check:audit` after a JS dependency change | verify + CI |
| S09 | Tenant isolation: HRIS has no tenant (`AGENTS.md` → Open decisions). MUST NOT claim isolation between organizations. Scope rules use S05 | review |
| S10 | MUST compute authority and money fields on the server: prices, totals, status, document numbers, actor, timestamps. Request types carry ids, quantities, and user text | test + review |
| S11 | MUST require an `idempotency_key` (UUID) on every request that posts a balance, money, or a document. Store scope + key + request hash with a unique constraint in the same transaction as the effect | test (T08) + review |
| S12 | MUST enforce money and quantity invariants: positive amounts unless zero is valid, `CHECK` constraints, exact decimal arithmetic, no float | test + review |
| S13 | MUST NOT update or delete a posted balance change, approved document, or financial record. A correction is a reversal row that references the original | test + review |
| S14 | MUST guard sensitive actions with separation of duties: a dedicated permission key, a required reason, a before/after history row. An actor cannot decide their own document, manage their own account, or grant a permission they do not hold | test + review |
| S15 | MUST rate limit abuse-prone endpoints (login, refresh, export) per account and per IP, with `middleware.RateLimit` | test + review |
| S16 | MUST verify every inbound external callback (signature, timestamp, unique event id). HRIS has no inbound webhook today | review |
| S17 | MUST NOT add an update or delete path to a domain history table. The activity log is operational and can be cleaned; it is not the legal audit | review |
| S18 | MUST protect exports: read or `*:export` permission, a row cap checked before rendering, formula-injection escaping, an activity log entry | test + review |
| S19 | MUST validate uploads: size limit, type by magic bytes, random storage keys (`storage.GenerateKey`), presigned URLs for download | test + review |
| S20 | MUST keep each identity on its own route group: `/api/app/*` accepts only an access token, `/api/auth/refresh` only a refresh token, and every route except `GET /health` first passes `BFFCredential`. Never read the identity or role from a path, header, or body field | test + review |
| S21 | MUST NOT fetch a URL that a user, a setting, or a job payload supplies unless it passes a host allowlist with private addresses blocked. HRIS has no such URL today | test + review |
| S22 | MUST bound the cost of every request: the 60 s request context (`middleware.Timeout`), a hard `take` maximum, `BodyLimit`, `maxLength` and `maxItems` in the spec, an index for each free-text search, and a database `statement_timeout` (gap: none today) | review + test |
| S23 | MUST treat third-party responses as untrusted input: validate the shape, set a timeout and a size cap, re-check any value that changes money or status | review |
| S24 | MUST keep the deployed surface known: no debug or documentation route. Outside `BFFCredential` only `GET /health` is public | review + test |
| S25 | MUST store credentials safely: passwords with argon2id (`apps/api/internal/platform/auth/password.go`), refresh tokens that rotate per use and stay revocable, revocation on a password or role change | test + review |
| S26 | MUST NOT write user input into a log message string, a header, or a redirect target unescaped. Use `slog` attributes; header values carry no CR or LF | review |

OWASP Top 10:2025 and API Top 10:2023 map to these rules in `rules/owasp.md`; every security review reports each item.

## J — Background jobs (detail: `rules/jobs.md`)

| ID | Rule | Enforced by |
|---|---|---|
| J01 | MUST run job workers in `cmd/worker`, never in the API process. The API only inserts jobs through the insert-only client | review |
| J02 | MUST insert a job that must commit with its data in the same transaction (`InsertTx`). A best-effort job is inserted after the commit and has a recovery path | review + test |
| J03 | MUST make every worker idempotent and let River unique options stop a duplicate of a long run | test + review |
| J04 | MUST put only ids, mode, and the actor email in a job `Args` struct. Bulk data stays in Postgres. No secrets | review |
| J05 | MUST let River own the retry (`MaxAttempts`, default backoff). Cancel a job that can never succeed with `river.JobCancel`. Record a final failure where users need it | review |
| J06 | MUST keep workers thin: validate the `Args`, call one service function, record the output | review (BSEC005 retired) |
| J07 | MUST name each job kind with a constant in `apps/api/internal/platform/jobs/jobs.go`, never rename a stored kind, and register the worker in `apps/api/cmd/worker/jobs.go` | review |
| J08 | MUST NOT put a job in Redis. River tables live in the main Postgres; Redis holds only the rate limit, the act-as keys, and the BFF session | review |
| J09 | MUST register cron work as a `river.PeriodicJob` with a fixed `ID`. A business time uses `Asia/Jakarta` (UTC+7, no daylight saving) | review + test |
| J10 | MUST store progress and results that users need after River removes the finished job in Postgres domain tables | review |

## T — Tests (detail: `rules/testing.md`)

| ID | Rule | Enforced by |
|---|---|---|
| T01 | MUST test every exported service function: success plus every business error it can return (`Status` and `Code` of the `*httpx.AppError`) | review |
| T02 | MUST have at least one route test per endpoint through `httptest` on the registered mux. Protected endpoints test 401 and, when they check a permission, 403. A self-service route (S01 exception) tests 401 and own-row scope, and has no 403 test | review |
| T03 | MUST start a bug fix with a test that fails for the bug | review |
| T04 | MUST use the real test Postgres and Redis through `apps/api/internal/platform/db/dbtest`. MUST NOT fake the database. A fake is allowed only for external IO (`deps.Storage`, the clock) | review |
| T05 | MUST NOT use `t.Skip`, delete assertions, narrow `-run`, or loosen a gate to make it pass | review |
| T06 | MUST name tests as behavior sentences and keep them independent: unique fixture prefix, scoped cleanup, no dependence on test order | review |
| T07 | MUST test concurrency for every function that moves a balance or money or changes a status: N parallel goroutines or a deterministic race behind a held lock. Assert the invariant | review |
| T08 | MUST test idempotency for every S11 endpoint: replay → one effect; other payload → 409; parallel identical calls → one effect; key scoped per actor | review |
| T09 | SHOULD prove list and detail endpoints have no N+1. HRIS has no statement-count helper yet, so review D09 by hand and record the gap | review |
| T10 | Tenant isolation tests: not applicable (S09); test scope rules (S05) instead | review |
| T11 | MUST turn each row of the module's abuse-case table (`docs/modules/<module>/README.md`) into a test | review |
| T12 | MUST NOT run k6 or other load tests without the user's explicit yes; the repo has no k6 runner | review |
| T13 | MUST take golden fixture values from the business rule by hand, with the approver, date, and change reason per case; never delete a case (ADR 0019) | `scripts/check-golden-fixtures.ts` (its folder still names the deleted TypeScript path; open item) |
