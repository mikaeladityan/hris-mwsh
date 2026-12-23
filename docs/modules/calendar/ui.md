# Calendar — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/calendar/`. Routes: `apps/web/src/app/(application)/calendar/`.
Every item is `planned`. Rules: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md).
All screens are backoffice screens (ADR 0037). QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-calendar.md`.

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Kalender `/calendar` | HR finds a calendar of a company; weekly | List report, paged, page size 20 (user, design round 1) | Side panel: 4 fields, one group | + Tambah Kalender | DS-F02, DS-F04 |
| Detail kalender `/calendar/$id` | HR reads the days of one year and the linked locations, then proposes a change; monthly | Object page (display) with tabs Hari and Lokasi | Calendar edit: side panel. Link a location: side panel (2 fields) | Ajukan Perubahan on both tabs (one primary action); Tautkan Lokasi is a secondary button on the tab Lokasi | DS-F03, DS-F04 |
| Perubahan Kalender `/calendar/changes` | A checker or a maker follows the requests; daily in the busy season | Worklist: tabs with counts, no filter row, paged, page size 25 (user, design round 1) | – | none | DS-F02 |
| Ajukan perubahan `/calendar/changes/new` | HR lists the days to add, move, change, or remove, and gives a reason; yearly and on a swap | Object page (create mode) with line items | Page: line items (DS-F04) | Ajukan (footer) | DS-F03, DS-F04 |
| Detail perubahan `/calendar/changes/$id` | A checker reads the items and the steps, then decides; per request | Object page (display) with a decision footer | – | Setujui / Tolak pair | DS-F03, DS-B03 |
| Sumber Hari Libur `/calendar/source` | HR reads the sync status, presses "Sinkronkan", or opens the SKB CSV import wizard; yearly and after a failure | Object page (display) with tabs Status and Data Sumber | The CSV import is its own wizard page `/calendar/source/import` (Q-IMP8). Built today: a side panel with one file field (T37); T64 replaces it after the platform merge | Sinkronkan | DS-F03, DS-F04 |
| Impor Hari `/calendar/changes/import` (planned, delta 2026-12-23) | HR uploads a CSV of extra holidays, special work days, and half days for several calendars, reviews the issues, and runs the import for the valid rows; a few times a year, more before a new year | Wizard, stand-alone page, 4 steps from the platform parts: Unggah, Pratinjau (the read-only review), Jalankan (progress), Hasil | – (no create or edit form) | The one primary button of the step: Unggah Berkas, Jalankan Impor, none (loader), Impor Berkas Baru | DS-F03, DS-F05, DS-B01, DS-M03, DS-M04 |
| Day types (Data Master) | A master data administrator keeps the list `day_type`; yearly | The list report `/master-data/day-types` in the Data Master submenu "Kalender & Jadwal" (Settings delta; tab and object name "Jenis Hari"). The privacy change categories list sits in the fifth submenu "Privasi" at `/master-data/privacy-change-categories` (user decision 2026-12-23) | The existing side panel | + Tambah | DS-F02, DS-F04 |

Recommendations and reasons:

| Decision | Choice | Reason |
|---|---|---|
| Where the days are shown | Tab `Hari` on the calendar detail, one year at a time, in full (no paging) | A calendar has under 100 days a year; the reader needs the whole year; the API takes a date range |
| Source value beside the override | The day table shows the effective value and a link "Lihat Perubahan" to the request. The request detail shows the source value, the new value, the proposer, the decider, and the time | BR26: the day list stays short and has one meaning (what applies). The history belongs to the request (design review c1-F5) |
| Edit of a day | None. A row has no edit action; "Ajukan Perubahan" opens the form with the row selected | BR4: no direct write |
| Approve | Confirm dialog without a password | An approval changes the calendar and cannot be undone (DS-M03); no password because the calendar change is not a sensitive value (README ASSUMPTION A3) |
| Where the sync lives | Its own screen `Sumber Hari Libur` | The sync is global and not tied to one calendar (BR33) |
| Menu | Sidebar group "Kalender" with three items: Kalender, Perubahan Kalender, Sumber Hari Libur | The routes differ in permission and purpose; each has its own guard (FS01) |
| Where the import starts | Menu item "Impor Hari (CSV)" in "Lainnya" of the list `/calendar` and of the page `/calendar/changes/new`. No sidebar item | The import spans several calendars and makes requests; DS-G01 puts import in "Lainnya"; a sidebar item would add a fourth entry for a yearly task |
| Wizard in a page, not a side panel | Page `/calendar/changes/import` | The wizard does not belong to one list row; it spans calendars (DS-F05) |
| Where the reason is typed | Step 1, beside the file | The reason goes with the upload and is stored in the run (job args hold ids only, J04). Step 2 stays read only (DS-F05) |
| Loader and queue | The execute runs in a River job (user decision Q-IMP1). Step 3 shows `ImportProgress` with a bar and polls the status every 1,000 ms. The upload shows a pending state | Platform BR11, BR19 |
| Template download | A button "Unduh Templat CSV" next to the file control in step 1; the same button in step 1 of `/calendar/source/import` | BR50, BR51; user requirement; platform glossary (DS-W07) |
| Review before run | Step 2 is the review. The run starts only after a confirm dialog that names the valid and the error counts. The run processes the valid rows only | User decision 2026-12-23 (Q-IMP2) |

## Screen flow

```mermaid
flowchart LR
  side(["Sidebar: Kalender"]) --> list["/calendar"]
  list -->|"+ Tambah Kalender"| cpanel[["Calendar panel"]]
  list -->|"row"| detail["/calendar/$id"]
  detail -->|"Ubah"| cpanel
  detail -->|"Ajukan Perubahan"| form["/calendar/changes/new"]
  detail -->|"Tautkan Lokasi"| lpanel[["Location panel"]]
  form -->|"Ajukan"| change["/calendar/changes/$id"]
  worklist["/calendar/changes"] -->|"row"| change
  change -->|"Setujui"| approve{{"Approve dialog"}}
  change -->|"Tolak"| reject{{"Reject dialog"}}
  src["/calendar/source"] -->|"Sinkronkan"| worklist
  src -->|"Unggah CSV SKB"| simp["/calendar/source/import"]
  simp -->|"Kembali"| src
  list -->|"Lainnya: Impor Hari (CSV)"| imp["/calendar/changes/import"]
  form -->|"Lainnya: Impor Hari (CSV)"| imp
  imp -->|"Kembali"| worklist
  imp -->|"link of a request"| change
```

Entry points. HR (maker): the sidebar group "Kalender" opens `/calendar`. A checker: the notification of a new request opens `/calendar/changes/$id`, or the tab "Menunggu Saya" of `/calendar/changes`. A sync run that proposes a request notifies the holders of step 1 and links to `/calendar/changes/$id`. A master data administrator: Data Master (Settings).

## Screens

| Route | Screen | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/calendar` | Kalender list | `calendar:read` | + Tambah Kalender (`calendar:manage`) | planned |
| `/calendar/$id` | Calendar detail, tabs Hari and Lokasi | `calendar:read` | Ajukan Perubahan, Ubah, Tautkan Lokasi (`calendar:manage`) | planned |
| `/calendar/changes` | Worklist | `calendar:read` | – | planned |
| `/calendar/changes/new` | Request form | `calendar:manage` | Ajukan (`calendar:manage`) | planned |
| `/calendar/changes/$id` | Request detail | `calendar:read` | Setujui, Tolak (`calendar:approve`, current step); Batalkan Permintaan (`calendar:manage`, the maker) | planned |
| `/calendar/source` | Sync status and source data | `calendar:read` | Sinkronkan, Unggah CSV SKB (`calendar:manage`) | planned |
| `/calendar/source/import` | Import wizard for the source CSV | `calendar:manage` | Unduh Templat CSV, Unggah Berkas, Jalankan Impor (`calendar:manage`) | planned |
| `/calendar/changes/import` | Import wizard for entries | `calendar:manage` | Unduh Templat CSV, Unggah Berkas, Jalankan Impor (`calendar:manage`) | planned |

## Elements

### List `/calendar`

Floorplan: list report, paged.

```wireframe
Sidebar @sidebar | Kalender | + Tambah Kalender @primary
Cari nama | Perusahaan | Status
Table: Nama | Perusahaan | Default | Ikuti Sumber | Lokasi | Status | ⋮ @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `name`, `company.name`, `is_default`, `follows_source`, `location_count`, `active` | open → `/calendar/$id`; `GET /api/app/calendar/calendars?search&company_id&active&page&take` | `calendar:read` | AC1 |
| Search, Perusahaan, Status | – | filter (URL) | `calendar:read` | – |
| + Tambah Kalender | – | → Calendar panel (create) | `calendar:manage` | AC1 |
| Row menu "Ubah" | – | → Calendar panel (edit) | `calendar:manage` | – |
| Row menu "Nonaktifkan" | – | `PATCH /api/app/calendar/calendars/{id}` with `active`; 409 shows the toast "Kalender masih dipakai. Lepas lokasi atau pilih kalender default lain dulu." | `calendar:manage` | AC2 |
| Header menu "Lainnya" → "Impor Hari (CSV)" | – | → `/calendar/changes/import` | `calendar:manage` | AC69 |

### Calendar panel (side panel)

| Element | Data sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Fields | `company_id` (combobox, create only; options from `GET /api/app/settings/lookups/companies`), `name`, `is_default` (switch), `follows_source` (switch), `active` (edit only) | create `POST /api/app/calendar/calendars`; edit `PATCH /api/app/calendar/calendars/{id}`; 409 on a duplicate name shows "Nama kalender sudah dipakai." at the field; a second default shows "Perusahaan sudah punya kalender default." | `calendar:manage` | AC1, AC50 |

### Detail `/calendar/$id`

Floorplan: object page, display. Header: the calendar name, a status badge, and the primary action of the active tab.

```wireframe
Sidebar @sidebar | Kalender Kantor | Aktif | Ajukan Perubahan @primary
Perusahaan | Default | Ikuti Sumber | Alur persetujuan
Tab: Hari | Lokasi
Tahun: 2027 ▾
Table: Tanggal | Hari | Efek | Jenis | Nama | Jam | Berlaku untuk | Asal | Status | Perubahan @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Key facts (5) | `company.name`, `is_default`, `follows_source`, `active`, last sync time | – | `calendar:read` | AC1 |
| Approval flow | the steps of the effective workflow version (`approver_permission` label, `time_limit_hours`) | `GET /api/app/calendar/calendars/{id}` | `calendar:read` | AC8 |
| Select Tahun | `from`, `to` of the year | reload | `calendar:read` | – |
| Tab Hari, table | `entry_date`, weekday, `effect` (Libur, Masuk, Setengah Hari), `day_type.name`, `name`, `work_from`, `work_until`, `employee_types[]`, `origin` (Sumber, Manual), `status`, and a link "Lihat Perubahan" to `created_by_change_id` (and `cancelled_by_change_id` for a cancelled row) | `GET /api/app/calendar/calendars/{id}/entries?from&to&include_cancelled` | `calendar:read` | AC4, AC16, AC41 |
| Switch "Tampilkan yang dibatalkan" | – | `include_cancelled` | `calendar:read` | AC16 |
| Row menu "Ajukan Perubahan" | – | → `/calendar/changes/new?calendar_id&entry_id` | `calendar:manage` | AC41 |
| Tab Lokasi, table | `location.name`, `location.time_zone`, `period` (from, to), `status` (Berlaku, Akan Berlaku, Ditutup) | `GET /api/app/calendar/calendars/{id}/assignments` | `calendar:read` | AC19 |
| Button Ajukan Perubahan (the one primary action of the page, on both tabs) | – | → `/calendar/changes/new?calendar_id` | `calendar:manage` | AC4 |
| Button Tautkan Lokasi (secondary, tab Lokasi only) | – | → Location panel | `calendar:manage` | AC19 |
| Header menu "Ubah" | – | → Calendar panel (edit) | `calendar:manage` | – |

Empty states: "Belum ada hari pada tahun 2027." with the action "Ajukan Perubahan" for a maker; "Belum ada lokasi yang memakai kalender ini." with "Tautkan Lokasi".

### Location panel (side panel)

| Element | Data sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Fields | `location_id` (combobox of the locations of the company; `GET /api/app/settings/lookups/locations?company_id`), `start_date` | `Tambahkan` → `POST /api/app/calendar/location-assignments` with `calendar_id`; 422 for a company mismatch or a begun date shows the message at the field | `calendar:manage` | AC19, AC20, AC21 |

### Worklist `/calendar/changes`

Floorplan: worklist, no filter row. Tabs with counts: "Menunggu Saya", "Saya Ajukan", "Selesai".

```wireframe
Sidebar @sidebar | Perubahan Kalender
Tab: Menunggu Saya (2) | Saya Ajukan (1) | Selesai
Table: Diajukan | Kalender | Pengaju | Ringkasan | Langkah | Status @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tabs | `counts.waiting_me`, `counts.mine`, `counts.decided` | switch tab (URL `scope`) | `calendar:read`; the tab "Menunggu Saya" shows only for a holder of an approver key | AC28 |
| Table row | `submitted_at`, `calendar.name`, `maker.name` or "Sistem" for the origin SYNC, `item_count`, `current_step`, `status` | open → `/calendar/changes/$id`; `GET /api/app/calendar/changes?scope&page&take` | `calendar:read` | AC4, AC37 |

### Page `/calendar/changes/new`

Floorplan: object page, create mode, line items (DS-F04). Footer: Ajukan (primary) and Batal. A guard asks "Buang perubahan?" before the page is left with changes (DS-O05).

```wireframe
Sidebar @sidebar | Ajukan Perubahan Kalender
Kalender | Alasan
Alur persetujuan: Langkah 1 ... @muted
Table: Aksi | Tanggal | Efek | Jenis | Nama | Jam | Berlaku untuk | ⋮ @table
+ Tambah Baris
Batal | Ajukan @primary
```

| Element | Data sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Fields | `calendar_id` (select), `reason` (required, 1 to 500 characters) | – | `calendar:manage` | AC3 |
| Approval flow | the steps of the effective workflow for the calendar (read only) | `GET /api/app/calendar/calendars/{id}` | `calendar:read` | AC8 |
| Item table | per row: `action` (Tambah, Pindah, Ubah, Hapus), `entry_id` (select of live entries; Pindah, Ubah, Hapus), `entry_date` (new date for Tambah and Pindah), `effect`, `day_type_id`, `name`, `work_from`, `work_until` (Setengah Hari only), `employee_type_ids` (multi-select, empty = semua). The form shows only the fields that the action allows (api.md → required and forbidden fields): Tambah shows date, effect, day type, name, and employee types; Ubah shows effect, day type, name, and employee types, and no date; Pindah shows only the target entry and the new date, with the other attributes read-only; Hapus shows only the target entry | rows kept in the form until `Ajukan` | `calendar:manage` | AC4, AC5, AC16, AC41, AC43, AC62, AC63 |
| Option sources | day types, employee types | `GET /api/app/settings/lookups/reference-lists/day_type` and `/employee_type` | active account | AC4 |
| Ajukan | all fields and `idempotency_key` | `POST /api/app/calendar/changes`; 201; 422 for BR8, BR22, BR28 shows the message at the row or the field | `calendar:manage` | AC4, AC13, AC33, AC43 |

Uncertain outcome (DS-M07): a lost answer keeps the form read-only with "Kirim Ulang" (the same `idempotency_key`).

The page header has a menu "Lainnya" with "Impor Hari (CSV)" (`calendar:manage`, AC69). The "Buang perubahan?" guard runs before the link.

### Page `/calendar/changes/$id`

Floorplan: object page, display, with a decision footer. Header: "Perubahan Kalender" with the calendar name and the status badge. Key facts (5): Kalender, Pengaju (or "Sistem (sinkronisasi)"), Diajukan, Status, Alasan.

```wireframe
Sidebar @sidebar | Perubahan Kalender — Kalender Kantor | Menunggu | Lainnya ▾
Pengaju | Diajukan | Alasan
Items: Aksi | Tanggal | Efek | Jenis | Nama | Berlaku untuk | Hasil @table
Langkah: # | Penyetuju | Status | Batas Waktu | Keputusan @table
Tolak | Setujui @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Key facts | `calendar.name`, `maker` or system, `submitted_at`, `status`, `reason`, `source_run` (link for the origin SYNC) | `GET /api/app/calendar/changes/{id}` | `calendar:read` | AC4, AC37 |
| Items table | `action`, `entry_date`, `effect`, `day_type.name`, `name`, `work_from`, `work_until`, `employee_types[]`, `result` (applied, none) | same | `calendar:read` | AC4, AC16, AC38, AC39 |
| Section "Nilai Sumber dan Riwayat" (read only, below the items) | per item on an entry: the source value (`source.date`, `source.name`, `source.day_kind`) beside the new value, `origin`; at the request level: `proposer` ("Sistem (sinkronisasi)" for SYNC), `decider`, `decided_at` | same (`GET /api/app/calendar/changes/{id}`) | `calendar:read` | AC41, AC57, AC60 |
| Status SUPERSEDED, EXPIRED, CANCELLED | An `Alert` names the reason: "Digantikan oleh sinkronisasi terbaru.", "Kedaluwarsa karena tanggal sudah dimulai.", "Dibatalkan oleh pengaju." Steps show EXPIRED or SKIPPED | same | `calendar:read` | AC54, AC65 |
| Steps table | `step_order`, approver label, `status`, `due_at`, `decided_by`, `decided_at`, `reason` | same | `calendar:read` | AC8, AC9, AC12 |
| Button Setujui (primary, success) | – | → Approve dialog | `calendar:approve`, shown to the holder of the current step who is not the maker | AC4, AC10, AC11 |
| Button Tolak | – | → Reject dialog | same | AC12 |
| Header menu "Batalkan Permintaan" | – | → Cancel dialog | `calendar:manage`, the maker only, while pending; never shown for a SYNC request (it has no maker; an approver rejects it) | AC3, AC60 |
| Message "Menunggu keputusan <langkah>" | – | `Alert` while pending | – | – |

### Dialogs

| Dialog | Content | Action → endpoint | AC |
|---|---|---|---|
| "Setujui perubahan kalender?" | The number of items and the calendar name | `Setujui` → `POST /api/app/calendar/changes/{id}/approve`; 409 `CHANGE_EXPIRED` or `CONFLICT` shows an `Alert` in the dialog | AC4, AC14, AC15 |
| "Tolak perubahan kalender?" | Field `reason` (optional, up to 500) | `Tolak` → `POST /api/app/calendar/changes/{id}/reject` | AC12 |
| "Batalkan permintaan?" | The calendar name | `Batalkan Permintaan` → `POST /api/app/calendar/changes/{id}/cancel`; the other button is "Kembali" | AC3 |

### Page `/calendar/source`

Floorplan: object page, display. Header: "Sumber Hari Libur" and the primary action `Sinkronkan` (disabled with the reason when the kill switch is off or the host is not configured).

```wireframe
Sidebar @sidebar | Sumber Hari Libur | Sinkronkan @primary | Lainnya ▾
Status sync: Aktif | Sinkron terakhir sukses | Gagal terakhir
Tab: Status | Data Sumber
Table: Mulai | Jenis | Pemicu | Status | Hari | Permintaan | Dilewati | Galat @table
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Key facts (5) | `enabled` (read from Settings), `configured` (host set), `source_host` (the host name only), `last_success_at`, `last_failure` (`at`, `error_code`, `message`) | `GET /api/app/calendar/source/status` | `calendar:read` | AC45, AC52 |
| Alert | "Sinkronisasi dimatikan di Pengaturan." or "Sinkron terakhir gagal. Data lama tetap dipakai." | – | `calendar:read` | AC45, AC52 |
| Tab Status, run table | `started_at`, `kind`, `trigger`, `status`, `rows_fetched`, `requests_created`, `skipped_overrides`, `skipped_past`, `error_code` (last 20 runs; full, no paging) | `GET /api/app/calendar/source/runs` | `calendar:read` | AC40, AC51, AC52 |
| Tab Data Sumber, table | `source_date`, `day_kind` (Libur Nasional, Cuti Bersama), `name`, `run.finished_at`; select Tahun | `GET /api/app/calendar/source/days?year` | `calendar:read` | AC34 |
| Button Sinkronkan | – | `POST /api/app/calendar/source/runs`; 202; the table polls the run until it ends (DS-M05); 409 `SYNC_DISABLED` or `SYNC_RUNNING` shows an `Alert` | `calendar:manage` | AC45, AC51 |
| Header menu "Unggah CSV SKB" | – | → `/calendar/source/import` | `calendar:manage` | AC49, AC90 |

### Page `/calendar/source/import` (planned, delta 2026-12-23, Q-IMP8)

The same wizard as `/calendar/changes/import` (below), for the import type `source`: the same parts, the same four steps, the same BFF helpers, and the routes `/api/files/calendar-source-import` (upload) and `/api/files/calendar-source-template` (download). The route guard needs `calendar:manage`. The differences:

| Step | Difference | Endpoint | AC |
|---|---|---|---|
| 1 Unggah | No field Alasan. The rules show the columns `DATE`, `KIND`, `NAME`, the cap 64 KiB, and the cap 100 days a year (from the config). Button "Unduh Templat CSV" | `GET /api/app/calendar/import/source/config`, `GET /api/app/calendar/import/source/template`, `POST /api/app/calendar/import/source/preview` | AC84 |
| 2 Pratinjau | Counts `total_rows`, `valid_rows`, `error_rows`; a table of the years with `day_count`; the issue table with the messages of this file → Import messages (source codes), paged 20 rows. "Jalankan Impor" is disabled while `error_rows` is above 0 (BR54). The confirm dialog names both counts: "<valid> hari dari <n> tahun akan disimpan sebagai data sumber. <error> baris galat." | the preview answer | AC49, AC87 |
| 3 Jalankan | The bar and the line "Diproses <x> dari <total> baris." The job is one chunk, so the bar goes from the indeterminate state to 100. 409 `SYNC_RUNNING` shows an `Alert` | `POST /api/app/calendar/import/source/execute`, `GET /api/app/calendar/import/source/status/{import_id}` | AC88, AC90 |
| 4 Hasil | The counters (days stored), `run_id`, and `requests_created`; a failed run says that no snapshot was stored. The link "Lihat Perubahan" goes to `/calendar/changes?scope=waiting_me`; "Impor Berkas Baru" and "Kembali" (to `/calendar/source`) | – | AC64, AC67 |

Source import messages (the platform codes use the platform texts):

| Code | Severity | Message |
|---|---|---|
| `REQUIRED_MISSING` | error | Kolom wajib masih kosong. Isi kolom ini. |
| `DATE_INVALID` | error | Tanggal tidak valid. Tulis dengan format YYYY-MM-DD. |
| `YEAR_OUT_OF_RANGE` | error | Tahun harus antara 2000 dan 2100. |
| `KIND_INVALID` | error | Jenis hari harus NATIONAL_HOLIDAY atau COLLECTIVE_LEAVE. |
| `NAME_INVALID` | error | Nama harus 1 sampai 200 karakter. |
| `DUPLICATE_DATE` | error | Tanggal ini muncul dua kali. Hapus salah satu baris. |
| `YEAR_TOO_MANY_DAYS` | error | Tahun ini punya lebih dari 100 hari. Periksa berkas. |
| `FORMULA_CHARACTER` | error | Sel diawali tanda = + - atau @. Hapus tanda itu. |

A test asserts that every code of `SourceImportIssueCode` has a text.


### Page `/calendar/changes/import` (planned, delta 2026-12-23)

Floorplan: wizard, stand-alone page, 4 steps with `ImportSteps` (Unggah, Pratinjau, Jalankan, Hasil), built from the parts of the platform (`docs/modules/import-platform/ui.md`). One `h1` "Impor Hari Kalender" and "Kembali". The route guard needs `calendar:manage`. The step comes from `deriveImportStep`. The URL holds `import_id` after the execute, so a reload returns to the step of the run: `queued` and `active` show Jalankan, `completed` and `failed` show Hasil. An unknown id (404) returns to step 1. The platform status of a `previewed` run is 404, so a reload during Pratinjau returns to step 1; the run expires by itself. The BFF routes are `/api/files/calendar-import` (upload) and `/api/files/calendar-import-template` (download), the pattern of the platform helpers.

Step 1, Unggah (`CsvUploadPanel`):

```wireframe
Sidebar @sidebar | Impor Hari Kalender
Langkah: 1 Unggah | 2 Pratinjau | 3 Jalankan | 4 Hasil @muted
Aturan berkas CSV (alert) @muted
Kolom wajib: COMPANY_CODE, DATE, EFFECT, DAY_TYPE_CODE, NAME | Maksimal 256 KiB dan 500 baris
Berkas CSV: [Pilih Berkas] | Unduh Templat CSV
Alasan (1 sampai 500 karakter)
Batal | Unggah Berkas @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Rules (`CsvRulesAlert`, `CsvUploadPanel` `rules`) | `columns[]` with required marks, `max_rows`, `max_items`, `max_file_kib` (the web keeps no copy) | `GET /api/app/calendar/import/entries/config` | `calendar:manage` | AC77, AC83 |
| Button "Unduh Templat CSV" (`TemplateDownloadButton`) | – | `GET /api/files/calendar-import-template` → `GET /api/app/calendar/import/entries/template`; file `template-hari-kalender.csv` | `calendar:manage` | AC83 |
| File control and drop zone (a hidden `type="file"` opened by a `Button`) | one `.csv` file; the client checks the name, size above 0, and `max_file_kib` | kept in the form | `calendar:manage` | AC77 |
| Field Alasan | `reason` (required, 1 to 500) | sent with the file | `calendar:manage` | AC69 |
| Button "Unggah Berkas" (primary) | file, `reason` | `POST /api/files/calendar-import` → `POST /api/app/calendar/import/entries/preview`; 201; the button reads "Memproses…" and both buttons are disabled while the call runs. 400, 413, and 429 show an `Alert` with the message of the code | `calendar:manage` | AC77, AC83, AC86 |

Step 2, Pratinjau (the review; read only):

```wireframe
Sidebar @sidebar | Impor Hari Kalender
Langkah: 1 Unggah | 2 Pratinjau | 3 Jalankan | 4 Hasil @muted
Baris: 120 | Valid: 112 | Galat: 8 | Peringatan: 3
Alert: 8 baris galat tidak ikut diimpor @muted
Kalender Kantor MDL: 80 hari | Alur: 2 langkah
Kalender Mal JKT: 32 hari | Alur: 1 langkah
Masalah baris: Baris | Kolom | Pesan | Tingkat @table
< 1 2 3 > @muted
Sampel baris valid (10) @table
Unggah Ulang | Jalankan Impor @primary
```

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Counts (key facts) | `total_rows`, `valid_rows`, `error_rows`, `warning_rows`, `expires_at` | the preview answer of the upload, kept in the page state | `calendar:manage` | AC76 |
| Alert when `error_rows` > 0 | "<n> baris galat tidak ikut diimpor. Perbaiki berkas, lalu unggah ulang, atau jalankan impor untuk baris yang valid." | – | – | AC76 |
| Calendar cards | `groups[]`: `calendar.name`, `company.code`, `item_count` (valid rows), `flow.steps` (approver label, time limit), `flow.warnings` (`NO_ACTIVE_HOLDER`) | – | `calendar:manage` | AC69, AC77, AC78 |
| Issue table (`ImportRowErrors`) | `row_number`, `column`, the message of this file → Import messages for `code`, `severity`; the first 200 issues, the exact total, and the line "Menampilkan 200 dari <total> masalah"; paged 20 rows a page on the client (Q-IMP7) | page through the issues | `calendar:manage` | AC70–AC77 |
| Sample table | `headers`, `sample_rows` (at most 10 valid rows) | – | `calendar:manage` | AC69 |
| Button "Unggah Ulang" | – | to step 1 with the file cleared (the run stays until it expires) | `calendar:manage` | – |
| Button "Jalankan Impor" (primary) | – | opens the confirm dialog; disabled when `valid_rows` is 0 | `calendar:manage` | AC76 |

Confirm dialog "Jalankan impor?" (DS-M03, DS-W04): "<valid> baris valid akan diajukan sebagai permintaan perubahan kalender. <error> baris galat tidak ikut." The buttons are "Jalankan Impor" and "Batal". The dialog always names both counts, also when the error count is 0. It posts `POST /api/app/calendar/import/entries/execute` with `import_id`; 202 moves to step 3. 400 `IMPORT_PREVIEW_EXPIRED` returns to step 1 with "Pratinjau kedaluwarsa. Unggah berkas lagi."; 409 shows "Impor ini sudah dijalankan."; 400 `IMPORT_NO_VALID_ROWS` shows its message (AC76, AC80, AC81).

Step 3, Jalankan (`ImportProgress`):

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Progress bar with percent (`aria-live="polite"`) and the line "Diproses <x> dari <total> baris." | `state`, `progress`, `total_rows` | polls `GET /api/app/calendar/import/entries/status/{import_id}` every 1,000 ms; stops at `completed` and `failed` and on 401, 403, and 429; the bar is indeterminate before the first answer | `calendar:manage` | AC82, AC86 |
| Status error | "Status impor tidak dapat dimuat." and "Periksa Status" | retry the status query | – | AC86 |

Step 4, Hasil:

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Result counters (`ImportProgress` result part) | `created` (rows made into items), `skipped`, `failed`; `updated` is not shown | – | `calendar:manage` | AC79, AC82 |
| Alert for `failed` | "Impor tidak dapat diselesaikan." with the text of `failed_code`; the permintaan that were created stay | – | – | AC82 |
| Table of requests | `requests[]`: `calendar.name`, `item_count`, `change_id` | link → `/calendar/changes/$id` | `calendar:read` | AC69, AC86 |
| Issue table (`ImportRowErrors`, from `result.issues`) | the rows skipped by the job: `row_number`, `column`, message, `severity` | page 20 rows a page | `calendar:manage` | AC79 |
| Button "Impor Berkas Baru" (primary) and "Kembali" | – | to step 1; "Kembali" to `/calendar/changes` with `scope=mine` | `calendar:read` | – |

After `completed` or `failed`, the web invalidates the keys of the change worklist and the calendar list once per `import_id` (FD05).

### Import messages (Indonesian text, DS-W03)

One message for each issue code; the API sends the code and the web maps it. The issue may carry `params` (follow-up F3, closed), so a message may name a number with a `{name}` placeholder. The job skips a row with the same codes.

| Code | Severity | Message |
|---|---|---|
| `REQUIRED_MISSING` | error | Kolom wajib masih kosong. Isi kolom ini. |
| `COMPANY_NOT_FOUND` | error | Kode perusahaan tidak ditemukan. Periksa kolom COMPANY_CODE. |
| `CALENDAR_NOT_FOUND` | error | Kalender tidak ditemukan di perusahaan ini. Periksa kolom CALENDAR_NAME. |
| `LOCATION_NOT_FOUND` | error | Kode lokasi tidak ditemukan di perusahaan ini. Periksa kolom LOCATION_CODE. |
| `TARGET_MISMATCH` | error | Kalender dan lokasi menunjuk kalender yang berbeda. Kosongkan salah satu kolom. |
| `NO_CALENDAR` | error | Perusahaan belum punya kalender default. Isi CALENDAR_NAME atau buat kalender default. |
| `DATE_INVALID` | error | Tanggal tidak valid. Tulis dengan format YYYY-MM-DD. |
| `DATE_BEGUN` | error | Tanggal sudah dimulai di salah satu lokasi. Pilih tanggal yang belum dimulai. |
| `EFFECT_INVALID` | error | Efek harus OFF, WORK, atau HALF. |
| `DAY_TYPE_INVALID` | error | Kode jenis hari tidak ada atau tidak aktif. |
| `EMPLOYEE_TYPE_INVALID` | error | Kode tipe karyawan tidak ada. Pisahkan beberapa kode dengan tanda \|. |
| `NAME_INVALID` | error | Nama harus 1 sampai 100 karakter. |
| `TIME_INVALID` | error | Jam tidak valid. Tulis dengan format HH:MM. |
| `TIME_REQUIRED` | error | Setengah hari butuh jam mulai, jam selesai, atau keduanya. |
| `TIME_NOT_ALLOWED` | error | Jam hanya boleh diisi untuk efek HALF. Kosongkan jam. |
| `TIME_ORDER` | error | Jam mulai harus lebih awal dari jam selesai. |
| `DUPLICATE_IN_FILE` | error | Baris ini mengulang kalender, tanggal, dan tipe karyawan dari baris lain. |
| `ENTRY_EXISTS` | error | Tanggal ini sudah punya hari aktif untuk tipe karyawan yang sama. |
| `FORMULA_CHARACTER` | error | Sel diawali tanda = + - atau @. Hapus tanda itu. |
| `ITEM_LIMIT` | error | Baris ini melebihi batas baris per permintaan untuk kalender ini. Unggah baris ini dalam impor berikutnya. |
| `NO_APPROVAL_FLOW` | error | Perusahaan ini belum punya alur persetujuan. Hubungi administrator Pengaturan. |
| `LOCATION_SHARED_CALENDAR` | warning | Kalender ini dipakai beberapa lokasi. Hari ini berlaku untuk semuanya. |

The platform codes `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, and `IMPORT_ROW_LIMIT` use the platform texts. The module adds `IMPORT_NO_VALID_ROWS` ("Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang.") and `IMPORT_PREVIEW_EXPIRED` ("Pratinjau kedaluwarsa. Unggah berkas lagi."). A test asserts that every code of `EntryImportIssueCode` has a text.

## Permission matrix

Roles come from [README](README.md) → Actors and permissions.

| Action (permission) | Calendar maker (`calendar:manage`) | Calendar approver (`calendar:approve`) | Calendar viewer (`calendar:read`) | Master data admin (`master-data:manage`) | Active account, no key |
|---|---|---|---|---|---|
| View calendars, days, requests, sync status (`calendar:read`) | allow | allow | allow | deny | deny |
| Create and edit a calendar, link a location (`calendar:manage`) | allow | deny | deny | deny | deny |
| Submit and cancel own request (`calendar:manage`) | allow | deny | deny | deny | deny |
| Approve or reject a step (`calendar:approve` and the step key) | deny | allow | deny | deny | deny |
| Press "Sinkronkan", use the source CSV import wizard (`calendar:manage`) | allow | deny | deny | deny | deny |
| Use the import wizard of entries: template, preview, submit (`calendar:manage`) | allow | deny | deny | deny | deny |
| Keep the list `day_type` (`master-data:manage`) | deny | deny | deny | allow | deny |
| Read the day types as options (lookup, no key) | allow | allow | allow | allow | allow |

`calendar:approve` depends on `calendar:read`, `calendar:manage` on `calendar:read`, so every approver and maker can also read. `<Can>` hides buttons; `RequirePerm` in the API is the authority (FS01).

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` (modes 2, 3) | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/calendar` | paged | 20 | – | 30 s | 2026-12-22, user |
| `/calendar/changes` | paged | 25 | – | 30 s | 2026-12-22, user |
| Day table, locations, steps, runs, source days | full (no paging) | – | – | 30 s | 2026-12-22, user (design round 1 text) |
| `/calendar/changes/import` step 2, issue table | paged on the client (at most 200 issues loaded with the preview) | 20 | – | none (the data comes with the upload answer and stays in the page state) | 2026-12-23, user (Q-IMP7) |

## List state in the URL (FD04)

| Screen | Param | Type | Default |
|---|---|---|---|
| `/calendar` | `search`, `company_id`, `active`, `page` | text, id, bool, number | empty, all, all, 1 |
| `/calendar/$id` | `tab`, `year`, `include_cancelled` | text, number, bool | `days`, the current year, false |
| `/calendar/changes` | `scope`, `page` | enum, number | `waiting_me` when the account holds an approver key, else `mine`; 1 |
| `/calendar/source` | `tab`, `year` | text, number | `status`, the current year |
| `/calendar/source/import` | `import_id` (after the execute) | uuid | none (step 1) |
| `/calendar/changes/import` | `import_id` (after the execute) | uuid | none (step 1) |

No personal data goes into a URL (FS11).

## Forms

| Form | Schema (`packages/shared/src/calendar/`) | Idempotency key | Server error map |
|---|---|---|---|
| Calendar | `calendar.schema.ts` | no | 409 name → `name`; 409 default → `is_default` |
| Location link | `location-assignment.schema.ts` | no | 409 overlap and 422 → `start_date` or `location_id` |
| Change request | `change.schema.ts` (line items, `reason`) | yes | 422 → the row field; 409 → an `Alert` |
| Decision | `decision.schema.ts` (`reason`) | no | 409 → an `Alert` in the dialog |
| Source import (step 1 and the execute) | `source-import.schema.ts` (file presence and extension; `import_id` for the execute) | no: a second execute of one `import_id` answers 409 | 400, 413, 415 map to the file field; 422, 409, and 400 `IMPORT_PREVIEW_EXPIRED` map to an `Alert` |
| Entry import (step 1 and the execute) | `entry-import.schema.ts` (`reason` 1 to 500; file presence and extension; `import_id` for the execute) | no: a second execute of one `import_id` answers 409 (BR48) | 400, 413, 415 map to the file field; 400 `IMPORT_NO_VALID_ROWS` and `IMPORT_PREVIEW_EXPIRED` and 409 map to an `Alert` |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| `/calendar` | skeleton rows | "Belum ada kalender." and "+ Tambah Kalender" for a maker; after a filter: "Tidak ada kalender yang cocok." | inline retry |
| Day table | skeleton rows | "Belum ada hari pada tahun <tahun>." | inline retry |
| `/calendar/changes` | skeleton table | "Tidak ada perubahan yang menunggu Anda." (per tab) | inline retry |
| `/calendar/changes/$id` | skeleton page | – | "Perubahan tidak ditemukan." (404 for an out-of-scope id) |
| `/calendar/source` | skeleton | "Belum ada sinkronisasi." | inline retry |
| `/calendar/source/import` | step 1: skeleton for the config; "Unggah Berkas" shows "Memproses…" while the upload runs; step 3 shows the bar | step 2: the issue table renders nothing when the file has no issue | `Alert` by error code (Import messages); 409 `SYNC_RUNNING` shows "Sinkronisasi sedang berjalan. Tunggu sampai selesai."; an expired run returns to step 1 |
| `/calendar/changes/import` | step 1: skeleton for the config; "Unggah Berkas" shows "Memproses…" and disables the buttons while the upload runs; step 3 shows the bar | step 2: the issue table renders nothing when the file has no issue | `Alert` by error code (Import messages); an expired run returns to step 1 with "Pratinjau kedaluwarsa. Unggah berkas lagi."; a failed status poll shows "Status impor tidak dapat dimuat." with "Periksa Status" |
| No permission | the route guard redirects as the other backoffice routes do | – | – |
