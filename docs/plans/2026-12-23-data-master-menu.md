# Plan: Data Master menu

Date: 2026-12-23 · Branch: `feature/data-master-menu` (flow §2.0) · Tier: Standard
Modules: [settings](../modules/settings/README.md), [organization](../modules/organization/ui.md) (one screen), `rbac` (two texts)

## Change brief

- Data Master leaves the Pengaturan tabs and becomes a sidebar entry with three submenus (settings BR38–BR40).
- Each submenu opens a page whose tabs are the lists of its group. The select "Daftar" is removed.
- Jenis Kontrak gets its first link: it is a tab of Kontrak & Status.
- Design: [ui.md](../modules/settings/ui.md) → Sidebar entry "Data Master", List `/master-data/$list`; [organization ui.md](../modules/organization/ui.md) → Data Master `Jenis Kontrak`.
- Findings: [settings README](../modules/settings/README.md) → Delta: Data Master menu. Text search was used; the `codegraph` CLI is not installed here.
- Standard, not Full: one frontend track, no contract, API, or permission key change. The `organization` and `rbac` edits only follow the move.
- Non-goals: new lists or fields, a redirect of the old paths, a new visual style, an API change.

## Per position

| Position | Holder | Tasks | Done when | Hand-off to |
|---|---|---|---|---|
| SA | solo | Discovery (done, `65560ce`) | Ready stop passed 2026-12-23 | ARC |
| ARC | solo | T1, T7, T8 | Plan approved; records done | FE; after T8: QA |
| BE | n/a | – | – | – |
| FE | solo | T2–T6 | Tasks in the ledger; web suites green | ARC |
| QA | solo | T9–T12 | CODE review `APPROVED`; no QA report (skipped by the user) | User (end stop) |

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | docs | ARC | docs | `docs/plans/2026-12-23-data-master-menu.md` | `feature-plan` | flow §5 | Approval commit exists before T2 | – |
| T2 | fe | FE | route | new `apps/web/src/app/(application)/master-data/$list.tsx` and `contract-types.tsx`; delete `apps/web/src/app/(application)/system-settings/master-data/`; `apps/web/src/routeTree.gen.ts`; `apps/web/src/features/settings/settings-access.ts`; `scripts/parity/allowlist.ts`; tests `system-settings/routes.test.ts`, `settings/settings-shell.test.tsx`, `employee/routes.test.ts`. See N1 | `frontend-route`, `frontend-auth` | FA01, FS01, FD04, L567 | `bun run --cwd apps/web test:logic src/test/system-settings src/test/employee` and `bun run --cwd apps/web test:ui src/test/settings` (fail first: AC53, AC57, AC58); `bun run --cwd apps/web typecheck:heap`; `bun scripts/check-parity.ts --strict` | T1 |
| T3 | fe | FE | ui | new `apps/web/src/features/settings/master-data/master-data.groups.ts` and `components/master-data-header.tsx`; `components/master-data-list.tsx`; `master-data/$list.tsx`; `apps/web/src/features/organization/components/contract-type-list.tsx`; new `apps/web/src/test/settings/master-data-header.test.tsx`; tests `settings/master-data-list.test.tsx`, `organization/contract-type.test.tsx`, `organization/elements.test.tsx`. See N2, N3 | `frontend-design`, `frontend-ui`, `frontend-testing` | DS-F02, DS-L05, DS-W01, FA03, FU08 | `bun run --cwd apps/web test:ui src/test/settings src/test/organization` (fails first: AC54, AC55, AC56 tab part, AC60, AC61). A parametric test of the three groups checks the tab order, the paths, the first tab, and that each of the eight lists occurs once; it replaces the test of the select. The topbar title follows the group, also on Jenis Kontrak; `bun run --cwd apps/web typecheck:heap`; visual: `/master-data/locations`, `/master-data/contract-types` | T2 |
| T4 | fe | FE | ui | `apps/web/src/components/layout/sidebar.config.ts`; `apps/web/src/features/rbac/role/components/company-access-dialog.tsx`; `apps/web/src/features/rbac/permission/permission-scopes.ts`; tests `layout/sidebar.permissions.test.ts`, `layout/use.navigation.test.tsx`, `layout/navigation-search.test.ts`, `layout/sidebar-nav.test.tsx`, `layout/sidebar.redirect-active.test.ts`, `layout/menu-search.test.tsx`, `rbac/company-access-dialog.test.tsx`, `rbac/permission-scopes.test.ts`, `rbac/permission-scope-panel.test.tsx`. See N4 | `frontend-ui`, `frontend-auth`, `frontend-testing` | DS-L06, FS01, L055 | `bun run --cwd apps/web test:logic src/test/layout src/test/rbac` and `bun run --cwd apps/web test:ui src/test/layout src/test/rbac` (fail first: AC52, AC56 submenu part, AC59 in the rendered search, with and without `master-data:manage`; label and breadcrumb of the scope); `bun run --cwd apps/web typecheck:heap`; visual: sidebar open, collapsed, and mobile | T3 |
| T5 | fe | FE | self-review | – | `frontend-security-review` | FS01 | Evidence `docs/reviews/2026-12-23-data-master-menu-fe-security.md`; each `Elements` row and matrix line checked against the component | T4 |
| T6 | fe | FE | hand-off | – | none (hand-off) | – | Ledger row; next ARC | T5 |
| T7 | docs | ARC | docs | `docs/modules/settings/README.md`, `docs/modules/settings/ui.md`, `docs/modules/organization/ui.md`: `planned` → `implemented` | `module-documentation` | – | `rg -n "2026-12-23-data-master-menu" docs/modules` shows no `planned` row | T6 |
| T8 | docs | ARC | hand-off | – | none (hand-off) | – | Records commit; next QA | T7 |
| T9 | qa | QA | black box | `docs/qa/2026-12-23-data-master-menu.md` | none (QA checklist: docs/qa/README.md) | – | One or more BB rows per AC52–AC61. PASS needs a saved assertion for each Expected clause (L379); a screenshot is only extra evidence | T8 |
| T10 | qa | QA | white box | same file | none (QA checklist: docs/qa/README.md) | – | WB rows for BR38–BR40 and AC52–AC61: `path:line`, test file, exact test title (L508); the FE security evidence exists and has no open high or medium finding | T9 |
| T11 | qa | QA | self-review | – | none (QA checklist: docs/qa/README.md) | – | Every AC and BR has a row; cell counts match the header (L517) | T10 |
| T12 | qa | QA | hand-off | – | none (hand-off) | – | `branch-finish`; push, PR into `staging` | T11 |

### Notes

- N1 (T2): `SETTINGS_ENTRY_PERMS` holds `settings:read` and `master-data:manage` (`settings-access.ts:9`) → `settings:read` only. The `master-data` tab leaves `SETTINGS_TABS` and `SettingsTabKey`. An account with only `master-data:manage` that opens `/system-settings` goes to `/`. The guards of both moved routes stay unchanged. `/master-data` has no index route, because no link opens it.
- N2 (T3): today the select reads `MASTER_DATA_LISTS` (`master-data-list.tsx:52`). `master-data.groups.ts` is the one source of the groups: key, title, and ordered tabs (path, label). The header and the sidebar both read it, so they cannot differ. `contract-types` is a tab there, not a member of `MASTER_DATA_LISTS`: the `$list` route still refuses it.
- N3 (T3): today `ContractTypeList` owns its title (`contract-type-list.tsx:30`, `:63`, `:67`), and `MasterDataList` has none. The header (title, primary action, tabs) is a component and not a layout route, because DS-F02 puts the primary action of the child beside the title. `ContractTypeList` drops its `h1`, its link to Pengaturan, and its `usePageTitle`. The tabs reuse the `Tabs` with `Link` pattern of `settings-shell.tsx`. On a narrow screen the tab row scrolls inside its own container (DS-L05). The header calls `usePageTitle` with the group title. In `MasterDataList` the header stays mounted; a new child component gets `key={list}`. It owns `useDebouncedUrlInput` (today in `master-data-list.tsx:33`), the filter row, and the table. An unmount clears the timer of the hook, so a waiting search text ends with its list (AC61), and the keyboard focus stays on the tabs. The AC61 test uses fake timers: a list change before 500 ms and after the commit, then the check of the target search after the timer.
- N4 (T4): the menu has one entry for both areas (`sidebar.config.ts:84-90`). Each submenu links to its first tab. `match` holds the other tab paths, and `keywords` holds the tab labels. No link redirects, so no `activeOn` is needed (L060). The dialog text becomes "Belum ada perusahaan. Tambahkan perusahaan di Data Master › Perusahaan & Lokasi."; the scope label and breadcrumb (`permission-scopes.ts:25`) become "Data Master" and `["Data Master"]`. `sidebar.redirect-active.test.ts:19-22` finds only static route files: it also accepts `$list.tsx` when `isMasterDataList` accepts the last segment, and still fails for a link without a route.

## Ownership

| Track | May write |
|---|---|
| `fe` | the files of T2–T4, `docs/reviews/2026-12-23-data-master-menu-fe-security.md` |
| `docs` | `docs/modules/settings/`, `docs/modules/organization/`, this plan |
| `qa` | `docs/qa/2026-12-23-data-master-menu.md` |

## Execution Context

- Plan approved: user, 2026-12-23 (start bundle; includes the round 2 fix of F2)
- Execution mode: 1 (user, 2026-12-23)
- Transport: inline
- Orchestrator: none
- Main executor: claude:claude-opus-5-6 (this session; user, 2026-12-23)
- Parallel executors: none (one track)
- Doc author: claude:claude-opus-5-6
- Doc reviewer: codex:gpt-6.3-astra, effort high
- Code reviewer: agy:gemini-4-neon-high, effort high (user, 2026-12-23). The first choice codex:gpt-6.3-astra hit its usage limit until 2026-12-27
- Review cap: 2 per stage
- Finish: push the branch and open a PR into `staging` (user, 2026-12-23)
- GitHub tracking: no
- Team mode: solo
- Positions: SA=solo; ARC=solo; BE=n/a; FE=solo; QA=solo
- QA report: n/a — skipped by the user, 2026-12-23. T9, T10, and T11 do not run
- Visual check in the browser: yes (user, 2026-12-23): read only, local API, before and after screenshots, desktop and mobile
- Base commit: `e3ad584` (`origin/staging`)
- Environment per track: `fe`: this worktree; Vitest needs no database; the visual check uses Vite on port 3011 and the running local API on port 3000

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| self-review SA | discovery | claude:claude-opus-5-6 | `65560ce` | `feature-design` step 6 part A | 0 | Every screen has a flow entry and an `Elements` table; AC52–AC59 name a screen |
| self-review ARC | plan | claude:claude-opus-5-6 | plan commit | `feature-plan` checklist | 0 | AC52–AC61 and BR38–BR40 map to T2–T4, T9, T10 |
| review-PLAN | r1 | codex:gpt-6.3-astra high (cli, read-only) | `b8fc6ad` | record `docs/reviews/2026-12-23-data-master-menu-plan-r1.md` | 0 | REVISE: 1 high, 7 medium, 4 low; all accepted and fixed |
| self-review SA | AC60, AC61 | claude:claude-opus-5-6 | `21744f5` | `feature-design` step 6 part A | 0 | Both ACs name a screen and a component test |
| review-PLAN | r2 | codex:gpt-6.3-astra high (cli, read-only) | `21744f5` | record `docs/reviews/2026-12-23-data-master-menu-plan-r2.md` | 0 | REVISE: 1 medium, 3 low; all accepted and fixed. Round 2 is the last round on Standard, so no reviewer checked the fix of F2 (medium). The user decides in the start bundle |
| baseline | fe | claude:claude-opus-5-6 | `e3ad584` code | `test:logic` (system-settings, employee, layout, rbac), `test:ui` (settings, organization, layout, rbac), `check-parity --strict` | 0 | 299 logic and 553 UI tests passed; parity 0 error |
| T2 | fe | claude:claude-opus-5-6 | on `d93b219` | `test:logic` (system-settings, employee), `test:ui` (settings), `typecheck:heap`, `check-parity --strict`, `build` (route tree) | 0 | RED first: 2 UI tests failed and 2 route files did not resolve; then 368 logic and 93 UI tests passed; parity 0 error; no lesson |
| T3 | fe | claude:claude-opus-5-6 | on `6148d25` | `test:ui` (settings, organization), `typecheck:heap`, browser on port 3011 (5 pages, desktop and mobile) | 0 | RED first: 27 tests failed; then 101 settings and 378 organization tests passed; without `key={list}` the AC61 test fails; no page overflow; no lesson |
| T4 | fe | claude:claude-opus-5-6 | on `943b54b` | `test:logic` and `test:ui` (layout, rbac), `typecheck:heap`, browser on port 3011 (sidebar open, collapsed, mobile) | 0 | RED first: 19 tests failed; then 218 logic and 93 UI tests passed (the two suites together); no lesson |
| T5 security | fe | claude:claude-opus-5-6 | `076c85d` | `frontend-security-review` | 0 | No finding; evidence `docs/reviews/2026-12-23-data-master-menu-fe-security.md`; each `Elements` row and matrix line checked |
| T6 hand-off | fe | claude:claude-opus-5-6 | `076c85d` | – | – | Solo mode; next ARC (T7) |
| T7 docs | docs | claude:claude-opus-5-6 | on `87a8c26` | `rg -n "planned .*2026-12-23-data-master-menu" docs/modules` | 1 | No row left; the PRD has no row for this menu change |
| T8 hand-off | docs | claude:claude-opus-5-6 | this commit | – | – | Solo mode; next CODE review, then QA (T9) |
| verify | fe | claude:claude-opus-5-6 | `4fda27e` | `check:conventions`, `check:arch`, `typecheck`, `test:logic`, `test:ui` (3 shards), `build`, `check-parity --strict`, `check:workflow`, `verify-greps`, `check:security` | 0 | 15 arch, 1377 logic, and 991 UI tests passed; security-quality PASS |
| browser walk | fe | claude:claude-opus-5-6 | `4fda27e` | read-only script on port 3011 | 0 | 32 of 32 assertions passed: the tabs of each group, the active submenu, AC57, AC58, AC59, AC61 without a company filter |
| review-CODE | r1 | codex:gpt-6.3-astra high (cli, read-only) | `4fda27e` | `codex exec` | 1 | Not done: usage limit of the account until 2026-12-27 21:35. No finding and no verdict |
| T9–T11 | qa | – | – | – | – | Skipped by the user, 2026-12-23: no QA report |
| review-CODE | r1, second reviewer | agy:gemini-4-neon-high high (cli, `--mode plan --sandbox`) | `ef21ef6` | record `docs/reviews/2026-12-23-data-master-menu-code-r1.md` | 0 | APPROVED: 1 low, accepted and fixed (docs only); no lesson |
| review-CODE | r2 | agy:gemini-4-neon-high high (cli, `--mode plan --sandbox`) | `e7a6688` | record `docs/reviews/2026-12-23-data-master-menu-code-r2.md` | 0 | APPROVED: no finding |
| lessons | close-out | claude:claude-opus-5-6 | – | `lessons.ts check` | 0 | none — the reviewer quota stop is already L262 |
