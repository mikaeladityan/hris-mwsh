---
name: bug-fix
description: 'Bug tier: find the root cause before a fix. Reproduce with a failing test, test one hypothesis at a time, make the smallest fix, and escalate the tier when needed. Use for "bug", "kenapa 500", "test merah", "regresi", a failing CI job, or a failed Verification.'
---

# Bug Fix

No fix before the cause is known. A guess that makes the symptom go away usually moves the bug.

## 1. Branch

On `main` or `staging`: run `start-feature` steps 0–3. They create `bugfix/<short-name>` from
`staging`, or `hotfix/<short-name>` from `main` for a production emergency, before the first
commit. A merged hotfix needs a back-merge PR from `main` into `staging` (flow §2.0.1). An urgent
change that is not a bug uses the entry of its own job type, not this skill (flow §2.0.2). Inside `feature-execute`, stay on the
plan's branch and run §2–§6 only. Skip §7–§8: the task's `Verification` and the track gates cover
the fix, and the ledger row holds the root cause (flow §8). The plan is approved there, so §3
writes the failing test on the branch.

Outside an approved plan, the plan gate holds (flow §5): §3 and §4 change nothing in the
checkout. Probes run in a scratch worktree that is never committed:

```bash
git worktree add --detach /tmp/<topic>/repro HEAD
cp apps/api/.env apps/api/.env.test /tmp/<topic>/repro/apps/api/   # gitignored files
(cd /tmp/<topic>/repro && bun install)
```

The scratch worktree uses the test database of `.env.test`. Do not run its tests while another
agent runs tests on the same database (flow §6.4). Keep it until §5 has copied the failing test
and the probe notes to the branch and the test fails there. Then remove it:
`git worktree remove --force /tmp/<topic>/repro`. `--force` is needed because the scratch holds
the uncommitted test; it deletes only that copy.

## 2. Capture

Write down, before you read code:

- The exact symptom: error text, status code, error `code` (for example `VALIDATION_ERROR`),
  wrong value, screenshot path.
- How to trigger it: request, input, user and permission keys, data state.
- Expected result, and where that expectation comes from (module docs, test, user).
- When it started, if known: a commit, a deploy, a dependency change, a migration.

When no module doc or test states the expected result, do not choose it. Ask the user in one
message:
- the symptom;
- the expected result you propose, with its source or `[Guessing]`;
- one alternative.

This is a material ambiguity (flow §5). Record the answer in the plan mini's `## Design`.

## 3. Reproduce with a failing test

Write the test in the scratch worktree (§1). It moves to the branch as T1 after the Plan stop.
Pick the lowest layer that shows the bug:

| Symptom in | Test |
|---|---|
| Query, constraint, transaction, database error | Service test with a real Postgres, a `*_test.go` file in `apps/api/internal/modules/<module>/` (`backend-testing`) |
| Status code, auth, permission, validation, response shape | Handler test with `httptest` in `apps/api/internal/modules/<module>/` |
| Wire schema, enum, permission catalog | Contract test in `packages/contract/` (`bun test`) or the spec itself |
| Form or URL-filter schema | `bun test` next to the schema in `packages/shared/src/<module>/` |
| River job, import, sheet sync | Worker test in `apps/api/internal/modules/<module>/` with the job args |
| BFF server function, session, CSRF | Vitest logic test in `apps/web/src/test/<module>/` (`frontend-testing`) |
| Service, query options, hook, form logic | Vitest logic test in `apps/web/src/test/<module>/` (`frontend-testing`) |
| Rendering or interaction only | Written repro (steps + screenshot); a component test (`test:ui`) only for a behavior risk |

Run it and keep the failing output. The failure must match the symptom. If you cannot
reproduce it, stop and report what you tried. Do not fix an unreproduced bug.
When a money bug does not reproduce locally, read the deployment's change-history and snapshot
rows, read-only, before you close it (L530).

Run the full backend suite through the package script: `bun run --cwd apps/api test`. For one
package, run `go test -race -count=1 ./internal/modules/<module>/...` from `apps/api`. The harness
`apps/api/internal/platform/db/dbtest/dbtest.go` reads `apps/api/.env.test`. It refuses a template
database without `_test` in its name and a `REDIS_DB` below 1. That refusal is an environment problem, not the bug.

## 4. Trace the cause

Before the first hypothesis, run `bun .agents/skills/lessons-learned/scripts/lessons.ts find <error words>`. A hit is the first
hypothesis.

1. Follow the code path from the entry (route, controller, service, worker, query hook) to the
   failing point. Use CodeGraph first (`docs/conventions/discovery.md` §1): `codegraph_explore`
   through MCP, or `codegraph explore`, `codegraph callers`, and `codegraph impact` from the CLI
   when `.codegraph/` exists.
2. Gather evidence instead of reading harder:

   | Area | Evidence |
   |---|---|
   | API | `LOG_LEVEL=debug` (`log/slog`, `apps/api/internal/platform/logging/logging.go`); the `go test` output; the `*httpx.AppError` constructor and its `code` (`apps/api/internal/platform/httpx/errors.go`); `httpx.WriteError` logs an unhandled error with the request ID and answers a 500 without the cause |
   | SQL | The query in `queries.sql` of the module and its generated function in `store/`. Use `EXPLAIN (ANALYZE, BUFFERS)` in `psql` for a slow query. Read the constraint name in the error and map it to `*pgconn.PgError` code (23505, 23503) in the service |
   | sqlc | A compile error or a stale `store/` after a schema or query change → run `go tool sqlc generate` in `apps/api`, then `bun run --cwd apps/api sqlc:diff` |
   | Job | The worker log of `bun run --cwd apps/api worker` (job id, River `failed` events from `apps/api/internal/platform/jobs/jobs.go`); the job args against the worker code |
   | TanStack Start (BFF) | `ApiClientError` from `apps/web/src/lib/api-error.ts`; the BFF call in `apps/web/src/lib/api.server.ts`; the session in `apps/web/src/lib/session.server.ts`; TanStack Query and Router devtools; the server log of the SSR request |
   | Regression | `git log -S '<symbol>'`, `git bisect` with the failing test |

3. Write one hypothesis: "X happens because Y, shown by Z." Test it with one change or one
   probe in the scratch worktree (§1) or in `/tmp/<topic>/`, never in the checkout (flow §5,
   §8.1). Record the result. Then write the next hypothesis.
4. After three failed hypotheses, stop. Report the evidence and question the design with the
   user.
5. Write the plan mini (`feature-plan` → Plan mini, `feature-plan/templates/plan-mini.md`) on the `bugfix/`
   or `hotfix/` branch. Its `## Design` holds the capture, the failing test, and the root cause.
   T1 is the fix, with the failing test as its `Verification`. Then ask the Plan stop
   (`feature-plan` → Plan mini): approval, and `Main executor` as a choice. Team mode: the
   holder of every touched path writes the plan mini. When two holders own the paths, `ARC`
   writes it and the Plan stop asks the holder choice for each track (`docs/team.md` →
   Position boundary). Do not edit the checkout before the answer. Inside `feature-execute`, skip this step: the plan's ledger row
   holds the cause.

**Service or code?** For a failure with Postgres, Redis, or River, separate the environment
from the application before you edit code:

1. Read the full error. Find the service and the effective target. Never print secrets.
2. Probe the service from the normal shell: `pg_isready`, `redis-cli -n <db> ping`.
3. If a sandbox cannot reach a service that the host can reach, run the same test command on
   the host. That is an environment finding, not an application bug.
4. Keep the sandbox probe, the host probe, and the test exit code as separate evidence.

## 5. Fix

- First copy the failing test and the probe notes from the scratch worktree to the branch. See
  the test fail there (RED). Then remove the scratch worktree (§1).
- Fix the cause, at the layer where it lives. Do not add a guard in a later layer to hide it.
- Keep the change inside one module where possible. Follow the layer skill for that file.
- The failing test passes. The neighbor tests still pass.
- Add a test for each sibling case the cause can also break, when it is cheap.
- After each task commit, check the plan mini for `GitHub tracking: ya (issue #<n>)`. When it is there,
  run `github-tracking` → Task committed on issue `#<n>`.

## 6. Escalate

Ask which business rule is correct before changing either screen when their values disagree (L149).

Stop and change the tier when the fix needs:
a goose migration, a contract change (`packages/contract/openapi/`), a new permission key, an auth change,
cross-module behavior, a destructive data change, or a business rule decision. Then follow
`docs/ai-development-flow.md` §2.0 rule 4 on the same branch: `start-feature` step 4,
`feature-discovery`, `feature-design` (Full: the module docs; Standard: the docs delta), then
`feature-plan`. Standard gets one combined DESIGN+PLAN review (flow §7). The plan mini is the
discovery input. Until the new plan is approved, commit no work file; `check:plan-gate` reads
every plan of the branch (L521).

## 7. Review

Run the affected tests and the build check of the touched track first (`go build ./...` through `bun run --cwd apps/api typecheck`, or the web `typecheck`). The reviewer sees a fix
that passes them. Do not run the full gate here: it runs once on the final commit, in
`branch-finish` §2 (flow §1, `docs/conventions/testing-policy.md`). Both review gates apply, in
this order:

1. **Security.** Run `backend-security-review` or `frontend-security-review` on the diff of the
   touched track. Write the findings and their dispositions under `Security:` in the bug report.
   No finding is a valid result; say what was checked. A fix that changes production source
   under `apps/api/internal/`, `apps/api/cmd/`, or `apps/web/src/` also needs the security evidence file that
   `bun run check:security` reads (`feature-execute` §4 step 1 gives the path and the
   required lines). Commit source and evidence before scanning (L158). Run `git fetch origin main staging`,
   then `bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD`.
   Record its output in the evidence file and, in a `bug-fix` job (bugfix or hotfix), the bug report's `Security:` line.
   Commit the evidence update and rerun the scan. If the rerun prints the same PASS line, stop.
   If it fails or prints a different line, fix the cause, commit, and repeat from the scan.
   Do not edit the evidence for an identical PASS line.
   If a security fix changed source or tests, rerun the affected tests and the typecheck.
   Report reused and fresh results separately (bounded verification).
2. **CODE.** The builder never closes it on its own fix. Before each round, commit the bug report
   (§8). Then send the diff to the reviewer named in the `start-feature` step 0 line. The reviewer
   is of another model family. Use `.agents/prompt-review.md`, stage CODE. Pass the plan mini as
   `Plan` and the bug report as `Bug report`. Launch the reviewer read-only with the reviewer row of
   `orchestrator/references/transports.md`. OpenCode is never valid. When the reviewer row has no
   `pass` for the installed CLI version, run its reviewer probe (`transports.md` §4) first. A
   `partial` or `fail` row is not valid.
   Save each round in `docs/reviews/<date>-<topic>-code-branch-r<n>.md` with the dispositions.
   Add one `review-CODE` ledger row per round (`orchestrator/references/review-loop.md` → Ledger row per round).
   - `bugfix`: the normal loop (`orchestrator/references/review-loop.md`), review cap 5.
   - `hotfix`: the same loop, review cap 2. If round 2 is not `APPROVED`, stop and report to the
     user. The user decides one of two paths. Never close the gate on a commit the reviewer did not see.
     - Ship: list the open findings in the PR. The readiness is at most "Ready for PR"; the
       verify evidence sets it (`branch-finish` §4). `POLICY.md` → Manual merge rule decides the
       merge. Record the decision in a ledger row.
     - Continue: the loop goes on, on the same `hotfix/` branch, with review cap 5. This is a user
       exception to `.agents/prompt-review.md` rule 5. Write the decision in the bug report and
       commit it before the next round.
   - Reviewer `none` (the user said so): write `Review: none (user decision)` in the report. The PR
     body says so, and the user approves the PR (`POLICY.md` → Manual merge rule, item 3).

## 8. Report

The CODE approval covers the plan text up to `## Ledger` (`POLICY.md` → Manual merge rule, item 3).
So the report is complete before the CODE round that approves it:

1. After the §7 security gate, run the close-out below once. Then write the report into the plan
   mini's `## Record`. Commit it before the first CODE round.
2. A round answers `REVISE`: commit the fix first. Put a lesson of the round in that commit (L032).
   Run the affected §7 checks on it. When a line of the report changes, commit the updated report.
   It holds the new SHA, the new output, and the new `Lessons:` line. Then send that HEAD to the
   next round.
3. After the final `APPROVED`, do not edit `## Record`. Add only ledger rows and review files. A
   lesson or a report change after the `APPROVED` needs a new CODE round.
4. Reviewer `none` (the user said so): run the same security gate and close-out. Write the report
   before `branch-finish`. The report is the evidence for the exception.

The close-out of step 1 is the one close-out of a Bug job (`lessons-learned` → Close-out).
`branch-finish` §3 does not run it again. The report ends with its `Lessons:` line: the lesson ids,
or `none` with the reason. Add `Fold due: N active lessons` when `check` warns.

Use the §7 affected-test and typecheck runs, any reruns after security fixes, and the final
security output. Write the report in this format:

```markdown
Bug: <symptom>
Repro: <the trigger and steps, or "see ## Design">
Root cause: <one or two sentences> — evidence: <path:line, log, test>
Fix: <what changed> (<commit>)
Test: <test name> — failed before, passes after (outputs attached); for a rendering-only bug (§3): <repro steps and screenshot paths, before and after>
Verification: <§7 affected tests and typecheck, reruns after security fixes, final security scan output; the full gate follows in `branch-finish` §2; note unavailable steps>
Security: <findings and dispositions, or "none — checked: <what>">
Review: <"CODE review: the review-CODE rows in ## Ledger", or "none (user decision)">
Related risks: <sibling cases not covered, if any>
Lessons: <L0NN[, L0NN] | none — <reason: a one-step slip, a product decision>>
```

## Stop rules

| Situation | Action |
|---|---|
| Cannot reproduce | Stop; report the attempts and ask for data or steps |
| No doc or test states the expected result | Stop; ask the user (§2) |
| Three hypotheses failed | Stop; report the evidence; question the design with the user |
| Fix needs a Standard or Full trigger | Stop; change the tier |
| Baseline already fails for another reason | Stop; report it as a separate problem |
| `dbtest` refuses the database or `REDIS_DB` | Stop; fix `apps/api/.env.test`; never weaken the guard |
