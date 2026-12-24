# Plan: employee home page (Beranda)

Date: 2026-12-25 · Branch: `feature/employee-home` (flow §2.0) · Tier: Standard · Job: feature
Modules: [schedule](../modules/schedule/README.md) (owner of the employee shell), with small changes for `announcement` and `attendance`

## Brief

- Goal: after login the employee sees the hours of today, the punch button, and the required announcements on one page.
- Expected result: `/me/home` follows schedule `ui.md` → Beranda. It is the landing page and the first item of the bottom navigation.
- Non-goals: the API, the contract, a month summary, a punch that starts on Beranda, the backoffice Dashboard, and the QA findings Q1 to Q4.

## Discovery

| Fact | Source |
|---|---|
| The API has every value: `/auth/me` (name, position), `/attendance/me/today`, `/announcements?filter=pending` | `auth.yaml`, `attendance.queries.ts`, `announcement.queries.ts` |
| The API sends no company name to an employee | `ResponseAuthMe`. The mockup shows one; the page does not |
| The signature has no page of its own. It is a card on `/me` | `features/me/components/index.tsx`. The shortcut links to an anchor |
| An installed app opens Akun today, because the manifest starts at `/me` | `apps/web/public/manifest.json` |
| The item Akun is marked current on every employee page, because `/me` is a prefix of all of them [Likely] | `bottom-nav.tsx` sets no match option; T2 proves it with a test. The item with the longest matching path wins, so `/me/address` keeps `Akun` |
| `attendance` imports from `features/me`, so a home page inside `features/me` makes a cycle (FA03) | `punch-route.server.ts`. The page goes to `features/home` |

Decisions of the user, 2026-12-25: content as the mockup; landing on Beranda; the action opens `/me/attendance`; this session builds.
Coverage: BR26, BR27, BR29, BR63, BR64; AC50, AC151 to AC155, AC157 to AC160; announcement BR29, AC54.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | Page Beranda, route | `apps/web/src/features/home/components/*`, `apps/web/src/app/(employee)/me/home.tsx`, `apps/web/src/routeTree.gen.ts`, `apps/web/src/features/me/announcement/components/required-card.tsx`, `apps/web/src/features/me/signature/components/signature-card.tsx` (anchor), `apps/web/src/test/home/home-page.test.tsx` | `frontend-design`, `frontend-ui`, `frontend-route`, `frontend-testing` | `bun run --cwd apps/web test:ui src/test/home` (fails first; AC157 to AC160) | - |
| T2 | fe | FE | Landing, navigation, manifest, move of the two cards | `apps/web/src/features/auth/auth.landing.ts`, `apps/web/src/components/employee-shell/{bottom-nav,install-card,card-slot}.tsx`, `apps/web/src/components/layout/account-menu.config.ts`, `apps/web/public/manifest.json`, `apps/web/src/features/schedule/components/my-schedule-page.tsx`, tests in `apps/web/src/test/{auth,employee-shell,layout,schedule,attendance,me}` | `frontend-auth`, `frontend-route`, `frontend-testing` | `bun run --cwd apps/web test:logic src/test/auth src/test/employee-shell src/test/schedule src/test/attendance`; `bun run --cwd apps/web test:ui src/test/employee-shell src/test/layout src/test/schedule src/test/me` (fail first; AC50, AC151 to AC155, AC160) | T1 |
| T3 | fe | FE | Gates, browser check, QA delta | `docs/reviews/2026-12-25-employee-home-fe-security.md`, `docs/qa/2026-12-25-employee-home.md`, `docs/prd/README.md` | `frontend-security-review`, `frontend-verify` | `frontend-verify` on the final commit; browser at 360, 390, and 430 px and 200 percent text on the real API | T2 |

## Risks

- The branch starts from `feature/attendance-mobile-redesign`, because Beranda uses its look and its shift bar. That branch merges first.
- Employees who know Jadwal as the first page must find it in the second item. A saved link to `/me/schedule` still works.

## Execution Context

- Plan approved: user, 2026-12-25 (start bundle, flow §5)
- Execution mode: 1 (full execution)
- Transport: inline
- Orchestrator: none
- Doc author: claude:opus-5.6
- Doc reviewer: codex:gpt-6.1-sol, effort high (one combined DESIGN and PLAN review)
- Main executor: claude:opus-5.6 (this session, chosen by the user)
- Parallel executors: none
- Code reviewer: codex:gpt-6.1-sol, effort high
- Review cap: 2 in total (Standard)
- Finish: stop before push
- GitHub tracking: no
- Team mode: solo
- Positions: solo (this developer holds every position)
- QA report: `docs/qa/2026-12-25-employee-home.md`
- Contract SHA: n/a
- Base commit: `a21bc4c7` (HEAD of `feature/attendance-mobile-redesign`)

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Lessons: none yet
