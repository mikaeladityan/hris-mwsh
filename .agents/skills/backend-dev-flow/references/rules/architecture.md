# Rules A and E — Architecture and Errors

ADR 0031 owns the design. The machine checks are in `apps/api/internal/archtest/archtest.go`
and the `depguard` rules of `apps/api/.golangci.yml`.

## A01 — Module layout

```text
apps/api/internal/modules/<module>/
├─ routes.go          # Register(mux *http.ServeMux, d deps.Deps): patterns and middleware chains
├─ handler.go         # decode the request, call the service, write the envelope (handler_<topic>.go when large)
├─ service.go         # business rules and data access through store/ (service_<topic>.go when large)
├─ errors.go          # module-private *httpx.AppError factories
├─ queries.sql        # sqlc input: the only place for SQL
├─ store/             # sqlc output, generated and committed; never edit by hand
├─ jobs.go            # only a module with a River job: Args, worker, RegisterJobs
└─ *_test.go
```

- A module needs its own entry in `apps/api/sqlc.yaml` (`queries`, `out: internal/modules/<module>/store`).
- No `shared/` folder. Code that two modules need moves to `apps/api/internal/platform/<pkg>` (A02, A08).
- The file split inside a module is free. It must not add a new layer: no `repository`, `dao`, or `usecase` package.
- A module exposes only `Register` (and `RegisterJobs` when it owns a job). Nothing else is imported from outside.
- Auth, me, rbac, user, master, and activitylog are the modules today. The `activitylog` module
  still uses the file names `route.go`, `controller.go`, and `schema.go`; new code follows the names above.
- Scaffold a new module by copying a neighbor (`backend-module`).

## A02 — No module imports another module

`arch:module-never-imports-module` fails an import from `internal/modules/<a>` to `internal/modules/<b>`.
Shared domain code moves to `apps/api/internal/platform/<pkg>`. ADR 0030 and its allowed-edge list
do not apply to Go: no module pair is allowed.

```go
// ❌ the user module reaches into the rbac module
import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"

// ✅ the shared primitive lives in platform; both modules call it
import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
```

A foreign key to the table of another module is allowed. A query against the tables of another
module needs a reason in review: prefer a `platform` function that owns the invariant.

## A03 — Acyclic imports

The Go compiler refuses an import cycle. If package A needs B and B needs A, move the shared
part to `apps/api/internal/platform/` or turn one direction into a job (`backend-jobs`).

## A04 — Layer responsibilities

| Layer | Does | Does not |
|---|---|---|
| `routes.go` | One `route(pattern, perm, handler, guards...)` call per endpoint; the chain `Authenticate` → `RequireActive` → `RequirePerm` → extra guards → `d.Validate` | Business logic, SQL |
| handler | Read validated input, take the user from the context, one service call, activity log, `httpx.WriteSuccess` | Business `if`s, SQL, transactions, loops over data |
| service | Business rules, `db.InTx`, locks, mapping store rows to contract types, job inserts | Import `net/http` types for decisions, know HTTP status codes except through `*httpx.AppError` |
| `store/` | Generated sqlc methods | Import any other package of its module |

Machine checks:
- `arch:store-is-lowest-layer`: a `store` package imports no non-store package of its own module.
- `arch:platform-never-imports-modules`: `internal/platform/**` and `internal/contract` import no module.
- `arch:nothing-imports-cmd`: only a binary under `cmd/` is a root.
- "A handler runs no SQL" and "a service never decides with `http.ResponseWriter`" are review checks.

```go
// ❌ transport leaks into the domain
func getDivision(w http.ResponseWriter, r *http.Request) error { /* pool.QueryRow(...) in the handler */ }

// ✅
func (h *handler) get(w http.ResponseWriter, r *http.Request) error {
    row, err := readDivision(r.Context(), h.pool, r.PathValue("id"))
    if err != nil { return err }
    httpx.WriteSuccess(w, http.StatusOK, row)
    return nil
}
```

## A05 — The service is the data-access layer

HRIS has no repository layer. A service:
- is a set of functions or one small struct on the pool; no static type with one method per query;
- calls the generated `store.New(db)` where `db` is `store.DBTX` (a pool or a `pgx.Tx`);
- takes `db store.DBTX` when a caller may pass its transaction; the caller opens it with `db.InTx` (D03);
- maps store rows to generated contract types before it returns (H04).

`depguard:no-database-sql` refuses `database/sql` drivers and ORMs (`lib/pq`, `sqlx`, `gorm`).

## A06 — Wiring

| Singleton | Where |
|---|---|
| Config | `apps/api/internal/platform/config` (`caarlos0/env`, read at start; a missing value stops the process) |
| `pgxpool.Pool` | `apps/api/internal/platform/db` (`db.NewPool`), one per process |
| Redis client | `apps/api/internal/platform/redis` |
| River clients | `apps/api/internal/platform/jobs` (insert-only for the API, worker client for `cmd/worker`) |
| Object storage | `apps/api/internal/platform/storage`, behind the `deps.Storage` interface |
| Logger | `apps/api/internal/platform/logging` (`log/slog` JSON) |

`apps/api/internal/app/app.go` builds one `deps.Deps` and calls each module's `Register`. A new
module adds one `Register` line there. No package-level global holds a client. No DI container.
`arch:no-http-framework` and `depguard:no-http-framework` refuse every HTTP framework: the router is `net/http`.

## A07 — No single-implementation abstractions

An interface with one implementation adds indirection and buys nothing: tests use the real
database (T04). External IO sits behind a small interface that the consumer defines
(`deps.Storage` for object storage). Tests pass a fake that records calls.
`docs/architecture/0005-dependency-direction.md` maps each DI term to this repo.

## A08 — `platform` imports no module

`apps/api/internal/platform/**` and `apps/api/internal/contract` never import
`apps/api/internal/modules/**`. A `platform` helper takes plain values or the caller's
`store.DBTX` and returns plain values. The module service applies the business rule.
Domain code that two or more modules need (RBAC assignment checks in `platform/rbac`) belongs here.

## A09 — Pure calculation has no I/O

A pure calculation function does no I/O and reads no clock, so golden tests stay stable.
Pass `now time.Time` and database values as arguments. The `deps.Deps.Now` field is the clock of a module.
No machine check exists in Go: review reads imports of such a file (no `pgx`, no `net/http`, no `time.Now`).

## E01 — `*httpx.AppError` with a stable code

`apps/api/internal/platform/httpx/errors.go` defines the only error type a service returns for a client-visible case:

| Constructor | Status | Default code |
|---|---|---|
| `httpx.BadRequest` | 400 | `BAD_REQUEST` |
| `httpx.Unauthorized` | 401 | `UNAUTHORIZED` |
| `httpx.Forbidden` | 403 | `FORBIDDEN` |
| `httpx.NotFound` | 404 | `NOT_FOUND` |
| `httpx.Conflict` | 409 | `CONFLICT` |
| `httpx.PayloadTooLarge` | 413 | `PAYLOAD_TOO_LARGE` |
| `httpx.Validation` | 422 | `VALIDATION_ERROR` + `details` |
| `httpx.TooManyRequests` | 429 | `TOO_MANY_REQUESTS` |
| `httpx.Storage` | 502 | `STORAGE_ERROR` |
| `httpx.ServiceUnavailable` | 503 (+ `Retry-After`) | `SERVICE_UNAVAILABLE` |

Pass a specific `code` for every business case the frontend must tell apart. The message is
Indonesian and safe to show. Keep repeated errors in a module-private factory in `errors.go`:

```go
func errUserNotFound() *httpx.AppError { return httpx.NotFound("User tidak ditemukan", "") }
```

Codes are `UPPER_SNAKE`, prefixed by the area when names would clash. A new business case is a
new `code`, not a new constructor. Add a constructor only for a new HTTP status that several modules need.

## E02 — Map only what you expect

```go
// ❌ every failure becomes "duplicate"
if err != nil { return httpx.Conflict("Nama sudah digunakan", "", nil) }

// ✅ map the known cases, wrap the rest (becomes a logged 500)
switch {
case pgCode(err) == pgUniqueViolation:
    return httpx.Conflict("Kode sudah digunakan", "", nil)
case errors.Is(err, pgx.ErrNoRows):
    return errNotFound()
default:
    return fmt.Errorf("create division: %w", err)
}
```

`pgCode` in `apps/api/internal/modules/user/errors.go` reads the SQLSTATE through `errors.As` on
`*pgconn.PgError`. Several modules keep a private copy. A shared helper belongs in `platform` (A08).

## E03 — Constraint violations become business errors

Do not check with a read and then write: another request can write between the two statements
(TOCTOU). Let the constraint decide, then map the error:

| Database signal | Meaning | Typical mapping |
|---|---|---|
| SQLSTATE `23505` | unique violation | 409 or 400 with a business message (match `ConstraintName` for several unique keys) |
| SQLSTATE `23503` | foreign key | 409 "masih dipakai" |
| `pgx.ErrNoRows` | no row | 404 |
| SQLSTATE `40001`, `40P01` | serialization failure, deadlock | retry once, or 409 "coba lagi" |

Project standard: a duplicate is a **409 or 400** with a business message; a lock conflict, a
foreign-key RESTRICT with children, a state or version conflict is **409**. Wrap the rest with `%w`.

## E04 — Do not leak internals

`httpx.WriteError` logs an unknown error once with `slog`, and returns
`500 INTERNAL_SERVER_ERROR` with the message `Internal Server Error`. Never put a database
message, a file path, or a stack in an `AppError` message. Never build a 500 by hand.

## E05 — A plain error stays at the edges

A plain `error` returned from a service becomes a 500. Use it only where no client waits:
start-up (`cmd/*`), River workers (a failed job; River retries it), and invariant breaks that mean a bug.
Always wrap it: `fmt.Errorf("<what failed>: %w", err)`.
