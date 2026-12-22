# Employee — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/employee/`. Routes:
`apps/web/src/app/(application)/employee/`. The web paths follow the module name (user decision 2026-12-22, parity rule): `/employee`, not `/employees`. API paths under `/api/app` are unchanged. All screens are backoffice screens (ADR 0037). QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-hr-core.md`.

This file comes first (`feature-design` step 3). `api.md` lists the endpoints that the `Elements`
tables name; `data.md` holds the fields they show. The tabs "Penempatan" and "Kontrak" belong to
[`organization`](../organization/ui.md); this file holds the page that frames them. Every item is `implemented`.

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Employees `/employee` | HR finds one employee or checks a group; daily | List report, paged (Q13) | – | + Tambah Karyawan | DS-F02 |
| Create `/employee/new` | HR registers a new hire with the account and the first placement; weekly | Object page, create mode | Page: three groups (data pribadi, penempatan, akun), so it fails the one-group test | Simpan (footer) | DS-F04 |
| Detail `/employee/$id` | HR reads one employee, changes data or state, and reads the history; daily | Object page, display, with tabs Ringkasan, Penempatan, Kontrak, Riwayat Status | Edit data: side panel, 5 fields, one group | none; Ubah Status (header) is an outline (secondary) button on every tab | DS-F03, DS-F04, DS-B01 |
| Change state dialog | A state owner moves the employee to another state with a reason; weekly | Dialog (one select, one select, one text) | Dialog: a confirmation with a reason (DS-M) | Ubah Status | DS-B02, DS-M |
| Change password `/me/change-password` | An account with the flag sets its own password before anything else; once per account | Single form page without the shell | Page | Simpan | DS-F04, DS-L |
| Users `/users` (module `user`, touched) | An administrator sees that an account belongs to an employee; rare | Existing list report | – | unchanged | DS-F02 |

Recommendation: the create form is one page, not a wizard and not a panel. The reason: it holds three
groups of 6 to 14 fields, and one submit must save all of them or none (BR8). A panel would stack on
the tabs of the detail page.

List mode (user decision Q13, 2026-12-22): the list `/employee` is paged. Histories inside the detail
show in full with no paging.

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Employees list | paged | 25 (ADR 0026) | – | 30 s | 2026-12-22, user |
| Status history, Penempatan, Kontrak (inside the detail) | full, no paging | – | – | 30 s | 2026-12-22, user |

## Screen flow

Entry point: sidebar group "Karyawan" → "Daftar Karyawan" (`/employee`) and "Kontrak Segera Habis" (module `organization`).

```mermaid
flowchart LR
  sidebar(["Sidebar: Karyawan"]) --> list["/employee"]
  list -->|"+ Tambah Karyawan"| create["/employee/new"]
  create -->|"Simpan"| detail["/employee/$id"]
  list -->|"row"| detail
  detail -->|"Ubah Data"| edit[["Edit data panel"]]
  edit -->|"Simpan"| detail
  detail -->|"Ubah Status"| state{{"Change state dialog"}}
  state -->|"Ubah Status"| detail
  detail -->|"tab Penempatan, Kontrak"| tabs["organization tabs"]
  login(["Login with the flag"]) --> pw["/me/change-password"]
  pw -->|"Simpan"| home(["Home"])
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/employee` (`app/(application)/employee/index.tsx`) | Employee list | `employee:read` | + Tambah Karyawan (`employee:manage`) | implemented |
| `/employee/new` | Create form | `employee:manage` | Simpan (`employee:manage`) | implemented |
| `/employee/$id` | Detail with tabs | `employee:read` | Ubah Data (`employee:manage`), Ubah Status (`employee:status:change`) | implemented |
| `/me/change-password` (module `me`, touched) | First-login password form | any signed-in account | Simpan (own account) | implemented |
| `/users` (module `user`, touched) | Row note and disabled actions for an employee account | `user:read` | unchanged for other accounts | implemented |

The sidebar group "Karyawan" shows when the account holds `employee:read`. `<Can>`, the sidebar, and the route
guards are UX only; the API `RequirePerm` is the authority.

## Elements

### List `/employee`

Floorplan: list report, paged.

```wireframe
Sidebar @sidebar | Daftar Karyawan @primary | + Tambah Karyawan @primary
Cari nama atau nomor | Perusahaan | Status | Divisi | Lokasi
Table: Nomor | Nama | Perusahaan | Divisi | Posisi | Lokasi | Status @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `employee_number`, `full_name`, `company.name`, `division.name`, `position.name`, `location.name`, `status` (badge) | `GET /api/app/employee/employees?search&company_id&status&division_id&location_id&page&take&sortBy&sortOrder`; row opens the detail | `employee:read` | AC24, AC25, AC34 |
| Search, Perusahaan, Status, Divisi, Lokasi | Options from the lookups (companies, divisions, locations) | filter → same endpoint; values in the URL | `employee:read` | AC34 |
| + Tambah Karyawan | – | → `/employee/new` | `employee:manage` | AC11 |

The division, position, and location columns show the effective primary assignment (`organization`). Search holds a name
fragment or a number; the URL holds it as the `search` filter, as the other lists do (FD04, FS11).

### Create `/employee/new`

Floorplan: object page, create mode. Title "Karyawan Baru". Three groups.

```wireframe
‹ Karyawan | Karyawan Baru @primary
Data Pribadi: Nama Lengkap | Nama Panggilan | Tanggal Lahir | Jenis Kelamin | Telepon | Email Pribadi | Tanggal Bergabung
Penempatan: Perusahaan | Divisi | Posisi | Lokasi | Tipe Karyawan | Mode Kerja | Atasan
Akun Login: Email
Batal @muted | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Required marks | `required_fields` (always-required fields and the Settings list) | `GET /api/app/employee/form-config` | `employee:manage` | AC14 |
| Perusahaan (select) | companies in the actor's access list | `GET /api/app/settings/lookups/companies` | none (lookup) | AC24 |
| Divisi, Posisi (select) | `id`, `name` | `GET /api/app/organization/lookups/divisions`, `.../positions` | none (lookup) | AC11 |
| Lokasi (select) | locations of the chosen company | `GET /api/app/settings/lookups/locations?company_id` | none (lookup) | AC11 |
| Tipe Karyawan, Mode Kerja (select) | items of the lists `employee_type`, `work_arrangement` | `GET /api/app/settings/lookups/reference-lists/{kind}` | none (lookup) | AC11 |
| Atasan (combobox, optional) | employees of the chosen company: `id`, `full_name`, `employee_number` | `GET /api/app/employee/employees?company_id&search&take=20` | `employee:read` | – |
| Nama, tanggal, jenis kelamin, telepon, email | form fields | – | `employee:manage` | AC14, AC17 |
| Simpan | – | `POST /api/app/employee/employees` (body has `idempotency_key`, one per page open) | `employee:manage` | AC11, AC12, AC13 |

After Simpan, the page opens the detail with the message "Karyawan dibuat. Akun login memakai kata sandi default; minta karyawan
masuk dan menggantinya." The page never shows the default password. The field order of the groups follows `docs/DESIGN.md` DS-O.
Server errors map to fields: 409 email → Email, 422 → the named fields, 403 Jabatan → a form message (DS-M).
The button is disabled while the request runs; a lost answer shows the uncertain-outcome state of ADR 0015 (DS-M07), and
the same `idempotency_key` makes the retry safe (BR8): the API replays the first result with status 201, and the form treats it as a success (AC43).
`employee:manage` depends on `employee:read` (Q9), so every holder of `employee:manage` also loads the Atasan options.

### Detail `/employee/$id`

Floorplan: object page, display mode. Header: number, name, status badge, company. Tabs: Ringkasan, Penempatan, Kontrak, Riwayat Status.

```wireframe
‹ Daftar Karyawan | MDL202612220042 · Budi · Aktif @primary | Ubah Data @muted | Ubah Status @muted
Perusahaan | Bergabung | Status Akun
Ringkasan | Penempatan | Kontrak | Riwayat Status
Data Pribadi: Nama | Panggilan | Lahir | Jenis Kelamin | Telepon @table
Akun: Email | Status Akun @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, Ringkasan | `employee_number`, `full_name`, `preferred_name`, `status`, `company.name`, `join_date`, `birth_date`, `gender`, `phone`, `account.email`, `account.status` | `GET /api/app/employee/employees/:id` | `employee:read` | AC1, AC24 |
| Ubah Data | – | → Edit data panel | `employee:manage` | AC33 |
| Ubah Status (hidden for a final state and for the own employee) | – | → Change state dialog. The button is an outline (secondary) button on every tab (DS-B01: the page has no primary action) | `employee:status:change` | AC7, AC9, AC27 |
| Tab Riwayat Status | `from_status`, `to_status`, `reason.name`, `note`, `actor.name` (or "Sistem"), `created_at` | `GET /api/app/employee/employees/:id/status-history` | `employee:read` | AC9 |
| Tab Penempatan, Kontrak | see `organization/ui.md`. The row status labels use the dates of the API only: Berlaku, Ditutup, Dibatalkan (no date computed in the browser) | see `organization/api.md` | `employee:read` | – |

A final employee shows no Ubah Data and no Ubah Status. A 404 shows the standard not-found page (BR14).

### Edit data panel

Floorplan: side panel, one group, 6 fields.

```wireframe
Ubah Data Karyawan @primary
Nama Lengkap | Nama Panggilan
Tanggal Lahir | Jenis Kelamin | Telepon
Batal @muted | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Fields | `full_name`, `preferred_name`, `birth_date`, `gender`, `phone`, `personal_email` | `PATCH /api/app/employee/employees/:id` | `employee:manage` | AC33, AC3 |

### Change state dialog

```wireframe
Ubah Status Karyawan @primary
Status Baru | Alasan
Catatan
Batal @muted | Ubah Status @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Status Baru (select) | only the allowed next states of the current state (BR5) | – | `employee:status:change` | AC7 |
| Alasan (select) | items of the list `status_change_reason` | `GET /api/app/settings/lookups/reference-lists/status_change_reason` | none (lookup) | AC9 |
| Ubah Status | – | `POST /api/app/employee/employees/:id/status` | `employee:status:change` | AC8, AC9, AC19, AC22 |

The dialog text for SUSPENDED, OFFBOARDING, and INACTIVE says "Akun login karyawan akan dinonaktifkan dan sesi dicabut." and for
CANCELLED "Akun login karyawan akan dihapus." (DS-M confirmation where data is lost).

### Change password `/me/change-password`

Floorplan: single form page without the sidebar shell. Shown to every account with the flag; the BFF redirects there.

```wireframe
Ganti Kata Sandi @primary
Kata sandi baru | Ulangi kata sandi baru
Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Form | – (the current password is the default; the form asks for it too, as the existing change-password form does) | `PATCH /api/app/me/password` | own account | AC36, AC37, AC38 |
| Keluar link | – | `POST /api/auth/logout` through the BFF | own account | AC36 |

On 403 `PASSWORD_CHANGE_REQUIRED` from any other call, the BFF redirects to this route (BR23). After success the app goes home.

### Users `/users` (touched)

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Row of an employee account | badge "Karyawan" with the employee number; the row menu hides "Ubah Jabatan", "Ubah Status", "Hapus" | the three calls answer 409 (BR13) | `user:update`, `user:delete` | AC23 |

## Permission matrix

Role × action. A system position passes every check; it is not listed.

| Action (permission) | HR viewer | HR operator | HR state owner | Master data administrator | Any active account |
|---|---|---|---|---|---|
| read list and detail (`employee:read`) | allow | allow | allow | deny | deny |
| create employee (`employee:manage`) | deny | allow | deny | deny | deny |
| edit data (`employee:manage`) | deny | allow | deny | deny | deny |
| change state (`employee:status:change`) | deny | deny | allow | deny | deny |
| status reasons list (`master-data:manage`) | deny | deny | deny | allow | deny |
| change own password (none) | allow | allow | allow | allow | allow |

A role that holds several keys sees the union. The HR operator also needs the keys of the Jabatan that the new account gets (BR13 of `organization`).

## List state in the URL (FD04)

| URL param | Control | Default |
|---|---|---|
| `search` | search input (name or number) | empty |
| `company_id` | select | all companies of the actor |
| `status` | select | all |
| `division_id`, `location_id` | select | all |
| `page`, `take` | pager | 1, 25 |
| `sortBy`, `sortOrder` | column header | `employee_number`, `asc` |

## Forms

| Form | Fields (form schema in `packages/shared/src/employee/`) | Server errors mapped | Status |
|---|---|---|---|
| create | `company_id`, `full_name`, `preferred_name`, `birth_date`, `gender`, `phone`, `personal_email`, `join_date`, `email`, `division_id`, `position_id`, `location_id`, `employee_type_id`, `work_arrangement_id`, `manager_id`, `idempotency_key` | 409 `CONFLICT` email → `email`; 422 → fields; 403 → form message; 404 company → `company_id` | implemented |
| edit data | `full_name`, `preferred_name`, `birth_date`, `gender`, `phone`, `personal_email` | 422 → fields; 409 final state → message | implemented |
| change state | `to_status`, `reason_id`, `note` | 422 → fields; 409 → message and reload | implemented |
| change password | `current_password`, `new_password` | 422 → fields | implemented |

## States

| Screen | Loading | Empty | Error | No permission |
|---|---|---|---|---|
| List | `TableSkeleton` | "Belum ada karyawan." with + Tambah Karyawan for `employee:manage` | retry banner | route guard to the not-allowed page |
| Detail | `Skeleton` per section | – | 404 not-found page; other errors retry | not-allowed page |
| Create | – | – | field and form messages | not-allowed page |
| Change password | – | – | field messages | – |
