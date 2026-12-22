# Plan: web-push drop timer test

Date: 2026-12-22 · Branch: `bugfix/web-push-drop-timer` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: `-` (web-push test only)

## Brief

- Goal: the BR40 test of `dropPushSubscription` fails at random under load.
- Expected result: the test passes on every run, on any machine speed.
- Non-goals: no change of the product code, the 2-second limit, or the assertions.

## Design

- Symptom: the full web gate failed once with "expected undefined to be ENDPOINT_HASH" (`push-browser.drop.test.ts:69`).
- Trigger: a slow machine or a loaded CPU. The file alone and later full runs pass.
- Expected result: the hash is answered after the 2-second limit (BR40, AC60); the test states it.
- Root cause: `push-browser.ts:121` hashes with the real `crypto.subtle.digest` inside the promise that `settleWithin` limits (`push-browser.ts:124`). The fake timer can fire before the digest ends.
- Product: correct. A hung `getRegistration` leaves no endpoint, so no hash exists. A real digest is far faster than the real 2-second timer.
- Fix: the test waits for a promise that `unsubscribe` resolves, then advances the fake time.
- Reproduction: 0 failures in 40 runs under load, so the race is proven by the gate log and the code, not by a local repro.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | logic test | `apps/web/src/test/me/notification/push-browser.drop.test.ts` | `frontend-testing` | `vitest run --config vitest.logic.config.ts src/test/me/notification/push-browser.drop.test.ts` | – |

## Execution Context

- Plan approved: user, 2026-12-22 (decision of the coordinator task; no Plan stop)
- Execution mode: 1
- Transport: inline
- Main executor: claude:sonnet
- Code reviewer: codex (launched by the coordinator)
- Review cap: 5
- Finish: stop before push
- Team mode: solo
- Positions: SA=n/a; ARC=n/a; BE=n/a; FE=solo; QA=n/a

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Lessons: L589
| review-CODE | r1 | codex:gpt-6-luna medium | `63190b1` | full diff | REVISE | bf1-F1 rejected with evidence |
| review-CODE | r2 | codex:gpt-6-luna medium | `63190b1` | bf1-F1 confirmation | APPROVED | `docs/reviews/2026-12-22-web-push-drop-timer-code.md` |
