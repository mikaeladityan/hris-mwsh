# Rules T — Tests

How-to details (helpers, fixtures, commands) live in the `backend-testing` skill. Scope and
bounded verification: `docs/conventions/testing-policy.md`.

## T01 — Service coverage

For each exported service function, write tests for:
- the success path, asserting the returned DTO (`Response<F>Schema.safeParse(res).success`) and
  the persisted state;
- every business error the function can throw, asserting the class or the status and code:
  `rejects.toMatchObject({ statusCode: 409, code: "IDEMPOTENCY_CONFLICT" })`;
- the change row for documents with history (S02).

## T02 — Route coverage

For each endpoint, at least:
- one success request through `app.request()` asserting `res.status` explicitly (never only
  `body.status === "success"`) and the response shape;
- no token → 401;
- a token without the permission **and** `is_system: false` → 403. A system token bypasses
  `requirePerm`, so it can never prove a 403. An authenticated-only route (S01 exception) checks no
  permission. It has the 401 test and an own-row scope test (another account's id → 404), and no 403 test.
  A global lookup read (S01 exception) has the 401 test and a 200 test for a token without a
  permission and `is_system: false`, and no 403 test;
- one validation or business error asserting the status (422 from `validate`, or the module's code).

## T03 — Bug fix starts red

Write a test that reproduces the bug and watch it fail for the right reason. Then fix.
A test that was never red does not prove the fix.

## T04 — Real database and Redis

`bunfig.toml` preloads `src/test/preload.ts`. It refuses to run unless `NODE_ENV=test`, the
database name contains `_test`, and `REDIS_DB` differs from development
(`src/test/test-environment.ts`). It runs `resetDatabase()` and `flushRedis()` before and after
the run. SQL, constraints, locks, and transactions are tested for real. Mocking Prisma tests the
mock.

- Never `mock.module` on `config/prisma.js`. `mock.module` replaces the module for the whole
  `bun test` process and breaks later files.
- `spyOn` is for external IO only (S3 `putObject`, `GoogleSheetsClient.prototype.*`), scoped to
  the file that needs it (`backend-testing` → `references/external-io.md`).
- Import-pipeline service tests may `spyOn` the queue and Redis boundary in the test file
  (`<x>ImportQueue.add`, `redisClient.set`, `ImportCacheService.get`) when the test is about the
  pipeline logic.
  Never Prisma.

## T05 — Never game the gate

Do not use `test.skip`, `test.only`, `test.todo`, delete or weaken assertions, add `ARCH_ONLY=1`
to a test that needs the database, or relax a convention rule to get green. If a test is wrong,
fix the test and explain why in the commit message.

## T06 — Readable, independent tests

- Name: behavior sentence (`"the same key with a different payload returns 409 IDEMPOTENCY_CONFLICT"`).
- Arrange / act / assert, separated by blank lines.
- Assert the specific error: `rejects.toMatchObject({ statusCode: 404 })` or
  `rejects.toThrow(BadRequestError)`, not only `rejects.toThrow()`.
- Create the data a test needs inside the test, with a unique prefix (`EMP-TEST-LEAVE`), and clean
  up by that prefix in `beforeEach`/`afterEach`. Never a blanket `deleteMany()` on a shared table
  in a new test.
- No dependence on file order, wall-clock time, or row order without `orderBy`.
- `bun run test` (`scripts/test-parallel.ts`, ADR 0011) has two modes:
  - no path: the regular suite in parallel workers, one database clone and one Redis index each;
  - `bun run test <path>`: a scoped serial run of those paths.

`bun run test:serial` runs the regular suite in one process. Both scripts skip
the `migration/` folder of `src/test/`; `bun run test:migration` runs it. HRIS has no migration
test or `test:migration` script yet; the first contract test adds them. Do not rely on file order or on rows
of another file.

## Integrity tests (T07–T12)

T01–T06 prove that one request does the right thing. T07–T11 prove that the wrong request, the
repeated request, and the parallel request cannot cheat.

## T07 — Concurrency tests

The examples use the target `LeaveBalance` pattern of `data.md`; they are not existing code.

**Why.** A race is invisible in a sequential test. Two requests that take the last leave day at
the same moment pass every single-request test and still overdraw the balance.

**Pattern A — parallel calls.**

```ts
test("race condition: 2 parallel leave grants don't lose an update", async () => {
    await leaveBalanceService.adjust({ ...base, days: 10, idempotency_key: crypto.randomUUID() }, ACTOR_USER);

    await Promise.all([
        leaveBalanceService.adjust({ ...base, days: 5, idempotency_key: crypto.randomUUID() }, ACTOR_USER),
        leaveBalanceService.adjust({ ...base, days: 5, idempotency_key: crypto.randomUUID() }, ACTOR_USER),
    ]);

    expect(await balanceOf(ids.employee, ids.year)).toBe(20);
});
```

Use N ≥ 10 calls for money and balance paths when the pool allows it (the `pg` pool defaults to
10 connections; a call that holds one connection and waits for a second deadlocks at high N).
Assert the invariant from the database: final balance, row counts, change rows. Assert the error
of every failed call (`Promise.allSettled` + `toMatchObject`).

**Pattern B — deterministic race.** Parallel calls can finish in order by luck. Hold the row lock
in a test transaction, start the calls, wait until they block, then release:

```ts
const holder = await holdLock((tx) => lockBalanceRow(tx, balanceId));   // tx: SELECT … FOR UPDATE, then wait
const calls = Promise.allSettled([callA(), callB()]);
await waitForLockWaiters(2);                                   // pg_stat_activity wait_event_type = 'Lock'
await holder.release();
const results = await calls;
```

Helpers: `src/test/fixtures/race.ts` (`holdLock`, `waitForLockWaiters`). HRIS example:
`src/test/rbac/lock-wait.service.test.ts`. Typical cases: last leave day, reverse or approve
twice, two documents that get the same number, a role change and a posting.

## T08 — Idempotency tests

**Why.** S11 only helps if a retry really returns the first result and creates nothing.

```ts
test("the same key with a different payload returns 409 IDEMPOTENCY_CONFLICT", async () => {
    const request = payload();
    await leaveBalanceService.adjust(request, IDEM_ACTOR);

    await expect(leaveBalanceService.adjust({ ...request, days: 6 }, IDEM_ACTOR))
        .rejects.toMatchObject({ statusCode: 409, code: "IDEMPOTENCY_CONFLICT" });
    expect(await balanceOf(ids.employee, ids.year)).toBe(5);
});

test("concurrent identical requests post once; keys are scoped per actor", async () => {
    const request = payload();
    const results = await Promise.all([leaveBalanceService.adjust(request, IDEM_ACTOR), leaveBalanceService.adjust({ ...request }, IDEM_ACTOR)]);

    expect(results.filter((r) => !r.replayed)).toHaveLength(1);
    expect((await leaveBalanceService.adjust(request, OTHER_ACTOR)).replayed).toBe(false);
});
```

Also write the plain replay: same key and payload twice → equal response, `replayed: true`, one
change row. Count every side effect: the document, change rows, balances, attachments.

## T09 — Statement count (N+1 guard)

**Why.** An N+1 hides behind a helper (`await loadOwner(row)` inside `map`). A page of 20 rows runs
21 queries.

Prove no N+1 with the driver statement count: equal for a small and a large input. Count with
`spyOn(pg.Client.prototype, "query")`, as in `src/test/rbac/act-as-scope.test.ts`. Give both
inputs the same kinds of rows and branches; vary every loop source in the large input. Assert the
row count of each kind in each answer before you compare the statement counts. HRIS has no shared
helper: also check each list and detail function for `await` inside a loop (D09). Run
`EXPLAIN ANALYZE` on new queries, and record "T09 helper missing" as a gap in the plan (L473).

The manual large-data benchmark records the statement count per request of each measured flow
(its explainer captures the Prisma query events of one request; `docs/testing/large-data-benchmark.md`).
Use that number as evidence for a measured flow. It does not replace a test-time helper.

## T10 — Tenant isolation: not applicable

HRIS has no tenant (S09). Test scope rules instead: another user's import preview → 404, a
self-service route ignores a foreign id, an actor cannot manage their own account (S05, S14).

## T11 — Abuse-case tests

**Why.** The abuse cases in the module README are the fraud paths someone thought of during
design. Without a test, each one is only a promise.

**Pattern.** One test per row of `docs/modules/<module>/README.md` → Abuse cases. The test name
says the abuse and the expected refusal.

| Abuse case (README row) | Test name |
|---|---|
| Client sends `status` or `created_by` | `"create ignores a client status and stores DRAFT"` (S10) |
| Leave days `0` or `-5` | `"rejects a zero or negative day count with 422"` (S12) |
| Leave above the balance | `"leave above the balance returns LEAVE_BALANCE_INSUFFICIENT and leaves the balance unchanged"` (S12) |
| Edit or delete a posted document | `"an approved leave request cannot be changed; cancellation is the only path"` (S13) |
| Creator approves own document | `"an employee cannot approve their own leave request"` (S14) |
| Retry with the same key and another payload | `"the same key with a different payload returns 409 IDEMPOTENCY_CONFLICT"` (S11) |
| CSV cell `=HYPERLINK(...)` | `"report CSV prefixes formula cells with a quote"` (S18) |

A new abuse case found in a review goes into the README table first, then into a test.

## T12 — Load tests

The repo has no k6 runner. `src/test/conventions/k6-fixture-safety.test.ts` asserts that no
`test:k6:*` script exists in `apps/api/package.json`. A load test is never part of the gate.
Before any load test, ask exactly: `Perlu menjalankan K6 untuk scope ini? (yes/no)`. Run only
after an explicit `yes` and a confirmed target environment, auth, VUs, duration, thresholds, and
data-safety boundary. Never target production. Otherwise record `K6: skipped — not requested`.

## T13 — Golden fixtures for critical calculations

A golden fixture set proves a critical calculation with expected values from the business rule.
A golden master records the current output, so it cannot prove that the output is correct.
ADR 0019 owns the design. HRIS has no set yet; a payroll or leave accrual calculation is a likely first set.

- One JSON set per calculation, `<calculation>.json` in the `golden/` folder of `apps/api/src/test/`, and its runner
  `<calculation>.golden.test.ts`. The folder holds no other file.
- Compute each expected value by hand from its `BRn` rule. Never copy a value from the
  implementation output, and never call the implementation to build an expected value.
- Each case names its `id`, `ac`, `rules`, `tags`, `inputs`, `intermediate` steps with their
  rounding, `expected` values with a precision, `approved_by`, `approved_on`, and `change_reason`.
- The business owner approves each value. A change needs a new `change_reason` and a new
  `approved_on`. Never delete a case: retire it with a reason and a date.
- Cover at least one `boundary`, `missing_data`, `rounding`, and `large_value` case.
- A stored value (`stored`) needs a database test of the write path.

Gates: an arch test checks the shape in `gate`. HRIS has no fixture set yet; the first set adds
`golden-fixtures.arch.test.ts` to `src/test/arch/`.
`bun run check:golden` checks changed cases against the merge base. In CI, the `positions` job of
`sop-gate.yml` also requires the label `golden-fixture-approved` for a change of the folder.
