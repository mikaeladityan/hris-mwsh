# Plan: attendance mobile redesign

Date: 2026-12-25 · Branch: `feature/attendance-mobile-redesign` (flow §2.0) · Tier: Fast · Job: feature
Modules: [attendance](../modules/attendance/README.md)

## Brief

- Goal: the employee attendance screens are plain and hard to scan on a phone.
- Expected result: `/me/attendance`, the punch flow, and `/me/attendance/history` follow [DESIGN.md](../modules/attendance/DESIGN.md) of the module.
- Non-goals: Beranda, the bottom navigation, Jadwal, Pengumuman, Akun, the backoffice, `docs/DESIGN.md`, the API, and the contract.

## Design

- Presentation only: no new route, form, action, query, permission, or contract field. So the tier is Fast.
- `styles.css` gets the class `.attendance-surface` (`--radius` and the `--hero*` values) and the `--color-hero*` theme names. It is additive.
- A new pure file `shift-bar.logic.ts` turns API instants into percent positions. `ShiftBar` draws them. T1 and T3 use it.
- The hero shows the planned hours, not a live clock: the API sends no server time, and the module forbids the phone clock.
- Behavior, UI text, and `data-testid` names stay. A test changes only when its text moves to another element.

Coverage: ui.md → Absensi, Punch steps, Riwayat Absensi saya; AC1, AC2, AC14, AC17, AC20, AC24, AC49, AC84.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | Theme scope, shift bar, Absensi screen | `apps/web/src/styles.css`, `apps/web/src/features/attendance/shift-bar.logic.ts`, `apps/web/src/features/attendance/components/shift-bar.tsx`, `apps/web/src/features/attendance/today.logic.ts`, `apps/web/src/features/attendance/components/today/*`, `apps/web/src/test/attendance/shift-bar.logic.test.ts`, `apps/web/src/test/attendance/today.logic.test.ts`, `apps/web/src/test/attendance/attendance-today-page.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-testing` | `bun run --cwd apps/web test:logic src/test/attendance/shift-bar.logic.test.ts` (fails first); `bun run --cwd apps/web test:ui src/test/attendance/attendance-today-page.test.tsx` | – |
| T2 | fe | FE | Punch flow | `apps/web/src/features/attendance/components/punch-flow/*`, `apps/web/src/test/attendance/photo-step.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-testing` | `bun run --cwd apps/web test:ui src/test/attendance/attendance-today-page.test.tsx src/test/attendance/photo-step.test.tsx` | T1 |
| T3 | fe | FE | History, month counts, records | `apps/web/src/features/attendance/history.logic.ts`, `apps/web/src/features/attendance/components/history/*`, `apps/web/src/test/attendance/history.logic.test.ts`, `apps/web/src/test/attendance/history-view.test.tsx`, `docs/modules/attendance/ui.md`, `docs/reviews/2026-12-25-attendance-mobile-redesign-security.md` | `frontend-design`, `frontend-ui`, `frontend-testing`, `frontend-security-review`, `frontend-verify` | `bun run --cwd apps/web test:logic src/test/attendance/history.logic.test.ts` (fails first); `bun run --cwd apps/web test:ui src/test/attendance/history-view.test.tsx`; then `frontend-verify` and before-and-after screenshots at 390 px | T1, T2 |

## Execution Context

- Plan approved: user, 2026-12-25 (Plan stop, flow §5)
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:opus-5.6 (this session, chosen by the user)
- Code reviewer: none
- Review cap: n/a
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: solo (this developer holds every position)

## Ledger

Format: `docs/ai-development-flow.md` §7. Each position adds a `self-review <code>` row before its hand-off.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| build | T1 | claude:opus-5.6 | `5ea08863` → `9f44f7c1` | `test:logic` shift-bar and today; `test:ui` today page | 0 | RED first: 2 failed files (missing module, 2 assertions). GREEN: 38 logic and 37 UI tests |
| build | T2 | claude:opus-5.6 | `9f44f7c1` → `350ace41` | `test:ui` today page and photo step | 0 | 40 passed. No send, key, or `disabled` condition changed |
| build | T3 | claude:opus-5.6 | `350ace41` → `3fa95a9e` | `test:logic` history; `test:ui` history view | 0 | RED first: 7 failed. GREEN: 32 logic and 17 UI tests. New file `history-row.tsx` |
| security | T1–T3 | claude:opus-5.6 | `3fa95a9e` | `bun run check:security` | 0 | PASS, no finding. `docs/reviews/2026-12-25-attendance-mobile-redesign-security.md` |
| verify | T1–T3 | claude:opus-5.6 | `3fa95a9e` | conventions, arch, typecheck, `test:logic`, `test:ui`, build, verify-greps, parity | 0 | 0 error and 0 warn; arch 22, logic 2836, UI 2252 passed; greps no hit |
| visual | T1–T3 | claude:opus-5.6 | `3fa95a9e` | preview harness with fake data, 390 px, 360 px, and 200 percent text | 0 | Before-and-after images in `.design-board/qa/attendance-mobile/` (not committed). No run against the real API |
| self-review FE | T1–T3 | claude:opus-5.6 | `3fa95a9e` → this commit | diff read against DESIGN.md and the plan | 0 | `docs/DESIGN.md` unchanged. The bottom navigation labels overlap at 200 percent text; the shell is out of scope |
| fix | Q5, Q6 | claude:opus-5.6 | `19f9c08a` → `8b202ceb`, `3c8c05ad` | `test:ui` attendance | 0 | RED first: 2 failed. `8b202ceb` went in with 1 stale assertion red (L297 not followed); `3c8c05ad` corrects it: 143 passed |
| qa | T1–T3 | claude:opus-5.6 | `3c8c05ad` → this commit | browser matrix on the real API, web suites, Go suite | 0 | `docs/qa/2026-12-25-attendance-mobile-redesign.md`: FAIL. Q1 and Q2 high, Q3 and Q4 medium, all on `staging` too |

## Record

QA report: `docs/qa/2026-12-25-attendance-mobile-redesign.md` (FAIL: Q1 to Q4 open, outside this diff; the user decides).

Lessons: L610 (large text on phone screens)
