# Employee — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/employee/`. Routes:
`apps/web/src/app/(application)/employee/`. The web paths follow the module name (user decision 2026-12-22, parity rule): `/employee`, not `/employees`. API paths under `/api/app` are unchanged. All screens are backoffice screens (ADR 0037). QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-hr-core.md`.

This file comes first (`feature-design` step 3). `api.md` lists the endpoints that the `Elements`
tables name; `data.md` holds the fields they show. The tabs "Penempatan" and "Kontrak" belong to
[`organization`](../organization/ui.md); this file holds the page that frames them. Every item is `implemented`, except the items marked `planned` (job `employee-import`: the import wizard, the batch list and detail, the entry in the list menu "Lainnya", and the account re-enable on the detail page). The design of the import follows the user decisions Q1–Q8 and the design batch 1 of 2026-12-22 (README → Import: clarifications).

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Employees `/employee` | HR finds one employee or checks a group; daily | List report, paged (Q13) | – | + Tambah Karyawan | DS-F02 |
| Create `/employee/new` | HR registers a new hire with the account and the first placement; weekly | Object page, create mode | Page: three groups (data pribadi, penempatan, akun), so it fails the one-group test | Simpan (footer) | DS-F04 |
| Detail `/employee/$id` | HR reads one employee, changes data or state, and reads the history; daily | Object page, display, with tabs Ringkasan, Penempatan, Kontrak, Riwayat Status | Edit data: side panel, 5 fields, one group | none; Ubah Status (header) is an outline (secondary) button on every tab | DS-F03, DS-F04, DS-B01 |
| Change state dialog | A state owner moves the employee to another state with a reason; weekly | Dialog (one select, one select, one text) | Dialog: a confirmation with a reason (DS-M) | Ubah Status | DS-B02, DS-M |
| Change password `/me/change-password` | An account with the flag sets its own password before anything else; once per account | Single form page without the shell | Page | Simpan | DS-F04, DS-L |
| Users `/users` (module `user`, touched) | An administrator sees that an account belongs to an employee; rare | Existing list report | – | unchanged | DS-F02 |
| Import wizard `/employee/import` (planned) | HR uploads a CSV of new employees, checks the errors, and submits it for approval; monthly at most | Wizard, stand-alone page, 3 steps (Unggah, Periksa, Ajukan) that ends in a read-only summary | Page (a file and a table do not fit a side panel) | Ajukan (summary step) | DS-F05, DS-B01 |
| Import batches `/employee/import/batches` (planned) | HR and the approver find a batch and its state; weekly | List report, paged (Q8) | – | none (the entry to a new import is a link "Impor Baru" in the "Lainnya" menu, not a primary action) | DS-F02, DS-B04 |
| Import batch `/employee/import/batches/$id` (planned) | The approver reads the rows and decides; the uploader follows the publish and reads the result; per batch | Object page, display mode, with status tabs over a paged row table | – | Setujui (success variant, only in state SUBMITTED for an approver). Tolak and Batalkan Batch are outline buttons | DS-F03, DS-B01, DS-B03 |
| Approve, reject, cancel dialogs (planned) | One decision with a reason or a confirmation | Dialog | Dialog: a decision (DS-M03) | Setujui, Tolak, Batalkan Batch | DS-F04, DS-W04 |
| Detail `/employee/$id` account group (touched, planned) | HR sees that an account was disabled for the default password and enables it again; rare | Same object page, group "Akun" | – | none (a secondary button "Aktifkan Kembali Akun") | DS-B01 |

Recommendation: the create form is one page, not a wizard and not a panel. The reason: it holds three
groups of 6 to 14 fields, and one submit must save all of them or none (BR8). A panel would stack on
the tabs of the detail page.

List mode (user decision Q13, 2026-12-22): the list `/employee` is paged. Histories inside the detail
show in full with no paging.

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Employees list | paged | 25 (ADR 0026) | – | 30 s | 2026-12-22, user |
| Status history, Penempatan, Kontrak (inside the detail) | full, no paging | – | – | 30 s | 2026-12-22, user |
| Import batches list (planned) | paged | 25 | – | 30 s | 2026-12-22, user (Q8) |
| Import batch rows, inside the batch detail (planned) | paged, one status tab at a time (Semua, Error, Peringatan, Duplikat, Siap) | 25 | – | 0 s while the state is PUBLISHING, else 30 s | 2026-12-22, user (design batch 1, question 4) |

Recommendation for the import (design batch 1, user answers 1, 1, 1, 1 of 2026-12-22): the wizard holds only the three steps of the uploader. Approval, status, and result live on the batch page, because the approver is often another person at another time. The wizard and the batch page of a STAGED batch share the row table and the summary components (one source for the preview).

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

Import flow (planned). Entry point: the menu "Lainnya" in the header of `/employee`, items "Impor Karyawan" (holder of `employee:import`) and "Riwayat Impor" (holder of `employee:import` or `employee:import:approve`). The notification of a submitted batch is not part of this job (the approver reads the list).

```mermaid
flowchart LR
  menu(["Lainnya on /employee"]) -->|"Impor Karyawan"| wiz["/employee/import wizard"]
  menu -->|"Riwayat Impor"| blist["/employee/import/batches"]
  wiz -->|"Unggah, step 2 and 3"| wiz
  wiz -->|"Ajukan"| bdetail["/employee/import/batches/$id"]
  blist -->|"row"| bdetail
  bdetail -->|"STAGED: Lanjutkan"| wiz
  bdetail -->|"Setujui"| appr{{"Approve dialog"}}
  bdetail -->|"Tolak"| rej{{"Reject dialog"}}
  bdetail -->|"Batalkan Batch"| canc{{"Cancel dialog"}}
  appr -->|"Setujui"| bdetail
  rej -->|"Tolak"| bdetail
  canc -->|"Batalkan Batch"| blist
```

Account re-enable (planned): `/employee/$id` group "Akun" → button "Aktifkan Kembali Akun" → the page reloads the detail.

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/employee` (`app/(application)/employee/index.tsx`) | Employee list | `employee:read` | + Tambah Karyawan (`employee:manage`) | implemented |
| `/employee/new` | Create form | `employee:manage` | Simpan (`employee:manage`) | implemented |
| `/employee/$id` | Detail with tabs | `employee:read` | Ubah Data (`employee:manage`), Ubah Status (`employee:status:change`) | implemented |
| `/me/change-password` (module `me`, touched) | First-login password form | any signed-in account | Simpan (own account) | implemented |
| `/users` (module `user`, touched) | Row note and disabled actions for an employee account | `user:read` | unchanged for other accounts | implemented |
| `/employee/import` (`app/(application)/employee/import/index.tsx`) | Import wizard; the URL search holds `batch` (the id of the staged batch) so a reload resumes | `employee:import` | Unduh Template, Unggah, Ajukan (`employee:import`) | planned |
| `/employee/import/batches` | Batch list | `employee:import` or `employee:import:approve` | none | planned |
| `/employee/import/batches/$id` | Batch detail and result; read-only for every reader except the uploader | `employee:import` or `employee:import:approve` (every batch in the company scope) | Setujui, Tolak (`employee:import:approve`), Batalkan Batch and Lanjutkan (`employee:import`, uploader only) | planned |
| `/employee/$id` (touched) | Group "Akun" shows the due date, the disabled state, and the re-enable button | `employee:read` | Aktifkan Kembali Akun (`employee:manage`) | planned |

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
| Lainnya (menu, planned) | Items "Impor Karyawan" and "Riwayat Impor"; each shows only for the holder of its key. The menu is hidden when no item shows | → `/employee/import`, → `/employee/import/batches` | `employee:import`; `employee:import` or `employee:import:approve` | AC51 |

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

| Alert "Akun dinonaktifkan" (planned) | Shown when `account.locked_for_default_password` is true: "Akun login dinonaktifkan karena kata sandi default tidak diganti dalam batas waktu. Aktifkan kembali agar karyawan dapat masuk." (warning `Alert`, DS-M01) | – | `employee:read` | AC79 |
| Group "Akun", fields "Batas Ganti Kata Sandi" and "Status Akun" (planned) | `account.password_change_due_at` (a date; empty when no flag or the account is not ACTIVE), `account.status` | `GET /api/app/employee/employees/:id` | `employee:read` | AC76, AC77 |
| Aktifkan Kembali Akun (planned; secondary button in group "Akun", shown only when the account is locked and the employee is ACTIVE) | – | `POST /api/app/employee/employees/:id/account/reactivate`; success toast "Akun diaktifkan kembali"; no confirm dialog (a routine, reversible action, DS-M03) | `employee:manage` | AC79, AC80 |

A final employee shows no Ubah Data and no Ubah Status. A 404 shows the standard not-found page (BR14). When the employee is SUSPENDED and the account carries the BR37 mark, the button stays hidden and the Alert says that the employee state must be ACTIVE first (AC80).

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

### Import wizard `/employee/import` (planned)

Floorplan: wizard, stand-alone page (DS-F05). Title "Impor Karyawan". Steps: 1 Unggah, 2 Periksa, 3 Ajukan. Step 3 is the read-only summary; the user submits only there. The step is derived from the batch (no batch: step 1; batch STAGED: steps 2 and 3).

```wireframe
‹ Daftar Karyawan | Impor Karyawan @primary
1 Unggah | 2 Periksa | 3 Ajukan @muted
Langkah 1: Unduh Template @muted | Nilai yang sah @table
Seret file CSV ke sini atau pilih file | Unggah @primary
```

Step 1 Unggah:

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Rules alert | The column list with its required marks, the file limit, the row limit (`max_rows`), and the rule that lines that start with `#` are ignored | `GET /api/app/employee/import/config` | `employee:import` | AC46, AC51 |
| Unduh Template (button) | – | file route → `GET /api/app/employee/import/template` (a CSV download) | `employee:import` | AC51, AC52 |
| Table "Nilai yang sah" | Companies of the uploader (`code`, `name`), divisions, positions, locations (`code`, `name`, company), employee types, work arrangements: the values that the columns accept | `GET /api/app/settings/lookups/companies`, `.../locations`, `.../reference-lists/{kind}`, `GET /api/app/organization/lookups/divisions`, `.../positions` (the existing lookups, no new endpoint; Q7) | none (lookups) | AC48, AC50 |
| Drop zone and Unggah (button) | – (a hidden `type=file` input opened by a shadcn `Button`, accept `.csv`; client check of extension and size is UX only) | file route → `POST /api/app/employee/import/batches` (multipart `file`); on 201 the URL gets `batch=<id>` and the step is 2 | `employee:import` | AC46, AC47, AC49 |

Step 2 Periksa:

```wireframe
‹ Impor Karyawan | Periksa Data @primary
Total 120 | Siap 110 | Duplikat 6 | Peringatan 3 | Error 1
Semua | Error 1 | Peringatan 3 | Duplikat 6 | Siap 110 @primary
Table: Baris | Nama | Email | Perusahaan | Status | Catatan @table
< 1 2 3 > @muted
Unggah Ulang @muted | Lanjut @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Counts | `total_rows`, `ready_rows`, `duplicate_rows`, `warning_rows`, `error_rows` | `GET /api/app/employee/import/batches/:id` | `employee:import` (the wizard opens only a STAGED batch of the own account, AC84) | AC54, AC71, AC72 |
| Status tabs with counts | tabs Semua, Error, Peringatan, Duplikat, Siap; the tab is the URL param `state` | → rows endpoint | same | AC71 |
| Row table | `row_number` (first column, bold), `full_name`, `email`, `company_code`, `state` (badge), `issues[]` (column, fixed message; never the cell value, BR28) | `GET /api/app/employee/import/batches/:id/rows?state&page&take&sortBy&sortOrder` | same | AC54, AC55, AC56, AC72 |
| Alert when `error_rows` > 0 | "Ada N baris error. Perbaiki file lalu unggah ulang." (error `Alert`; Lanjut stays hidden) | – | same | AC64 |
| Unggah Ulang | – | cancels the STAGED batch, then returns to step 1: `POST /api/app/employee/import/batches/:id/cancel` | `employee:import` | AC58 |
| Lanjut | – | → step 3 (client step only) | same | – |

Step 3 Ajukan (read-only summary):

```wireframe
‹ Periksa Data | Ringkasan @primary
Karyawan baru 110 | Dilewati (duplikat) 6 | Perusahaan: MDL, FLB
Peringatan: 3 baris | [ ] Saya sudah memeriksa 3 peringatan
Kembali @muted | Ajukan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Summary | `ready_rows` (to be created), `duplicate_rows` (skipped), the companies of the batch, the template version | `GET /api/app/employee/import/batches/:id` | `employee:import` | AC71, AC73 |
| Acknowledge checkbox (only when `warning_rows` > 0) | "Saya sudah memeriksa N peringatan" (design batch 1, question 3: one check for all warnings) | sent with Ajukan | `employee:import` | AC72 |
| Ajukan (primary) | – (disabled with a visible reason when `error_rows` > 0 or `ready_rows` is 0: an Alert says "Tidak ada baris baru untuk dibuat" or the error count; hidden-state reason is obvious, DS-O03) | `POST /api/app/employee/import/batches/:id/submit` (body: `content_hash` read with the batch, `warnings_acknowledged`); on 200 → `/employee/import/batches/$id` | `employee:import` | AC64, AC72, AC73 |

The page guards unsaved work (DS-O05): leaving a STAGED batch keeps it in the list (the user can continue from the batch page), so no discard dialog is needed. Message after Ajukan: toast "Batch diajukan untuk persetujuan".

### Import batches `/employee/import/batches` (planned)

Floorplan: list report, paged.

```wireframe
Sidebar @sidebar | Riwayat Impor @primary
Status | Pengunggah
Table: Referensi | Diunggah | Pengunggah | Baris | Dibuat | Status @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `reference` (first column, bold, for example `IMP-3F9A12BC`), `created_at`, `uploader_name`, `total_rows`, `created_count`, `status` (badge) | `GET /api/app/employee/import/batches?status&uploader&page&take&sortBy&sortOrder`; the row opens the detail | `employee:import` or `employee:import:approve` | AC61, AC81 |
| Filter Status | the nine states | filter → same endpoint; URL | same | AC81 |
| Filter Pengunggah | "Semua" or "Saya" (the own account). Per-person choice is out of scope | filter → same endpoint; URL `uploader=me` | same | AC61 |

Read scope (design review r1, finding d2-F1): a holder of `employee:import` or of `employee:import:approve` reads every batch whose resolved companies are all in the company scope of the actor. A batch outside that scope answers 404 and is left out of the list. The filter "Saya" narrows the list to the batches of the own account; it is not a permission. Only the uploader continues, submits, or cancels its own batch (see the batch page). Empty states: no batch yet ("Belum ada impor." with a link "Impor Karyawan" for `employee:import`); no filter result ("Tidak ada batch yang cocok dengan filter.").

### Import batch `/employee/import/batches/$id` (planned)

Floorplan: object page, display mode. Header: reference, status badge. Key facts (at most 5): Pengunggah, Diunggah, Perusahaan, Versi Template, Baris.

```wireframe
‹ Riwayat Impor | IMP-3F9A12BC · Menunggu Persetujuan @primary | Tolak @muted | Batalkan Batch @muted | Setujui @primary
Pengunggah | Diunggah | Perusahaan | Versi Template | Baris
Ringkasan hasil @table
Semua | Error | Peringatan | Duplikat | Siap @primary
Table: Baris | Nama | Email | Perusahaan | Status | Catatan @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and key facts | `reference`, `status`, `uploader_name`, `created_at`, `companies[]` (`code`), `template_version`, `total_rows` | `GET /api/app/employee/import/batches/:id` (the screen polls it every second while the status is APPROVED or PUBLISHING; it stops at a final state and on 401, 403, 429) | `employee:import` (own) or `employee:import:approve` | AC59, AC81 |
| State Alert | SUBMITTED: "Batch menunggu persetujuan." APPROVED or PUBLISHING: "Karyawan sedang dibuat. Halaman ini diperbarui otomatis." (progress is indeterminate: the job is one transaction; DS-M05 shows the busy text and the way to leave) | – | same | AC81 |
| Result group (PUBLISHED, FAILED) | `created_count`, `duplicate_rows`; for FAILED: `failed_row_number` and a fixed reason message (BR32, BR40); never a cell value | same GET | same | AC66, AC67 |
| Failure reason message (FAILED) | One fixed Indonesian message per `failed_code`, shown with the row number when `failed_row_number` is set (table below). A cell value never shows | same GET | same | AC67, AC69, AC70 |
| Rejection note (REJECTED) | `decision_reason`, `decided_by_name`, `decided_at` | same GET | same | AC64 |
| Status tabs and row table | as step 2 of the wizard; the rows are gone after the retention (BR36): then the tabs hide and the Alert says "Baris sudah dihapus sesuai masa simpan." | `GET /api/app/employee/import/batches/:id/rows` | same | AC71, AC75 |
| Setujui (success variant, only for SUBMITTED) | – | → Approve dialog | `employee:import:approve` | AC62, AC66 |
| Tolak (outline, only for SUBMITTED) | – | → Reject dialog | `employee:import:approve` | AC64 |
| Batalkan Batch (outline, shown only to the uploader, state STAGED or SUBMITTED) | – | → Cancel dialog | `employee:import` (uploader only) | AC58, AC83 |
| Lanjutkan (link-button, shown only to the uploader, state STAGED) | – | → `/employee/import?batch=<id>` | `employee:import` (uploader only) | AC58, AC84 |
| Notice "Belum diajukan" (a STAGED batch that another account uploaded) | "Batch ini belum diajukan oleh <uploader_name>. Anda hanya dapat melihatnya." (info `Alert`). The page is read-only: the header, key facts, status tabs, and the row table show; Setujui, Tolak (the state is not SUBMITTED), Batalkan Batch, and Lanjutkan do not show, and the wizard steps do not show (design review r1, finding d2-F2) | – | `employee:import` or `employee:import:approve` | AC83 |

The detail response carries `uploaded_by_me` (boolean), so the screen decides these controls without a second call. The wizard route `/employee/import?batch=<id>` opens a batch only when it is STAGED and `uploaded_by_me` is true. For any other batch the route shows the standard not-found page (404), and the API answers 403 `FORBIDDEN` when another account calls submit or cancel on the batch (AC84).

Failure reason messages (one per `failed_code`, spec enum `EmployeeImportFailure`). The screen shows "Impor gagal. Tidak ada karyawan yang dibuat." first, then the message, then "Baris <failed_row_number>." when the row number is set. A message never holds a cell value.

| `failed_code` | Message (Indonesian) |
|---|---|
| `ROW_INVALID` | "Data baris tidak lagi memenuhi aturan: kolom wajib, format, atau data master." |
| `EMAIL_TAKEN` | "Email login baris ini sudah dipakai akun lain." |
| `LOCATION_INVALID` | "Lokasi baris ini tidak lagi valid untuk perusahaannya." |
| `JABATAN_NOT_ASSIGNABLE` | "Jabatan untuk divisi dan posisi baris ini tidak ada atau tidak dapat diberikan oleh pengunggah." |
| `UPLOADER_UNAVAILABLE` | "Akun pengunggah tidak ada atau tidak lagi punya izin impor." |
| `SCOPE_LOST` | "Pengunggah tidak lagi punya akses ke salah satu perusahaan dalam batch ini." |
| `CONTENT_CHANGED` | "Isi baris berubah setelah disetujui." |
| `ROW_LIMIT` | "Jumlah baris melebihi batas yang berlaku saat ini." |
| `TIMEOUT` | "Proses terlalu lama dan dihentikan. Unggah ulang file dengan baris lebih sedikit." |
| `LOCK_TIMEOUT` | "Sistem sedang sibuk dan proses dihentikan. Unggah ulang file nanti." |
| `INTERNAL` | "Terjadi kesalahan sistem. Hubungi administrator." |

Decision dialogs (DS-W04, DS-M03). Each has one primary action.

| Dialog | Content | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Approve: "Setujui impor IMP-3F9A12BC?" | "110 karyawan dan akun login akan dibuat. Karyawan yang bergabung hari ini atau sebelumnya langsung aktif. Proses ini tidak dapat dibatalkan." Buttons "Setujui" and "Batal" | `POST /api/app/employee/import/batches/:id/approve` (body: `content_hash` of the batch that the screen showed); 202; the page starts to poll | `employee:import:approve` | AC62, AC65, AC74 |
| Reject: "Tolak impor IMP-3F9A12BC?" | One required text field "Alasan" (max 500 characters). Buttons "Tolak" and "Batal" | `POST /api/app/employee/import/batches/:id/reject` | `employee:import:approve` | AC64 |
| Cancel: "Batalkan impor IMP-3F9A12BC?" | "Batch dihentikan dan tidak dapat dilanjutkan." Buttons "Batalkan Batch" and "Kembali" (a business cancellation, DS-W04) | `POST /api/app/employee/import/batches/:id/cancel` | `employee:import` | AC58 |

A 409 on a decision (the state changed, or `IMPORT_CONTENT_CHANGED`) closes the dialog, reloads the batch, and shows the message in an Alert. An uncertain outcome of a decision shows the DS-M07 state in the dialog; the retry is safe because the second call answers 409 and the page reloads the real state (AC74).

## Permission matrix

Role × action. A system position passes every check; it is not listed.

| Action (permission) | HR viewer | HR operator | HR state owner | Master data administrator | Import uploader | Import approver | Any active account |
|---|---|---|---|---|---|---|---|
| read list and detail (`employee:read`) | allow | allow | allow | deny | allow | allow | deny |
| create employee (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| edit data (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| change state (`employee:status:change`) | deny | deny | allow | deny | deny | deny | deny |
| re-enable an account (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| status reasons list (`master-data:manage`) | deny | deny | deny | allow | deny | deny | deny |
| download template, upload, submit (`employee:import`) | deny | deny | deny | deny | allow | deny | deny |
| read every batch of the companies in scope (`employee:import` or `employee:import:approve`) | deny | deny | deny | deny | allow | allow | deny |
| continue, submit, or cancel the batch that the own account uploaded (`employee:import`) | deny | deny | deny | deny | allow | deny | deny |
| approve or reject a batch (`employee:import:approve`) | deny | deny | deny | deny | deny | allow | deny |
| change own password (none) | allow | allow | allow | allow | allow | allow | allow |

The columns "Import uploader" and "Import approver" are roles that hold the key shown, plus `employee:read` (a dependency of both keys). One account may hold both keys; then it also approves its own batch (user decision Q3: RBAC only). A role that holds several keys sees the union. The HR operator also needs the keys of the Jabatan that the new account gets (BR13 of `organization`).

## List state in the URL (FD04)

| URL param | Control | Default |
|---|---|---|
| `search` | search input (name or number) | empty |
| `company_id` | select | all companies of the actor |
| `status` | select | all |
| `division_id`, `location_id` | select | all |
| `page`, `take` | pager | 1, 25 |
| `sortBy`, `sortOrder` | column header | `employee_number`, `asc` |

Import screens (planned):

| Screen | URL param | Control | Default |
|---|---|---|---|
| Wizard | `batch` | none (set after the upload) | empty |
| Batch list | `status`, `uploader` (`me`), `page`, `take`, `sortBy`, `sortOrder` | selects, pager, column header | all, all, 1, 25, `created_at`, `desc` |
| Batch detail and wizard step 2 | `state` (`all`, `error`, `warning`, `duplicate`, `ready`), `page`, `take` | status tabs, pager | `all`, 1, 25 |

## Forms

| Form | Fields (form schema in `packages/shared/src/employee/`) | Server errors mapped | Status |
|---|---|---|---|
| create | `company_id`, `full_name`, `preferred_name`, `birth_date`, `gender`, `phone`, `personal_email`, `join_date`, `email`, `division_id`, `position_id`, `location_id`, `employee_type_id`, `work_arrangement_id`, `manager_id`, `idempotency_key` | 409 `CONFLICT` email → `email`; 422 → fields; 403 → form message; 404 company → `company_id` | implemented |
| edit data | `full_name`, `preferred_name`, `birth_date`, `gender`, `phone`, `personal_email` | 422 → fields; 409 final state → message | implemented |
| change state | `to_status`, `reason_id`, `note` | 422 → fields; 409 → message and reload | implemented |
| change password | `current_password`, `new_password` | 422 → fields | implemented |
| import upload | `file` (one CSV; the form schema holds extension and size checks as UX only) | 400 header → form message with the header name; 413 → message with the limit; 422 → none (the row errors show in step 2) | planned |
| import submit | `content_hash`, `warnings_acknowledged` | 409 → message and reload; 422 → message | planned |
| import approve | `content_hash` | 409 → message and reload; 403 → message | planned |
| import reject | `reason` (required, max 500) | 422 → field | planned |

## States

| Screen | Loading | Empty | Error | No permission |
|---|---|---|---|---|
| List | `TableSkeleton` | "Belum ada karyawan." with + Tambah Karyawan for `employee:manage` | retry banner | route guard to the not-allowed page |
| Detail | `Skeleton` per section | – | 404 not-found page; other errors retry | not-allowed page |
| Create | – | – | field and form messages | not-allowed page |
| Change password | – | – | field messages | – |
| Import wizard (planned) | Busy text "Memproses file…" in the upload region only (DS-M04); the table of valid values has its own `Skeleton` | step 2 with 0 rows: "File tidak berisi baris data." (the server answers 400 first, so this shows only after a purge) | 400 and 413 messages in step 1 with "Unggah ulang"; a failed batch load shows a retry banner | route guard (`employee:import`) to the not-allowed page |
| Batch list (planned) | `TableSkeleton` | "Belum ada impor." with a link "Impor Karyawan" for `employee:import`; "Tidak ada batch yang cocok dengan filter." | retry banner | not-allowed page |
| Batch detail (planned) | `Skeleton` per section; row table `TableSkeleton` | tab with 0 rows: "Tidak ada baris di tab ini." | 404 not-found page (also for a batch outside the company scope, BR25); a failed poll keeps the last state and shows a retry banner | not-allowed page |
