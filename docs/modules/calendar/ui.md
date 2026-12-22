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
| Sumber Hari Libur `/calendar/source` | HR reads the sync status, presses "Sinkronkan", or uploads the SKB CSV; yearly and after a failure | Object page (display) with tabs Status and Data Sumber | CSV upload: side panel (1 field) | Sinkronkan | DS-F03, DS-F04 |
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
  src -->|"Unggah CSV"| csv[["CSV panel"]]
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
| `/calendar/source` | Sync status and source data | `calendar:read` | Sinkronkan, Unggah CSV (`calendar:manage`) | planned |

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
| Header menu "Unggah CSV SKB" | – | → CSV panel | `calendar:manage` | AC49 |

### CSV panel (side panel)

| Element | Data sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Field | one file (`.csv`, up to 64 KiB; columns `date`, `kind`, `name`) | `Unggah` → `POST /api/app/calendar/source/csv`; 201; 422 lists the line numbers; 413 for a large file | `calendar:manage` | AC49 |

## Permission matrix

Roles come from [README](README.md) → Actors and permissions.

| Action (permission) | Calendar maker (`calendar:manage`) | Calendar approver (`calendar:approve`) | Calendar viewer (`calendar:read`) | Master data admin (`master-data:manage`) | Active account, no key |
|---|---|---|---|---|---|
| View calendars, days, requests, sync status (`calendar:read`) | allow | allow | allow | deny | deny |
| Create and edit a calendar, link a location (`calendar:manage`) | allow | deny | deny | deny | deny |
| Submit and cancel own request (`calendar:manage`) | allow | deny | deny | deny | deny |
| Approve or reject a step (`calendar:approve` and the step key) | deny | allow | deny | deny | deny |
| Press "Sinkronkan", upload the CSV (`calendar:manage`) | allow | deny | deny | deny | deny |
| Keep the list `day_type` (`master-data:manage`) | deny | deny | deny | allow | deny |
| Read the day types as options (lookup, no key) | allow | allow | allow | allow | allow |

`calendar:approve` depends on `calendar:read`, `calendar:manage` on `calendar:read`, so every approver and maker can also read. `<Can>` hides buttons; `RequirePerm` in the API is the authority (FS01).

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` (modes 2, 3) | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/calendar` | paged | 20 | – | 30 s | 2026-12-22, user |
| `/calendar/changes` | paged | 25 | – | 30 s | 2026-12-22, user |
| Day table, locations, steps, runs, source days | full (no paging) | – | – | 30 s | 2026-12-22, user (design round 1 text) |

## List state in the URL (FD04)

| Screen | Param | Type | Default |
|---|---|---|---|
| `/calendar` | `search`, `company_id`, `active`, `page` | text, id, bool, number | empty, all, all, 1 |
| `/calendar/$id` | `tab`, `year`, `include_cancelled` | text, number, bool | `days`, the current year, false |
| `/calendar/changes` | `scope`, `page` | enum, number | `waiting_me` when the account holds an approver key, else `mine`; 1 |
| `/calendar/source` | `tab`, `year` | text, number | `status`, the current year |

No personal data goes into a URL (FS11).

## Forms

| Form | Schema (`packages/shared/src/calendar/`) | Idempotency key | Server error map |
|---|---|---|---|
| Calendar | `calendar.schema.ts` | no | 409 name → `name`; 409 default → `is_default` |
| Location link | `location-assignment.schema.ts` | no | 409 overlap and 422 → `start_date` or `location_id` |
| Change request | `change.schema.ts` (line items, `reason`) | yes | 422 → the row field; 409 → an `Alert` |
| Decision | `decision.schema.ts` (`reason`) | no | 409 → an `Alert` in the dialog |
| CSV upload | `source-csv.schema.ts` (file only) | no | 422 → a list of lines; 413 → the field |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| `/calendar` | skeleton rows | "Belum ada kalender." and "+ Tambah Kalender" for a maker; after a filter: "Tidak ada kalender yang cocok." | inline retry |
| Day table | skeleton rows | "Belum ada hari pada tahun <tahun>." | inline retry |
| `/calendar/changes` | skeleton table | "Tidak ada perubahan yang menunggu Anda." (per tab) | inline retry |
| `/calendar/changes/$id` | skeleton page | – | "Perubahan tidak ditemukan." (404 for an out-of-scope id) |
| `/calendar/source` | skeleton | "Belum ada sinkronisasi." | inline retry |
| No permission | the route guard redirects as the other backoffice routes do | – | – |
