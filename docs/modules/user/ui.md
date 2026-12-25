# User — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/user/`. Route:
`apps/web/src/app/(application)/user/`. QA report (black box per AC): `docs/qa/2026-12-22-company-access-scope.md` (deferred by the user; QA runs at the end).
This file holds only the screens that the company access scope touches. Every item is `implemented`. The other screens of
the module (edit profile, change Jabatan, status, password, delete, act-as grant) keep their legacy design.

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| List `/user` | A company administrator finds and manages the accounts of own companies; a group administrator also finds accounts with no company; daily | List report, paged (unchanged) | Side panel (see Create panel) | "Tambah User" (unchanged) | DS-F02, DS-G01 |
| Create panel (from `/user`) | A company administrator creates one account and sets its companies; when staff join | Side panel, one group of 6 fields | Side panel (`Sheet`): 6 fields, one group, no line items (DS-F04). It replaces the old create dialog because the file is touched (`docs/DESIGN.md` → Known Deviations, DS-F04) | "Simpan" (footer) | DS-F04, DS-O01, DS-O02 |

List loading mode: unchanged (paged, as today). This design adds no list screen, so it asks no list-mode question
(`AGENTS.md` → Open decisions).

## Screen flow

Entry point: the sidebar item "User" (`user:read`).

```mermaid
flowchart LR
  list["/user list"] -->|"Tambah User (user:create)"| create[["Create panel"]]
  create -->|"Simpan"| list
  list -->|"filter Tanpa perusahaan (company:access:all)"| list
  list -->|"row menu (existing actions)"| existing{{"Existing dialogs"}}
  list -->|"row menu Act as"| actas{{"Act-as (module act-as)"}}
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/user` (`app/(application)/user/index.tsx`) | List; new column Perusahaan; new filter Tanpa perusahaan | `user:read` | Tambah User (`user:create`); row actions as today | implemented |
| Create panel (`features/user/components/dialogs/create.tsx` becomes a `Sheet`) | Create an account with its company list | `user:create` | Simpan (`user:create`) | implemented |

## Elements

### List `/user`

Floorplan: list report (paged). Only the changed parts are listed.

```wireframe
Sidebar @sidebar | User @primary
Cari email atau nama | Semua Status | Semua Jabatan | Semua Perusahaan | Reset | + Tambah User @primary
| Email | Nama | Jabatan | Status | Perusahaan | Aksi |
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Column "Perusahaan" (after Status) | `company_all`, `company_count`. Text: "Semua perusahaan" when `company_all`; "<n> perusahaan" when `company_count` > 0; "Belum ada perusahaan" otherwise | – | `user:read` | AC21 |
| Filter "Semua Perusahaan" (select with one option "Tanpa perusahaan"; shown only to a holder of `company:access:all`, DS-O03) | – | filter → `GET /api/app/users?without_company=true` | `user:read` and `company:access:all` | AC22 |
| Reset (existing) | – | clears `without_company` with the other filters | `user:read` | AC22 |
| Row "Act as" flag (existing) | `can_act_as` | – | none (grant) | AC13 |
| Empty state, no row in scope | – | "Tidak ada user pada perusahaan Anda." (DS-G06: names the cause) | `user:read` | AC1 |

### Create panel

Floorplan: side panel from the right, one group (DS-F04). Fields in order: Email, Password (with "Buat Password"), Jabatan,
Nama Depan, Nama Belakang, Perusahaan.

```wireframe
Tambah User @title
Email
Password | Buat Password
Jabatan
Nama Depan
Nama Belakang
Perusahaan (pilih satu atau lebih)
Batal | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Field Perusahaan (multi-select, `components/ui/form/multi.select.tsx`; options from the lookup) | `id`, `code`, `name` of the companies in scope | options → `GET /api/app/settings/lookups/companies` (BR32 of Settings; no new endpoint) | active session | AC7 |
| Field Perusahaan, required mark | – | A non-all actor must pick at least one company. A group administrator may leave it empty and sees the hint "Kosong berarti akun belum punya perusahaan." (DS-O01: the wrapper draws the mark) | – | AC7, AC8 |
| Field Perusahaan, one company in scope | – | The company is preselected and stays selected (the actor has no other choice) | – | AC7 |
| Simpan | form values | `POST /api/app/users` with `company_ids` | `user:create` | AC7, AC8 |

Server errors: 404 on `company_ids` → toast "Perusahaan tidak ditemukan" and the field resets to the lookup; 422 on
`company_ids` → the field error "Pilih minimal satu perusahaan" (non-all) or "Perusahaan tidak aktif" (inactive company).
A lost answer shows the uncertain outcome of DS-M07 (the panel keeps its draft; the list reloads to check).

## Permission matrix

Roles come from `README.md` → Actors and permissions.

| Action (permission) | Company administrator | Group administrator |
|---|---|---|
| read the list (`user:read`) | allow (own companies only) | allow |
| see the Perusahaan column | allow | allow |
| use the filter Tanpa perusahaan (`company:access:all`) | deny (hidden) | allow |
| create an account (`user:create`) | allow (company required, own companies) | allow (company optional) |
| start act-as from a row | allow (target inside own scope) | allow |

## List state in the URL (FD04)

| URL param | Control | Default |
|---|---|---|
| `search`, `status`, `role_id`, `page`, `take` | as today | as today |
| `without_company` | select "Semua Perusahaan" (one option) | absent |

## Forms

| Form | Fields (from the form schema in `packages/shared/src/user/`) | Server errors mapped | Status |
|---|---|---|---|
| create | `email`, `password`, `role_id`, `first_name`, `last_name`, `company_ids` | 404 → `company_ids`, 422 → fields, 409 (email) → field as today | implemented |

## States

Loading, error, and no-permission states of the list stay as today. The create panel adds one state: the company
lookup is loading (the field shows a skeleton) or empty (an actor with no company sees "Anda belum punya perusahaan.
Hubungi administrator grup." and "Simpan" stays disabled, because the API would answer 422).

---

# Delta 2026-12-24: account activation and reset by link (implemented)

Rules: `UA-BR1` to `UA-BR4` in [README.md](README.md); the shared design (the dialog, the states, the wording) is in [`auth/ui.md`](../auth/ui.md) → "Change 2026-12-24".
This file lists only what changes on `/user`.

## UA Screen design decisions

| Screen | Task | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| `/user` row menu (touched) | An administrator makes a link for an account that has no employee; rare | Existing list report; one row action changes | – | none (the page keeps "+ Tambah User") | DS-G04, DS-B01 |
| Create panel (touched) | An administrator creates an account with a typed password; rare | Existing side panel | Side panel, unchanged | Simpan | DS-F04 |

No new list screen, so no list-mode question. The list stays paged as today.

## UA Elements

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Row action "Buat Tautan Akun" (replaces "Reset Kata Sandi"; hidden for the own account, for an account with an employee, and for a protected target: the same item fields that hide the role and status actions today, user BR8, UA-BR5) | – | loads `GET /api/app/users/{id}` first (the list row has no `link_id`), shows the confirm when the loaded `link_state` is LIVE, and sends the `link_id` shown in that confirm as `replace_link_id`; then opens the shared dialog "Tautan Akun" → `POST /api/app/users/{id}/access-link` (auth ui.md → Confirm "Buat tautan baru?") | `user:update` | UA-AC5, UA-AC3, UA-AC8 |
| Row action "Batalkan Tautan" (shown only while a link is live, and under the same target rules as "Buat Tautan Akun") | – | loads the detail, shows the confirm with that link, then `DELETE /api/app/users/{id}/access-link?link_id=<id shown>`; a 409 `LINK_CHANGED` reloads the state | `user:update` | UA-AC8 |
| Edit Profil dialog, group "Akun": state line (the User menu has no detail screen; user decision 2026-12-25) | The state of AA-BR18: "Belum diaktivasi", "Tautan berlaku sampai <date>" (from `link_expires_at`), "Tautan kedaluwarsa", "Aktif sejak <date>"; the line shows for an account with no employee only | – (read of `GET /api/app/users/{id}`, which needs `user:read`) | `user:update` (opens the dialog from the row menu) | UA-AC6 |
| Column "Status Akun" is **not** added to the list | – | the list needs no new column for the rare task; the state shows on the detail and through the row action labels | – | – |
| Create panel, new help text under the password field | "Karyawan baru memakai tautan dari halaman karyawan. Kata sandi ini harus diganti saat masuk pertama." | – | `user:create` | UA-AC1 |
| Dialog "Reset Kata Sandi" (`reset-password.tsx`) | removed | the file, its hook, its service function, and its server function go (api.md → Removed) | – | UA-AC2 |

The row state needs `link_state` on the user list item, and the detail needs `link_expires_at` (api.md). The phone for the WhatsApp button is `users.phone`, returned only by the issue answer as `whatsapp_number` (the list item stays unchanged).

## UA Permission matrix

| Action | Holder of `user:update` only (user scope) | Holder of `user:create` only | Holder of `user:read` only | Act-as session |
|---|---|---|---|---|
| Make or replace a link of an account with no employee | allow | deny | deny | deny |
| Void a live link | allow | deny | deny | deny |
| See the state line in the Edit Profil dialog (opens from the row menu, which needs `user:update`; user decision 2026-12-25, plan note N10) | allow (`user:update` depends on `user:read`, permissions.yaml:143) | deny (no row menu, so no dialog) | deny (no row menu, so no dialog) | allow only when the acted-as account holds `user:update` and the target is in its scope (else deny) |
| Typed password at create (the account gets the flag) | deny | allow | deny | per the keys of the target |
| Reset with a typed password | removed | removed | removed | removed |

Wording: toast "Tautan dibuat" and "Tautan dibatalkan" (DS-W11). The panel keeps its title "Tambah User".
