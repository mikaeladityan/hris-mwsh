# Testing Playbooks

This index selects a verification recipe by the layer of the change. The TDD scope follows
[`docs/conventions/testing-policy.md`](../conventions/testing-policy.md). These playbooks do not
add a component-test duty for presentation changes.

## Selection matrix

| Change | Must verify | Playbook / skill |
|---|---|---|
| Prisma schema, migration, query, transaction | Migration applies on a disposable `_test` database, constraints, indexes, query plan for hot queries, enum parity | `backend-database`; `bun run --cwd apps/api test:migration`; `bun run check:parity` |
| Shared Zod contract | Parse, reject, boundary values, DTO types | `packages/shared` tests (`bun run --cwd packages/shared gate`); `backend-dev-flow`, `frontend-api-client` |
| Backend service | RED → GREEN → REFACTOR, every error path, activity log entry | `backend-testing` |
| Backend route | Status codes, `sendSuccess` envelope, 401/403, validation errors | [API integration](./api-integration.md); `backend-testing` |
| Background job | Enqueue with `jobId`, lock, progress, retry, permanent failure | [Import/export/queue](./import-export-queue.md); `backend-jobs`; `backend-testing` |
| Import or export | Header contract, row limits, lock, progress, round trip | [Import/export/queue](./import-export-queue.md); `backend-jobs` |
| Stock, money, or status change | Parallel calls keep the invariant; conflict returns the documented status | [API integration](./api-integration.md); `backend-testing` |
| Frontend service, query, hook, form schema | Request mapping, response and error mapping, query keys, invalidation, 401/403 | `frontend-testing` |
| Presentational UI | Browser or visual check, responsive, focus, required states | [Browser / UI](./browser-ui.md); `frontend-ui` |
| Critical end-to-end flow | Browser run, only after the user says yes | [Browser / UI](./browser-ui.md) |
| CI pipeline | Same gates as `backend-verify` and `frontend-verify` on a runner | [CI](./ci.md) |
| Large-data performance | Latency, plans, imports, and integrity at 1M+ rows on an isolated instance, with pass/fail thresholds; manual, never in CI | [Large-data benchmark](./large-data-benchmark.md) (history: the script is removed in S12b); `backend-database`, `backend-testing` |

Feature-specific UI test records (`*-fe-uit.md`, `*-uit.md`)
in this folder are history of earlier changes. Read the one for the screen you change.

## Evidence minimum

Record the full command, the working directory, a fresh run or a cache hit, the fixtures and
services used, and the risks that stay unverified. For UI, record the route, the account and
permissions, the viewports, the states checked, and a screenshot or the reason a browser was
not available. A successful build alone does not prove visual correctness.

## Command index

```bash
# services for backend tests (host Postgres + Redis)
pg_isready && redis-cli ping

# root (repo root)
bun run check:bun
bun run check:workflow
bun run check:parity
git fetch origin main staging
bun run check:security -- --base "$(git merge-base "$(bun scripts/base-branch.ts)" HEAD)" --head HEAD
bun run test:scripts
bunx turbo run gate                            # conventions + arch + typecheck per package (+ web logic, shared tests)

# backend (apps/api; needs apps/api/.env.test)
bun run --cwd apps/api test:setup              # migrate flamboyan_test
NODE_ENV=test bun test --serial src/test/<module>/   # affected module, from apps/api
bun run --cwd apps/api test                    # full suite, parallel workers (backend-verify; ADR 0011)
bun run --cwd apps/api test:serial             # full suite, one database, for debugging
bun run --cwd apps/api test:migration          # migration contracts and query plans
bun run --cwd apps/api gate                    # conventions + arch + typecheck

# shared contract
bun run --cwd packages/shared gate

# frontend (apps/web)
bunx vitest run --config vitest.logic.config.ts src/test/<module>   # affected feature, from apps/web
bun run --cwd apps/web test:logic
bun run --cwd apps/web test:ui
bun run --cwd apps/web gate
```

Run the commands that match the layer. Never delete a test or lower a gate to make a suite
green.
