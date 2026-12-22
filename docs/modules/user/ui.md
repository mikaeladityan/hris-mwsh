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
