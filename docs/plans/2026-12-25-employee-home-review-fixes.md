# Plan: review fixes for PR #129 (Beranda and attendance redesign)

Date: 2026-12-25 · Branch: `bugfix/employee-home-review-fixes` (flow §2.0) · Tier: Bug · Job: bugfix
Base: head of PR #129 (`5b8a5374`, branch `feature/employee-home`). The PR of this branch targets `feature/employee-home`.
Modules: [attendance](../modules/attendance/README.md), [schedule](../modules/schedule/README.md)
Plans of the base: [attendance mobile redesign](2026-12-25-attendance-mobile-redesign.md), [employee home](2026-12-25-employee-home.md)

## Brief

- Goal: fix the 12 findings of the CODE review of `5b8a5374` (4 medium, 8 low).
- Non-goals: any scope change of PR #129, the API, the contract, and `routeTree.gen.ts`.
- Executor: claude:claude-sonnet-5-5. Code and doc reviewer: cli codex gpt-6.2-astra, effort high, run by the orchestrator.

## Dispositions

| Id | Severity | Disposition | Change |
|---|---|---|---|
| s3-F1 | medium | Accepted | `today-times.tsx`: the card also shows while `canBreak`. Test: a lost break answer, then empty day data, then the same key resends |
| s4-F1 | medium | Accepted | `required-card.tsx`: header and title group wrap. Test on the wrap classes (jsdom has no layout) |
| s8-F1 | medium | Accepted for the doc; the code was already right | `ui.md`: count a day once for a `MISSING_CLOCK_OUT` period. `monthCounts` already does it |
| s8-F2 | medium | Accepted | AC151 and AC53 cover the manifest work only. `sw.js` (push) exists and has no fetch listener |
| s1-F1 | low | Accepted | `punch-flow.tsx`: the bottom row starts at the left. The primary action stays inside each step |
| s4-F2 | low | Accepted | `PendingPrivacyNotice` type; test `notice-pending.test.ts` |
| s5-F1 | low | Accepted | Class tokens checked one by one |
| s6-F1 | low | Accepted | `it.each` over CLOCK_IN and CLOCK_OUT with label, href, and no camera or location call |
| s7-F1 | low | Accepted | `splitPeriods("DONE", "NEXT")` with `next_action: none` selects period 2 |
| s9-F1 | low | Accepted | schedule `ui.md`: `/me/home` implemented |
| s9-F2 | low | Accepted | schedule `ui.md`: wireframe shows five nav items |
| s9-F3 | low | Accepted | employee-home plan coverage excludes AC156 |

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | Attendance fixes | `today-times.tsx`, `punch-flow.tsx`, `attendance-today-page.test.tsx` | `bug-fix`, `frontend-design`, `frontend-ui`, `frontend-testing` | `test:ui src/test/attendance/attendance-today-page.test.tsx` (new test fails first) | – |
| T2 | fe | FE | Home fixes | `required-card.tsx`, `notice-pending.ts`, `required-card.test.tsx`, `notice-pending.test.ts`, `home-page.test.tsx`, `home.logic.test.ts` | `frontend-design`, `frontend-ui`, `frontend-testing` | `test:ui` and `test:logic` of those files | – |
| T3 | docs | FE | Docs | `docs/modules/attendance/ui.md`, `docs/modules/schedule/README.md`, `docs/modules/schedule/ui.md`, `docs/plans/2026-12-25-employee-home.md` | `module-documentation` | read against the code | – |

## Record

- Verification: CI only (user decision 2026-12-23, temporary deviation). Run locally: the targeted `test:ui` and `test:logic` files above, `typecheck:heap`, `check:conventions`, `check:arch`, and `verify-greps` against `6c0943cb` (0 hits).
- Not run: the full `gate`, `build`, `check:security`, `go test`.
- Visual note for s4-F1 and s1-F1: jsdom has no layout, so the tests check the wrap classes. Check at 360 px with 200% text on a device or in the browser.
- Plan gate: the orchestrator dispatched the fixes with the scope of the review. This plan mini was written during the work, not before it.

## Ledger

| Task | Skill | Commit | Evidence |
|---|---|---|---|
| T1 | `bug-fix`, `frontend-testing` | see `git log` | new test red without the `canBreak` condition, green with it |
| T2 | `frontend-testing` | see `git log` | `test:ui` and `test:logic` green |
| T3 | `module-documentation` | see `git log` | AC151 matches `manifest.test.ts` and `sw.js` |
