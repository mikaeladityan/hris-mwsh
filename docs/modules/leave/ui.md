# Leave — UI

Design rules: `docs/DESIGN.md` (DS-W01 to DS-W11 and the Glossary apply). Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md). Flows: [flow.md](flow.md).
Feature code: `apps/web/src/features/leave/`. Routes: `apps/web/src/app/(employee)/me/permohonan/saldo` (employee shell, tab of the `Permohonan` page, [ADR 0039](../../architecture/0039-employee-shell-minimal.md)) and `apps/web/src/app/(application)/cuti/` plus `apps/web/src/app/(application)/master-data/jenis-cuti` (backoffice shell, mobile-first per DS-L02).
QA report (black box per AC): `docs/qa/<date>-time-off.md`, written by the QA group of the plan. Every item below is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

The browser never calls the API (ADR 0033): a server function of the BFF calls each endpoint. The employee tab `Saldo Cuti` lives in the shell page that [`permohonan` ui.md](../permohonan/ui.md) owns.

## Screen design decisions

| Decision | Choice | Reason |
|---|---|---|
| Task of the employee tab | An employee checks how many leave days remain, when they lapse, and what changed | A few times a month, on a phone |
| Floorplan `/me/permohonan/saldo` | Fiori **object page, display**, phone form: two balance cards (Cuti Tahunan, Cuti Pengganti), a "Akan Hangus" line, then the history as a list. No primary action on this tab. The link `Buat Permohonan` of the shell page stays the one primary action | DS-F03, DS-B01 |
| History list loading mode (user decision 2026-12-24, Q1) | Infinite scroll, no virtualization, at most 100 rows loaded, like `Pengumuman` | `AGENTS.md` → Open decisions |
| Balance wording | Days with one decimal and a unit: "18 hari", "0,5 hari". Never "unit" or "setengah hari" as a number. The server sends half-day units. The client divides by 2 for display only | BR2 |
| Lapse line | "6 hari hangus pada 10 September 2027" for the earliest lot with a balance. No line when nothing lapses | BR4 |
| Floorplan `/cuti/saldo` | Fiori **list report**, **paged** (page, take 25, URL state). Filters in a filter dialog (Perusahaan, Divisi, Status Karyawan, Cari Karyawan). Identifier first (`Nomor Karyawan`). Row action menu | user decision 2026-12-24, Q1; DS-F02, DS-G01, DS-G02, DS-G04 |
| Primary action of `/cuti/saldo` | `Unggah Penyesuaian` beside the title (opens `/cuti/penyesuaian/unggah`) | DS-B01 |
| Floorplan `/cuti/saldo/$employeeId` | Fiori **object page, display**: header (name, number, status), two balance cards, section "Rincian Saldo" (open groups of days with `Sisa` and `Hangus Pada`), section "Riwayat" (the ledger, **paged**, take 25). Primary action `Sesuaikan Saldo` in the header | DS-F03, DS-B01 |
| Adjust as a side panel | `Sesuaikan Saldo` opens a side panel with 3 fields (Jenis Saldo, Jumlah Hari, Alasan). Few fields, the user keeps the context of the balance | DS-F04 |
| Adjust refusal for own balance | The button is hidden when the viewer is the employee. The API still refuses with 403 | BR15, AC19 |
| Upload page `/cuti/penyesuaian/unggah` | Fiori **wizard** in three steps: `Pilih Berkas` (file and the one reason), `Tinjau` (the preview with the row issues), `Ringkasan` (a read-only summary of counts and the reason). The submit `Jalankan Penyesuaian` is on the summary step (DS-F05). Primary action changes per step: `Lanjut`, `Lanjut`, `Jalankan Penyesuaian`. After submit the user goes to the status page `/cuti/penyesuaian/$importId` that shows the progress | DS-F03, follows the import platform wizard |
| Upload history `/cuti/penyesuaian` | List report, **paged**, columns: `Waktu`, `Diunggah Oleh`, `Alasan`, `Baris Berhasil`, `Baris Dilewati`, `Status`. Primary action `Unggah Penyesuaian` | DS-F02, DS-G01 |
| Leave types `/master-data/jenis-cuti` | List report, **paged**, one row per type. Create and edit on an **object page** `/master-data/jenis-cuti/baru` and `/master-data/jenis-cuti/$id` (about 10 fields in three groups: DS-F04). Deactivate by a row action, not delete | user decision 2026-12-24, Q5, Q1; D11 |
| Numbers per type | The type page shows the current Settings values as read-only lines with a link `Atur di Pengaturan` (the values are versioned with maker-checker in Settings, not edited here) | user decision 2026-12-24, Q3 |
| Messages | Success: toast ("Saldo disesuaikan", "Penyesuaian dijalankan", "Jenis cuti disimpan"). Field problem: at the field. Page state: `Alert` (for example a running upload). Lost answer: DS-M07 with the same idempotency key | DS-M01, DS-M07, DS-W11 |
| Empty states | Employee history: "Belum ada riwayat saldo". Balance list with filter: "Tidak ada karyawan untuk filter ini" with `Reset Filter`. Upload history: "Belum ada unggahan" | DS-G06, DS-W05 |

## Names (DS-W06 to DS-W11)

| Meaning | UI text | Never write | Source |
|---|---|---|---|
| The balance | Saldo Cuti | Leave balance, Kuota | Glossary term to add |
| The two buckets | Cuti Tahunan, Cuti Pengganti | Annual, Compensatory, Comp-off | BR1, BR14 |
| One group of days with one lapse date | "Hangus Pada" column, section "Rincian Saldo" | Lot, Batch (developer terms) | DS-W06 |
| The balance kind | Jenis Saldo | Bucket | DS-W06 |
| Days that lapse | Hangus | Expired, Kedaluwarsa for balance days (Kedaluwarsa is a request status) | BR4 |
| Days held for a pending request | Ditahan | Hold, Blokir | BR7 |
| Available days | Tersedia | Sisa bersih | BR7 |
| HR correction | Penyesuaian | Koreksi, Adjust | BR15 |
| Upload | Unggah Penyesuaian | Import | `docs/DESIGN.md` Glossary |
| Ledger entry kinds | Pemberian (GRANT), Ditahan (HOLD), Dipakai (USE), Dilepas (RELEASE), Hangus (EXPIRE), Penyesuaian (ADJUST), Kredit Cuti Pengganti (COMP_CREDIT), Dibawa (CARRY), Pembalikan (REVERSAL) | the enum codes | BR1 |
| The Data Master list | Jenis Cuti/Izin | Leave Type | user decision Q5 |

New terms go to the Glossary in a plan task.

## Screen flow

```mermaid
flowchart LR
  tab["/me/permohonan/saldo"] -->|"row"| tab
  bal["/cuti/saldo"] -->|"row"| emp["/cuti/saldo/$employeeId"]
  emp -->|"Sesuaikan Saldo"| adj{{"Adjust side panel"}}
  bal -->|"Unggah Penyesuaian"| up["/cuti/penyesuaian/unggah"]
  hist["/cuti/penyesuaian"] -->|"Unggah Penyesuaian"| up
  up -->|"Jalankan Penyesuaian"| st["/cuti/penyesuaian/$importId"]
  st --> hist
  types["/master-data/jenis-cuti"] -->|"Tambah or row"| typePage["/master-data/jenis-cuti/$id"]
```

Entry points: an employee opens the bottom nav `Permohonan`, then the tab `Saldo Cuti`. HR opens the sidebar group "Cuti dan Lembur", items `Saldo Cuti` and `Riwayat Unggah`. A Data Master manager opens `Data Master`, item `Jenis Cuti/Izin`.

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/me/permohonan/saldo` | Own balances and history | none (own rows) | none | implemented |
| `/cuti/saldo` | HR list of balances | `leave:balance:read` | open, upload (`leave:balance:adjust`) | implemented |
| `/cuti/saldo/$employeeId` | HR detail of one balance and its ledger | `leave:balance:read` | adjust (`leave:balance:adjust`) | implemented |
| `/cuti/penyesuaian` | History of uploads | `leave:balance:adjust` | upload | implemented |
| `/cuti/penyesuaian/unggah` | Upload wizard | `leave:balance:adjust` | preview, execute | implemented |
| `/cuti/penyesuaian/$importId` | Progress and result of one upload (own uploads only) | `leave:balance:adjust` | none | implemented |
| `/master-data/jenis-cuti` | List the leave types | `master-data:manage` | create, deactivate (`master-data:manage` and all-company access) | implemented |
| `/master-data/jenis-cuti/baru`, `/master-data/jenis-cuti/$id` | Create and edit one type | `master-data:manage` | save (`master-data:manage` and all-company access) | implemented |

## Elements

### Own balance tab `/me/permohonan/saldo`

Floorplan: object page, display, phone.

```wireframe
Top bar | Permohonan | Bell
Tabs | Pengajuan | Saldo Cuti @primary | Lembur
Card | Cuti Tahunan | 18 hari tersedia | 6 hari ditahan
Line | 6 hari hangus pada 10 September 2027
Card | Cuti Pengganti | 1 hari tersedia
Heading | Riwayat
Row | 10 Mar 2026 | Pemberian | +12 hari
Row | 11 Jan 2027 | Ditahan | -3 hari
Bottom nav | Beranda | Jadwal | Absensi | Permohonan @primary | Akun
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Balance cards | `bucket`, `balance_units`, `held_units`, `available_units` | load → `GET /api/app/leave/me/balances` | none | AC7, AC24 |
| Lapse line | `next_expiry` (`expires_on`, `units`) | from the same call | none | AC4 |
| History row | `occurred_on`, `kind`, `units`, `reference_label` | load more → `GET /api/app/leave/me/ledger?cursor` | none | AC24, AC26 |

### Balance list `/cuti/saldo`

Floorplan: list report, paged.

```wireframe
Title | Saldo Cuti | Unggah Penyesuaian @primary
Toolbar | Cari | Filter
Table | Nomor Karyawan | Nama | Cuti Tahunan | Cuti Pengganti | Ditahan | Hangus Terdekat | Aksi
Pager | 1 2 3
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `employee_number`, `employee_name`, `annual_units`, `comp_units`, `held_units`, `next_expiry_on` | load → `GET /api/app/leave/balances?page&take&search&company_id&division_id&status` | `leave:balance:read` | AC24 |
| Row action `Lihat Rincian` | – | → `/cuti/saldo/$employeeId` | `leave:balance:read` | AC24 |
| Unggah Penyesuaian | – | → `/cuti/penyesuaian/unggah` | `leave:balance:adjust` | AC20 |
| Employee filter lookup | `id`, `employee_number`, `name` | `GET /api/app/leave/lookups/employees` | `leave:balance:read` | AC24 |

### Balance detail `/cuti/saldo/$employeeId`

Floorplan: object page, display. Ledger paged.

```wireframe
Title | Reffy (EMP-0123) | Sesuaikan Saldo @primary
Card | Cuti Tahunan | 18 tersedia | 24 saldo | 6 ditahan
Card | Cuti Pengganti | 1 tersedia
Heading | Rincian Saldo
Table | Jenis Saldo | Periode | Sisa | Hangus Pada
Heading | Riwayat
Table | Tanggal | Jenis | Jumlah | Referensi | Oleh | Alasan
Pager | 1 2
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, cards | `employee_*`, `balances` | load → `GET /api/app/leave/balances/{employee_id}` | `leave:balance:read` | AC7, AC24 |
| Rincian Saldo | `lots` (`bucket`, `period_start`, `period_end`, `units_left`, `expires_on`) | from the same call | `leave:balance:read` | AC4, AC6 |
| Riwayat | `entries` (`occurred_on`, `kind`, `units`, `reference`, `actor_name`, `reason`) | load → `GET /api/app/leave/balances/{employee_id}/ledger?page&take` | `leave:balance:read` | AC26 |
| Sesuaikan Saldo | `bucket`, `days`, `reason` | `POST /api/app/leave/balances/{employee_id}/adjustments` | `leave:balance:adjust` | AC18, AC19 |

Adjust side panel fields: `Jenis Saldo` (radio: Cuti Tahunan, Cuti Pengganti), `Jumlah Hari` (number in steps of 0.5, positive or negative, not 0), `Alasan` (10 to 1,000 characters). Primary `Simpan Penyesuaian`. Refusal texts: "Saldo tidak boleh kurang dari 0." (422), "Kamu tidak dapat menyesuaikan saldo sendiri." (403).

### Upload wizard `/cuti/penyesuaian/unggah`

Floorplan: wizard.

```wireframe
Steps | Pilih Berkas @primary | Tinjau | Ringkasan
Link | Unduh Templat
File | Berkas CSV
Textarea | Alasan untuk semua baris
Bar | Batal | Lanjut @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Template link | CSV with BOM and CRLF | `GET /api/app/leave/adjustment-imports/template` | `leave:balance:adjust` | AC20 |
| Step 1 `Lanjut` | `file`, `reason` | `POST /api/app/leave/adjustment-imports/preview` (multipart) | `leave:balance:adjust` | AC20, AC21 |
| Step 2 preview | counts, `issues` (`row`, `code`), first valid rows | from the preview answer | `leave:balance:adjust` | AC20, AC21, AC22 |
| Step 3 summary | `valid_rows`, `skipped_rows`, `reason` (read only) | from the preview answer | `leave:balance:adjust` | AC20 |
| Step 3 `Jalankan Penyesuaian` | `import_id` | `POST /api/app/leave/adjustment-imports/execute` | `leave:balance:adjust` | AC20, AC23, AC27 |
| Status page | `state`, `progress`, `result` | poll → `GET /api/app/leave/adjustment-imports/{import_id}/status` every 1 s | `leave:balance:adjust` | AC23 |

Step 3 `Jalankan Penyesuaian` is disabled when `valid_rows` is 0. A row with an issue shows in a table with the issue text, never as a toast. The issue texts are in Indonesian per code: `REQUIRED_MISSING` "Kolom wajib masih kosong", `EMPLOYEE_NOT_FOUND` "Nomor karyawan tidak ditemukan" (the same code and text for a number that does not exist and for an employee outside the access list of the actor, S05), `EMPLOYEE_INACTIVE` "Karyawan tidak aktif", `DUPLICATE_EMPLOYEE` "Nomor muncul lebih dari sekali", `DAYS_INVALID` "Hari harus berupa angka", `DAYS_STEP` "Hari harus kelipatan 0,5", `DAYS_ZERO` "Hari tidak boleh 0", `WOULD_GO_NEGATIVE` "Saldo akan kurang dari 0", `SELF_ADJUST` "Tidak dapat menyesuaikan nomor sendiri".

### Upload history `/cuti/penyesuaian`

Floorplan: list report, paged.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `created_at`, `actor_name`, `reason`, `applied_rows`, `skipped_rows`, `state` | load → `GET /api/app/leave/adjustment-imports?page&take` | `leave:balance:adjust` | AC20, AC23 |
| Unggah Penyesuaian | – | → `/cuti/penyesuaian/unggah` | `leave:balance:adjust` | AC20 |

A run shows only to the account that made it, for every role including Admin (BR18). The run record is removed after 7 days (import platform). The history reads the summary from `leave_adjustment_runs` ([data.md](data.md)), not from the run record.

### Leave types `/master-data/jenis-cuti`

Floorplan: list report, paged. Create and edit open the object page of the type.

```wireframe
Title | Jenis Cuti/Izin | Tambah Jenis @primary
Table | Kode | Nama | Mengurangi Saldo | Berbayar | Dokumen | Status | Aksi
Pager | 1
Page | Nama | Kode | Mengurangi Saldo | Berbayar | Aturan Dokumen | Hitung Hari Berdasarkan | Izinkan Setengah Hari | Menjadi Alasan Absensi | Khusus Gender
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `code`, `name`, `deducts`, `paid`, `document_rule`, `active` | load → `GET /api/app/leave/types?page&take&active` | `master-data:manage` | AC14 |
| Type page fields | `code`, `name`, `deducts`, `paid`, `document_rule`, `count_basis`, `allows_half_day`, `excuses_attendance`, `eligible_gender`, `sort_order` | create → `POST /api/app/leave/types` (with `idempotency_key`), edit → `PATCH /api/app/leave/types/{id}` | `master-data:manage` (and all-company access) | AC14, AC15 |
| Current numbers | `max_days_per_request`, `backdate_limit_work_days`, `attachment_from_day` (read only, effective today) | from the detail call `GET /api/app/leave/types/{id}` | `master-data:manage` | AC14, AC15 |
| Row action `Nonaktifkan`, `Aktifkan` | – | `POST /api/app/leave/types/{id}/deactivate`, `/activate` | `master-data:manage` and all-company access (`company:access:all`). A one-company manager does not see these row actions, and the API answers 403. The list stays readable for them | AC14 |

`code` is read only after the first save: a request snapshot and an integration name the type by its code (L048). A type used by a request cannot be deleted. The UI has no delete action (D11).

## Permission matrix

| Role | Own balance | Read any balance | Adjust a balance | Upload adjustments | Manage leave types |
|---|---|---|---|---|---|
| Employee | allow (own rows) | deny | deny | deny | deny |
| Atasan (no HR key) | allow (own rows) | deny (the balance snapshot shows in the request detail, [permohonan](../permohonan/ui.md)) | deny | deny | deny |
| HR | allow (own rows) | allow (company access list) | allow (not own balance) | allow | deny |
| Data Master manager (one company) | allow (own rows) | deny | deny | deny | read only (403 on write: a type is global) |
| Data Master manager (all-company access) | allow (own rows) | deny | deny | deny | allow |
| Admin | allow (own rows) | allow | allow (also HR balance) | allow (own uploads only in the history) | allow |

## Forms

| Form | Fields (names) | Validation | Source of the rule |
|---|---|---|---|
| Adjust balance | `bucket`, `days`, `reason` | `days` is a multiple of 0.5 and not 0. `reason` is 10 to 1,000 characters | BR15 |
| Upload reason | `reason`, `file` | `reason` is 10 to 1,000 characters. The file is CSV, 5 MiB at most | BR16, BR17 |
| Leave type | the type page fields above | `code` matches `^[a-z][a-z0-9_]{1,49}$`. `name` is 2 to 80 characters | BR11 |

Form schemas live in `packages/shared/src/leave/`. The adjustment form holds days and sends `days` (for example `0.5`) to the server, which converts to half-day units. The form never sends `units` (AC18). Responses carry `units` and the client divides by 2 for display. No `z.coerce`.

## URL state

| Route | Search params |
|---|---|
| `/cuti/saldo` | `page`, `take` (25), `search`, `company_id`, `division_id`, `status` |
| `/cuti/saldo/$employeeId` | `page`, `take` (25) for the ledger |
| `/cuti/penyesuaian` | `page`, `take` (25) |
| `/master-data/jenis-cuti` | `page`, `take` (25), `active` |
| `/cuti/penyesuaian/$importId` | none |
| `/me/permohonan/saldo` | none (infinite scroll state is not in the URL) |

## List loading modes

| Screen | Mode | Decided |
|---|---|---|
| `/me/permohonan/saldo` history | Infinite scroll, no virtualization, max 100 rows | user, 2026-12-24, Q1 |
| `/cuti/saldo`, ledger of `/cuti/saldo/$employeeId`, `/cuti/penyesuaian`, `/master-data/jenis-cuti` | Paged, take 25, in the URL | user, 2026-12-24, Q1 |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| Own balance tab | Skeleton cards | "Belum ada riwayat saldo" | `Alert` with `Coba Lagi` |
| Balance list and detail | Table skeleton | "Tidak ada karyawan untuk filter ini" with `Reset Filter` | `Alert` with `Coba Lagi`. 404 for an employee out of scope shows "Karyawan tidak ditemukan" |
| Upload wizard | Busy button while the preview runs | Step 2 with 0 valid rows: `Alert` "Tidak ada baris yang valid" and the button stays disabled | Errors 400 and 413 show "Berkas tidak dapat dibaca" or "Berkas melebihi 5 MiB" at the file field |
| Upload progress | Progress bar from `progress` | – | `failed` shows `Alert` "Sebagian penyesuaian sudah tersimpan. Lihat riwayat unggahan." |
| Leave types | Table skeleton | "Belum ada jenis cuti" | field errors at the field, 409 for a duplicate `code` at the `code` field |
