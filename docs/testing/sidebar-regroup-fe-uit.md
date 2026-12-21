# Sidebar regroup by workflow — UI verification matrix

Scope: the application sidebar (`apps/web/src/components/layout/sidebar.config.ts`) for every
signed-in user. Plan: `docs/plans/2026-10-26-sidebar-regroup.md` (DS-L06 in `docs/DESIGN.md`).
The change moves menus between groups only. URLs, route guards, and backend permissions stay the
same, and no record is written.

Browser verification: run on 2026-10-27 in the in-app browser. Web from the plan's worktree on
`localhost:3101` with `VITE_API_URL=http://localhost:3000`; API on `:3000`. Account: the Developer
(System) session that was already signed in (super-admin). Viewports: 1024x1150 (`lg`) and
375x812. The limited-permission cases did not run in the browser, because they need a sign-out of
the existing session; the Vitest cases cover them. Evidence: the plan ledger rows
`verify | browser` and `verify | dev env probe`. Screenshots stayed in the session and are not
committed.

Recheck on 2026-10-27 after plan N7 (own-account pages moved to the profile menu): signed in with the
seeded test account `kepala-purchasing@flamboyan.local` on the same servers, viewport 1024x760. Evidence: the
plan ledger row `verify | N7 browser`.

Recheck on 2026-10-27 after plan N8 (Channel back in Inventory › Issuance): Developer (System) session on the same
servers, viewport 1024x2700. The session bypasses every key, so it rechecks only the super-admin cases SBR-01 and SBR-02
(lesson L054). Evidence: the plan ledger row `verify | N8 browser`.

## Cases

| ID | Precondition and action | Observable expectation | Status |
| --- | --- | --- | --- |
| SBR-01 | Super-admin, desktop `lg`, any page | Dashboard without a label, then the groups Data master, PPIC, Purchasing, QC Incoming, Inventory, Outlet and Sales, Administrasi in this order (no Personal group since N7) | Browser pass before N7, with Personal; order after N7 by test; test "orders the groups by workflow with Data master right after Dashboard" |
| SBR-02 | Super-admin; read the whole navigation | Each group holds the items of the plan's design-note table, with the same titles and children | Browser pass (navigation read in full); tests "places every menu in the group of its workflow step", "shows the full tree for a super-admin (developer) via bypass" |
| SBR-03 | FG Forecast active in Pengaturan Forecast | The Forecast RM branch is titled "Rekomendasi"; Master RM is hidden | Browser: title "Rekomendasi" seen; children not opened. Tests "hides only RM master while FG Forecast is active", "removes master but keeps recommendations when FG activates" |
| SBR-04 | Desktop; open `/purchase/draft/local` | Purchasing › Purchase Draft opens; "Local" shows the active style | Browser pass |
| SBR-05 | Mobile; open `/outlet/sales`, then the menu | Outlet and Sales › Sales opens; "Sales Outlet" is active; Safety Stock Sales and Upload Sales are not | Browser pass; test "does not mark read-only Sales/BARDAT active on separate upload routes" |
| SBR-06 | Desktop; collapse the sidebar; open the Produk Jadi (FG) icon | Icon rail; the flyout lists Stok FG, Summary Stok FG, Import Stok FG; Escape closes it | Browser pass; tests "opens nested navigation filtered by permission and closes after choosing a link", "closes the flyout with Escape and returns focus to its trigger" |
| SBR-07 | Mobile 375 px; tap "Buka menu navigasi" | The Sheet shows the same groups and items as desktop | Browser pass |
| SBR-08 | Any user | No item sits more than one branch below a group label | Test "nests at most one branch level below a group label" |
| SBR-09 | User with no permission | Only Dashboard and Data master (Kurs Valuta); own-account pages are in the profile menu | Test "hides every gated section for a user with no permissions (staff)"; browser not run |
| SBR-10 | User with `inventory:fg-stock:read` only | Inventory › Produk Jadi (FG) with Stok FG and Summary Stok FG; no Daftar Produk, no Import Stok FG | Test "shows FG stock monitoring but not master list for an inventory:fg-stock:read-only user"; browser not run |
| SBR-11 | User with `inventory:fg-stock:write` only | No Inventory group, as before the regroup | Test "keeps the FG branch predicate: an inventory:fg-stock:write-only user sees no Inventory group"; browser not run |
| SBR-12 | User with `master:unit:read` only | Satuan UOM shows in Data master (security review F1, accepted) | Test "shows Satuan UOM in Data master for a holder of master:unit:read alone"; browser not run |
| SBR-13 | User with `purchase:po:local:read` and `supplier:read` | Purchasing shows Purchase Draft and Purchase Order with the Local child only | Test "shows only the local Draft child and no standalone candidate group"; browser not run |
| SBR-14 | User with `outlet:sales:upload` only | Outlet and Sales › Sales › Upload Sales only; no Daftar Outlet | Tests "places upload pages in Outlet and Sales without requiring outlet:read", "keeps Daftar Outlet and the upload children independently gated"; browser not run |
| SBR-15 | Desktop; collapsed rail | Every top-level item has its own icon | Resolved by the icon commit `7acd22ee` (plan N6); test "gives every top-level item its own icon for the collapsed rail"; browser pass in the icon session (32 buttons, 32 icons) |
| SBR-16 | Any signed-in user; open the profile menu in the sidebar footer, then the topbar avatar menu | Both list Profil Saya (`/me`) and Daftar Alamat (`/me/address`), then Keluar Sistem; Pengaturan (`/settings`) shows only with a system management key | Browser pass (Kepala Purchasing: both menus without Pengaturan; Daftar Alamat opens `/me/address`, API 200); tests "links every signed-in user to Profil Saya and Daftar Alamat", "adds Pengaturan for a holder of a system management key" |
| SBR-17 | Any user | The sidebar has no Personal group and no `/me` link | Browser pass (Kepala Purchasing); test "keeps own-account pages out of the sidebar; the profile menu holds them" |
| SBR-18 | User with `inventory:issuance-channel:manage` only | Inventory › Issuance shows Channel only; Data master has no Channel (plan N8) | Tests "shows Channel Issuance child only with channel-manage permission", "keeps Channel inside Inventory › Issuance with the gate of main"; browser not run for this permission set. Separate super-admin check: the Developer session shows Issuance › Finished Good, Raw Material, Channel and no Channel in Data master (ledger `verify | N8 browser`) |

## Runtime browser flow when authorized

Use a running API and the web dev server of the branch under test. Set `VITE_API_URL` to the API
origin and serve the web on a port listed in the API `CORS_ORIGINS` (lesson L053). Reuse an
existing sign-in. For SBR-09 to SBR-14, sign in with a seeded test account of that permission set,
only after the user agrees to sign out the current session. Navigation is read-only: do not create
accounts, change roles or permissions, or write data to get fixtures.
