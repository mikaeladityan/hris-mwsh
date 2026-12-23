# Act-as — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/me/act-as/` (session, banner,
dialogs) and `apps/web/src/features/user/` (Manage User list and row actions). Routes: the
existing `apps/web/src/app/(application)/user/index.tsx`; no new route. QA report (black box per
AC): `docs/qa/<YYYY-MM-DD>-act-as.md`.

Act-as adds no screen (user decision Q16). It changes Manage User, adds two dialogs, and adds
one banner to the app shell.

## Screen flow

Entry point per actor: a system account and a grantee with `user:read` open Manage User from
the sidebar. A grantee without `user:read` opens the same menu item, in the target view (BR13).

```mermaid
flowchart LR
  sidebar(["Sidebar: Manajemen User"]) --> list["/user list"]
  list -->|"System: row menu 'Atur act-as'"| grant{{"Atur act-as dialog"}}
  grant -->|"Simpan / Cabut hak"| list
  list -->|"row menu 'Act-as'"| confirm{{"Mulai act-as confirm"}}
  confirm -->|"Mulai"| home["/ as the target, banner shown"]
  home -->|"banner 'Kembali ke akun saya'"| list
  home -->|"session ends (60 min, revoke, replaced)"| own["own session, toast"]
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/user` (`app/(application)/user/index.tsx`) | Manage User: full list, or the target view of BR13 | `user:read`, or an act-as capability (`can_start` of `GET /api/app/me/act-as`) | Atur act-as (`user:update` + system account), Act-as (grant or system account) | implemented |

Two gates change for the target view (BR13). Both are UX only; the API guards stay the authority:

- The route `beforeLoad` of `/user` passes when the user holds `user:read`, or when `can_start` is true. It loads the full list only with `user:read`; otherwise it loads the target list.
- The sidebar item "Manajemen User" (`components/layout/sidebar.config.ts`, today `perm: user:read`) shows on the same condition. The app shell reads `GET /api/app/me/act-as` once after the session bootstrap.
| App shell (`components/layout/topbar.tsx` area) | Act-as banner on every screen during act-as | any session in act-as | Kembali ke akun saya | implemented |

## Elements

### List `/user` — full view (actor holds `user:read`)

Floorplan: list report (unchanged). Two new row actions and one badge column.

```wireframe
Sidebar @sidebar | Manajemen User @primary
Search | Jabatan | Status | + Tambah User @primary
Table: Nama | Email | Jabatan | Status | Act-as (badge, System only) | ⋮ @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | existing fields, plus `can_act_as`, `has_act_as_grant` | `GET /api/app/users?search&role_id&status&page&take` | `user:read` | AC26 |
| Badge "Act-as" (column) | `has_act_as_grant` (shown only to a system account) | – | system account | AC28 |
| Row menu "Atur act-as" (non-system rows) | – | → Atur act-as dialog | `user:update` + system account | AC28 |
| Row menu "Act-as" (rows with `can_act_as`) | – | → Mulai act-as confirm | grant or system account | AC5, AC11, AC26 |

### List `/user` — target view (actor without `user:read`, `can_start` true)

Floorplan: list report, read only. The same page component renders a reduced table.

```wireframe
Sidebar @sidebar | Manajemen User @primary
Search
Table: Nama | Email | Jabatan | Divisi | ⋮ (Act-as) @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `id`, `email`, `name`, `role_name`, `division_name` | `GET /api/app/me/act-as/targets?search&page&take` | grant or system account | AC25 |
| Search | – | filter → same endpoint, `search` | grant or system account | AC25 |
| Row menu "Act-as" | – | → Mulai act-as confirm | grant or system account | AC25 |

### Dialog "Atur act-as" (system account)

Floorplan: form dialog. One field and two actions.

```wireframe
Atur act-as — <nama> @primary
Divisi (multi-select, sub-Divisi ikut) @table
Batal | Cabut hak (destructive, only when a grant exists) | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Current grant | `division_ids`, `divisions[].name` | `GET /api/app/users/:id/act-as-grant` | `user:read` + system account | AC28 |
| Divisi multi-select | visible Divisions: `id`, `name`, `parent_id` | `GET /api/app/rbac/divisions` (existing) | RBAC read keys (system passes) | AC3 |
| Simpan | `division_ids` | `PUT /api/app/users/:id/act-as-grant` | `user:update` + system account | AC1, AC3 |
| Cabut hak | – | `ConfirmDialog` → `DELETE /api/app/users/:id/act-as-grant` | `user:update` + system account | AC21 |

### Confirm "Mulai act-as"

Floorplan: `ConfirmDialog`. Body: "Anda akan bekerja sebagai <nama> sampai paling lambat
<jam>. Approval, tanda tangan, dan perubahan profil <nama> tidak dapat dilakukan."

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Mulai | target `name`, `email` | `POST /api/app/me/act-as/session` → then `GET /api/app/me` with the act-as token | grant or system account | AC5, AC11 |

### Banner (app shell, during act-as)

Floorplan: a full-width `Alert` above the page content, on every screen, not closable.

```wireframe
Anda bekerja sebagai <nama> (<email>) · berakhir <jam> | Kembali ke akun saya @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Banner text | `target.name`, `target.email`, `expires_at` | `GET /api/app/me/act-as` | any act-as session | AC20 |
| Kembali ke akun saya | – | `DELETE /api/app/me/act-as/session`, then restore the own session | any act-as session | AC23 |

## Permission matrix

Actors from `README.md` → Actors and permissions. "Grantee" holds a grant; "Admin" holds
`user:read` and `user:update` without a grant; "Staff" holds neither.

| Action | System account | Grantee with `user:read` | Grantee without `user:read` | Admin | Staff |
|---|---|---|---|---|---|
| Open `/user` full view | allow | allow | deny | allow | deny |
| Open `/user` target view | deny (gets the full view) | deny (gets the full view) | allow | deny | deny |
| See the "Act-as" badge | allow | deny | deny | deny | deny |
| Atur act-as (set or revoke a grant) | allow | deny | deny | deny | deny |
| Start act-as on an eligible row | allow | allow | allow | deny | deny |
| Kembali ke akun saya | allow | allow | allow | deny | deny |

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` (modes 2, 3) | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/user` full view | paged (unchanged) | 20 | – | unchanged | existing screen |
| `/user` target view | paged, same as the full view | 20 | – | 30 s | 2026-11-17, user (Q16: Manage User only) |

## List state in the URL (FD04)

| URL param | Control | Default |
|---|---|---|
| `search` | search input (both views) | empty |
| `role_id`, `status` | selects (full view only) | all |
| `page`, `take` | pagination, from the `/user` URL | 1, 25 (ADR 0026) |

## Forms

| Form | Fields (from `@hris/shared`) | Server errors mapped | Status |
|---|---|---|---|
| Atur act-as | `division_ids` | 409 hidden Division → field; 422 → field; 403 → toast | implemented |

## Session behavior in the web app

Note: the BFF session (ADR 0033) supersedes this section. The act-as state now lives in the Redis session (`apps/web/src/lib/session.server.ts`, `ActAsState`). The bullets below describe the earlier SPA client.

- The act-as token lives in memory only, beside the own token (no Web Storage, `frontend-auth`).
  `apiFetch` sends the act-as token while a session is active.
- Start: store the token, read `GET /api/app/me` with it, so `<Can>`, the sidebar, and route
  guards use the target's permissions (BR6). Navigate to `/`.
- Reload: after the own session bootstraps, `GET /api/app/me/act-as` shows an active session;
  `POST /api/app/me/act-as/session/resume` returns a new act-as token (user decision Q19).
- While the act-as token is in use, `apiFetch` never runs the refresh flow and never retries.
  It checks this before the refresh step of `requestWithAuth` (`apps/web/src/lib/api.ts:143`).
  Any 401 then ends the act-as session in the web app and throws the original error. The
  request is not sent again, so a write never repeats under the actor's own identity.
- Ending in the web app: drop the act-as token, restore the own user, clear the query cache,
  toast "Sesi act-as berakhir", navigate to `/user`.
- At `expires_at`, the app ends the session the same way and calls
  `DELETE /api/app/me/act-as/session` with that session's act-as token (BR11 end entry). The server
  ends only that token's `sid`, also when the token is expired, so another tab's newer session stays.
- Every end path of an act-as session in the web app (expiry, an act-as 401, Kembali ke akun saya)
  sends `DELETE` with the act-as token of the session it ends, captured before the token is dropped.
  Logout sends it with the own token, because a logout ends whatever session is current.
- A 403 with `ACT_AS_BLOCKED`: toast "Aksi ini tidak tersedia saat act-as". The session stays.

## States

- Target view, empty: "Belum ada akun yang dapat Anda act-as." No action.
- Atur act-as dialog: loading skeleton while the grant loads; a 404 grant shows an empty selection.
- Banner: shown only while the act-as session is active; hidden in the own session.
- The other states of `/user` stay as in `docs/DESIGN.md`.
