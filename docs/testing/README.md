# Testing Playbooks

This index selects a verification recipe by the layer of the change. The TDD scope follows
[`docs/conventions/testing-policy.md`](../conventions/testing-policy.md). These playbooks do not
add a component-test duty for presentation changes.

## Selection matrix

| Change | Must verify | Playbook / skill |
|---|---|---|
| goose migration, `sqlc` query, transaction | Migration applies on a disposable `_test` database, constraints, indexes, query plan for hot queries, `sqlc diff`, enum parity | `backend-database`; `go run ./cmd/migrate up` (CI `backend-migration`); `bun run check:parity` |
| OpenAPI spec, permission catalog | Lint, bundle, generated files without a diff, form schemas still `satisfies` the types | `bun run --cwd packages/contract gate`; `bun run --cwd packages/shared gate`; `backend-dev-flow`, `frontend-api-client` |
| Backend service | RED → GREEN → REFACTOR, every error path, activity log entry | `backend-testing` |
| Backend route | Status codes, `WriteSuccess` envelope, 401/403, validation errors | [API integration](./api-integration.md); `backend-testing` |
| Background job | River insert (also `InsertTx`), unique job, retry, permanent failure | [Import/export/queue](./import-export-queue.md); `backend-jobs`; `backend-testing` |
| Import or export | Pattern only (no HRIS implementation yet): header contract, row limits, unique job, progress, round trip | [Import/export/queue](./import-export-queue.md); `backend-jobs` |
| Balance, money, or status change | Parallel calls keep the invariant; conflict returns the documented status | [API integration](./api-integration.md); `backend-testing` |
| Frontend service, BFF server function, query, hook, form schema | Request mapping, response and error mapping, session and CSRF boundary, query keys, invalidation, 401/403 | `frontend-testing` |
| Presentational UI | Browser or visual check, responsive, focus, required states | [Browser / UI](./browser-ui.md); `frontend-ui` |
| Critical end-to-end flow | Browser run, only after the user says yes | [Browser / UI](./browser-ui.md) |
| CI pipeline | Same gates as `backend-verify` and `frontend-verify` on a runner | [CI](./ci.md) |
| Release or rollback of session persistence, session Redis settings | `CONFIG GET` of the three Redis values, rollout order, rollback R1–R5, the OpenAPI gates | [Session persistence release](./session-persistence-release.md) |
| Large-data performance | Latency, plans, imports, and integrity at 1M+ rows on an isolated instance, with pass/fail thresholds; manual, never in CI | [Large-data benchmark](./large-data-benchmark.md) (a pattern; HRIS has no harness yet); `backend-database`, `backend-testing` |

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
bunx turbo run gate                            # lint + arch + typecheck per package (+ web logic, shared tests)

# backend (apps/api; needs apps/api/.env.test)
bun run --cwd apps/api test:setup              # migrate the hris_test template
(cd apps/api && go test -race -count=1 ./internal/modules/<module>/...)   # affected module
bun run --cwd apps/api test                    # full suite, one clone per package (backend-verify; ADR 0031 §10)
bun run --cwd apps/api gate                    # go vet + gofmt + golangci-lint + sqlc diff + archtest
bun run --cwd apps/api vulncheck               # govulncheck

# contract and form schemas
bun run --cwd packages/contract gate
bun run --cwd packages/shared gate

# frontend (apps/web)
bunx vitest run --config vitest.logic.config.ts src/test/<module>   # affected feature, from apps/web
bun run --cwd apps/web test:logic
bun run --cwd apps/web test:ui
bun run --cwd apps/web gate
```

Run the commands that match the layer. Never delete a test or lower a gate to make a suite
green.
