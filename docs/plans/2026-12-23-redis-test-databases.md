# Plan: redis test databases

Date: 2026-12-23 · Branch: `chore/redis-test-databases` (flow §2.0) · Tier: Fast · Job: chore
Modules: `-` (test harness and CI only)

## Brief

- Goal: Redis slots 0 to 14 are all taken, and the modules calendar, schedule, and announcement each need a slot. Redis has 16 indexes by default.
- Expected result: a test Redis with 64 indexes. `dbtest` allows slots 0 to 30. Two runners can share one Redis server.
- Non-goals: no new slot for any module. No change to module code. No change to any CI job except `backend-integration`.

## Design

- Decision: the user chose "Naikkan jadi 64 index" on 2026-12-23.
- `dbtest.go`: `maxRedisSlot` goes from 14 to 30. Base `REDIS_DB` 1 plus slot 30 is index 31. Base 32 plus slot 30 is index 62.
- Bases: 1 and 32. Indexes 0 and 63 stay free for the development Redis and the BFF session.
- `slots_test.go`: a new check keeps the constant, the "0 to N" text, and the slot list in step.
- CI: a GitHub service container cannot pass a server command. `backend-integration` starts Redis with a step: `docker run -d -p 6379:6379 redis:7 redis-server --databases 64`, then a bounded `redis-cli ping` loop.
- Docs: each place that states 16 indexes, the slot range, or the local test Redis command gets the new values.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | test harness | `apps/api/internal/platform/db/dbtest/dbtest.go`, `apps/api/internal/platform/db/dbtest/slots_test.go` | `backend-testing` | CI only (user decision 2026-12-23, temporary deviation); local: `gofmt -l`, `go vet ./internal/platform/db/dbtest/` | – |
| T2 | be | BE | CI | `.github/workflows/sop-gate.yml` | `backend-dev-flow` | CI only (user decision 2026-12-23, temporary deviation); local: `bun run check:workflow` | T1 |
| T3 | be | BE | docs | `docs/testing/ci.md`, `docs/ai-development-flow.md`, `.agents/skills/orchestrator/references/worktree-env.md`, `.agents/skills/backend-testing/SKILL.md`, `.agents/skills/backend-dev-flow/references/rules/testing.md`, `docs/testing/api-integration.md` | `backend-testing` | CI only (user decision 2026-12-23, temporary deviation); hand-off: stop before push | T1 |

## Execution Context

- Plan approved: user, 2026-12-23 (orchestrator relay) — Plan stop: approved by the user 2026-12-23 (orchestrator relay)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:sonnet
- Code reviewer: codex gpt-6-luna (other model family; the chore touches `.github/workflows/`)
- Review cap: 5
- Finish: stop before push
- Team mode: solo
- Positions: SA=n/a; ARC=solo; BE=solo; FE=n/a; QA=n/a

Verification: CI only (user decision 2026-12-23, temporary deviation).

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

QA report: n/a — chore on the test harness and CI; no product behavior changes.

Lessons: none — no mistake or correction in this change.
