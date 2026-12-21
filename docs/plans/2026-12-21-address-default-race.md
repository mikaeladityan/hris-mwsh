# Plan: address default race

Date: 2026-12-21 · Branch: `bugfix/address-default-race` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: `me` (self-service addresses; no module docs folder)

## Brief

- Goal: a "make default" write on an address that a parallel delete removed answers 500.
- Expected result: the write answers 404 `NotFoundError`, as for any unknown address, and changes nothing.
- Non-goals: no contract change, no migration, no change to the delete endpoint answer.

## Design

- Symptom: `PATCH /api/app/me/addresses/{id}/default`, and `PATCH /api/app/me/addresses/{id}` with
  `is_default: true`, answer 500 `INTERNAL_SERVER_ERROR`. The log shows `me: set default address: no rows in result set`.
- Trigger: a delete of the same address commits while the write waits on the address row lock.
- Expected result: 404. Source: `packages/contract/openapi/paths/me.yaml` lists `404` (`NotFound`) for both
  operations, and `TestSetDefaultOfAnUnknownOrForeignAddressIs404AndKeepsTheDefault` answers 404 for a missing row.
- Root cause: `apps/api/internal/modules/me/address.go:108` (`UpdateAddress`) and `:146` (`SetAddressDefault`)
  are `:one` queries in the default path. A deleted row gives `pgx.ErrNoRows`; `passOrWrap` (`:157`)
  wraps it as a 500. `AddressExists` (`:98`, `:136`) ran before the delete committed. The non-default
  path at `:83-85` already maps `pgx.ErrNoRows` to 404.
- Fix: map `pgx.ErrNoRows` of both default-path writes to `notFound(addressNotFound)`. The transaction
  rolls back, so `ClearDefaultAddresses` is undone and the old default stays.
- Failing test (RED, seen 2026-12-21 at 6845a55): `/tmp/hris-addr/repro/apps/api/internal/modules/me/address_race_test.go`,
  output in `/tmp/hris-addr/red.txt`. T1 copies it to the branch unchanged.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | endpoint | `apps/api/internal/modules/me/address.go`, `apps/api/internal/modules/me/address_race_test.go` | `backend-endpoint`, `backend-testing` | `go test -race -count=1 -run DeletedMeanwhile ./internal/modules/me/` fails first with 500, then passes; then `go test -race -count=1 ./internal/modules/me/` and `bun run --cwd apps/api typecheck` | – |
| T2 | be | BE | self-review | – | `backend-security-review` | `self-review BE` ledger row; security evidence file `docs/reviews/2026-12-21-address-default-race-security.md`; `check:security` PASS | T1 |
| T3 | be | BE | hand-off | – | none (hand-off) | `branch-finish`; end stop to the user | T2 |

## Execution Context

- Plan approved: user, 2026-12-21 (Plan stop, flow §5); GitHub tracking: no
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline. When the Main executor is not this session, hand the plan mini to that
  executor's session; it runs inline there. A plan mini never goes to the `orchestrator`
- Main executor: claude:sonnet (Orca worker in worktree `fix-address`), chosen by the user 2026-12-21
- Code reviewer: codex:gpt-6-luna medium
- Review cap: 2 (user, 2026-12-21)
- Finish: push + draft PR + CI check (user, 2026-12-21)
- Team mode: solo
- Positions: SA=Mikael Aditya N; ARC=Mikael Aditya N; BE=Mikael Aditya N; FE=n/a; QA=Mikael Aditya N

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before
its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| repro | – | claude:opus (orchestrator) | 6845a55 | `go test -race -count=1 -run DeletedMeanwhile ./internal/modules/me/` in scratch worktree `/tmp/hris-addr/repro` | 1 | both tests got 500 `no rows in result set`, want 404 (`/tmp/hris-addr/red.txt`) |

## Record

QA report: n/a — a status-code fix of two self-service endpoints with an automated test; no screen or form change.

Lessons: PENDING
