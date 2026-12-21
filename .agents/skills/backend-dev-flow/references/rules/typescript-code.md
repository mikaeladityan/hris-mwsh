# Rules G and C — Go Code, Concurrency, Dependencies

This file keeps its old name so that links from other skills stay valid. It holds the Go rules.

`apps/api/go.mod` pins Go 1.27.5. `bun run --cwd apps/api gate` runs `go vet`, the `gofmt` check,
`golangci-lint` (`apps/api/.golangci.yml`: the `standard` set plus `depguard`, `errorlint`, `gosec`,
`bodyclose`, `noctx`, `sqlclosecheck`, `rowserrcheck`), `sqlc diff`, and the archtest. When a check
rejects code, fix the code. Do not weaken the check. Review covers what no linter covers.

## G01 — No `any` for domain data

`any` switches the type checker off for every value it touches. No linter of the gate enforces
this rule, so review does.

```go
// ❌
func apply(row any) any
var meta map[string]any

// ✅ the generated or concrete type
func apply(row store.Division) contract.ResponseDivision
```

| Case | Anti-pattern | Use instead |
|---|---|---|
| Request body | `map[string]any` | The generated type of `internal/contract` |
| Query result | `[]map[string]any` | The row struct that sqlc generates |
| Transaction | `tx any` | `store.DBTX` or `pgx.Tx` |
| Error detail | `any` | `AppError.Details` only (the JSON edge), or a typed slice such as `[]issue` |

## G02 — No lazy `any` returns

An exported function returns a concrete type: `contract.ResponseDivision`, `store.Division`.
`any` is right only where the shape is unknown: a JSON edge, a generic helper with a type parameter.
Prefer generics (`func decodeBody[T any](r *http.Request) (T, error)`) over `any`.

## G03 — Log with `log/slog`

`apps/api/internal/platform/logging` builds the JSON `slog.Logger`. `depguard:no-std-log` refuses
the `log` package. Use the context forms (`slog.WarnContext(ctx, …)`) and attributes. `fmt.Print*`
has no linter: review rejects it. Never log a request body, a token, or a password (S03).

```go
slog.ErrorContext(ctx, "enqueue cleanup failed", "error", err.Error(), "account_id", accountID)
```

## G04 — No `unsafe`, no unchecked assertion

`gosec` flags `unsafe`. Use the comma-ok form: `v, ok := x.(T)`. When a library forces a
conversion, put it in one `platform` helper with a comment that names the limitation.

## G05 — Do not silence a check

`//nolint:<linter> // <reason>` is allowed only with the linter name and a reason, as in the code
of `apps/api/internal/platform/httpx/middleware/bff.go`. Never widen `exclusions` in `.golangci.yml` to
hide a finding. The exclusions today are generated code (`internal/contract/api.gen.go`, `store/`)
and `gosec`, `noctx` in test files.

## G06 — Handle every error, own every goroutine

An ignored error is invisible. `errcheck` runs in the standard set. A goroutine without an owner
leaks, and a panic in it ends the process.

```go
// ❌ the error vanishes
w.audit.LogAs(logCtx, actor, target, activity.Clean, desc)

// ✅ a deliberate best effort logs the error and says why it does not fail the work
if err := w.audit.LogAs(logCtx, actor, target, activity.Clean, desc); err != nil {
    w.log.ErrorContext(ctx, "write cleanup log", "error", err.Error())
}
```

`activity.Writer.Log` is fail-safe by design: it logs its own write error. `_ = tx.Rollback(ctx)`
is allowed only for a rollback after a failure, with a comment.

A goroutine needs a context to stop it, a `sync.WaitGroup` or channel to wait for it, and a
`recover` when a panic must not end the process. Work that must succeed is a River job (C03).

## G07 — Check before use

Check `err` first, then use the value. A map read, an index, and a type assertion carry an `ok`
or a bounds check. A missing row is `pgx.ErrNoRows` mapped to `NotFound` (E03), not a zero value.

## G08 — Formatting and imports

`gofmt` is the format (`fmt:check` script). Group imports: standard library, third party, then
`github.com/mikaeladityan/hris-mwsh/apps/api/...`. Use an alias only for a name clash
(`platformauth`, `goredis`, `platformstore`).

## G09 — Named types, not boolean flags

```go
// ❌ what does `true` mean at the call site?
execute(ctx, id, true)
// ✅
type Mode string
const (ModeSkip Mode = "skip"; ModeUpdate Mode = "update")
execute(ctx, id, ModeUpdate)
```

## G10 — Retired (ADR 0031)

Go has no barrel file. A package is the unit, and a package never re-exports the symbols of another package.

## G11 — Small functions

A long service function usually mixes validation, persistence, and side effects. Extract
unexported helpers. More than four parameters after `ctx` → pass a struct.
`context.Context` is always the first parameter of a function that does I/O.

## G12 — Make illegal states unrepresentable

A status is a Postgres `enum` in a goose file, the same values as a spec `enum` in
`packages/contract/openapi/components/`, and the typed constants that sqlc and oapi-codegen
generate. `bun scripts/check-parity.ts --strict` fails when the spec enum and the SQL enum differ.
Variants with different fields are separate generated types or a `oneOf` in the spec.
Never type a status as `string` in a module.

## G13 — Build and vet

`bun run --cwd apps/api typecheck` (`go build ./...`) and `go vet ./...` pass with no new error.
A contract change also needs `bun run --cwd packages/contract gate` and the web gate (H06).

## G14 — Comments and docs

- English. Explain **why**: constraint, business rule, trade-off, lock order. Do not narrate the code.
- Every exported identifier has a doc comment that starts with its name.
- Name the contract section when code implements one (`// BR3: …`, `// ADR 0034 item 5`).
- Name the lock order next to the primitive that takes the locks.

## G15 — Dependencies

- Add a Go module only in `apps/api` (`go get <module>`), and commit `go.mod` and `go.sum`.
- Build tools are `tool` lines of `go.mod` (`golangci-lint`, `oapi-codegen`, `goose`, `sqlc`,
  `govulncheck`). Run them with `go tool <name>`. No global install.
- Run `bun run --cwd apps/api vulncheck` after a change. Say in the PR why the standard library is not enough.
- Never add an HTTP framework, an ORM, or a second driver (`depguard`).
- A JS package goes only in the workspace that uses it, with `bun add`; run `bun run check:audit`.
- The list of direct dependencies is `../dependencies.md`.

## C01 — Bound the work of a request

One slow request holds a goroutine, a pool connection, and memory.

| Risk | Use instead |
|---|---|
| Parse a large XLSX or CSV, or render a big file, in the request | Cap the rows in a preview, then a River job (`backend-jobs`) |
| Decode a large image | Check size and type first (`apps/api/internal/modules/me/image.go`), bounded input |
| Read a whole body into memory | `http.MaxBytesReader` through `middleware.BodyLimit` (S06) |

## C02 — No request state in package variables

A package variable lives for the whole process and is shared by every request. Allowed: a
constant, a compiled `regexp`, a read-only table, a `sync.Once` for a lazy singleton in `platform`.
Not allowed: a cache of request data without a bound and an owner. Hold dependencies in a struct
that `Register` builds from `deps.Deps`.

## C03 — No fire-and-forget for required work

A detached `go func()` loses its error and dies with the process. Use it only for a best-effort
side effect that has a recovery path. Work that must happen is a River job (J01, J02).

## C04 — Deadlines on outbound calls

Every outbound call has a deadline: the request context (the `Timeout` middleware sets 60 s),
`http.Client.Timeout`, or `context.WithTimeout`. Build each HTTP request with
`http.NewRequestWithContext` (`noctx` checks this). Cap the response body size. HRIS has no outbound
HTTP call today; object storage uses the `minio-go` client with the request context.

## C05 — Bound parallel work

One goroutine per row on user-sized input drains the pool. Use a fixed number of workers or a
buffered channel as a semaphore. Set `MaxWorkers` for each River queue (`platform/jobs` sets 10 on
the default queue). A report read uses a fixed number of set-based statements instead of
parallel per-id queries (L392).
