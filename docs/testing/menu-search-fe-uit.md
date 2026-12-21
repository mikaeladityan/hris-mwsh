# Menu search frontend verification

Feature: [Navigation and menu search](../modules/navigation.md).
Plan: [2026-11-04 menu search](../plans/2026-11-04-menu-search.md).
Status: frontend gate, UI tests, build, and scoped Developer browser checks passed. Review outcomes are recorded in the plan ledger.

## Automated evidence

Tests ran in the isolated menu-search worktree with Bun 1.3.14 as the script launcher.
Vitest used installed Node 22.19.0 through a command-local PATH, with `CI=1`.
Tests mock feature query and router boundaries, while dialog and command primitives remain real.
They do not establish browser layout or authenticated destination loading.

| Check | Observed result | Evidence |
|---|---|---|
| T1 layout logic and master-unit RBAC | 188 passed | `/tmp/menu-search/t1-logic-green.log` |
| T1 existing navigation UI | 24 passed | `/tmp/menu-search/t1-ui.log` |
| T2 layout logic, including matching | 200 passed | `/tmp/menu-search/t2-green.log` |
| T3 search interactions | 10 passed | `/tmp/menu-search/t3-green.log` |
| T4 keyboard helper | 5 passed | `/tmp/menu-search/t4-keyboard-green.log` |
| T4 complete layout UI suite | 47 passed | `/tmp/menu-search/t4-ui-green.log` |
| T4 TypeScript check | Exit 0 | `/tmp/menu-search/t4-types.log` |
| Frontend security review and scan | PASS; no findings | [Security evidence](../reviews/2026-11-04-menu-search-fe-security.md) |
| Placeholder adjustment: search and topbar UI | 23 passed | `/tmp/menu-search/trigger-ui.log` |
| Placeholder adjustment: architecture and palette | 10 passed | `/tmp/menu-search/trigger-arch.log` |

The plan ledger records the earlier RED runs and the pre-change baseline.
Temporary logs are local evidence; test sources and this report are committed.

## Acceptance matrix

| Acceptance | Automated coverage | Browser check |
|---|---|---|
| AC1: complete visible catalog | Catalog, hook, and search component tests | Compare open search with sidebar and account links. |
| AC2: visibility parity | Existing permission tests; hook defaults, bypasses, and settings updates | Use restricted and system accounts. |
| AC3: matching and aliases | Prefix, case, separators, parent words, and alias tests | Enter `stok`, `pembelian import`, and `forecast rm`. |
| AC4: context and duplicate targets | Settings alias merge and five RM target tests | Inspect repeated Fragrance and Import labels. |
| AC5: destination behavior | Adapter and component tests for purchase, RM, and recipe targets | Open destinations and inspect actual URL context. |
| AC6: keyboard and focus | Click, arrows, Enter, Escape, current-page selection, and shortcut tests | Inspect focus trap and focus ring visibility. |
| AC7: safe local exploration | Revocation, text-only matching, no anchors, and no navigation/preload assertions | Inspect network traffic while typing and hovering. |
| AC8: responsive layout | No automated layout claim | Inspect the sidebar trigger, scrolling, wrapping, and viewport overflow. |
| AC9: lifecycle and existing shortcuts | Query reset, listener cleanup, modal/editing guards, and Ctrl+B tests | Repeat opening across sidebar states. |

## Browser checklist

The user authorized desktop and 390px browser checks on 2026-11-05.
The first attempt stopped at login; a later run inspected the feature with an existing authenticated Developer session.
The offline plan viewer does not count as application visual evidence.

### Attempt on 2026-11-05

- Frontend: feature worktree at `http://localhost:3002`; API: unchanged main checkout at `http://localhost:3000`.
- Database: existing local development database `erp_v1`; no seed or migration ran.
- Route observed: `/login?next=%2F`; authenticated state was not confirmed.
- Account source: existing Developer seed definition; no credentials, tokens, or cookies are included in evidence.
- Initial empty `VITE_API_URL` produced a login 406; setup switched to the documented direct API origin (L053).
- A desktop viewport request did not complete; subsequent tab, inventory, and native Chrome checks also stopped responding.
- The requested viewport dimensions were not confirmed; no desktop or mobile screenshot was captured.
- Console evidence showed an extension-related hydration attribute mismatch on the login page, before feature rendering.
- Owned API and frontend processes were stopped; ports 3000 and 3002 were confirmed clear.
- Local setup logs: `/tmp/menu-search/browser-api.log`, `/tmp/menu-search/browser-web.log`, and `/tmp/menu-search/browser-web-direct.log`.
- Result: blocked. Resume the existing matrix after browser control reconnects.

The browser viewport override may need resetting after reconnection; its final state could not be inspected.

### Resumed check after the placeholder adjustment

Browser control recovered on 2026-11-05. The old tab was stale; a fresh tab used the same Chrome browser.
The existing session restored the Developer actor, whose visible role was **System · Developer**.
The frontend used the direct API origin from L053.
The trigger now has muted **Cari menu…** text and no visible Ctrl/Cmd+K hint.

Observed CSS viewports were 1600×802 and 390×844.
The viewport override was adjusted for existing browser zoom; browser zoom itself was unchanged.
The mobile dialog measured approximately 358×538 pixels, with 16-pixel side margins.
Its result list measured 384 pixels high and scrolled through 2923 pixels of content.
Neither viewport had horizontal page overflow.

| Case | Observed result | Screenshot under `/tmp/menu-search/browser/` |
|---|---|---|
| Desktop placeholder trigger | Muted text and search icon; no shortcut badge | `placeholder-desktop.jpg` |
| Full catalog and initial focus | 50 command options; input focused; bounded list | `search-desktop.jpg` |
| Empty query results, collapsed sidebar | Empty message visible; Enter stayed on Dashboard; Escape restored trigger focus | `empty-desktop.jpg` |
| Historical mobile topbar trigger (superseded) | Accessible icon fits beside the account control | `trigger-mobile.jpg` |
| Mobile result scrolling | End selected the last account result and scrolled the list | `search-mobile.jpg` |
| Mobile parent labels | Sales titles and context remained readable; Tab stayed inside the dialog | `labels-mobile.jpg` |

The query `pembelian import` showed Draft and Order destinations.
ArrowDown and Enter opened `/purchase/po?category=IMPORT&status=ORDERED&page=1&take=25&sort_by=created_at&sort_order=desc`.
The dialog closed and focus returned to the search trigger.
Reopening cleared the previous query.
The browser reported one extension-related hydration warning; no menu-search error was observed.

The viewport override and sidebar width were restored after verification.
Owned API and frontend processes were stopped.
No seed, migration, or business mutation ran.
Restricted-account, failed-settings, 1024px, and network-inspection cases remain browser-not-run.
The Developer bypass does not prove restricted-account visibility (L054).

| Viewport | State | Expected result | Result |
|---|---|---|---|
| 1600×802 | Expanded sidebar, all results | Search trigger and breadcrumb remain readable. | Pass |
| 1600×802 | Collapsed sidebar | One search opens; sidebar toggle remains functional. | Pass; Ctrl+B covered by automated tests |
| 1024×768 | Long labels and repeated titles | Parent context wraps without clipping. | Pending |
| 390×844 | Historical topbar and open search | Icon trigger works; dialog fits the viewport. | Pass; superseded by the sidebar placement follow-up |
| 390×844 | Long result list | Results scroll without horizontal page overflow. | Pass |
| Desktop | Empty results | Empty message appears; Enter cannot navigate. | Pass |
| Desktop and mobile | Keyboard or button close | Focus returns to the connected opener. | Pass |
| All | Loading or failed settings | Visibility follows the existing sidebar defaults. | Pending |

### Sidebar placement follow-up — 2026-11-05

The user selected the below-logo sidebar design after comparing two placement previews.
The former topbar trigger is removed. Expanded sidebars show **Cari menu…**; collapsed sidebars show an accessible search icon.
One shell search controller serves both desktop and mobile triggers.

| Viewport | Check | Observed result | Evidence |
|---|---|---|---|
| 1600×764 | Expanded sidebar | Search sits below the logo and above Dashboard. The topbar has no search control. No horizontal overflow. | `sidebar-desktop.jpg` |
| 1600×764 | Collapsed sidebar | Search remains reachable as an icon. Opening focuses the input; Escape restores the icon trigger. | `sidebar-collapsed.jpg` |
| 390×844 | Mobile drawer | The labeled search trigger appears below the logo. No horizontal overflow. | `sidebar-mobile.jpg` |
| 390×844 | Mobile search | The dialog is approximately 358 pixels wide. Input focus and result rendering work. | `sidebar-mobile-search.jpg` |
| 390×844 | Cancel search | Escape closes search and restores its trigger. The navigation drawer remains open. | DOM and focus observation |
| 390×844 | Select destination | ArrowDown and Enter selected Import Purchase Order. Both overlays closed. Category IMPORT and status ORDERED reached the destination. | URL and destination heading |
| 390×844 | Shortcut without drawer | Ctrl+K opened one search dialog and focused the input. Selecting Dashboard returned to the home page. | DOM and focus observation |

Screenshots are in `/tmp/menu-search/browser/`.
The purchase page rendered its heading and selected tabs, but its list displayed **Gagal memuat daftar PO**.
This verifies navigation only; purchase data loading did not pass and is outside this placement change.
The console showed the existing extension-injected `cz-shortcut-listen` hydration warning.
No search-specific console error was observed.
The viewport override and expanded sidebar were restored. Owned API and web servers were stopped.

Automated follow-up: three new desktop/mobile opening, cancellation, and selection cases failed before implementation.
The search and shell suites then passed all 26 cases.
The full frontend gate passed: zero convention findings, 10 architecture checks, TypeScript, and 2164 logic tests.
The full component suite passed all 1374 tests across 181 files.
The production build passed with dependency bundling warnings.
Logs: `/tmp/menu-search/sidebar-{red,green,gate,full-ui,build}.log`.

Record the route, account permissions, viewport, screenshot path, and result when browser checks run.
After a UI follow-up, reconcile summary counts and label superseded evidence before review (L077).
Use [Browser and UI Verification](browser-ui.md) for the evidence format.

## Review fixes — 2026-11-05

Repeated clicks and Enter presses reproduced duplicate navigation while the closing dialog remained mounted.
Both regression cases failed before the selection guard and passed after it.
The tests use real dialog primitives with simulated live animation styles, because jsdom lacks those browser styles.
This is automated interaction evidence, not a new browser animation check.

The shared internal URL predicate preserves the existing catalog and destination behavior.
All 26 target and catalog tests passed before and after extraction.
All 28 focused menu search and shell component tests passed.

Final verification on the fixed source:

| Check | Observed result | Log |
|---|---|---|
| Frontend gate | Zero convention findings; 10 architecture checks; TypeScript; 2164 logic tests passed | `/tmp/menu-search/review-fixes-gate.log` |
| Full component suite | 1376 tests passed across 181 files | `/tmp/menu-search/review-fixes-ui.log` |
| Production build | Passed with existing dependency bundling warnings | `/tmp/menu-search/review-fixes-build.log` |

No visual behavior changed. The sidebar placement browser evidence above remains applicable.

## Limitations

Browser assertions need a running frontend and an authenticated account with suitable permissions.
No backend or shared contract changed, so their test gates and Postman updates are not applicable.
No dependency changed, so dependency audit is not applicable to this change.
