# Security review: redis-test-databases (be)

Branch: `chore/redis-test-databases`. Plan: `docs/plans/2026-12-23-redis-test-databases.md`. Reviewed range: `e3ad584..263fcd6`.
Reviewer: claude:sonnet (the worker that built the change; self-review). The CODE gate is a separate review by codex gpt-6-luna (rounds 1 to 3).

Scope: apps/api/internal/platform/db/dbtest
Skill: backend-security-review

The change touches one Go package for tests only (`dbtest.go`, `slots_test.go`), one CI job (`backend-integration` in `.github/workflows/sop-gate.yml`), and docs. It has no route, no handler, no SQL, no migration, no config variable, and no production code path. `dbtest` is imported by `_test.go` files only.

Routes reviewed: 0. Workers reviewed: 0. Abuse-case walk: n/a (no endpoint).

## What changed

1. `maxRedisSlot` goes from 14 to 30. A test package uses Redis index `REDIS_DB` + slot. The documented bases are 1, 2, and 32, and each base + 30 stays below 64.
2. `TestMaxRedisSlotMatchesDocs` checks the constant, the "0 to N" comments, the listed slots, and the documented bases against the 64-index limit. It reads `dbtest.go` only.
3. CI: the `redis` service container of `backend-integration` becomes a step. The step runs `docker run -d --name redis-test -p 6379:6379 redis:7.4.12@sha256:19f8c410eb398a34e767a57c9fd37cb9fb6e8c7b34439db8e8b856d861c10669 redis-server --databases 64`. A bounded loop (30 tries, 1 second apart) waits for `redis-cli ping`. The step fails with the container log when Redis does not answer.

## Findings

No must-fix finding. No should-fix finding. Two nits, both accepted with no fix.

1. **nit, `.github/workflows/sop-gate.yml` (S04, S07)**: the Redis container publishes port 6379 without a password. The old service container did the same. The runner is an ephemeral CI host, the job holds no secret for Redis, and the data is test data that `dbtest` flushes. Disposition: accepted, no change in exposure.
2. **nit, pre-existing, `.github/workflows/sop-gate.yml` (supply chain)**: the `postgres:16` service images are floating tags. This change pins only the new Redis image. Disposition: accepted, out of scope. Pin them in a separate chore.

## Checklist coverage

### 1. Authorization (S01, S05)
- No route, no middleware, no permission key changed.

### 2. SQL (D04, D05, D09)
- No SQL changed. No `queries.sql` or `store/` file is in the diff.

### 3. Input (H02, H03, S06)
- No request input. The test reads the repo's own `dbtest.go` with a fixed relative path. No user value reaches a path or a shell command.

### 4. Data exposure (H04, E04, S03)
- No response, log call, or activity row changed. The CI step prints the attempt count and, on failure, the Redis container log. The log holds no secret.

### 5. Configuration (S04, S07, S08)
- No secret in code, tests, or docs. No new environment variable. `REDIS_DB` and `REDIS_PORT` keep their meaning. `dbtest.Redis` still refuses a `REDIS_DB` below 1, so index 0 (the development default) is never flushed.
- The slot range grows, so a test flushes more indexes (up to `REDIS_DB` + 30). The docs name index 0 and index 63 as reserved for the development Redis and the BFF session (L555). `worktree-env.md` still requires a `dbsize` check before a base is assigned.
- The API bind address and the BFF credential are untouched.
- No new Go or Bun dependency. `vulncheck` and `check:audit` do not apply.

### 6. Jobs and integrations (J04, J06, C04)
- No job, worker, or outbound call changed.

### 7. Organization scope (S09)
- No tenant or organization boundary added.

### 8. Fraud and integrity (S10 to S19, D12 to D14)
- No balance, money, or document path. No idempotency key, race, or history table is touched.

### 9. Identity, outbound calls, cost, surface (S20 to S26)
- No credential group, no outbound request from the product, no served route. The Docker image is pulled by CI only and is pinned by version and digest (supply chain). The digest came from the Docker Hub registry API (`docker-content-digest` of the tags `7`, `7.4`, and `7.4.12`: the three are equal).

## Coverage (owasp.md)

- Idempotency: n/a, no write endpoint.
- Race conditions: n/a for the product. Two runners that share one Redis server and overlapping bases flush each other. The docs warn about it (`ai-development-flow.md` §6.4, `worktree-env.md`).
- N+1: n/a, no query.
- OWASP Top 10:2025: not found for every item that applies to code. A03 (supply chain): checked, the new image is pinned by digest. The rest is n/a: no production code path changed.
- OWASP API Top 10:2023: n/a, no API route changed.

## Checked, no issue
- Authorization: no route changed.
- SQL and N+1: no SQL changed.
- Configuration: no secret, no new variable, index 0 protected by the `REDIS_DB` check.
- CI step: bounded wait, fails closed with the container log, image pinned by digest.
- Fraud and integrity: n/a.

## Not run
- Test suites and gates (user decision 2026-12-23: CI is the evidence for this chore, temporary deviation).

Findings: none must-fix, none should-fix, 2 nits accepted.

Remediation: none needed.

Re-review: pending CI

Status: PASS
