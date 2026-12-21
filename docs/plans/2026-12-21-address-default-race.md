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
| launch | T1–T2 | claude:sonnet (Orca `ctx_1b662329706e`) | 68f4864 | `orca orchestration worker-start --run run_1418f4797da8 --spec-file /tmp/hris-audit/spec-address.md` | 0 | Outcome succeeded (checkpoint unit) |
| T1 | T1 | claude:sonnet | 68f4864 → 7b5c6c1 | `go test -race -count=1 -run DeletedMeanwhile ./internal/modules/me/`; `go test -race -count=1 ./internal/modules/me/`; `bun run --cwd apps/api typecheck`; `bun run --cwd apps/api gate` | 1 then 0 | RED 500 for both tests, GREEN 404 after the fix; test file equals the scratch repro (`diff` empty) |
| T2 | T2 | claude:sonnet | 7b5c6c1 → 9ab7e5e | backend-security-review on the T1 diff | 0 | `docs/reviews/2026-12-21-address-default-race-security.md`: 0 findings, Status PASS |
| self-review BE | – | claude:sonnet | 9ab7e5e | backend-security-review checklist (T2) | 0 | see T2 |
| verify (orchestrator) | T1 | claude:opus | 9ab7e5e | `go test -race -count=1 ./internal/modules/me/` (rerun); `bun run check:security -- --base 6845a55 --head HEAD` | 0 | me ok; `security-quality: PASS (4 changed files, 1 security scope(s))` |
| review CODE r1 | – | codex:gpt-6-luna medium | cfbae63 | `codex exec -s read-only` (`/tmp/hris-audit/addr-code-r1.txt`) | 0 | APPROVED, no finding; `docs/reviews/2026-12-21-address-default-race-code-branch-r1.md` |

## Record

Bug: `PATCH /api/app/me/addresses/{id}/default`, and `PATCH /api/app/me/addresses/{id}` with `is_default: true`, answered 500 when a parallel delete removed the address.
Root cause: the default-path writes `UpdateAddress` and `SetAddressDefault` are `:one` queries; a row deleted after `AddressExists` gives `pgx.ErrNoRows`, and `passOrWrap` wrapped it as a 500 — evidence: `apps/api/internal/modules/me/address.go:108`, `:146`, `:157` at 6845a55; `/tmp/hris-addr/red.txt`.
Fix: both writes map `pgx.ErrNoRows` to `notFound(addressNotFound)`; the transaction rolls back, so the old default stays (7b5c6c1).
Test: `TestSetDefaultOfAnAddressDeletedMeanwhileIs404`, `TestUpdateWithIsDefaultOfAnAddressDeletedMeanwhileIs404` — failed before with 500, pass after with 404.
Verification: `go test -race -count=1 ./internal/modules/me/` ok (worker and orchestrator rerun); `bun run --cwd apps/api typecheck` and `gate` exit 0 (worker); `check:security` PASS (4 changed files, 1 security scope). The full gate follows in `branch-finish` §2.
Security: none — checked: own-row scope (`user_id` in every query stays), no new input, no new error detail in the 404, transaction rollback on the new path (`docs/reviews/2026-12-21-address-default-race-security.md`).
Review: `docs/reviews/2026-12-21-address-default-race-code-branch-r1.md` — APPROVED at cfbae63
Related risks: `deleteAddress` (`address.go:117`) still takes no `LockUser`; with this fix the race answers 404 and leaves consistent data, so no change.

QA report: n/a — a status-code fix of two self-service endpoints with an automated test; no screen or form change.

Lessons: none — the job had no failed command, retry, or accepted review finding
Fold due: 18 active lessons
