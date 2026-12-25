# Employee — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/employee/`. Routes:
`apps/web/src/app/(application)/employee/`. The web paths follow the module name (user decision 2026-12-22, parity rule): `/employee`, not `/employees`. API paths under `/api/app` are unchanged. All screens are backoffice screens (ADR 0037). QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-hr-core.md`.

This file comes first (`feature-design` step 3). `api.md` lists the endpoints that the `Elements`
tables name; `data.md` holds the fields they show. The tabs "Penempatan" and "Kontrak" belong to
[`organization`](../organization/ui.md); this file holds the page that frames them. Every item is `implemented`, except the items marked `planned` (job `employee-import`: the import wizard, the batch list and detail, the entry in the list menu "Lainnya", and the account re-enable on the detail page). The design of the import follows the user decisions Q1–Q8 and the design batch 1 of 2026-12-22 (README → Import: clarifications).

**Revision r2 (2026-12-23).** Changes of r2 are marked "(r2)" in place; the section "Revision r2 (planned)" at the end of "Elements" collects the new elements (Talenta parameters, sensitive data reveal, optional email, login field). Where an older line says 2 MiB, 500 rows, or 11 failure codes, r2 wins (5 MiB, 1,000 rows, 13 codes). Open questions Q5 to Q7 (README) can still change the login screen text and the FAILED page.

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

The create form has no username field (r3): the server generates it (BR58) and the detail shows it. After Simpan, the page opens the detail with the message "Karyawan dibuat. Akun login memakai kata sandi default; minta karyawan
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
| Isi Email (r5 new, d5a-F1; secondary button in group "Akun", shown only when the account email is a placeholder; opens a small dialog with one field "Email" and the buttons Batal and Simpan) | – | `POST /api/app/employee/employees/:id/account/email`; success toast "Email akun disimpan; karyawan harus masuk ulang"; errors: 409 "Email sudah dipakai." on the field, 422 "Email tidak valid." on the field; the button is hidden for the actor's own employee | `employee:manage` | AC119–AC121 |
| Aktifkan Kembali Akun (planned; secondary button in group "Akun", shown only when the account is locked and the employee is ACTIVE) | – | `POST /api/app/employee/employees/:id/account/reactivate`; success toast "Akun diaktifkan kembali"; no confirm dialog (a routine, reversible action, DS-M03) | `employee:manage` | AC79, AC80 |

A final employee shows no Ubah Data and no Ubah Status. A 404 shows the standard not-found page (BR14). When the employee is SUSPENDED and the account carries the BR37 mark, the button stays hidden and the Alert says that the employee state must be ACTIVE first (AC80).

### Revision r2 elements (planned)

**Create form `/employee/new` (r2).** The field "Email" in the group "Akun Login" is optional. Label "Email (opsional)". Helper text: "Kosongkan bila karyawan belum punya email. Karyawan masuk dengan nomor karyawan." An empty email makes an account with a hidden placeholder (BR43). The server error "email dipakai" still maps to the field; the domain `no-email.invalid` maps to the field with "Email tidak valid." (AC88). The required mark of Email leaves `form-config`.

**Detail `/employee/$id` (r2).**

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Group "Data Pribadi" (more fields) | `birth_place`, `religion`, `marital_status`, `blood_type` (Indonesian labels of the fixed lists), `grade`, `employee_class`, `job_level`, `resign_date` (only when set), `nik_masked` (for example `************0001`). No address | `GET /api/app/employee/employees/:id` | `employee:read` | AC90 |
| Account Username field **(r3 new)** | `account.username` (read only text in group "Akun", always shown; helper "Dibuat otomatis dari nama.") | same | `employee:read` | AC131 |
| Ubah Username (r3 new; secondary button next to the field; dialog with one field "Username", helper "Tepat 3 huruf kecil, a sampai z.", buttons Batal and Simpan; hidden for the actor's own employee) | – | `POST /api/app/users/:id/username`; toast "Username disimpan"; field errors: 409 "Username sudah dipakai." and 422 "Username tidak valid." | `user:update` | AC130 |
| Profile page `/me` (module `me`, touched, r3 new): field "Username" with the button "Ubah Username" | `me.username`, `me.username_next_change_at` | `PUT /api/app/me/username`; the dialog is the same as above; when `username_next_change_at` is in the future the button is disabled and the helper says "Username dapat diubah lagi pada <tanggal>."; 409 too soon shows the same text; the toast after a save says "Username disimpan; masuk berikutnya memakai username baru" | any signed-in account (own row). [changed 2026-12-25: `/account` keeps the field with its own button; the employee app has it in the form Profil Saya, schedule BR65] | AC129 |
| Account Email field | `account.email`; for a placeholder the field shows "—" and the helper "Masuk dengan nomor karyawan." | same | `employee:read` | AC88 |
| Tampilkan Data Sensitif (secondary button in the group "Data Pribadi"; hidden without the key) | After a click: `nik`, `address_id_card`, `address_residential` show in place. The values hide again after 60 seconds, on tab change, or on leaving the page; the browser keeps them in memory only (no cache entry, no URL). The toast says nothing; the server writes one activity line per click | `GET /api/app/employee/employees/:id/sensitive` | `employee:sensitive:read` | AC90 |
| Badge "Nonaktif (impor)" | Shown for an INACTIVE employee that has `resign_date` | – | `employee:read` | AC95 |

The Edit data panel (r2) gets the fields `birth_place`, `religion`, `marital_status`, `blood_type`, `grade`, `employee_class`, `job_level`, `phone`, `personal_email`, and the other fields as before. The fields NIK, "Alamat KTP", and "Alamat Domisili" show in the panel only for a holder of `employee:manage` and `employee:sensitive:read`; they load through the reveal call first, so the person sees what the person overwrites (BR44). Without the key the panel does not show them (AC91).

**Login `/login` (module `auth`, touched, r2; r3 changed).** The field label "Email" becomes "Email, nomor karyawan, atau username" (r3; the base has no copywriting rules, so plain Indonesian). The error message is one text: "Email, nomor karyawan, atau kata sandi salah." (BR43; the same text for both causes). The browser autofill keeps `autocomplete="username"`.

**Import wizard, step 1 Unggah (r2).**

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Rules alert (changed) | The column list (27 columns), the file limit 5 MiB, `max_rows` (1,000), the `#` comment rule, and "Anda juga dapat mengunggah ekspor Talenta (35 kolom). Format dikenali dari baris judul." | `GET /api/app/employee/import/config` | `employee:import` | AC46, AC47, AC93 |
| Parameters of a Talenta file: Perusahaan (select), Mode Kerja (select) | Both show only after the browser has read the first line of the chosen file and found the Talenta headers of `config` (a UX hint; the server decides). Perusahaan lists the companies of the uploader; Mode Kerja lists the reference items. Both are required for a Talenta file (the Unggah button stays disabled until both are set, with the reason shown) | `GET /api/app/settings/lookups/companies`, `.../reference-lists/work_arrangement`; the values go in the multipart fields of `POST .../import/batches` | `employee:import` | AC93 |
| Table "Nilai yang sah" (more) | Besides the master data of the earlier text: a note "Posisi yang belum ada akan dibuat di divisi yang sudah ada." and the fixed lists with their accepted texts (agama, status pernikahan, golongan darah, jenis kelamin; the value table of README → Import revision r2) | `GET .../config` and the existing lookups | none (lookups) | AC94, AC50 |
| Warning about the sensitive columns | "File memuat NIK dan alamat. File tidak disimpan; baris dihapus saat batch selesai atau dalam 7 hari." (info `Alert`; the number of days comes from `config`) | – | `employee:import` | AC75, AC92 |

**Import wizard, step 2 Periksa (r2).** The summary shows the detected format ("Templat HRIS" or "Ekspor Talenta"). The row table columns become: Baris, Nama (tidied), Nomor (the file number, or "Otomatis"), NIK (masked), Perusahaan, Status, Catatan. Counts: Total, Siap, Duplikat, Peringatan, Error, and "Karyawan nonaktif" (rows with a Resign Date). Row issues use fixed Indonesian messages, never a cell value, for example "Nomor karyawan memakai format nomor otomatis.", "Divisi tidak ditemukan.", "Jabatan baru akan dibuat." (warning), "Nilai agama tidak dikenal; kolom dikosongkan." (warning), "Atasan tidak ditemukan; kolom dikosongkan." (warning), "Tanggal keluar sebelum tanggal masuk.", "Awali telepon dengan angka atau + diikuti angka." A section "Posisi dan jabatan baru" lists each new position and Jabatan (names only, with the count of rows that use it). It shows when `new_position_count` or `new_jabatan_count` is above 0. If the uploader lacks `system:position:manage` or `system:role:manage`, a row that needs a creation shows the error "Anda tidak punya izin membuat posisi atau jabatan." (BR50).

**Import wizard, step 3 Ajukan (r2).** The summary adds: "Posisi baru N, Jabatan baru N (tanpa hak akses)", "Karyawan nonaktif (resign) N", and "Nomor dari file N, nomor otomatis N". The acknowledge checkbox counts warning rows and new Jabatan together.

**Batch detail (r2).** After PUBLISHED, REJECTED, CANCELLED, or EXPIRED the row tabs are hidden and the Alert says "Baris sudah dihapus saat batch selesai." (the earlier text "sesuai masa simpan" is replaced; AC104). The counts group stays. For STAGED and SUBMITTED a line says "Batch kedaluwarsa bila tidak ada tindakan dalam N hari." (`expiry_days` from the detail response). The approve dialog adds: "N posisi dan N jabatan baru akan dibuat tanpa hak akses." when the counts are above 0, and "N karyawan nonaktif akan dibuat." when there are resign rows. After FAILED the rows are deleted too (user answer Q6 = A): the page shows the counts, the failure message, and the failed row number only.

**Credential download (r2b, BR55).** For the uploader only (`uploaded_by_me` and `employee:import`), a PUBLISHED batch whose `credentials_available` is true shows a group "Kata sandi awal" with a warning `Alert` and one button:

```wireframe
Kata Sandi Awal @primary
Daftar kata sandi awal tersedia satu kali. Simpan di tempat aman dan bagikan langsung ke karyawan. @muted
Unduh Daftar (sekali) @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Credential file columns (r3 changed) | The downloaded CSV has the columns: Nomor Karyawan, Nama Lengkap, Username, Kata Sandi Awal, Aktif Mulai. The screen shows no username or password | – | `employee:import` (uploader) | AC126, AC131 |
| Alert "Kata sandi awal" | "Daftar ini hanya dapat diunduh satu kali dan kedaluwarsa dalam N jam setelah batch selesai. Setelah itu kata sandi tidak dapat ditampilkan lagi; gunakan reset kata sandi di menu Pengguna." (warning `Alert`; N is `credential_ttl_hours` from the detail response) | – | `employee:import` (uploader) | AC115, AC116 |
| Unduh Daftar (sekali) (secondary button) | – | A confirm dialog first (DS-M03: an action that cannot be repeated): "Unduh daftar kata sandi awal? Daftar hanya bisa diunduh satu kali." Buttons "Unduh" and "Batal". On "Unduh" the BFF file route streams `GET /api/app/employee/import/batches/:id/credentials` as a download; after success the page reloads the detail and the group shows "Daftar sudah diunduh." | `employee:import` (uploader) | AC115 |
| After the download or the expiry | "Daftar kata sandi awal sudah diunduh atau kedaluwarsa. Gunakan reset kata sandi untuk karyawan yang belum masuk." (info `Alert`) | – | same | AC116 |
| Failure | A 404 or a 500 on the download shows the same Alert with the reset advice; no password ever shows on the page, in a toast, or in the URL | – | same | AC117, AC118 |

Other readers (a holder of either key who did not upload the batch, and an approver) see no group "Kata sandi awal" and no download button (AC116). The approve dialog adds one line: "Setiap akun mendapat kata sandi acak sendiri. Pengunggah mengunduh daftarnya satu kali setelah batch selesai." The first-login screen is unchanged: a flagged account sees only `/me/change-password` and the sidebar and every other route stay out of reach (BR54, AC114); a direct call of another page or route sends the session back to that screen, and the API answers 403 (AC112).

Failure messages added (r2):

| `failed_code` | Message (Indonesian) |
|---|---|
| `NUMBER_TAKEN` | "Nomor karyawan dari file ini sudah dipakai karyawan lain." |
| `JABATAN_CREATE_FORBIDDEN` | "Pengunggah tidak lagi punya izin membuat posisi atau jabatan." |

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

### Import wizard step 1, platform adoption (implemented, `docs/plans/2026-12-24-employee-import-platform.md`)

Job `employee-import-platform` (README → Import platform adoption delta, BR61, BR65, BR68). Only step 1 changes its parts. Steps 2 and 3, the batch pages, and the dialogs keep their parts; their row number becomes the source line.

Screen design decision: the floorplan stays (wizard, DS-F05). Step 1 keeps its two columns: the left column holds the rules and the upload; the right column holds "Nilai yang sah". The upload card becomes the shared `CsvUploadPanel` (`docs/modules/import-platform/ui.md` → CsvUploadPanel).

```wireframe
‹ Daftar Karyawan | Impor Karyawan @primary
1 Unggah | 2 Periksa | 3 Ajukan @muted
Kolom templat HRIS (27, berurutan) dan catatan Talenta @muted | Nilai yang sah @table
Unggah berkas CSV: aturan, Kolom wajib, Maksimal 5 MB dan 1.000 baris @muted
[Perusahaan] [Mode Kerja] (hanya berkas Talenta) @muted
Seret berkas CSV ke sini | Pilih Berkas @muted
Unduh Templat CSV @muted | Unggah Berkas @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Column list alert | The 27 HRIS columns in order with the mark "wajib", and the note that a Talenta export (35 columns) is read by its header row. The limit line moves into the panel | `GET /api/app/employee/import/config` | `employee:import` | AC51 |
| Sensitive note | "File memuat NIK dan alamat. File tidak disimpan; baris dihapus saat batch selesai atau kedaluwarsa." (unchanged) | – | `employee:import` | – (unchanged) |
| `CsvUploadPanel` rules | `rules.requiredHeaders` = the required column keys of the config; `rules.maxBytes` = `max_file_bytes`; `rules.maxRows` = `max_rows` | `GET /api/app/employee/import/config` | `employee:import` | AC46 |
| Talenta fields (`uploadExtra`) | "Perusahaan" and "Mode Kerja" selects (the existing label); in the `uploadExtra` slot; shown when the first line of the chosen file equals the Talenta headers (the existing `isTalentaHeaderLine`: BOM removed, cells split at comma, semicolon, or tab, quotes and edge spaces removed, compared without case), or after a 400 `IMPORT_PARAMETERS_REQUIRED` | lookups (unchanged) | none (lookups) | AC93, AC146 |
| Drop zone and "Pilih Berkas" | The chosen file name. `onSelect(file)` is called after the client check; the page reads the first line for the Talenta hint. `onSelect(null)` follows a refused or replaced file and clears the hint | – (UX only) | `employee:import` | AC146 |
| "Unggah Berkas" | Disabled while `blockReason` is set: "Membaca baris judul berkas…" while the first line is read, then the existing text `IMPORT_TALENTA_PARAMS_REASON` ("Pilih perusahaan dan mode kerja untuk file Talenta sebelum mengunggah."), shown under the button | BFF `POST /api/files/employee-import` → `POST /api/app/employee/import/batches` (multipart `file`, `company_code`, `work_arrangement`); on success the URL gets `batch=<id>` | `employee:import` | AC140, AC146, AC147 |
| "Unduh Templat CSV" (`TemplateDownloadButton`) | – | BFF `GET /api/files/employee-import-template` → `GET /api/app/employee/import/template` | `employee:import` | AC142 |
| Error alert in the panel | The fixed text of the code from `IMPORT_FILE_ERROR_MESSAGES` for the four file codes (for `IMPORT_FILE_TOO_LARGE` it names the size, the 100 columns, and the cell length); the employee texts for `IMPORT_PARAMETERS_REQUIRED` and 429; else the server message | – | – | AC141 |

States: `idle`, `file chosen` (the first line is read; the button is disabled with "Membaca baris judul berkas…"), `Talenta, fields missing` (button disabled with the reason), `uploading` ("Memproses…"), `error` (alert; the file stays chosen). Permission: without `employee:import` the panel is not shown (unchanged).

Row number (BR68): the row table of steps 2 and 3 and of the batch page shows `row_number` as "Baris N", where N is the line of the file. The first data row of an unedited template is "Baris 4". The FAILED alert names `failed_row_number` the same way.

### Import issue messages (planned)

One fixed Indonesian message per issue `code` (spec enum `EmployeeImportIssueCode`, BR28). The row table shows the column label and the message. A message never holds a cell value. The step 2 counts "Jadi INACTIVE" (`resign_count`) and, in step 3, "Nomor dari file" and "Nomor otomatis" (`file_number_count`, `auto_number_count`) come from the batch detail.

| Severity | `code` | Message | AC |
|---|---|---|---|
| ERROR | `REQUIRED` | Wajib diisi | AC54 |
| ERROR | `FORMULA_CHARACTER` | Tidak boleh diawali karakter rumus (=, +, -, @) | AC55 |
| ERROR | `TOO_LONG` | Terlalu panjang | AC54 |
| ERROR | `INVALID_VALUE` | Nilai tidak sesuai daftar yang diizinkan | AC54 |
| ERROR | `INVALID_EMAIL` | Format email tidak valid | AC54 |
| ERROR | `EMAIL_RESERVED_DOMAIN` | Domain email ini tidak boleh dipakai | AC88 |
| ERROR | `EMAIL_TAKEN` | Email sudah dipakai akun lain | AC54 |
| ERROR | `INVALID_DATE` | Tanggal harus berformat TTTT-BB-HH | AC54 |
| ERROR | `RESIGN_BEFORE_JOIN` | Tanggal resign tidak boleh sebelum tanggal masuk | AC54 |
| ERROR | `INVALID_PHONE` | Nomor telepon tidak valid | AC54 |
| ERROR | `INVALID_NIK` | NIK harus 16 digit angka | AC54 |
| ERROR | `INVALID_NUMBER_FORMAT` | Format nomor karyawan tidak valid | AC54 |
| ERROR | `NUMBER_GENERATED_SHAPE` | Nomor karyawan menyerupai nomor otomatis | AC54 |
| ERROR | `NUMBER_REPEATED_IN_FILE` | Nomor karyawan muncul lebih dari sekali di file | AC54 |
| ERROR | `COMPANY_NOT_FOUND` | Perusahaan tidak ditemukan | AC54 |
| ERROR | `DIVISION_NOT_FOUND` | Divisi tidak ditemukan | AC54 |
| ERROR | `LOCATION_NOT_FOUND` | Lokasi tidak ditemukan | AC54 |
| ERROR | `LOCATION_COMPANY_MISMATCH` | Lokasi bukan milik perusahaan baris ini | AC54 |
| ERROR | `EMPLOYEE_TYPE_NOT_FOUND` | Tipe karyawan tidak ditemukan | AC54 |
| ERROR | `WORK_ARRANGEMENT_NOT_FOUND` | Mode kerja tidak ditemukan | AC54 |
| ERROR | `JABATAN_NOT_ASSIGNABLE` | Jabatan tidak dapat Anda berikan | AC54 |
| ERROR | `JABATAN_CREATE_FORBIDDEN` | Anda tidak berhak membuat posisi atau jabatan baru | AC54 |
| ERROR | `NEW_POSITION_LIMIT` | Jumlah posisi baru melebihi batas | AC54 |
| WARNING | `NEW_POSITION` | Posisi baru akan dibuat | AC72 |
| WARNING | `NEW_JABATAN` | Jabatan baru akan dibuat | AC72 |
| WARNING | `VALUE_UNMAPPED` | Nilai tidak dikenali dan dikosongkan | AC72 |
| WARNING | `MANAGER_NOT_FOUND` | Atasan tidak ditemukan; dikosongkan | AC72 |
| WARNING | `POSSIBLE_DUPLICATE_PERSON` | Nama dan tanggal lahir sama dengan karyawan yang ada | AC72 |
| WARNING | `USERNAME_NOT_GENERATED` | Nama kurang dari 3 huruf; username tidak dibuat dan perlu diatur manual | AC136 |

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

## Name tidy-up page (implemented)

Rules: [`README.md`](README.md) → Name tidy-up delta, BR71 to BR75 and AC169 to AC176. Feature code: `apps/web/src/features/settings/name-tidy/` (the page saves a Settings parameter version, so it lives beside the parameter feature, like the quiet hours page of `notification`). Route: `apps/web/src/app/(application)/system-settings/name-tidy/`. The tab belongs to the Settings shell (`docs/modules/settings/ui.md` → Delta "Tab Perapian Nama"). The generic version form is not changed by this job (user decision, 2026-12-24).

### Screen flow (name tidy-up)

Entry point: the tab "Perapian Nama" of the shell "Pengaturan", for every account with `settings:read`.

```mermaid
flowchart LR
  shell["/system-settings (tabs)"] -->|"tab Perapian Nama"| page["/system-settings/name-tidy"]
  page -->|"Simpan"| page
  page -->|"link Lihat Riwayat Versi"| detail["/system-settings/parameters/name_tidy.rules"]
```

### Screen design decisions (name tidy-up)

| Decision | Choice | Source |
|---|---|---|
| Task | A maker fixes the spelling of words that the name tidy-up must not change, for example `bin`, `SE`, or `McDonald`; a few times a year | BR71, BR72 |
| Placement | A tab "Perapian Nama" in the Settings shell, route `/system-settings/name-tidy`, guard `settings:read` (user answer Q1, 2026-12-24) | DS-F01 |
| Floorplan | One page of the Settings shell: a summary region for the current rules and one form region. It is not a list, so no list mode applies | DS-F01, DS-F03 |
| Create or edit | A page form with one rules group (two fields) and one period group (two fields). It is a page because it is the only content of the tab | DS-F04 |
| Primary action | "Simpan" in the form footer, one only. "Setel Ulang" is a ghost button that returns the form to the current value | DS-B01, DS-B02 |
| Save path | The existing version route of Settings (`POST /api/app/settings/parameters/name_tidy.rules/versions`, scope `global`). No new endpoint and no preview (user answer Q1). The value is not sensitive, so the answer is 201 and no approval exists | Settings BR13; BR71 |
| Word list control | The shadcn `Textarea` (`TextAreaForm`), one word per line, with a counter "n dari 200 kata" (user answer Q2). The form trims each line, drops blank lines, and shows an error under the field per line number | DS-N01, DS-O01 |
| Short capitals control | The shadcn `Input` with `inputMode="numeric"`, whole number 0 to 10 | DS-N01 |
| UI term | "Kata pengecualian" for `fixed_words`; the help text is "Kata yang selalu ditulis persis seperti di daftar ini, misalnya bin, SE, atau McDonald." (user answer Q3) | DS-W06 to DS-W11 |
| Messages | Success toast "Versi dijadwalkan"; field errors under the field; a lost answer follows DS-M07 with "Kirim Ulang" and the same `idempotency_key` | DS-M01, DS-M07; Settings AB7 |

### Page `/system-settings/name-tidy`

```wireframe
Pengaturan @sidebar | Parameter | Persetujuan | Workflow | Template | Perapian Nama @primary
Aturan Perapian Nama @primary | Lihat Riwayat Versi @muted
Aturan Saat Ini: 5 kata pengecualian (bin, binti, van, de, al) | Huruf kapital pendek: 3 | Versi berikutnya mulai 2026-12-30 @muted
Kata pengecualian @textarea (satu kata per baris, 5 dari 200 kata)
Batas huruf kapital pendek @input
Berlaku Mulai @input | Alasan @input
Setel Ulang @muted | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Summary "Aturan Saat Ini" | `value` of the version with status Berlaku at the global scope (the query reads `status=effective`, the contract enum `SettingsVersionStatus`; the UI word stays "Berlaku"): `fixed_words` (the first 10 words and "dan n lainnya") and `short_capitals_max_letters`; when no version exists the empty text of States (name tidy-up) | `GET /api/app/settings/parameters/name_tidy.rules/versions?scope_level=global&status=effective&take=1` | `settings:read` | AC169, AC175 |
| Summary "Versi berikutnya" | `effective_from` of the earliest version with status Terjadwal, when one exists. The endpoint orders versions by `effective_from DESC, id` (`settings/api.md` → List query), so `take=1` alone returns the latest. The page reads `total` with `take=1`, then the last page of 100: `page=ceil(total/100)&take=100` (this stays inside the limits `take` 1–100 and `page × take` ≤ 10,000 when `total` ≤ 10,000), and shows the smallest `effective_from` of that page. When `total` is 0, the page shows "Tidak ada versi terjadwal" and makes no second read (the API needs `page` ≥ 1). When `total` is above 10,000, the page shows "Tanggal tidak dapat ditentukan". The second response carries its own `total`. The page accepts the result only when `ceil(total of the second response / 100)` equals the page it asked for (it is still the last page) and the response holds exactly `total − (page − 1) × take` items (the endpoint reads rows and total in two queries, `settings/service_parameter.go:155`, `:162`, so `items` can be empty while `total` is 101). Otherwise (a version was added or cancelled between the two reads, for example 100 → 101) it reads again with the new total, once. A second mismatch shows "Tanggal tidak dapat ditentukan". A second response with `total` 0 shows "Tidak ada versi terjadwal" | `GET /api/app/settings/parameters/name_tidy.rules/versions?scope_level=global&status=scheduled&take=1`, then `…&page=<ceil(total/100)>&take=100` | `settings:read` | AC169 |
| Info `Alert` | Fixed text: "Nama dirapikan saat disimpan: spasi berlebih dihapus dan huruf awal tiap kata menjadi kapital. Aturan ini berlaku untuk nama karyawan, nama panggilan, tempat lahir, nama akun, dan nama posisi. Nama yang sudah tersimpan berubah hanya saat nama itu disimpan lagi." | – | `settings:read` | AC153, AC157 |
| Kata pengecualian (textarea) | `fixed_words`, one per line; help text under the field (Q3, kept as the user chose it); under it a second muted line: "Kata bertitik dan kata kapital pendek (jika ada kata lain di luar daftar yang memakai huruf kecil) tetap ditulis seperti diketik, dan menang atas daftar ini. Contoh: Ahmad AL Faruq tetap AL meski daftar memuat al. bin AL menjadi bin al, dan a PT menjadi A Pt, karena kata di luar daftar harus punya huruf kecil yang tetap kecil setelah dirapikan."; counter "n dari 200 kata" | form field | `settings:manage` + `company:access:all` | AC169, AC175, AC176 |
| Batas huruf kapital pendek (input) | `short_capitals_max_letters`; help text: "Kata kapital sepanjang ini atau lebih pendek tetap kapital jika ada kata di luar daftar yang punya huruf kecil yang tetap kecil setelah dirapikan, misalnya Budi PT tetap Budi PT, tetapi a PT menjadi A Pt. Isi 0 untuk mematikan." | form field | same | AC156, AC169 |
| Berlaku Mulai (date picker) | `earliest_effective_from` is the lower bound and the default | `GET /api/app/settings/parameters/name_tidy.rules` | `settings:read` | AC169 |
| Alasan (textarea, required) | – | form field | `settings:manage` + `company:access:all` | AC169 |
| Simpan | `scope_level` `global`, `value`, `effective_from`, `reason`, `idempotency_key` | `POST /api/app/settings/parameters/name_tidy.rules/versions` | `settings:manage` + `company:access:all` (service check, Settings BR27) | AC169, AC176 |
| Setel Ulang | – | resets the form to the current value; asks "Buang perubahan?" when the form changed (DS-O05) | – | – |
| Link "Lihat Riwayat Versi" | – | → `/system-settings/parameters/name_tidy.rules`, where a maker corrects or cancels a scheduled version | `settings:read` | – |

A viewer without both change keys sees the summary and the `Alert`. The fields show the current value as read-only text, and the footer has no "Simpan" (AC169). The form starts with the current value: one word per line in the stored order.

Browser checks, for a fast answer only (the server decides, AC176): a line with a space inside, also a no-break space or another Unicode separator or control character (`data.md` → Name tidy-up: one word definition for the schema, the page, and `Tidy`) → "Baris n: tulis satu kata tanpa spasi."; a line over 30 characters → "Baris n: kata terlalu panjang (maksimal 30 huruf)."; two lines with the same match key (BR72; the page uses the same rune mapping as the loader) → "Baris n: kata ini sudah ada di baris m."; over 200 words → "Daftar terlalu panjang (maksimal 200 kata)."; a number outside 0 to 10 → "Isi angka 0 sampai 10.". Server errors map to fields: `422` on `value` shows under the field that the message names, and an index in a word-list error shows as "Baris index+1"; `422` on `effective_from` and `reason` as in the Settings version form; `403` shows the toast "Anda tidak punya akses untuk mengubah aturan perapian nama."; `409` shows a toast and reloads.

### States (name tidy-up)

| Region | Loading | Empty | Error | No permission |
|---|---|---|---|---|
| Summary | line skeleton | "Aturan belum diatur. Menyimpan nama gagal sampai aturan diisi." (BR79: with no value a name save answers 500, so this state means a deployment problem; the catalog sync writes the first value) | `Alert` "Aturan perapian nama gagal dimuat." + "Coba Lagi" | route guard (`settings:read`) |
| Summary, stored value breaks the parameter schema | – | – | `Alert` "Nilai tersimpan tidak valid. Menyimpan nama gagal sampai aturan diperbaiki." (BR79: an effective version whose value breaks the schema makes a name save answer 500) | – |
| Form | field skeleton | – (the form always shows; an empty word list is a valid value) | First load: `Alert` "Form gagal dimuat." + "Coba Lagi". After a failed re-read the form stays mounted with its draft and shows "Data terbaru gagal dimuat. Form tetap menampilkan data terakhir." with "Coba Lagi"; the summary shows its own error beside the last data | read-only text, no "Simpan" |

### Permission matrix (name tidy-up)

| Action | Viewer (`settings:read`) | Maker (+ `settings:manage`) | Group maker (+ `company:access:all`) | Other account |
|---|---|---|---|---|
| Open the tab and read the rules | allow | allow | allow | deny (route guard) |
| Save a new version | deny | deny | allow | deny |

The parameter is global, so a save needs both keys (Settings BR27, AC33). The page shows the form and "Simpan" only when the account holds both keys (`settings-access.ts`). The API stays the authority and answers 403.

### Other screens

No other screen changes. The employee create and edit forms, the own profile, the User menu, and the RBAC position screens show the value that the API returns, so after a save they show the tidy text (BR75). They hold no new field, button, or message.

## Permission matrix

Role × action. A system position passes every check; it is not listed.

| Action (permission) | HR viewer | HR operator | HR state owner | Master data administrator | Import uploader | Import approver | Any active account |
|---|---|---|---|---|---|---|---|
| read list and detail (`employee:read`) | allow | allow | allow | deny | allow | allow | deny |
| create employee (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| edit data (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| change state (`employee:status:change`) | deny | deny | allow | deny | deny | deny | deny |
| re-enable an account (`employee:manage`) | deny | allow | deny | deny | deny | deny | deny |
| reveal NIK and addresses (`employee:sensitive:read`, r2, planned) | deny | deny | deny | deny | deny | deny | deny |
| edit NIK and addresses (`employee:manage` and `employee:sensitive:read`, r2, planned) | deny | deny | deny | deny | deny | deny | deny |
| create a position and a Jabatan through an import row (`system:position:manage` and `system:role:manage` of the uploader, r2, planned) | deny | deny | deny | deny | deny | deny | deny |
| status reasons list (`master-data:manage`) | deny | deny | deny | allow | deny | deny | deny |
| download template, upload, submit (`employee:import`) | deny | deny | deny | deny | allow | deny | deny |
| read every batch of the companies in scope (`employee:import` or `employee:import:approve`) | deny | deny | deny | deny | allow | allow | deny |
| continue, submit, or cancel the batch that the own account uploaded (`employee:import`) | deny | deny | deny | deny | allow | deny | deny |
| approve or reject a batch (`employee:import:approve`) | deny | deny | deny | deny | deny | allow | deny |
| change own password (none) | allow | allow | allow | allow | allow | allow | allow |

The three r2 rows show `deny` for every role of the table on purpose: no role of the table holds these keys; the deployment grants them to a Jabatan (an HR operator that must edit NIK holds both keys). A system position passes. The columns "Import uploader" and "Import approver" are roles that hold the key shown, plus `employee:read` (a dependency of both keys). One account may hold both keys; then it also approves its own batch (user decision Q3: RBAC only). A role that holds several keys sees the union. The HR operator also needs the keys of the Jabatan that the new account gets (BR13 of `organization`).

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
| create (r2) | The same fields; `email` is optional (empty string becomes no email); 422 for the domain `no-email.invalid` → `email` | – | planned |
| edit data (r2) | Adds `birth_place`, `religion`, `marital_status`, `blood_type`, `grade`, `employee_class`, `job_level`, and (with the key) `nik`, `address_id_card`, `address_residential`; NIK: 16 digits | 403 sensitive without key → form message; 422 → fields | planned |
| import upload (r2) | Adds `company_code` and `work_arrangement` for a Talenta file; the size limit is 5 MiB; 400 `IMPORT_PARAMETERS_REQUIRED` → the two selects | as the row below | planned |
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

---

# Delta 2026-12-24: account links and no secrets at create (planned)

Rules: [README.md](README.md) → Delta 2026-12-24 (EA rows) and [`auth/README.md`](../auth/README.md) → AA rows. The dialog, the bulk run, the result page, the state line, the filter, and the wording are designed in
[`auth/ui.md`](../auth/ui.md) → "Change 2026-12-24"; this file does not copy them. It lists what changes on the `employee` screens.

## EA Screen design decisions

| Screen | Task | Floorplan | Change | Rule |
|---|---|---|---|---|
| `/employee` list | HR finds accounts that wait for activation and picks up to 200 for a link run | List report, paged (unchanged) | + checkbox column, selection menu "Aksi", filter and column "Status Akun" | DS-F02, DS-G02, DS-G05 |
| `/employee/new` | HR creates an employee | Object page, create mode (unchanged) | The success message changes; no field changes | DS-F03, DS-M01 |
| `/employee/$id` group "Akun" | HR reads the account state and makes or voids a link | Object page, display (unchanged) | + state line, "Buat Tautan", "Batalkan Tautan" | DS-F03, DS-B01 |
| Batch detail (PUBLISHED) | The uploader reads the result | Object page (unchanged) | The credential download goes away for new batches; a link to the list filter appears | DS-B01 |
| `/me/change-password` | An account with the flag sets a password | Single form page (unchanged) | none | – |

List mode: unchanged, paged 25 (Q13). The selection and the result page: [`auth/ui.md`](../auth/ui.md) → List modes.

## EA Elements

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| List: checkbox column, "Pilih semua hasil filter", menu "Aksi" with "Buat Tautan Akun" | see `auth/ui.md` → `/employee` list | `GET /api/app/employee/employees/selection`, `POST /api/app/employee/account-links/bulk` | `employee:manage` (the column and the menu hide without it) | AA-AC19, AA-AC20 |
| List: filter and column "Status Akun" | `account_state` | `GET /api/app/employee/employees?account_state=...` | `employee:read` | AA-AC28 |
| Create: success message | Toast "Karyawan dibuat". The detail opens with an information `Alert` in the group "Akun": "Akun belum bisa dipakai masuk. Buat tautan aktivasi dan kirim ke karyawan." The old text about the default password goes away | – | `employee:manage` | EA-AC1 |
| Detail: group "Akun" | state line, "Buat Tautan", "Batalkan Tautan" | see `auth/ui.md` → group "Akun" | `employee:read`, `employee:manage` | AA-AC28 |
| Batch detail, PUBLISHED summary | The existing counts, plus the line "<n> akun dibuat. Buat tautan aktivasi dari Daftar Karyawan." and a link "Lihat Akun Belum Diaktivasi" to `/employee?account_state=NOT_ACTIVATED`. `<n>` is the existing `created_count` of the batch (a fixed fact of the publish). The design keeps no permanent batch-to-employee relation (the staged rows with `employee_id` are deleted at the final state, `employee/data.md:182`), so a live count of "still waiting" is not possible and the screen does not claim one. The text does not show the current state of any employee, so it reveals nothing outside the reader's scope (aa2-s1-F3, aa2-s1-F4). The line shows when `<n>` is above 0 | – | `employee:import` or `employee:import:approve` | EA-AC4 |
| Batch detail, "Unduh Daftar (sekali)" button (existing, r2b) | Shown **only** when `credentials_available` is true, that is for a batch published before the release. A new batch never shows it. The confirm text stays | `GET /api/app/employee/import/batches/{id}/credentials` (kept to drain, then removed) | `employee:import`, uploader only | EA-AC3 |
| Approve dialog text (line 231 of the r3 section, **superseded**) | The old line "Setiap akun mendapat kata sandi acak sendiri. Pengunggah mengunduh daftarnya satu kali setelah batch selesai." goes. New line: "Akun dibuat tanpa kata sandi. Setelah batch selesai, buat tautan aktivasi dari Daftar Karyawan dan kirim ke tiap karyawan." The file download sentence stays only on the detail of a batch that still holds a file (aa-s3-F11) | `POST .../approve` (unchanged) | `employee:import:approve` | EA-AC3 |
| Old file group texts (the Alerts of AC115 and AC116, for a batch that still holds a file) | The advice "gunakan reset kata sandi di menu Pengguna" changes to "minta HR membuat tautan aktivasi untuk karyawan yang belum masuk" (the reset route is removed) | – | `employee:import` (uploader) | EA-AC3 |
| Alert "Akun dinonaktifkan" and button "Aktifkan Kembali Akun" (existing) | unchanged. The Alert text now says "…karena kata sandi tidak diatur dalam batas waktu." (it also covers an unactivated account) | `POST /employees/:id/account/reactivate` | `employee:manage` | EA-AC5 |

The text of the Alert "Akun dinonaktifkan" changes from "kata sandi default tidak diganti" to "kata sandi tidak diatur" because the account may never have had a default password (DS-W07: one name for one meaning).
The column "Status Akun" and the field "Status Akun" in the group "Akun" use the same term; the old header field "Status Akun" of the detail (the account status ACTIVE, PENDING, SUSPENDED) is renamed "Akses Akun" to avoid two meanings under one name.

## EA Permission matrix additions

| Action | `employee:manage` | `employee:read` only | `employee:import` only |
|---|---|---|---|
| Checkbox column, "Aksi", bulk run | allow | deny | deny |
| Make or void a link (single) | allow | deny | deny |
| Filter and column "Status Akun" | allow | allow | allow (`employee:import` depends on `employee:read`, permissions.yaml:68-73) |
| Download a credential file made before the release | deny | deny | allow (uploader only, as today) |

`employee:import` and `employee:import:approve` both depend on `employee:read`, so a holder of either key reads the list and sees the filter and the column. The link actions still need `employee:manage` (aa-s3-F12, aa-s2-F9).

## EA States additions

| Region | State | Text |
|---|---|---|
| List, filter "Status Akun" with no result | no match | "Tidak ada karyawan dengan status akun ini." (DS-G06) |
| List, selection | 0 selected | the menu "Aksi" shows **disabled** for a holder of `employee:manage` (DS-G05); the count line is not shown. A holder without `employee:manage` sees no column and no menu |
| Batch detail | PUBLISHED with `created_count` 0 | the line about links is not shown |
