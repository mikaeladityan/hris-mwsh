# Rules T — Tests

How-to details (helpers, fixtures, commands) live in the `backend-testing` skill. Scope and
bounded verification: `docs/conventions/testing-policy.md`.

The suite runs with `bun run --cwd apps/api test` (`go test -race -count=1 -timeout 30m ./...`). A test package
gets its own database, cloned from a migrated template, and its own Redis index
(`apps/api/internal/platform/db/dbtest/dbtest.go`, read its package comment).

## T01 — Service coverage

For each exported service function, write tests for:
- the success path, asserting the returned contract type and the persisted state;
- every business error the function can return, asserting `Status` and `Code` of the `*httpx.AppError`
  (`errors.As(err, &appErr)`, then compare);
- the change row for documents with history (S02).

Use table-driven tests (`t.Run`) for several inputs of one function.

## T02 — Route coverage

For each endpoint, at least:
- one success request through `httptest` against a mux on which the module's `Register` ran, asserting `rec.Code` explicitly and the response shape;
- no token → 401;
- a token without the permission **and** `is_system: false` → 403. A system token bypasses `RequirePerm`, so it can never prove a 403.
  A self-service route (S01 exception) checks no permission. It has the 401 test and an own-row scope test (another account's id → 404), and no 403 test;
- one validation or business error asserting the status (422 from `d.Validate`, or the module's code);
- one `logging_activities` row for a mutation (S02).

A module test builds `deps.Deps` from the test pool, a test Redis client, and fakes, then mounts the module on its own mux (`apps/api/internal/modules/doc.go`).

## T03 — Bug fix starts red

Write a test that reproduces the bug and watch it fail for the right reason. Then fix.
A test that was never red does not prove the fix.

## T04 — Real database and Redis

`dbtest.Run(m, "<pkg>")` in `TestMain` clones the template database (its name holds `_test`) and drops the clone at exit.
`dbtest.Pool(t)` returns the pool; `dbtest.Redis(t, slot)` returns a client on `REDIS_DB + slot` and flushes it.
Each package takes one Redis slot and adds it to the list in the `dbtest` package comment; `TestRedisSlotsAreNotShared` fails on a clash.
Seed helpers (`ResetAccessData`, `SeedDivision`, `SeedPosition`, `SeedRole`, `SeedAccount`, `SeedActAsGrant`, `SeedRefreshToken`, `SeedBase`) in
`apps/api/internal/platform/db/dbtest/seed.go` insert the common rows. SQL, constraints, locks, and transactions are tested for real. A fake database tests the fake.

- A fake is for external IO only: `deps.Storage` (a fake that keeps objects in memory and records calls), and the clock (`deps.Deps.Now`).
- Setup: `.env.test` names the template database and the base Redis index; `bun run --cwd apps/api test:setup` migrates the template. Start the test Redis on port 6380 with `--databases 64` (`backend-testing` → Environment and isolation).
- Never point a test at the development database.

## T05 — Never game the gate

Do not use `t.Skip`, delete or weaken assertions, narrow the run with `-run` in a gate command, use `-short` to hide a test, or relax a lint rule
to get green. If a test is wrong, fix the test and explain why in the commit message.

## T06 — Readable, independent tests

- Name: a behavior sentence (`TestCreateUserRefusesDuplicateEmail`, or a `t.Run("the same key with a different payload returns 409", …)`).
- Arrange, act, assert, separated by blank lines.
- Assert the specific error: `Status` and `Code`, not only `err != nil`.
- Create the data a test needs inside the test with a unique prefix, and clean up by that prefix. Never a blanket `DELETE` on a shared table in a new test.
- No dependence on test order, wall-clock time, or row order without `ORDER BY`. Inject the clock.
- `go test -race` runs every package in parallel with its own database. Tests inside one package share that clone.

## Integrity tests (T07–T12)

T01–T06 prove that one request does the right thing. T07–T11 prove that the wrong request, the
repeated request, and the parallel request cannot cheat.

## T07 — Concurrency tests

The examples use the target `LeaveBalance` pattern of `data.md`; they are not existing code.

**Pattern A — parallel calls.**

```go
func TestAdjustTwoParallelGrantsLoseNoUpdate(t *testing.T) {
    seedBalance(t, 10)
    var wg sync.WaitGroup
    for range 2 {
        wg.Add(1)
        go func() {
            defer wg.Done()
            if _, err := svc.Adjust(ctx, base(5, uuid.NewString()), actor); err != nil { t.Error(err) }
        }()
    }
    wg.Wait()
    if got := balanceOf(t); got != 20 { t.Fatalf("balance = %d, want 20", got) }
}
```

Use N ≥ 10 calls for money and balance paths when the pool allows it. A call that holds one connection
and waits for a second deadlocks when N reaches the pool size. Assert the invariant from the database: final balance,
row counts, change rows. Assert the error of every failed call. Never call `t.Fatal` from a goroutine: use `t.Error`.

**Pattern B — deterministic race.** Parallel calls can finish in order by luck. Hold the row lock in a
test transaction, start the calls, wait until they block (`pg_stat_activity.wait_event_type = 'Lock'`), then release.
HRIS example: `apps/api/internal/modules/rbac/lockwait_test.go`. Typical cases: last leave day, reverse or
approve twice, two documents that get the same number, a role change and a posting.

## T08 — Idempotency tests

S11 only helps if a retry really returns the first result and creates nothing. Test:
- the plain replay: same key and payload twice → equal response, `replayed: true`, one change row;
- the same key with a different payload → 409 `IDEMPOTENCY_CONFLICT`, and the state is unchanged;
- parallel identical requests → exactly one effect;
- the same key from another actor → a new request.

Count every side effect: the document, change rows, balances, attachments.

## T09 — Statement count (N+1 guard)

An N+1 hides behind a helper (`loadOwner(row)` inside a loop). A page of 20 rows runs 21 queries.
Prove no N+1 with the driver statement count: equal for a small and a large input. HRIS has no shared helper.
A `pgx.QueryTracer` on the test pool can count statements. Until a helper exists, review each list and detail function for
a store call inside a loop (D09), run `EXPLAIN ANALYZE` on new queries, and record "T09 helper missing" as a gap in the plan (L473).
The manual large-data benchmark (`docs/testing/large-data-benchmark.md`) records the statement count of a measured flow as evidence.

## T10 — Tenant isolation: not applicable

HRIS has no tenant (S09). Test scope rules instead: another user's import preview → 404, a
self-service route ignores a foreign id, an actor cannot manage their own account (S05, S14).

## T11 — Abuse-case tests

One test per row of `docs/modules/<module>/README.md` → Abuse cases. The test name says the abuse and the expected refusal.

| Abuse case (README row) | Test name |
|---|---|
| Client sends `status` or `created_by` | "create ignores a client status and stores DRAFT" (S10) |
| Leave days `0` or `-5` | "rejects a zero or negative day count with 422" (S12) |
| Leave above the balance | "leave above the balance returns LEAVE_BALANCE_INSUFFICIENT and leaves the balance unchanged" (S12) |
| Edit or delete a posted document | "an approved leave request cannot be changed; cancellation is the only path" (S13) |
| Creator approves own document | "an employee cannot approve their own leave request" (S14) |
| Retry with the same key and another payload | "the same key with a different payload returns 409 IDEMPOTENCY_CONFLICT" (S11) |
| CSV cell `=HYPERLINK(...)` | "report CSV prefixes formula cells with a quote" (S18) |

A new abuse case found in a review goes into the README table first, then into a test.

## T12 — Load tests

The repo has no k6 runner. A load test is never part of the gate. Before any load test, ask exactly:
`Perlu menjalankan K6 untuk scope ini? (yes/no)`. Run only after an explicit `yes` and a confirmed target environment, auth, VUs,
duration, thresholds, and data-safety boundary. Never target production. Otherwise record `K6: skipped — not requested`.

## T13 — Golden fixtures for critical calculations

A golden fixture set proves a critical calculation with expected values from the business rule.
A golden master records the current output, so it cannot prove that the output is correct.
ADR 0019 owns the design. HRIS has no set yet; a payroll or leave accrual calculation is a likely first set.

- One JSON set per calculation, and its runner `<calculation>_golden_test.go` in the owning package. Keep fixtures in a `testdata/golden/` folder of the owning package.
- Compute each expected value by hand from its `BRn` rule. Never copy a value from the implementation output, and never call the implementation to build an expected value.
- Each case names its `id`, `ac`, `rules`, `tags`, `inputs`, `intermediate` steps with their rounding, `expected` values with a precision, `approved_by`, `approved_on`, and `change_reason`.
- The business owner approves each value. A change needs a new `change_reason` and a new `approved_on`. Never delete a case: retire it with a reason and a date.
- Cover at least one `boundary`, `missing_data`, `rounding`, and `large_value` case.

`scripts/check-golden-fixtures.ts` (`bun run check:golden`) reads every `testdata/golden/` folder and every `*_golden_test.go` runner under `apps/api/internal/`
(ADR 0019 amendment 2026-12-22). The `golden-fixture-approved` label of CI belongs to the same gate.
**Open item.** No Go check validates the case shape of ADR 0019 Decision 5 yet. The runner test of each set must fail on a missing field.
