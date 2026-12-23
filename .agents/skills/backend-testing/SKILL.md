---
name: backend-testing
description: 'Write, fix, and run go tests for apps/api: service and route tests on the real test Postgres and Redis (dbtest), PASETO tokens, fakes for external IO, and integrity tests. Use for any backend change or bug fix, and for "test gagal", "flaky", "race condition".'
---

# Backend Testing

Tests prove real behavior: real SQL, real constraints and locks, real routing, real validation,
real auth. The database is never mocked (T04). Runtime: Go `testing` with `httptest`. Use the standard library
and the helpers of `apps/api/internal/platform/db/dbtest/`. Rules: T01–T13
(`../backend-dev-flow/references/rules.md`; detail in `rules/testing.md`). Scope and bounded
verification: `docs/conventions/testing-policy.md`.

| Reference | Read when |
|---|---|
| `references/http-helpers.md` | Writing route tests (tokens, `httptest`, fixtures, envelopes) |
| `docs/testing/api-integration.md` | The request matrix every endpoint test set must cover |
| `references/integrity.md` | Races, held-lock races, idempotency, scope, abuse cases, workers (T07–T11) |
| `references/external-io.md` | The code calls object storage, Google Sheets, a job insert, or another external API |
| `docs/testing/import-export-queue.md` | Import, export, or job changes |
| `../backend-module/templates/06-tests.md` | You want a complete example for one module |

## Three layers

| Layer | Location | Proves | DB |
|---|---|---|---|
| Contract | `packages/contract/src/*.test.ts` and `apps/api/internal/parity/` | The spec, the generated files, and the route table agree | No |
| Service | `apps/api/internal/modules/<module>/*_test.go` (external test package) | Business rules, constraints, transactions, locks, every error | Real test Postgres + Redis |
| Route | the same package, through `httpx.Base(mux)` | Middleware order, `RequirePerm`, the request validator, status codes, envelope, activity log | Real test Postgres + Redis |

Pure helpers get plain table tests. The layer rules are the archtest in `apps/api/internal/archtest/`
(`bun run --cwd apps/api check:arch`, no database).

## What to write

| Change | Tests |
|---|---|
| New service function | Success + each error (status and code) + the change row for documents (T01) |
| New endpoint | The T02 set: success with the explicit status, 401, 403 or the S01 exception case, 422 or the main 4xx. A new response projection asserts its fields and values, not only the status (L441) |
| New spec schema | Boundary cases through the route: trims, max lengths, enums |
| Soft-delete table | Hidden from detail and list, trash list, restore, delete twice → 400 (`backend-database` → soft-delete.md) |
| Bug fix | A test that fails for the bug **first**, then the fix (T03) |
| Refactor with a characterization test | Literal output captured from the old code, never a second output of the same mapper (L422) |
| Balance, money, or status change | Parallel calls or a held-lock race; the invariant from the database (T07) |
| Request with `idempotency_key` (S11) | Replay, other payload → 409, parallel identical → one effect, key per actor (T08) |
| Owner-scoped data | Another user → 404; self-action → 403 (T10 → S05) |
| Module with an abuse-case table | One test per row (T11) |
| Import / export / job | `docs/testing/import-export-queue.md` matrix; the worker `Work` function with a fake job |
| Migration with a data contract | A test on the real migrated tables in one rolled-back transaction (`backend-database`) |
| Critical calculation with approved examples | A golden fixture set (T13 below; HRIS has no set yet) |

- Keep the anonymous 401 test. Prove that a new handler fails first with an authenticated request (L370).
- Check the server version and the observed SQLSTATE before you assert a restricted-delete error (L369).
- In an overflow test, keep every other guarded sum below the bound, so only the tested guard answers (L374).
- Seed every documented AC input separately; a fixture that folds two inputs hides a reader that drops one (L447).
- Test an ordering rule with a fixture whose tie-break order is opposite to its main order (L481).
- Before you report a missing validation, send the same body through the route; a direct service call
  skips the request validator (L558).

## Environment and isolation

`dbtest` (`apps/api/internal/platform/db/dbtest/dbtest.go`) reads `apps/api/.env.test`, found from the test's directory up to
the module root. Without the file it reads the process environment (`DATABASE_URL`, `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `REDIS_DB`).

- `dbtest.Run(m, "<pkg>")` in `TestMain` clones the migrated template database into `<template>_<pkg>` with
  `CREATE DATABASE ... TEMPLATE` and drops the clone at exit. The template name in `DATABASE_URL` must contain `_test`.
  Each package owns one database, so packages run in parallel.
- `dbtest.Pool(t)` returns the pool of the clone. `dbtest.ResetAccessData(t, pool)` clears the access tables before a test;
  seed with `SeedDivision`, `SeedPosition`, `SeedRole`, `SeedAccount`, `SeedActAsGrant`, `SeedRefreshToken` (`seed.go`).
- `dbtest.Redis(t, slot)` returns a client on index `REDIS_DB + slot`, flushed at start and at the end of the test.
  Each package that needs Redis takes one slot. The list of slots is in the package comment of `dbtest.go`.
  Before you add a slot, run `config get databases` and check the index range of every running suite (L592).
  `TestRedisSlotsAreNotShared` fails when two packages share a slot. `REDIS_DB` must be 1 or more.
- Wrap the handler of every route test env with `dbtest.ValidateResponses(t, h)`. A response that `openapi.yaml`
  does not define, or a status that its operation does not list, fails the test (AC13, ADR 0032 §2).
- A singleton row outlives the reset. Set the row up in each test that writes it, or restore it in `t.Cleanup`.
  Say which one in a comment (L279, L361).
- Run each refused statement of an SQL probe in a savepoint; fail the probe on SQLSTATE 25P02 (L480).
- Before a test runs migration SQL in a rolled-back transaction, check the rewritten SQL for `COMMIT` and CRLF line ends (L154).

| Var | `.env` (dev) | `.env.test` | Why |
|---|---|---|---|
| `DATABASE_URL` | development database | `hris_test` (template) | `ResetAccessData` deletes rows |
| `REDIS_DB` | `0` | `2` or more | `dbtest.Redis` runs `FLUSHDB` |
| `REDIS_PORT` | `6379` | `6380` | The test Redis has no persistence |
| `*_SHEET_SYNC_ENABLED` | per environment | `false` | No live Google API calls |

Rules:
- `.env.test` is gitignored. A fresh clone has none; create it from `apps/api/.env.example`. CI sets the
  same variables as job `env:` (`.github/workflows/sop-gate.yml` → `backend-integration`).
- Never override `DATABASE_URL` or `REDIS_DB` on the command line to make tests run. Fix `.env.test`.
- `bun run --cwd apps/api test:setup` sources `apps/api/.env.test` and migrates the template database. Never run it from a
  worktree against the main checkout database by accident: read `DATABASE_URL` of this worktree's `.env.test` first (L091, `backend-verify`).
- Start the test Redis: `redis-server --port 6380 --databases 64 --save '' --appendonly no --daemonize yes`.
  Without `--databases 64` the server has 16 indexes, and a slot above 15 fails. Restart an old test Redis that runs without it.
- One runner per test database and Redis index range at a time (`docs/ai-development-flow.md` §6.4).
  Record the owner before you start; release it after the process exits.
- When a new table restricts its parent row (`ON DELETE RESTRICT`), delete its child rows in every fixture cleanup of that parent, revisions first (L133).
- Do not replace a shared package function with a global variable in a test. A swap leaks into parallel tests in the same package (L362).

## Run

```bash
cd apps/api
bun run test                                                     # go test -race -count=1 -timeout 30m ./... (packages run in parallel)
go test -race -count=1 ./internal/modules/rbac/...               # one module
go test -race -count=1 -run TestCreateDivision ./internal/modules/rbac/   # one test
bun run check:arch                                               # architecture tests (no database)
bun run --cwd ../../packages/contract test                       # contract tests
```

Before a full API suite, confirm that the test Redis answers on 6380 and a Redis on 6379.
Match the 6380 server to the managed test Redis: a `PONG` alone does not show which Redis answered (L378).
Before a full API run in a worktree, check that the template database holds no rows left by a scoped run. Every clone copies its rows (L500).
Run the affected packages while you work. Plan rows use `bun run --cwd apps/api test`. Run the full suite once in `backend-verify`.
While the full suite runs, start no other `go test` on the same template database and Redis range (L063).
Never edit a test file while a suite runs; wait for its exit, or edit a copy elsewhere. Go compiles the package at the start of the run (L198).
After a test seeds a large fixture or runs a bulk INSERT, run `ANALYZE` on those tables.
Finish `ANALYZE` before the test runs `EXPLAIN`, a timed query, or a timeout check (L336).
Never `t.Skip`, comment out, or weaken a test to get green (T05).

## Sandbox and local services

1. Run the exact command from `apps/api`.
2. `connection refused` on `127.0.0.1:5432` or `:6380` inside a sandbox, while Postgres and Redis run on the
   host, means network isolation, not an application failure.
3. Rerun the same command with network access to localhost (an escalated run).
4. Record both results and the diagnosis. Never claim a pass from a run that could not reach its
   services, and never switch to mocks to get around the sandbox.

## Style (T06)

- Name = behavior sentence: `TestDeleteRefusesASecondDeleteOfTheSameDivision`. Use table tests for many cases of one rule.
- Arrange / act / assert, separated by blank lines. Call `t.Helper()` in helpers.
- Assert the specific error: the `*httpx.AppError` status and code (`errors.As`). Use `errors.Is` for sentinels.
- Unique fixture values and scoped cleanup (`t.Cleanup`); no blanket `DELETE` on a shared table in a new test. Truncate tables only in
  the access reset; a scoped fixture cleanup removes only its own rows (L462).
- A test removes each row that it commits. The package clone resets once per package, not per test (L494).
- Restore every fixture field that the cleanup uses to find its rows. A changed field hides the row from cleanup (L081).
- Before you change the contract of a shared test helper, check every caller and keep its meaning.
  Use a new helper for new semantics (L412).
- Parse each route response with the generated response type of `apps/api/internal/contract/` and decode with `DisallowUnknownFields`
  where the contract is strict (`strictData` in `apps/api/internal/modules/rbac/helpers_test.go`). Never declare a mirror type (L407).
- No exact timestamps, no dependence on test order, no row order without `ORDER BY`. Sort text values in Go before you compare a list; never assert the SQL text order (L410).
- Assert only the rows and calls that the test made: scope each export or list assertion to them.
  Subtract the rows of other tests from a total count (L204, L411, L432).
- Writes in quick succession tie on `now()`. A test that asserts their order gives each write its own explicit timestamp.
- When a test freezes the clock, order rows by a value that encodes the order, not by `created_at` (L293).
- Inject the clock (`Now func() time.Time` in `deps.Deps`) instead of sleeping.

## Golden fixtures (T13)

Use a golden fixture set for a critical calculation with business-approved examples (ADR 0019).

1. Write the cases in `<calculation>.json` in a `golden/` folder next to the calculation. Compute each value by hand from its rule.
2. Write `<calculation>_golden_test.go`. It only calls the implementation; it computes no expected value.
3. Record each intermediate step and its rounding. Give each expected value a precision.
4. Ask the business owner to approve the values. Record `approved_by`, `approved_on`, and `change_reason`.
5. Add a database test when a case has `stored` values.
6. Run `bun run --cwd apps/api check:arch` from the repo root.
7. Commit the fixture, then run `bun run check:golden` from the repo root; it reads committed files only (L474).

To change a value, write a new `change_reason` and `approved_on`, and get a new approval.
Never delete a case; add `retired` with a reason and a date. The PR needs the label
`golden-fixture-approved`. The location of the golden folder in the Go tree is an open decision: ask the user before the first set.

## Load tests (T12)

The repo has no k6 runner. Ask exactly: `Perlu menjalankan K6 untuk scope ini? (yes/no)`. Run only
after an explicit `yes` with a confirmed target, auth, VUs, duration, thresholds, and data-safety
boundary. Never against production. Otherwise record `K6: skipped — not requested`.

For latency, plans, and imports at 1,000,000 rows or more, use the manual harness
(`docs/testing/large-data-benchmark.md`, ADR 0014 and 0020). It runs on an isolated VPS-profile
instance, never in CI or `go test`, and its report marks rows `pass` or `fail` against the agreed
thresholds.
