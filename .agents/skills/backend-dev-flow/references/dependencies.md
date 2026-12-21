# Dependencies, Type Checking, and Build Config

Add a package only to the workspace that uses it, with `bun add` (G15). Run `bun run check:audit` after a
dependency change (S08). CI installs with `bun install --frozen-lockfile`, so commit `bun.lock`.

## Audit ignores

`bun run check:audit` runs `bun audit` with one `--ignore` per row of this table. Add a row only when
all three conditions are true:

1. No fixed version can be installed.
2. The package is dev-only: `bun audit --production` passes.
3. The user accepts the risk.

Remove the row when the upstream fix ships.

Before you deny a dependency bump as out of scope, trace each advisory with `bun pm why` (L265).

| Advisory | Package | Path | Reason | Exit condition | Accepted |
|---|---|---|---|---|---|
| GHSA-g3hv-75wg-m249 (moderate, DoS) | `minimatch` 10.2.x | `archunit` 2.5.5 (dev) | The fix is `minimatch` 11.0.1 or later, and 11.x removes `makeRe`; `archunit` calls it, so an override breaks the arch tests. Only static repo glob patterns reach it | `archunit` supports `minimatch` 11 ([ArchUnitTS #122](https://github.com/LukasNiessen/ArchUnitTS/issues/122)) | user, 2026-11-24 (plan `2026-11-24-data-retention` T25) |
| GHSA-c859-jr93-m5j4 (moderate, `escape()` output) | `minimatch` 10.2.x | `archunit` 2.5.5 (dev) | The fix is `minimatch` 11.0.8 or later; the same `makeRe` limit as the row above applies. Only static repo glob patterns reach it | `archunit` supports `minimatch` 11 ([ArchUnitTS #122](https://github.com/LukasNiessen/ArchUnitTS/issues/122)) | user, 2026-12-21 (plan `2026-12-21-deps-audit` T2) |

The root `overrides` pin `brace-expansion` per major line (1.1.21, 2.1.7, 5.0.12) to the fixed
versions. Remove an override when every dependent range already resolves to a fixed version.
When you override a package that has a companion package, pin the companion to the same version.
`seroval-plugins` 1.8.0 needs `seroval` 1.8.0 (L288).

## Root `package.json`

- `packageManager: "bun@1.4.5"`. `bun run check:bun` (`scripts/check-bun-version.ts`) fails on
  another Bun version; the API `test` script runs it first.
- Workspaces: `apps/*`, `packages/*`. Turbo runs the package tasks.
- Root scripts: `gate` (check:bun + `turbo run gate`), `check`, `test`, `typecheck`, `build`,
  `check:parity`, `check:workflow`, `check:security`, `check:audit`, `test:scripts`, `typecheck:scripts`.

## `apps/api/package.json` — runtime dependencies

| Package | Use |
|---|---|
| `hono` | HTTP framework, middleware, validator, RPC types |
| `@prisma/client`, `@prisma/adapter-pg`, `pg` | Prisma 7 on a `pg` Pool (`src/config/prisma.ts`) |
| `prisma` (dev) | CLI: `migrate`, `generate`, `validate` |
| `zod` | Validation; schemas come from `@hris/shared` |
| `@hris/shared` (`workspace:*`) | Wire contract, enums, permission registry |
| `bullmq`, `ioredis` | Queues and Redis |
| `paseto` | PASETO v3.local tokens (`src/lib/paseto.ts`) |
| `envalid` | `src/config/env.ts` |
| `winston` | `src/lib/logger.ts` |
| `csv-parse` | CSV import parsing (`src/lib/csv.ts`) |
| `googleapis` | Google Sheets mirror (`src/lib/google-sheets.ts`) |
| `sharp` | Image processing (`src/lib/image.ts`) |
| `slugify`, `uuid`, `fast-xml-parser` | Slugs, ids, XML parsing |
| `archunit`, `ts-morph` (dev) | Architecture tests and the convention linter |

S3 uses Bun's built-in `S3Client` (`src/lib/s3.ts`); do not add an AWS SDK.

## `packages/shared/package.json`

- Depends only on `zod`. Exports `"./*": "./src/*.ts"`, so consumers import
  `@hris/shared/<path>/<file>` without a build step.
- Scripts: `check:conventions` (R009), `typecheck`, `check`, `gate` (conventions + tsc + `bun test`).
- Never add a server package or `@prisma/client`: `apps/web` imports this package.

## TypeScript config

The `apps/api/tsconfig.json` flags: `rules/typescript-code.md` (intro). `target: ES2022`, `types: ["bun"]`,
`noEmit`; `tsconfig.build.json` emits `dist/` for the RPC declarations. Never relax these flags (G05).

## `turbo.json`

```json
{
  "tasks": {
    "typecheck": { "dependsOn": ["^build"], "outputs": [] },
    "check":     { "dependsOn": ["^build"], "outputs": [] },
    "test":      { "dependsOn": ["^build"], "outputs": [] },
    "gate":      { "dependsOn": ["^build"], "outputs": [] },
    "build":     { "dependsOn": ["^build"], "outputs": ["dist/**", ".output/**"] },
    "dev":       { "cache": false, "persistent": true },
    "@hris/api#test": { "dependsOn": ["^build"], "outputs": [], "cache": false }
  }
}
```

`apps/web` depends on `@hris/api` and `@hris/shared`, so `bunx turbo run typecheck --filter=@hris/web`
builds `@hris/api` first and the web typecheck sees the current route types (H06).
The API test task is never cached: it depends on the database.

## CI (`.github/workflows/sop-gate.yml`)

| Job | Runs |
|---|---|
| `sop-gate` | `bun install --frozen-lockfile`, `bunx prisma generate`, `check:workflow`, `test:scripts`, `typecheck:scripts`, `bunx turbo run gate`, `check-parity.ts --strict` |
| `SECURITY QUALITY` | `bun run check:security` against the PR base |
| `backend-integration` | Postgres 16 + Redis 7 services, `test:setup`, `bun run test` in `apps/api` |
| `frontend-ui` | `bun run test:ui` in `apps/web` |
| `backend-migration` | Disposable Postgres, `prisma migrate deploy`, `bun run test:migration` |

A new required environment variable for tests goes into the `env:` block of the job that needs it.
