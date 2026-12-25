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
| `/me/privacy-notice` (`useMePrivacyNotice`) tells if the banner shows; the install card must hide then | `employee-notice-banner.tsx`, `install-card.tsx` prop `blocked`. Today Jadwal does not pass it (AC154) |
| A feature folder without a spec tag fails the strict parity check | `scripts/parity/module-parity.ts`; T1 adds `features/home` to the allowlist |
| The signature has no page of its own. It is a card on `/me` | `features/me/components/index.tsx`. The shortcut links to an anchor |
| An installed app opens Akun today, because the manifest starts at `/me` | `apps/web/public/manifest.json` |
| The item Akun is marked current on every employee page, because `/me` is a prefix of all of them [Likely] | `bottom-nav.tsx` sets no match option; T2 proves it with a test. The item with the longest matching path wins, so `/me/address` keeps `Akun` |
| `attendance` imports from `features/me`, so a home page inside `features/me` makes a cycle (FA03) | `punch-route.server.ts`. The page goes to `features/home` |

Decisions of the user, 2026-12-25: content as the mockup; landing on Beranda; the action opens `/me/attendance`; this session builds.
Coverage: BR26, BR27, BR29, BR63, BR64, BR65; AC50, AC60, AC61, AC151 to AC155 and AC157 to AC167 (AC156 is not in this change); announcement BR20, BR29, AC54, AC57, AC58.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | fe | FE | Page Beranda, route | `apps/web/src/features/home/home.logic.ts`, `apps/web/src/features/home/components/*`, `apps/web/src/app/(employee)/me/home.tsx`, `apps/web/src/routeTree.gen.ts`, `apps/web/src/features/me/announcement/components/required-card.tsx` (look only), `apps/web/src/features/me/signature/components/signature-card.tsx` (`id="tanda-tangan"`), `scripts/parity/allowlist.ts`, `apps/web/src/test/home/*` | `frontend-design`, `frontend-ui`, `frontend-route`, `frontend-testing` | FA01, FA03, FU02, FU04, FU05, FS11 | `bun run --cwd apps/web test:logic src/test/home` and `test:ui src/test/home src/test/me/announcement src/test/me/signature` (fail first; AC157 to AC159, links and redirect of AC160, AC154 on Beranda); `bun scripts/check-parity.ts --strict`; `bun run --cwd apps/web typecheck` | – |
| T2 | fe | FE | Landing, navigation, manifest, move of the two cards | `apps/web/src/features/auth/auth.landing.ts`, `apps/web/src/components/employee-shell/{bottom-nav,install-card,card-slot}.tsx`, `apps/web/src/components/employee-shell/bottom-nav.logic.ts`, `apps/web/src/components/layout/account-menu.config.ts`, `apps/web/public/manifest.json`, `apps/web/src/features/schedule/components/my-schedule-page.tsx`, tests in `apps/web/src/test/{auth,employee-shell,layout,schedule,attendance,me}` | `frontend-design`, `frontend-ui`, `frontend-auth`, `frontend-route`, `frontend-testing` | FS01, FS04, FU03, FU05 | `bun run --cwd apps/web test:logic src/test/auth src/test/employee-shell src/test/layout src/test/schedule src/test/attendance`; `test:ui src/test/employee-shell src/test/layout src/test/schedule src/test/me` (fail first; AC50, AC60, AC151 to AC155, the current item of AC160); `bun run --cwd apps/web typecheck` | T1 |
| T3 | fe | FE | self-review | `docs/reviews/2026-12-25-employee-home-fe-security.md` | `frontend-security-review` | FS01 to FS12 | Affected tests; `bun run --cwd apps/web typecheck`; the evidence file; ledger row `self-review FE` | T2 |
| T4 | docs | ARC | records | `docs/modules/schedule/{README,ui}.md` | `module-documentation` | – | The links resolve; BR64 and Beranda have the status `implemented`; committed before the CODE review | T3 |
| T5 | qa | QA | black box, white box | `docs/qa/2026-12-25-employee-home.md` | `module-documentation` | – | One case for each AC and one row for each BR of the Coverage line | T4 |
| T6 | qa | QA | self-review | – | none (QA checklist: `docs/qa/README.md`) | – | Ledger row `self-review QA` | T5 |
| T7 | fe | FE | Page head of the shell | `apps/web/src/components/employee-shell/{employee-shell,top-bar,bell,bottom-nav.logic,back-link}`, `apps/web/src/app/(employee)/route.tsx`, `apps/web/src/features/home/components/home-page.tsx`, tests in `apps/web/src/test/{employee-shell,home}` | `frontend-design`, `frontend-ui`, `frontend-testing` | FU03, FU05 | `test:logic` and `test:ui` of `src/test/employee-shell src/test/home` (fail first; AC161) | T6 |
| T8 | fe | FE | Akun as a menu, three pages | `apps/web/src/features/me/components/*`, `apps/web/src/features/me/{address,change-password,sessions,signature}/components/*`, `apps/web/src/components/employee-shell/{menu-row,install-app-item}.tsx`, `apps/web/src/app/(employee)/me/{index,profile,signature,devices}.tsx`, `apps/web/src/routeTree.gen.ts`, `apps/web/src/features/home/components/home-shortcuts.tsx`, tests in `apps/web/src/test/{me,home,employee-shell}` | `frontend-design`, `frontend-ui`, `frontend-route`, `frontend-testing` | FA01, FA03, FA08, FU01, FU05, FS01 | `test:ui src/test/me src/test/home src/test/employee-shell`; `typecheck` (fail first; AC162, AC163) | T7 |
| T9 | qa | QA | security evidence, full verify, browser rows | `docs/reviews/2026-12-25-employee-home-fe-security.md`, `docs/qa/2026-12-25-employee-home.md` | `frontend-security-review`, `frontend-verify` | – | The full gate on the final commit; the browser at 360, 390, and 430 px and 200 percent text | T8 |
| T10 | fe | FE | One profile form, controls of the employee app | `apps/web/src/features/me/{employee-profile.schema.ts,components/employee-profile-form.tsx,components/account-pages.tsx}`, `apps/web/src/features/me/{address,change-password}/components/*`, `apps/web/src/components/employee-shell/employee-shell.tsx`, `apps/web/src/styles.css`, `docs/modules/attendance/DESIGN.md`, tests in `apps/web/src/test/me` | `frontend-design`, `frontend-ui`, `frontend-forms`, `frontend-testing` | FF02, FU01, FU02, FU05 | `test:ui src/test/me src/test/employee-shell`; the browser (AC164) | T8 |
| T11 | fe | FE | Look of Jadwal and Pengumuman, all periods of a split day | `apps/web/src/features/schedule/{my-schedule.format.ts,components/my-schedule-page.tsx}`, `apps/web/src/features/me/announcement/components/{own-announcement-list,own-announcement-detail,acknowledge-button}.tsx`, tests in `apps/web/src/test/{schedule,me/announcement}` | `frontend-design`, `frontend-ui`, `frontend-testing` | FU02, FU04, FU05 | `test:ui` and `test:logic` of `src/test/schedule src/test/me` (fail first; AC165, announcement AC57); the browser | T10 |
| T12 | fe | FE | Look of Pemberitahuan and Pemberitahuan Privasi | `apps/web/src/features/me/notification/components/notification-page.tsx`, `apps/web/src/features/privacy-notice/components/employee-notice-page.tsx`, `apps/web/src/features/me/announcement/components/acknowledge-button.tsx` | `frontend-design`, `frontend-ui` | FU02, FU04, FU05 | `test:ui` of `src/test/employee-shell src/test/privacy-notice`; the browser. Presentation only, so no new test | T11 |
| T13 | fe | FE | Privacy alert floats over the page, with `Tutup` | `apps/web/src/components/employee-shell/employee-shell.tsx`, `apps/web/src/features/privacy-notice/components/employee-notice-banner.tsx`, tests in `apps/web/src/test/{employee-shell,privacy-notice}` | `frontend-design`, `frontend-ui`, `frontend-testing` | FU04, FU05, FS01 | `test:ui` of `src/test/employee-shell src/test/privacy-notice` (fail first; AC166); the browser | T12 |
| T14 | fe | FE | Home card "Pengumuman" with a placeholder | `apps/web/src/features/me/announcement/components/required-card.tsx`, tests in `apps/web/src/test/{me/announcement,home}` | `frontend-design`, `frontend-ui`, `frontend-testing` | FU04 | `test:ui` of `src/test/me src/test/home` (fail first; announcement AC58); the browser | T13 |
| T15 | fe | FE | Motion base of the employee app: tokens, reduced motion, sheets and dialogs, press feedback | `apps/web/src/styles.css`, `apps/web/src/features/home/components/home-shortcuts.tsx`, `apps/web/src/features/attendance/components/history/history-view.tsx`, `docs/modules/attendance/DESIGN.md` (Motion) | `frontend-design`, `frontend-ui` | FU02, FU05 | the browser: running animations in the shell, none in the backoffice, none with reduced motion | T14; approval |
| T16 | fe | FE | Motion of the punch flow and of the recorded punch | `apps/web/src/features/attendance/components/{punch-flow/punch-flow.tsx,punch-flow/punch-steps.tsx,today/attendance-today-page.tsx,today/today-header.tsx,today/today-times.tsx,shift-bar.tsx}` | `frontend-design`, `frontend-ui`, `frontend-testing` | FU05, FS12 | `test:ui` of `src/test/attendance` (fail first: the bar fills after a punch, and not on a page load); the browser: a full punch | T15 |
| T17 | fe | FE | Privacy alert enters and leaves | `apps/web/src/features/privacy-notice/components/employee-notice-banner.tsx` | `frontend-ui`, `frontend-testing` | FU05 | `test:ui` of `src/test/privacy-notice` (AC166 stays green); the browser | T15 |

The user approved T15 to T17 on 2026-12-25 ("Pasang keenamnya") after the demo. CSS only, no new package, and no change to `docs/DESIGN.md` or to a backoffice screen. The demo is
`.design-board/motion/index.html` (gitignored).

T7 to T9 come from the user message of 2026-12-25 after the draft PR: a transparent head as in the mockup, and Akun as in the mockup.
T10 comes from the next user message of that day: the username in the profile form, one style for buttons and fields, and the rules in the design file.
T11 is the choice "Rapikan Jadwal" of the user on that day: the cards of Jadwal and Pengumuman follow the mockups `6-jadwal` and `7-pengumuman`.
T12 is the next choice, "Rapikan sisanya": the last two employee pages with the old look.
T13 and T14 come from two user messages of that day: an alert must not change the shape of the page, and the announcement card always shows.

The CODE review and `frontend-verify` follow T4. The browser check of T5 runs at 360, 390, and
430 px and with 200 percent text on the real API. It covers the bottom navigation and the scroll to the signature card.
The QA report covers the scope line below. Solo mode has no hand-off rows.

## Ownership

One track, one executor. T1 is the only writer of `scripts/parity/allowlist.ts`. T5 is the only writer of the QA report.
`docs/prd/README.md` has no row for a page of the shell, so it does not change.

## Risks

- The branch starts from `feature/attendance-mobile-redesign`, because Beranda uses its look and its shift bar. That branch merges first.
- Employees who know Jadwal as the first page must find it in the second item. A saved link to `/me/schedule` still works.

## Execution Context

- Plan approved: user, 2026-12-25. The user approved the plan before the doc review, and chose that review in the same answer
- Plan delta T7 to T14: ordered by the user, 2026-12-25, with the approved mockup as the target. No separate Plan stop
- Execution mode: 1 (full execution)
- Transport: inline
- Orchestrator: none
- Doc author: claude:opus-5.6
- Doc reviewer: agy:gemini-4-neon-high (one combined DESIGN and PLAN review). The user chose codex:gpt-6.1-sol first; its quota is empty until 2026-12-27
- Main executor: claude:opus-5.6 (this session, chosen by the user)
- Parallel executors: none
- Code reviewer: agy:gemini-4-neon-high (same reason)
- Review cap: 2 in total (Standard)
- Finish: draft PR #129 (user, 2026-12-25). No merge
- GitHub tracking: no
- Team mode: solo
- Positions: solo (this developer holds every position)
- QA report: `docs/qa/2026-12-25-employee-home.md`. Scope: the Coverage line of this plan
- Contract SHA: n/a
- Fork SHA: n/a (no track worktree)
- Base commit: `a21bc4c7` (HEAD of `feature/attendance-mobile-redesign`)

## Record

Lessons: L611, L612. T15 to T17: no new lesson (L076 already covers the closing panel). T11: no new lesson (the Elements map test caught the new `ui.md` rows as it should)

Verification of the CODE review fixes of the motion commits (pr129d-r1): CI only (user decision 2026-12-23, temporary deviation). Targeted checks ran: `test:ui` of the two changed suites, `typecheck:heap`, `check:conventions`, `check:arch`, and `verify-greps`. Executor: claude:claude-sonnet-5-5. Code and doc reviewer: cli codex gpt-6.2-astra, effort high, run by the orchestrator.

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| review DESIGN+PLAN r1 | – | codex:gpt-6.1-sol | `d8f5d9ce` | `codex exec -s read-only` | 1 | No review: usage limit until 2026-12-27 |
| review DESIGN+PLAN r1 | – | agy:gemini-4-neon-high | `d8f5d9ce` | `agy --mode plan --sandbox` | 0 | REVISE, 11 findings. `docs/reviews/2026-12-25-employee-home-design-r1.md` |
| review DESIGN+PLAN r2 | – | agy:gemini-4-neon-high | `587552e1` | `agy --mode plan --sandbox` | 0 | REVISE at the cap: F12, F13 medium, F14, F15 low, all about plan rows and one doc line. All fixed; no third round. `docs/reviews/2026-12-25-employee-home-design-r2.md` |
| build | T1 | claude:opus-5.6 | `1df123be` → `2d6945a3` | `test:logic src/test/home`; `test:ui src/test/home src/test/me/announcement src/test/me/signature`; `typecheck`; `check-parity --strict`; `build` | 0 | RED: both suites failed on the missing modules. GREEN: 7 and 118 tests. The arcs moved to `fingerprint-arcs.tsx` and the notice rule to `notice-pending.ts` (second use) |
| build | T2 | claude:opus-5.6 | `2d6945a3` → `69b1cc73` | `test:logic` and `test:ui` of auth, employee-shell, layout, schedule, attendance, me, home; `typecheck` | 0 | RED: 6 and 13 failures; Akun was current on each page. GREEN: 949 and 340 tests |
| build | T1, T2 | claude:opus-5.6 | `69b1cc73` → `688094d7` | browser at 360, 390, 430 px and 200% text; `test:ui` | 0 | Fixed: panel margin below the install card, touch height of the install card, menu pill and hours at large text. 114 tests |
| self-review FE | T3 | claude:opus-5.6 | `688094d7` → this commit | diff read against ui.md, DESIGN.md, and the plan | 0 | `docs/DESIGN.md` unchanged. Security PASS: `docs/reviews/2026-12-25-employee-home-fe-security.md`. The announcement heading takes two lines at 360 px with a badge |
| docs | T4 | claude:opus-5.6 | this commit | `bun run check:workflow` | 0 | BR64 is `implemented` |
| review CODE r1 | – | agy:gemini-4-neon-high | `454b85de` | `agy --mode plan --sandbox`, four slices | 0 | REVISE: 1 high, 3 medium, 6 low (one finding came twice). All accepted. `docs/reviews/2026-12-25-employee-home-code-branch-r1.md` |
| fix CODE r1 | T1, T2 | claude:opus-5.6 | `454b85de` → this commit | `test:logic src/test/home`; `test:ui` of home, signature, announcement, employee-shell; `typecheck` | 0 | RED: 2 failures. GREEN: 7 and 129 tests |
| review CODE r2 | – | agy:gemini-4-neon-high | `57150079` | `agy --mode plan --sandbox` | 0 | APPROVED, no finding. `docs/reviews/2026-12-25-employee-home-code-branch-r2.md` |
| verify | – | claude:opus-5.6 | `57150079` | `gate`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; `check:security` | 0 | 22 arch, 2852 logic, and 2281 UI tests. Security PASS |
| QA | T5 | claude:opus-5.6 | `57150079` → this commit | browser harness on the real API | 0 | 37 assertions PASS. `docs/qa/2026-12-25-employee-home.md` |
| self-review QA | T6 | claude:opus-5.6 | this commit | report read against the Coverage line | 0 | Each AC has a case. AC156 is not in this change. The black box sign-off is with the user |
| build | T7 | claude:opus-5.6 | `71104e4a` → `9d63bc86` | `test:logic` and `test:ui` of employee-shell, home; browser | 0 | RED: 6 failures. GREEN. The announcement badge wraps at 200% text |
| build | T8 | claude:opus-5.6 | `9d63bc86` → `a0b1bd34` | `test:ui` of me, home, employee-shell, layout, privacy-notice; browser | 0 | A shell test in `privacy-notice` was red in the full suite only: its router mock missed `useRouter` (L611) |
| build | T10 | claude:opus-5.6 | `a0b1bd34` → `7a7d9355` | `test:ui src/test/me src/test/employee-shell`; `typecheck`; browser | 0 | 276 tests. `/account` is equal pixel by pixel |
| review CODE | T7, T8, T10 | – | – | – | – | Not run: deferred by the user, 2026-12-25 |
| verify, QA | T9 | claude:opus-5.6 | `7a7d9355` → this commit | `check`; `test:logic`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; browser | 0 | 22 arch, 2853 logic, and 2308 UI tests. Security PASS (addendum). BB26 to BB31 PASS |
| build, QA | T11 | claude:opus-5.6 | `b1269aad` → `ba4f4df6` | `check`; `test:logic`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; browser | 0 | RED: 8 UI and 3 logic failures. GREEN: 2856 logic and 2314 UI tests. BB32 to BB35 PASS. The CODE review is still deferred |
| build, QA | T12 | claude:opus-5.6 | `7b1a9948` → `5a06a77e` | `check`; `test:logic`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; browser | 0 | 2856 logic and 2314 UI tests. BB36 to BB38 PASS; the first run of BB37 failed on test data, no lesson. The CODE review is still deferred |
| build, QA | T13, T14 | claude:opus-5.6 | `c01eace1` → `74d18c13` | `check`; `test:logic`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; browser | 0 | RED: 4 and 3 UI failures. GREEN: 2856 logic and 2317 UI tests. UI shard 1 failed once under host load and passed alone (L534), no new lesson. BB39 to BB43 PASS. The CODE review is still deferred |
| build, QA | T15, T16, T17 | claude:opus-5.6 | `e7326771` → `3cb80bf2` | `check`; `test:logic`; `test:ui`; `build`; `check-parity --strict`; `check:bun`; `verify-greps`; browser | 0 | RED: 3 UI failures and 1 missing module. GREEN: 2858 logic and 2323 UI tests. The self-review found that a closing panel took a second tap; fixed before the commit (L076). BB44 to BB50 PASS. The CODE review is still deferred |
| fix CODE r1 | T15, T16, T17 | claude:claude-sonnet-5-5 | `34f89e60` → `82b176e5` | `test:ui src/test/attendance/attendance-today-page.test.tsx` | 0 | pr129d-r1-s0-F1 (medium): the page returns focus to the action button, or to the page heading when the button is off. 45 tests; CI only for the rest (user decision 2026-12-23) |
| fix CODE r1 | T15, T16, T17 | claude:claude-sonnet-5-5 | `82b176e5` → `79647b9f` | `test:ui src/test/privacy-notice/employee-notice-banner.test.tsx`; `typecheck:heap`; `check:conventions`; `check:arch`; `verify-greps` | 0 | pr129d-r1-s1-F1 (`animationcancel`), s1-F2 (close the pressed version), s2-F1 (`animationName` in the test). 13 tests; 22 arch tests; 0 grep hits |
| fix CODE r2 | T15, T16, T17 | claude:claude-sonnet-5-5 | `b402498b` → this commit | `test:ui src/test/privacy-notice/employee-notice-banner.test.tsx`; `typecheck:heap`; `check:conventions`; `check:arch`; `verify-greps` | 0 | pr129d-r2-s0-F1 (low): the banner finishes only on `shell-alert-out`, so a cancelled entry animation keeps it. 14 tests; 22 arch tests; 0 grep hits |
