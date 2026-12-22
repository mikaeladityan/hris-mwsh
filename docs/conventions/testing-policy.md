# Testing Policy

This policy sets the TDD scope for this repository. It takes precedence over generic skill
instructions that require a test for every production change. `AGENTS.md` → "Testing policy" is
the short form. The how-to lives in `backend-testing` and `frontend-testing`. No extra approval
is needed for the presentation workflow below.

## Scope

| Scope | Required approach |
| --- | --- |
| Backend services, routes, bug fixes | RED → GREEN → REFACTOR. `go test` against a real Postgres and Redis through `dbtest` (`*_test.go` next to the code in `apps/api/internal/`); route tests through the real handler with success, 401, 403 (only where a permission is checked), and the main 4xx |
| Backend jobs | Insert (also with `InsertTx`), unique job, idempotent worker, retry, and failure recovery (`backend-jobs`) |
| Balance, money, or status changes | Concurrency test with parallel calls that asserts the invariant; conflict paths (unique violation, guarded `UPDATE`) return the documented status |
| List and detail queries | No query per row (N+1): assert the query count or the batch shape for 1 and many rows |
| Modules with an `Abuse cases` table | One test per row (T11). The table is in `docs/modules/<module>/README.md` |
| goose migrations | Apply the migrations to a disposable `_test` database (`go run ./cmd/migrate up`, CI job `backend-migration`); test constraints and query plans in a Go test |
| Contract (OpenAPI spec, permission catalog) | `bun run --cwd packages/contract gate` (lint, bundle, generate, diff) and `bun test` of the generators. A request that the spec refuses gets a Go test of the validator |
| Form schemas (`packages/shared`) | RED → GREEN at the canonical source: parse, reject, boundary values, normalization. Do not repeat schema tests in the frontend only to test imports |
| Frontend services and BFF server functions | RED → GREEN: request mapping, response unwrap, `ApiClientError`, session and CSRF boundary, and the auth boundary (401, 403) |
| Frontend query options, hooks, and state | RED → GREEN: query keys, `enabled` conditions, cache invalidation, mutations, races, and real state transitions |
| Frontend form schemas and pure helpers | RED → GREEN: valid input, limits, form-boundary conversion (no `z.coerce`), formatter edge cases |
| Frontend presentation components | No mandatory TDD or component unit tests for colors, layout, typography, markup, labels, prop forwarding, or standard dialog and button wiring. Use visual or browser review |

A test written after its code needs a mutation check (L009). Copy the file to `/tmp/<topic>/`
first. Break the code once. See the test fail. Restore the code from that copy, never with
`git checkout`: it restores uncommitted work to the old version. When two guards cover one
scenario, break each guard alone; each must fail a test. One guard hides the other. Note the
mutation in the ledger. A test that never failed may test nothing.

Keep business decisions in the backend and data shaping in services, query options, schemas, or
pure helpers. Test them there. Do not extract trivial presentation code only to create a test.
Add a component test only for a concrete behavior risk that the other layers cannot cover:
permission gating, submit and error states, keyboard flows. State that risk. No snapshot suites,
no coverage quotas.

Planning and review: classify each task by layer first. Require RED → GREEN evidence for the
backend, the contract, and frontend logic. For a presentation task, record visual or
browser evidence instead; do not write a placeholder failing render test. For mixed work, apply
each rule to its own part.

## Frontend test partition

Run the frontend commands from `apps/web`:

- `bun run test:logic` runs the logic and hook tests (`vitest.logic.config.ts`).
- `bun run test:ui` runs the existing component tests (`vitest.ui.config.ts`). CI runs them in
  the separate `frontend-ui` job.
- `bun run test` runs the full Vitest suite.
- `bun run gate` runs conventions, architecture tests, the type check, and `test:logic`.

The root regression `scripts/__tests__/frontend-test-partition.test.ts` checks that the logic,
UI, and architecture configs cover every test file exactly once. When you change the
partition, do not drop colocated tests or JSX hook tests.

## k6 tiers

Not used. The repo has no k6 scenarios. Do not claim latency or throughput from a local run or
a CI run.

## Manual QA: black box and white box

The `QA` position tests manually after the automated suites pass (`docs/team.md` → Team mode).
Black box cases come from the `AC` rows; white box rows come from the `BR` rows and the changed
code paths. The format, the required cases, and when a report is required are in
`docs/qa/README.md`. Manual QA adds evidence. It never replaces a required automated test.

## UI verification

Inspect the affected screens and interactions: responsive layout, keyboard and focus, contrast,
and the loading, error, and empty states that the change touches. The UI is light-only; dark
mode is a target (`docs/DESIGN.md`). Follow `docs/testing/browser-ui.md`. Report unavailable
browser verification honestly. A successful build does not prove visual correctness.

Never start a browser or an E2E run without asking first.

## Golden fixtures

A critical calculation with business-approved examples gets a golden fixture set (rule T13,
ADR 0019). Its expected values come from the business rule by hand, never from the
implementation. The business owner approves each value, and each case records the approver,
the date, and the change reason. A change needs a new reason and a new date. A case is never
deleted; it is retired. Gates: `bun run check:golden` before push, and the label `golden-fixture-approved` in CI. Both
read every `testdata/golden/` folder and `*_golden_test.go` runner under `apps/api/internal/`. No Go
check validates the case shape yet (ADR 0019 amendment).

## Existing tests and gates

Existing tests and quality gates stay in force. Do not delete tests, lower thresholds, add
`.skip` or `.only`, or relax a convention rule to get green. Update an existing test when an
intentional behavior change makes it wrong.

## Bounded execution and verification

These rules schedule local verification. They do not remove CI jobs, required reviews, or
delivery gates.

- Honor explicit user instructions to skip the spec or the plan. Load only the relevant code,
  layer skills, and references. Do not repeat completed workflow phases or ask again for a
  decision the user already gave in this session.
- Before you run a command, confirm its working directory, script, runtime flags, and
  environment. Backend tests need a `_test` template database and a `REDIS_DB` of 1 or more
  (`apps/api/.env.test`; `docs/ai-development-flow.md` §6.4). Verify the target before any
  write. The full `test` run clones the template per test package and gives each package its
  own Redis slot (`dbtest`, ADR 0031 §10); one such run at a time per template and Redis server.
- Before a migration, check which `DATABASE_URL` the process holds. `test:setup` sources
  `.env.test`; `migrate` uses the process environment. If the resolved target is not the
  authorized one, stop before the migration.
- Use the execution context that is known to reach Postgres and Redis. Do not retry first in a
  sandbox that is known to block them.
- Run the affected tests first. Run the full gate (`backend-verify`, `frontend-verify`) once,
  after the code and the reviews are stable. While fixing, run affected tests and the type check only; never run
  the full gate between review rounds (L033). A pipeline also runs one integration baseline before
  the CODE review (`orchestrator` O7). Do not run root monorepo tests, checks, or builds
  for a fix in one package without a reason.
- A follow-up correction reruns the affected tests and the type, convention, and build steps that
  its inputs touch. Keep the passing evidence for unchanged scopes. Rerun a full suite only when
  the change needs its coverage or a failure or environment change made the old evidence
  invalid. Say that reason before you start it.
- Report an earlier full-suite result and fresh incremental results separately. Never label old
  output as a fresh pass on the final code.
- Documentation-only and skill-only changes run `bun run check:workflow`, link checks, and
  `git diff --check` only. No application test, type check, or build unless tooling,
  configuration, or an application contract also changed.
- Keep one runner per template database and Redis server. Before you replace a runner,
  confirm that it and its children have exited. Use a separate log per attempt. Never mix
  failed or interrupted output into a passing result.
- Before a long gate, state what it verifies and why its scope is necessary. When the
  authorized work and its checks pass, report completion. Do not add suites, documents, or
  review rounds to stay busy.
