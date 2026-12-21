---
name: backend-testing
description: 'Write, fix, and run tests for the backend (apps/api) and the shared contract (packages/shared) with bun test — service tests against the real test Postgres and Redis, route tests through app.request() with PASETO tokens from encryptAccess, worker and bulk-upsert tests, spyOn for external IO (S3, Google Sheets, queues), and integrity tests (parallel races, held-lock deterministic races, idempotency replay, scope checks, abuse cases). Covers the .env.test isolation, preload reset, serial runs, and sandbox connectivity. Use whenever you add or change backend behavior, fix a backend bug (failing test first), see red or flaky tests, or the user says "add tests", "coverage", "test gagal", "bun test error", "race condition", "double submit", "N+1" — even when the user did not ask for tests explicitly.'
---

# Backend Testing

Tests prove real behavior: real SQL, real constraints and locks, real routing, real validation,
real auth. Prisma is never mocked (T04). Runtime: Bun. Use `bun test`, import from `bun:test`,
and mock with `mock()`/`spyOn` from `bun:test` (never Vitest or Jest APIs). Rules: T01–T13
(`../backend-dev-flow/references/rules.md`; detail in `rules/testing.md`). Scope and bounded
verification: `docs/conventions/testing-policy.md`.

| Reference | Read when |
|---|---|
| `references/http-helpers.md` | Writing route tests (tokens, `app.request`, fixtures, envelopes) |
| `docs/testing/api-integration.md` | The request matrix every endpoint test set must cover |
| `references/integrity.md` | Races, held-lock races, idempotency, scope, abuse cases, workers (T07–T11) |
| `references/external-io.md` | The code calls S3, Google Sheets, a queue, or another external API |
| `docs/testing/import-export-queue.md` | Import, export, queue, or worker changes |
| `../backend-module/templates/06-tests.md` | You want a complete example for one module |

## Three layers

| Layer | Location | Proves | DB |
|---|---|---|---|
| Contract | `packages/shared/src/<path>/<feature>.schema.test.ts` | zod boundaries: trims, max lengths, enums, `zQueryNumber`, `zDate` | No |
| Service | `apps/api/src/test/<feature>/<feature>.service.test.ts` | Business rules, constraints, transactions, locks, every error | Real test Postgres + Redis |
| Route | `apps/api/src/test/<feature>/<feature>.routes.test.ts` | Middleware order, `requirePerm`, `validate`, status codes, envelope, activity log | Real test Postgres + Redis |

Pure helpers (`sheet.utils.ts`, `lib/` functions) get plain unit tests. Structural rules have their
own suites: `src/test/arch/` (`ARCH_ONLY=1`, no database) and `src/test/conventions/` (rule unit
tests on in-memory ts-morph projects).

## What to write

| Change | Tests |
|---|---|
| New service function | Success + each error (`statusCode`, `code`) + the change row for documents (T01) |
| New endpoint | The T02 set: success with explicit `res.status`, 401, 403 or the S01 exception case, 422 or the main 4xx. A new response projection asserts its columns and values, not only the status (L441) |
| New shared schema | Boundary cases at the `packages/shared` source; no duplicate schema tests in the API |
| Soft-delete model | Hidden from detail and list, trash list, restore, delete twice → 400 (`backend-database` → soft-delete.md) |
| Bug fix | A test that fails for the bug **first**, then the fix (T03) |
| Refactor with a characterization test | Literal output captured from the old code, never a second output of the same mapper (L422) |
| Stock, money, or status change | Parallel calls or a held-lock race; the invariant from the database (T07) |
| Request with `idempotency_key` (S11) | Replay, other payload → 409, parallel identical → one effect, key per actor (T08) |
| Owner-scoped data | Another user → 404; self-action → 403 (T10 → S05) |
| Module with an abuse-case table | One test per row (T11) |
| Import / export / queue | `docs/testing/import-export-queue.md` matrix; worker process function with a fake job |
| Migration with a data contract | `src/test/migration/` + `bun run test:migration` |
| Critical calculation with approved examples | A golden fixture set in `src/test/golden/` (T13 below) |

- Keep the anonymous 401 test. Prove that a new handler fails first with an authenticated request (L370).
- Check the server version and the observed SQLSTATE before you assert a restricted-delete error (L369).
- In an overflow test, keep every other guarded sum below the bound, so only the tested guard answers (L374).
- Seed every documented AC input separately; a fixture that folds two inputs hides a reader that drops one (L447).
- Test an ordering rule with a fixture whose tie-break order is opposite to its main order (L481).
- Before you report a missing validation, send the same body through the route; a direct service call
  skips `validate()` (L558).

## Environment and isolation

`bun test` forces `NODE_ENV=test` and loads `apps/api/.env.test` on top of `.env` (Bun built-in).
`bunfig.toml` preloads `src/test/preload.ts`:
- `assertCurrentTestEnvironment()` (`src/test/test-environment.ts`) refuses to run unless the
  database name contains `_test`, differs from the development database, and `REDIS_DB` differs
  from development.
- `resetDatabase()` (real deletes, children before parents) and `flushRedis()` run before and
  after the run; `resetDatabase()` reseeds the RBAC positions and the accounts `TEST_SUPERADMIN_ID`
  and `TEST_STAFF_ID` (`src/test/setup.ts`). They run once per run, not per test file: a test file
  removes each row that it commits (L494).
- A singleton row (`id @default(1)`) outlives the reset (L279).
  - When every required field has a schema default, make `resetDatabase()` delete it and create it empty.
    Add a case in `src/test/setup.reset.test.ts`.
  - When a required field has no default, set the row up in `beforeEach` of each test file that writes it.
    Or restore it in `finally`. Say which one in a comment.
  - A test file that writes a singleton row saves the row first (L361). It restores the row after its tests.
- `ARCH_ONLY=1` skips all of it (architecture tests only).
- Migration tests (`src/test/migration/`) skip the reset and manage their own disposable schema.
- Validate rewritten transaction boundaries before executing migration SQL inside a rollback test (L154).
  Run each refused statement of an SQL probe in a savepoint; fail the probe on SQLSTATE 25P02 (L480).

| Var | `.env` (dev) | `.env.test` | Why |
|---|---|---|---|
| `DATABASE_URL` | development database | `flamboyan_test` | `resetDatabase()` issues real deletes |
| `REDIS_DB` | `0` or `1` | another index (for example `2`) | `flushRedis()` runs `flushdb()` |
| `*_SHEET_SYNC_ENABLED` | per environment | `false` | No live Google API calls |

Rules:
- `.env.test` is gitignored. A fresh clone has none; create it from `.env.example`. CI sets the
  same variables as job `env:` (`.github/workflows/sop-gate.yml` → `backend-integration`).
- Never override `DATABASE_URL` or `REDIS_DB` on the command line to make tests run. Fix `.env.test`.
- In an env validation test, spawn the child bun with cwd apps/api, `--no-env-file`, and the parent `process.env`.
  Give it safe values for unrelated required variables.
  Without the flag, Bun loads a deleted variable back from `.env` (L171, L417).
- Prisma CLI does not read `.env.test`: `bun run test:setup` migrates the test database with an
  inline URL. Never run it from a worktree: it targets `flamboyan_test` of the main checkout (L091,
  `backend-verify`). In a worktree, run from `apps/api`:
  `env DATABASE_URL=<DATABASE_URL of this worktree's apps/api/.env.test> bunx prisma migrate deploy`.
- One runner per test database and Redis index at a time (`docs/ai-development-flow.md` §6.4).
  Record the owner before you start; release it after the process exits.
- When a new table restricts its RM, delete its child rows in every RM fixture cleanup, revisions first (L133).
- Do not use `mock.module` in `apps/api` tests. It leaks into later files of the run (L362).

## Run

```bash
cd apps/api
bun run test                                                     # full suite: scripts/test-parallel.ts, 4 parallel workers (ADR 0011), 60 s timeout, migration tests excluded
bun run test src/test/suppliers/                                 # scoped serial run of those paths (same script)
bun run test:serial                                              # full suite in one serial process
bun run test src/test/suppliers/supplier.service.test.ts        # one file
bun run test --test-name-pattern=IDEMPOTENCY src/test/inventory/fg/stock/   # flags pass through
bun run test:migration                                           # migration contracts, own result
NODE_ENV=test bun test --serial ./src/test/migration/<file>      # one migration file; test ignores that folder (L537)
bun run check:arch                                               # architecture tests (no database)
bun run --cwd ../../packages/shared test                         # contract tests
```

Before a full parallel API suite, confirm that the test Redis answers on 6380 and a Redis on 6379.
Match the 6380 server to the managed test Redis: a `PONG` alone does not show which Redis answered (L378).
Before a full API run in a worktree, count the template rows and truncate the tables that scoped runs left.
A scoped run writes into the `_test` template, and every clone copies its rows (L500).
Run the affected files while you work: `bun run test <files>` from `apps/api`.
That is a scoped serial run with the package timeout of 60 s (L029).
Run the API type check on a new test file before you count its first green run as evidence.
`bun test` does not type-check, and Prisma drops a `where` field that is `undefined` (L543).
Plan rows use `bun run --cwd apps/api test <path>`. Run the full suite once in `backend-verify`.
While the full suite runs, start no other `bun test`: the preload wipes the shared test database (L063).
An `ARCH_ONLY=1` run waits too: parallel load times out arch N1 (L069).
Never edit a test file while a suite runs; wait for its exit, or edit a copy elsewhere. `bun test` loads each file only when the run reaches it (L198).
After a test seeds a large fixture or runs a bulk raw INSERT, run `ANALYZE` on those tables.
Finish `ANALYZE` before the test runs `EXPLAIN`, a timed query, or a timeout check (L336).
Never `.skip`, `.only`, `.todo`, or weaken a test to get green (T05).

## Sandbox and local services

1. Run the exact command from `apps/api`.
2. `ECONNREFUSED 127.0.0.1:5432` or `:6379` inside a sandbox, while Postgres and Redis run on the
   host, means network isolation, not an application failure.
3. Rerun the same command with network access to localhost (an escalated run).
4. Record both results and the diagnosis. Never claim a pass from a run that could not reach its
   services, and never switch to mocks to get around the sandbox.

## Style (T06)

- Name = behavior sentence: `"rejects a second delete of the same supplier"`.
- Arrange / act / assert, separated by blank lines.
- Assert the specific error: `rejects.toMatchObject({ statusCode: 409, code: "STALE_VERSION" })`.
- Unique fixture prefix and scoped cleanup in `beforeEach`/`afterEach`; no blanket `deleteMany()`
  on a shared table in a new test. Truncate tables only in a global test reset; a scoped fixture
  cleanup removes only its own rows (L462).
- In `finally`, restore every fixture field that the prefix cleanup uses to find its rows. A
  changed prefix field hides the row from cleanup, and each later cleanup fails (L081).
- Before you change the contract of a shared test helper, check every caller and keep its meaning.
  Use a new helper for new semantics (L412).
- Write a hook as an `async` function that awaits each Prisma call. Bun does not run a Prisma
  query that an arrow hook only returns (L050).
- Parse each route response with the exact `@hris/shared` schema that the web service parses,
  envelope included (`ResponseXSchema.safeParse`). Never declare a mirror type (L407).
- No exact timestamps, no dependence on file order, no row order without `orderBy`. Sort text values in JavaScript before you compare a list; never assert the SQL text order (L410).
- Assert only the rows and calls that the test made: scope each export or list assertion to them.
  Subtract the rows of other files from a total count. Call `mockClear()` right after `spyOn` before
  you count calls; another test file may keep that spy alive (L204, L411, L432).
- Compare a value before `toMatchObject` with an asymmetric matcher; Bun replaces the received
  property with the matcher (L536).
- When a test freezes the clock, order rows by a value that encodes the order, not by a JS-filled timestamp. Prisma 7 fills `@default(now())` in JS, so rows written in one call tie (L293).
  Writes in quick succession tie too (ms precision, random uuid tiebreak). A test that asserts their order gives each
  write its own clock with `setSystemTime` at increasing times (item S3b-1, correction history).

## Golden fixtures (T13)

Use a golden fixture set for a critical calculation with business-approved examples (ADR 0019).

1. Write the cases in `src/test/golden/<calculation>.json`. Compute each value by hand from its rule.
2. Write `<calculation>.golden.test.ts`. It only calls the implementation; it computes no expected value.
3. Record each intermediate step and its rounding. Give each expected value a precision.
4. Ask the business owner to approve the values. Record `approved_by`, `approved_on`, and `change_reason`.
5. Add a database test when a case has `stored` values.
6. Run `bun run --cwd apps/api check:arch` from the repo root.
7. Commit the fixture, then run `bun run check:golden` from the repo root; it reads committed files only (L474).

To change a value, write a new `change_reason` and `approved_on`, and get a new approval.
Never delete a case; add `retired` with a reason and a date. The PR needs the label
`golden-fixture-approved`.

## Load tests (T12)

The repo has no k6 runner. Ask exactly: `Perlu menjalankan K6 untuk scope ini? (yes/no)`. Run only
after an explicit `yes` with a confirmed target, auth, VUs, duration, thresholds, and data-safety
boundary. Never against production. Otherwise record `K6: skipped — not requested`.

For latency, plans, and imports at 1,000,000 rows or more, use the manual harness `bench:large`
(`docs/testing/large-data-benchmark.md`, ADR 0014 and 0020). It runs on an isolated VPS-profile
instance, never in CI or `bun test`, and its report marks rows `pass` or `fail` against the agreed
thresholds.
