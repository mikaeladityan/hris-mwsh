# Plan: attendance-offline-no-resend

Date: 2026-12-25 · Branch: `bugfix/attendance-offline-no-resend` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [attendance](../modules/attendance/README.md)

## Brief

- Goal: An action that an employee taps offline waits in memory and leaves by itself when the network returns (GitHub issue #132, QA finding Q2 of PR #129).
- Expected result (AC42, AC73, BR31): An offline attempt ends at once with "Absen belum terkirim" and Kirim Ulang. Nothing leaves by itself. Only a tap on Kirim Ulang sends it again with the same key.
- Non-goals: A queue or a background resend. A change to the punch wizard text. A change to the contract, the API, or `use.attendance-punch-flow.ts` (PR #129 edits that area).

## Design

Symptom: after the network goes off, "Mengirim..." stays. When the network returns, the request leaves and the stored time is the time of the return.

Root cause: `apps/web/src/hooks/use-command-outcome.ts:116` sets `networkMode: 'online'`. TanStack Query then pauses the mutation while `onlineManager` is offline and resumes it by itself when the `online` event fires. The `online` or `offline` browser event drives `onlineManager`, not `navigator.onLine`. The existing tests rely on this pause (`use.command-outcome.test.tsx`, cases that call `onlineManager.setOnline(false)`), so the pause was designed, but it breaks BR31.

Fix (smallest): set `networkMode: 'always'` so the mutation never pauses. In `mutationFn`, after `onSend()` and before `options.execute`, throw `ApiOutcomeUnknownError('network', ...)` when `onlineManager.isOnline()` is false. Both the first send and the resend path get this guard. `classifyMutationOutcome` returns `uncertain`, so `submit` and `resend` keep the key and the payload in the slot and show Kirim Ulang. A real browser that is offline also fails the `fetch`; the guard makes the result the same, and it makes the "nothing is sent" claim testable.

Expected source: BR31 and AC42 and AC73 of the attendance module docs, and issue #132.

Other forms on the hook: `useSessionCommand` and `useSubmitFlow` (about 25 callers) share the hook. Each caller already handles `uncertain` (a "Periksa Data" or Kirim Ulang state), so an offline attempt now ends in that state instead of an endless "Menyimpan...". T2 lists each caller shape and checks the uncertain path in the tests.

Tests that encode the old pause must change (the old behavior is the bug): "R3-H2 offline-paused submit holds the claim", "R4-M4 identity A, B, A while the send waits offline", "an identity change before the first send", "reads the live identity when an offline-paused resend resumes", "checks identity again when an offline resend resumes", and the paused refresh case near line 958 (a refresh is a query, not this mutation; it stays unchanged).

Tier check: no contract change, no endpoint, no auth, no migration. The shared hook touches many features in `apps/web` only. [Likely] this stays Bug. Escalate if the user wants a different offline text per form.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | hook (logic) | `apps/web/src/test/hooks/use.command-outcome.test.tsx`, `apps/web/src/hooks/use-command-outcome.ts` | `frontend-api-client`, `frontend-testing` | `bun run --cwd apps/web test:logic src/test/hooks/use.command-outcome.test.tsx` (fails first: a test fires the `offline` event with `window.dispatchEvent`, taps submit, expects `execute` never called, status `uncertain`, same key on resend after `online`) | – |
| T2 | fe | FE | caller check | `apps/web/src/test/hooks/use.session-command.test.tsx` and the callers of `useSessionCommand`/`useSubmitFlow` (read only unless a test shows a gap) | `frontend-testing` | `bun run --cwd apps/web test:logic src/test/hooks`, `bun run --cwd apps/web typecheck:heap` | T1 |

## Execution Context

- Plan approved: user, 2026-12-25 (Plan stop), option 1
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Review cap: 5
- Finish: stop before push; the orchestrator pushes and opens the draft PR
- Team mode: solo
- Positions: SA=all; ARC=all; BE=n/a; FE=all; QA=all

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Verification: CI only (user decision 2026-12-23, temporary deviation). Cheap targeted checks run without a database.

QA report: n/a — a Bug job; QA reports belong to PR #129.

Lessons: none yet
