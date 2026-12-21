# Navigation and menu search

Status: implemented and verified on `feature/menu-search`. Review outcomes and readiness are recorded in the plan ledger.
Plan: [Menu search](../plans/2026-11-04-menu-search.md).
Verification: [Menu search UIT](../testing/menu-search-fe-uit.md).

## Purpose and scope

ERP users can find an available destination without opening each sidebar group.
The sidebar search includes sidebar destinations and account destinations.
It does not search business records, execute actions, or store search history.
The feature adds no API, permission, database model, or dependency.

## User flow

1. Select **Cari menu**, or press Ctrl+K or Cmd+K.
2. Enter menu words, group words, or an alias.
3. Select a result, or use arrow keys and Enter.
4. Press Escape or select **Tutup** to close the dialog.

The empty query shows every available destination in its existing order.
Each result shows its title and parent context.
Account destinations follow sidebar groups under **Akun Saya**.
Place the search trigger below the sidebar logo, before Dashboard.
Expanded desktop and mobile sidebars show muted **Cari menu…** text without a visible Ctrl/Cmd+K hint.
The collapsed sidebar shows an accessible search icon with a tooltip.
Mobile users open the navigation drawer before selecting search.
The application shell mounts one search dialog and shortcut listener for both sidebar triggers.
Closing search keeps the mobile drawer open; selecting a destination closes both overlays.
The list scrolls within the dialog; it has no pagination or virtualization.

Opening focuses the search input and clears the previous query.
Closing restores focus to the connected original control or the clicked search trigger.
Selecting the current destination also closes the dialog.
Selections from a closing dialog are ignored while its exit animation completes.
An unmatched query shows **Menu tidak ditemukan**; Enter does nothing.

The opening shortcut ignores text editing, composition, repeated key events, and another open modal.
Inside the open search, Ctrl+K and Cmd+K retain input focus and prevent the browser shortcut.
Ctrl+B retains its existing sidebar behavior and editing protection.

## Visibility

`useNavigation` applies the existing sidebar permission and settings rules.
The catalog includes only permitted descendants of permitted ancestors.
An `allOf` constraint requires every listed permission.
System accounts, the wildcard permission, and the developer role keep their existing bypass behavior.

Missing forecast settings use the existing active-FG default.
Active FG forecasting hides **Master RM** and renames its parent to **Rekomendasi**.
The explicit `forecast rm` alias remains available after this rename.
The approval inbox hides only when approval is disabled and the pending count is successfully zero.
A missing or failed pending count keeps the permitted inbox visible.

Account metadata supplies **Profil Saya**, **Daftar Alamat**, and permitted **Pengaturan** links.
Existing account dropdown placement remains unchanged.
The `/settings` search result uses **Struktur Organisasi** and also matches **Pengaturan**.

These visibility rules provide navigation UX only.
Existing destination guards and backend permissions remain the authorization boundary.

## Matching and destinations

Matching ignores case and treats whitespace and punctuation as word separators.
Every query word must match a word prefix across the title, parent labels, or inherited aliases.
For example, `pembelian import` finds the Import purchase destinations.
The alias `po` does not match the middle of `import`.
Matching preserves source order; it has no relevance ranking or typo correction.

Catalog identity includes the URL and RM planning group.
Thus **FFO**, **FP Import**, **FP Local**, **Kertas Tester**, and **Master RM** remain separate destinations.
Ordinary duplicate targets merge their searchable labels into the first result.

The shared destination adapter preserves existing purchase redirect URLs.
It uses existing helpers for RM group changes and recipe horizon handoff.
RM navigation resets the page and preserves valid context according to the current domain helper.
Recipe navigation preserves valid horizons from Forecast and Forecast Others.

Only selection invokes router navigation.
Results are command items, without anchors or router links.
Opening, typing, hovering, and arrow movement do not preload destination routes.
Existing settings observers stay mounted while search is closed.
Normal page loading continues after selection.

## Maintenance

| Source | Responsibility |
|---|---|
| `apps/web/src/components/layout/sidebar.config.ts` | Sidebar groups, targets, permissions, and aliases |
| `apps/web/src/components/layout/account-menu.config.ts` | Account targets shared by dropdowns and search |
| `apps/web/src/components/layout/use.navigation.ts` | Shared permission and settings composition |
| `apps/web/src/components/layout/navigation-search.ts` | Catalog identity, flattening, and matching |
| `apps/web/src/components/layout/navigation-target.ts` | Destination context shared with sidebar links |
| `apps/web/src/components/layout/menu-search.tsx` | Dialog, selection, focus, and shortcut behavior |

Add a destination to its existing navigation configuration.
Add `keywords` to the destination, parent, or group when a useful alias differs from the visible label.
Child destinations inherit parent and group aliases.
Keep aliases near their source menu; do not create a separate URL list.
Update catalog tests when adding aliases or changing destination identity.
Preserve permission tests when changing visibility metadata.

## SOP decisions

| Rule | Choice |
|---|---|
| FA03, FA06 | Reuse shell configuration and existing query hooks; add no feature service imports. |
| FS01 | Share visibility rules; leave backend authorization unchanged. |
| FS03, FS04 | Treat query text as text; select targets only from the visible catalog. |
| FD04, FT05 | Keep transient search state local; use event handlers to reset it. |
| FU01, FU05 | Compose existing Dialog, Command, Button, and Kbd primitives. |
| FQ02, FQ06 | Test interaction risks with real primitives; require separate browser evidence for layout. |

## Abuse cases

| Case | Expected result | Rule | Test |
|---|---|---|---|
| Search for a restricted menu | No result appears. | FS01 | `use.navigation.test.tsx`, `navigation-search.test.ts` |
| Revoke permission while search is open | The result disappears; Enter cannot select its stale value. | FS01 | `menu-search.test.tsx` |
| Enter markup or an external URL | Text matching cannot create a target or execute HTML. | FS03, FS04 | `navigation-search.test.ts`, `navigation-target.test.ts` |
| Hover or browse results | No navigation or intent preloading occurs. | FA06 | `menu-search.test.tsx` |

No new resource scope or write action exists.
See the UIT document for acceptance coverage and pending visual checks.
