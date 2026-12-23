# Dependencies, Build Config, and CI

Add a Go module only to `apps/api/go.mod` (G15). Run `bun run --cwd apps/api vulncheck` after a Go
dependency change (S08). Add a JS package only to the workspace that uses it, with `bun add`, and run
`bun run check:audit`. CI installs JS with `bun install --frozen-lockfile`, so commit `bun.lock`. Commit `go.sum`.

## Audit ignores (JS)

`bun run check:audit` runs `bun audit` with one `--ignore` per row of this table. Add a row only when
all three conditions are true:

1. No fixed version can be installed.
2. The package is dev-only: `bun audit --production` passes.
3. The user accepts the risk.

Remove the row when the upstream fix ships. Before you deny a dependency bump as out of scope, trace each advisory with `bun pm why` (L265).

| Advisory | Package | Path | Reason | Exit condition | Accepted |
|---|---|---|---|---|---|
| GHSA-g3hv-75wg-m249 (moderate, DoS) | `minimatch` 10.2.x | `archunit` 2.5.5 (dev, `apps/web`) | The fix is `minimatch` 11.0.1 or later, and 11.x removes `makeRe`; `archunit` calls it, so an override breaks the web arch tests. Only static repo glob patterns reach it | `archunit` supports `minimatch` 11 ([ArchUnitTS #122](https://github.com/LukasNiessen/ArchUnitTS/issues/122)) | user, 2026-11-24 (plan `2026-11-24-data-retention` T25) |
| GHSA-c859-jr93-m5j4 (moderate, `escape()` output) | `minimatch` 10.2.x | `archunit` 2.5.5 (dev, `apps/web`) | The fix is `minimatch` 11.0.8 or later; the same `makeRe` limit as the row above applies. Only static repo glob patterns reach it | `archunit` supports `minimatch` 11 ([ArchUnitTS #122](https://github.com/LukasNiessen/ArchUnitTS/issues/122)) | user, 2026-12-21 (plan `2026-12-21-deps-audit` T2) |

The root `overrides` pin `brace-expansion` per major line (1.1.21, 2.1.7, 5.0.12) to the fixed
versions. Remove an override when every dependent range already resolves to a fixed version.
When you override a package that has a companion package, pin the companion to the same version.
`seroval-plugins` 1.8.0 needs `seroval` 1.8.0 (L288).

## Root `package.json`

- `packageManager: "bun@1.4.5"`. `bun run check:bun` (`scripts/check-bun-version.ts`) fails on another Bun version.
- Workspaces: `apps/*`, `packages/*`. Turbo runs the package tasks.
- Root scripts: `gate` (check:bun + `turbo run gate`), `check`, `test`, `typecheck`, `build`,
  `check:parity`, `check:workflow`, `check:skills`, `check:security`, `check:audit`, `test:scripts`, `typecheck:scripts`.

## `apps/api/go.mod` — direct requires

Go 1.27.5 (`go 1.27.5`). The direct `require` block:

| Module | Use |
|---|---|
| `github.com/jackc/pgx/v5` | PostgreSQL driver and `pgxpool` (`platform/db`); the sqlc `pgx/v5` driver |
| `github.com/pressly/goose/v3` | Migrations (`cmd/migrate`, embedded files) |
| `github.com/riverqueue/river`, `…/riverdriver/riverpgxv5`, `…/rivertype` | River jobs on Postgres (`platform/jobs`, ADR 0034) |
| `github.com/robfig/cron/v3` | Schedule parsing for a periodic job (`modules/auth/jobs.go`) |
| `github.com/redis/go-redis/v9` | Redis client: rate limit, act-as keys (`platform/redis`) |
| `aidanwoods.dev/go-paseto` | PASETO v3.local tokens (`platform/auth/tokens.go`) |
| `github.com/alexedwards/argon2id` | Password hashing (`platform/auth/password.go`) |
| `github.com/caarlos0/env/v11` | Environment parsing (`platform/config`) |
| `github.com/getkin/kin-openapi` | The request validator built from the spec (`httpx/middleware/validator.go`) |
| `github.com/oapi-codegen/runtime` | Runtime of the generated contract code |
| `github.com/minio/minio-go/v7` | S3-compatible object storage (`platform/storage`) |
| `github.com/google/uuid` | Random ids and storage keys |
| `golang.org/x/image` | Image re-encoding for avatar and signature (`modules/me/reencode.go`) |

The `tool` block pins the build tools. Run each with `go tool <name>` from `apps/api`: `golangci-lint`
(`github.com/golangci/golangci-lint/v2/cmd/golangci-lint`), `oapi-codegen`, `goose`, `sqlc`, `govulncheck`.
The long `// indirect` block is the tool and library closure; do not edit it by hand (`go mod tidy`).
Not allowed: an HTTP framework, an ORM, `database/sql` drivers beside pgx (`depguard`).

## Go build config

- `apps/api/.golangci.yml`: `golangci-lint` v2, `default: standard` plus `depguard`, `errorlint`, `gosec`, `bodyclose`, `noctx`, `sqlclosecheck`, `rowserrcheck`; the `gofmt` formatter. Generated code (`internal/contract/api.gen.go`, `store/`) is excluded.
- `apps/api/sqlc.yaml`: one entry per package that owns queries; `schema: migrations`; the `pgx/v5` driver; output in `store/`. A new module adds an entry (A01).
- `apps/api/internal/contract/oapi-codegen.yaml`: the generator config for `api.gen.go`.
- Never relax these files to get green (G05).

## Web and contract packages (what matters for backend work)

| Package | What backend work needs from it |
|---|---|
| `packages/contract` (`@hris/contract`) | The spec, `permissions.yaml`, the generators; devDependencies `@redocly/cli` (bundle, lint) and `openapi-typescript`. Gate: `bun run --cwd packages/contract gate` |
| `packages/shared` (`@hris/shared`) | Form and URL-filter Zod schemas that `satisfies` the contract types; depends on `@hris/contract` and `zod`. Never add a server package |
| `apps/web` runtime | `@tanstack/react-start` (the BFF server functions), `ioredis` (the BFF session store, ADR 0033), `@hris/contract`, `@hris/shared`, `zod` (forms only), `react-hook-form`, `@tanstack/react-query` |

The BFF calls the Go API with the shared secret (`BFF_SECRET`) and the client IP. A change to the API
header names (`X-BFF-Secret`, `X-Client-IP`) is a change to `apps/web/src/lib/api.server.ts` too.

## `turbo.json`

The Go tasks of `@hris/api` run `go` commands through the `apps/api/package.json` scripts, with explicit inputs:

| Task | Inputs |
|---|---|
| `@hris/api#build`, `@hris/api#typecheck` | `go.mod`, `go.sum`, `cmd/**`, `internal/**`, `migrations/**` |
| `@hris/api#gate` | the same plus `sqlc.yaml` and `.golangci.yml` |
| `@hris/api#test` | `dependsOn: ["^build"]`, never cached: it depends on the database |

## CI (`.github/workflows/sop-gate.yml`)

| Job | Runs |
|---|---|
| `workflow` | `check:workflow`, `check:skills`, root tooling tests and typecheck |
| `sop-gate` | `bun install --frozen-lockfile`, `bunx turbo run gate --concurrency=1` (Go gate, contract gate, web gate), `bun run vulncheck` in `apps/api`, `check-parity.ts --strict`, frontend greps |
| `security-quality` (`SECURITY QUALITY`) | `bun run check:security` against the PR base |
| `backend-integration` | Postgres and Redis services, `go run ./cmd/migrate`, `go test -race -count=1 -timeout 30m ./...` in `apps/api` |
| `frontend-ui` | `bun run test:ui` in `apps/web` |
| `backend-migration` | A disposable Postgres, `go run ./cmd/migrate up`, then `status` |
| `positions`, `ci-ok` | Team positions, golden fixtures, and the one check to read before a merge |

A new required environment variable for tests goes into the `env:` block of the job that needs it.
