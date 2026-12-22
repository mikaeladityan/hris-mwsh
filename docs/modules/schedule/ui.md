# Schedule — UI

Design rules: `docs/DESIGN.md`. Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md).
Feature code: `apps/web/src/features/schedule/`. Routes: `apps/web/src/app/(application)/schedule/` (backoffice shell) and `apps/web/src/app/(employee)/` (employee shell, [ADR 0039](../../architecture/0039-employee-shell-minimal.md)).
QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-schedule.md`, written by the plan. Every item below is `planned`.

Web paths follow the module name (parity rule of `organization/ui.md`). API paths are under `/api/app/schedule`, except the self-service route of `me`.

## Screen design decisions

The decisions of `frontend-design`, one line each, before any Elements table (L326).

| Decision | Choice | Reason |
|---|---|---|
| Task of the pattern list | HR finds a work pattern and opens it | List report, paged (user Q9) |
| Pattern create | Object page `/schedule/patterns/new` | Seven weekday rows or a list of shifts: line items, so a page, not a panel (DS-F04) |
| Pattern version add | Object page `/schedule/patterns/$id/versions/new` | Same reason; it copies the days of the current version |
| Pattern detail | Object page, one layout (DS-F03): key facts (type, company, status, current version) and a list of versions | Few facts, many rows |
| Assignment create | Side panel `Tambah Penetapan`, five fields, one group | DS-F04: 8 fields or fewer, no line items |
| Assignment import | Object page `/schedule/assignments/import`, one wizard column: Unggah → Tinjau → Berjalan → Hasil. Entry: button `Impor CSV` (secondary) beside `Tambah Penetapan` on the list | A file upload with a preview is a page, not a panel (DS-F04). Parts come from `apps/web/src/components/import/` (A16) |
| Import loader | While the job runs, `ImportProgress` shows a progress bar with the percent and the text "Impor sedang berjalan. Jangan tutup halaman ini." No other primary action | The user sees the process (user requirement 2026-12-23) |
| Import result | Counts, then a table of skipped rows with the row number and a fixed message, then `Lihat Penetapan` (primary) | DS-M01; the page state is an `Alert` for `failed` |
| Assignment end and cancel | `Dialog` with one date or one reason field | Decision with a small input (DS-F04) |
| Roster list | List report, paged, URL filters (user Q9) | Grows with stores and weeks |
| Roster create | Side panel `Buat Roster`: location, first day of the period, "salin dari minggu sebelumnya" | Three fields |
| Roster board | Object page with a week × employee grid (user Q9), not a list | The task is to fill cells of one store week |
| Board save | One `Simpan Draft` button saves the whole week (user D4). Edits stay local until then. An unsaved-changes guard asks before leaving (DS-O05) | Atomic save, one row version (D12) |
| Board primary action | One primary per state and per edit status. DRAFT with unsaved changes: `Simpan Draft` is primary and `Ajukan` is disabled with the reason "Simpan perubahan dulu". DRAFT without unsaved changes: `Ajukan` is primary and `Simpan Draft` is secondary and disabled. SUBMITTED `Setujui`, APPROVED `Kunci`, LOCKED none | DS-B01; the state and the edit status decide (review s2-F1) |
| Bulk fill | Side panel `Isi Massal` (5 fields: employees from the grid checkboxes, weekdays, value, range, preview). "Minggu ini saja" fills the screen cells only. "Sampai tanggal" is disabled while unsaved edits exist, shows a preview with the counts, then saves one DRAFT roster per period (BR36, answer b) | Few fields, no line items (DS-F04) |
| Cell values | The cell menu offers each shift of the roster, `Libur`, and `Ikut pola` (removes the entry, BR37). A used shift in a version edit is read-only (BR38) | Answer c, d3 |
| Findings | A panel under the grid: BLOCK first, then WARN, each row names the employee, the date, and the rule | The user decides from the facts |
| Submit with WARN | `Dialog` with one required reason field per fired WARN rule | BR15 |
| Lock | `ConfirmDialog` (irreversible: only a revision changes it) | DS-M03 |
| Approve, return | No confirm for `Setujui`; `Kembalikan` asks a reason in a dialog | Routine step; a return needs a reason |
| Revision and correction | `Buat Revisi`: `ConfirmDialog`. `Koreksi Entri`: `Dialog` with the shift select and a required reason | BR16, BR18 |
| Jadwal Saya | Employee shell, read-only list of 14 days without paging (user Q9). Floorplan: overview page (one role, one content block) | Phone first |
| Empty cases | Own text per case (DS-G06) | See States |
| Calendar days | A badge in the column header (board) or on the day card (Jadwal Saya) with the day type name and the effect | BR8, BR22 |
| Messages | Success: toast. Field problem: at the field. A page state: `Alert` (uncertain save: DS-M07) | DS-M01 |

## Screen flow

```mermaid
flowchart LR
  PL["/schedule/patterns"] -->|"Tambah Pola"| PN["/schedule/patterns/new"]
  PL -->|row| PD["/schedule/patterns/$id"]
  PD -->|"Tambah Versi"| PV["/schedule/patterns/$id/versions/new"]
  PD -->|"Batalkan Versi"| PC{{"Cancel version dialog"}}
  AL["/schedule/assignments"] -->|"Tambah Penetapan"| AP{{"Assignment panel"}}
  AL -->|"Akhiri / Batalkan"| AD{{"End or cancel dialog"}}
  AL -->|"Impor CSV"| AI["/schedule/assignments/import"]
  AI -->|"Lihat Penetapan"| AL
  RL["/schedule/rosters"] -->|"Buat Roster"| RP{{"Roster panel"}}
  RL -->|row| RB["/schedule/rosters/$id board"]
  RB -->|"Ajukan"| RS{{"Submit dialog"}}
  RB -->|"Kunci / Revisi / Koreksi"| RD{{"Confirm or correction dialog"}}
```

Entry point of a backoffice account: the sidebar group "Jadwal Kerja": HR opens `Pola Kerja` and `Penetapan Pola`, a Store Head, an approver, or HR opens `Roster Toko`.

Employee shell, mobile-only (BR26 to BR31):

```mermaid
flowchart LR
  LG["/login"] -->|"has backoffice destination"| BO["/ backoffice"]
  LG -->|"employee_id only"| ME["/me/schedule Jadwal Saya"]
  LG -->|"must change password and employee_id"| CP["/me/change-password"]
  LG -->|"must change password and no employee_id"| CB["/account/change-password"]
  ME -->|"bottom nav Pengumuman"| AN["/me/announcements"]
  ME -->|"top bar bell"| NT["/me/notifications"]
  ME -->|"bottom nav Akun"| AC["/me Akun"]
  AC --> PR["Profil Saya, Alamat, Ubah Password, Pemberitahuan Privasi"]
  AC -->|"Buka Backoffice (if allowed)"| BO
  BO -->|"Buka Aplikasi Karyawan (if employee_id)"| ME
  OM["old backoffice /me"] -->|"with employee_id"| AC
  OM -->|"without employee_id"| BA["/account"]
```

Entry point of an employee: the login landing of BR26. An account without `employee_id` opens the same profile components at `/account/*` in the backoffice layout (BR30). The URL `/me` is one path: with `employee_id` it shows the shell Akun page, without it redirects to `/account`. The bottom nav item `Akun` always opens the shell `/me`. `/me/announcements` and `/me/privacy-notice` belong to other pipelines ([ADR 0039](../../architecture/0039-employee-shell-minimal.md)).

## Screens

| Route | Screen | Floorplan | Read permission | Status |
|---|---|---|---|---|
| `/schedule/patterns` | Pola Kerja (list) | list report | `schedule:read` | planned |
| `/schedule/patterns/new` | Tambah Pola | object page (create) | `schedule:manage` | planned |
| `/schedule/patterns/$id` | Detail pola and versions | object page | `schedule:read` | planned |
| `/schedule/patterns/$id/versions/new` | Tambah Versi | object page (create) | `schedule:manage` | planned |
| `/schedule/patterns/$id/versions/$versionId/edit` | Ubah Versi (unbegun version, same form) | object page (edit) | `schedule:manage` | planned |
| `/schedule/assignments` | Penetapan Pola (list and panel) | list report | `schedule:read` | planned |
| `/schedule/assignments/import` | Impor Penetapan (wizard) | object page | `schedule:manage` | planned |
| `/schedule/rosters` | Roster Toko (list and panel) | list report | `schedule:read` | planned |
| `/schedule/rosters/$id` | Papan roster | object page | `schedule:read` | planned |
| `/me/schedule` (employee shell) | Jadwal Saya | overview page | none (own rows) | planned |
| `/me` (employee shell) | Akun (hub) | overview page | none | planned |
| `/me/notifications` (employee shell) | Pemberitahuan (own notifications, BR35) | overview page (list) | none (own rows) | planned |
| `/me/address`, `/me/change-password` (employee shell) | Alamat, Ubah Password (moved components) | existing | none | planned |
| `/account`, `/account/address`, `/account/change-password` (backoffice) | Profil Saya for an account without `employee_id` (same components) | existing | none | planned |
| old backoffice `/me` | removed: redirect by `employee_id` (with: shell `/me`, without: `/account`) | redirect | none | planned |

Sidebar (D1): group "Jadwal Kerja" with `Pola Kerja` (perm `schedule:read`), `Penetapan Pola` (`schedule:read`), `Roster Toko` (`schedule:read`). "Jadwal Saya" is not in this sidebar: the backoffice account menu gets `Jadwal Saya` and `Buka Aplikasi Karyawan` (BR28). Search aliases: "jadwal", "shift", "roster", "pola kerja". Sidebar config: `apps/web/src/components/layout/sidebar.config.ts`.

> The user answer D1 puts "Jadwal Saya" under the account group "Akun Saya". With the employee shell (D2) the entry for an account that uses the backoffice is the account menu item `Jadwal Saya` (links to `/me/schedule`), next to `Buka Aplikasi Karyawan`. Both items show only when `employee_id` is set.

## Elements

### Pola Kerja `/schedule/patterns`

Floorplan: list report. Title "Pola Kerja". Primary action `Tambah Pola` beside the title.

```wireframe
Sidebar @sidebar | Pola Kerja @primary
Cari nama | Tipe | Perusahaan | Status | + Tambah Pola @primary
Table @table
< 1 2 3 > @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | Name (first column, bold), type, company, status, current version start date | row → `/schedule/patterns/$id` · `GET /api/app/schedule/patterns` | `schedule:read` | AC1 |
| Search, Tipe, Perusahaan, Status | `search`, `pattern_type`, `company_id`, `active` | filter → same, query | `schedule:read` | AC30 |
| `Tambah Pola` | – | → `/schedule/patterns/new` | `schedule:manage` | AC1 |
| Row action `Nonaktifkan` or `Aktifkan` | – | `PATCH /api/app/schedule/patterns/{id}` | `schedule:manage` | AC1 |

### Tambah Pola `/schedule/patterns/new`

Floorplan: object page (create). Footer: `Simpan` (primary, success), `Batal`.

```wireframe
Tambah Pola Kerja @primary
Nama | Perusahaan | Tipe (Tetap, Fleksibel, Shift)
Berlaku mulai | Jam hari pengganti (opsional)
Per hari: Libur | Mulai | Selesai | Istirahat | Berbayar @table
Batal @muted | Simpan @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header fields | `name`, `company_id`, `pattern_type`, version `valid_from` | – | `schedule:manage` | AC1 |
| Companies | active companies in the actor access list | fill select → `GET /api/app/settings/lookups/companies` (existing) | active account | AC30 |
| Day rows (type Tetap) | per weekday: day off, start, end, break minutes, break paid | – | `schedule:manage` | AC1 |
| Day rows (type Fleksibel) | per weekday: day off, earliest start, latest start, core from, core until, minimum minutes, break minutes, break paid | – | `schedule:manage` | AC2 |
| Shift list (type Shift) | per shift: code, name, start, end, ends next day, break minutes, break paid; add and remove rows | – | `schedule:manage` | AC3 |
| Substitute hours (Tetap and Fleksibel) | `substitute_start`, `substitute_end` (both or none) | – | `schedule:manage` | AC13 |
| `Simpan` | request with `idempotency_key` | `POST /api/app/schedule/patterns` | `schedule:manage` | AC1–AC3 |

Unsaved-changes guard on `Batal` and navigation (DS-O05). `valid_from` must be a date that has not begun (BR2, AC34 pattern for versions).

### Detail pola `/schedule/patterns/$id`

Floorplan: object page. Header: name, type, status pill. Key facts: company, type, current version start date, next version start date. Page actions: `Tambah Versi` (primary), `Nonaktifkan` or `Aktifkan` in `Lainnya`.

```wireframe
Pola Kerja: <name> @primary
Perusahaan | Tipe | Versi berlaku | Status
Versi: No | Mulai | Sampai | Status | Aksi @table
Hari atau shift dari versi yang dipilih @table
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and facts | `name`, `pattern_type`, `company`, `active` | `GET /api/app/schedule/patterns/{id}` | `schedule:read` | AC1 |
| Version table | `version_no`, `valid_from`, `valid_until`, status label from dates and `cancelled_at`: Akan Berlaku, Berlaku, Berakhir, Dibatalkan | select a row → shows its days or shifts | `schedule:read` | AC32 |
| Days or shifts table | the days (types Tetap, Fleksibel) or shifts (type Shift) of the selected version | – | `schedule:read` | AC1–AC3 |
| `Tambah Versi` | – | → `/schedule/patterns/$id/versions/new` | `schedule:manage` | AC32 |
| Row action `Ubah Versi` (menu, unbegun versions only) | – | → `/schedule/patterns/$id/versions/$versionId/edit` (the Tambah Versi form with the saved values; `PATCH /api/app/schedule/patterns/{id}/versions/{version_id}`) | `schedule:manage` | AC74, AC79 |
| Row action `Batalkan Versi` | reason | dialog → `POST /api/app/schedule/patterns/{id}/versions/{version_id}/cancel` | `schedule:manage` | AC54, AC55 |
| `Nonaktifkan`, `Aktifkan` | – | `PATCH /api/app/schedule/patterns/{id}` | `schedule:manage` | AC1 |

A version row that has begun shows no edit and no cancel action (BR2, AC33). In the edit form, a shift that is used (BR38) shows its fields read-only with the hint "Shift ini sudah dipakai. Buat shift baru." and cannot be removed; a save that changes it answers `SHIFT_IN_USE` at the row.

### Tambah Versi `/schedule/patterns/$id/versions/new`

Same form as `Tambah Pola` without name, company, and type. The days or shifts start as a copy of the current version. Primary `Simpan`: `POST /api/app/schedule/patterns/{id}/versions` (`schedule:manage`, AC32). Field `valid_from` must be after today in the zone of every active location of the company (BR2); a violation answers 422 at the field.

### Penetapan Pola `/schedule/assignments`

Floorplan: list report. Primary action `Tambah Penetapan` beside the title (opens the panel). `Impor CSV` is a secondary button beside it (`schedule:manage`, AC101).

```wireframe
Sidebar @sidebar | Penetapan Pola @primary
Cari | Pola | Level | Status | + Tambah Penetapan @primary
Table @table
< 1 2 3 > @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | Pattern name (first column), level, target name, from, until, status label: Akan Berlaku, Berlaku, Berakhir, Dibatalkan | `GET /api/app/schedule/assignments` | `schedule:read` | AC4–AC7 |
| Filters | `search`, `pattern_id`, `target_level`, `status` | filter → same | `schedule:read` | AC30 |
| `Tambah Penetapan` panel | `pattern_id`, `target_level`, target (company, location, division, position, employee type, or employee), `valid_from`, `valid_until` (optional) | `POST /api/app/schedule/assignments` | `schedule:manage` | AC4, AC5, AC34 |
| Target options | by level: companies, locations, reference list `employee_type` (existing lookups), divisions and positions (`organization` lookups), employees (`GET /api/app/schedule/lookups/employees?search`) | fill select or search combobox | active account; employees: `schedule:manage` | AC6, AC7 |
| Row action `Akhiri` (menu) | `valid_until` | dialog → `POST /api/app/schedule/assignments/{id}/end` | `schedule:manage` | AC56 |
| Row action `Batalkan` (menu, bottom) | reason | dialog → `POST /api/app/schedule/assignments/{id}/cancel` | `schedule:manage` | AC56 |

### Impor Penetapan `/schedule/assignments/import`

Floorplan: object page (wizard). Title "Impor Penetapan Pola". Entry: `Impor CSV` on `/schedule/assignments` (`schedule:manage`, shown by `<Can>`). The route guard uses `schedule:manage`. The page uses the shared parts `CsvUploadPanel`, `TemplateDownloadButton`, `ImportRowErrors`, and `ImportProgress` (names from the platform brief, A16).

```wireframe
Impor Penetapan Pola @primary
Unduh Template @muted | Aturan: kolom wajib, maks. baris, maks. ukuran
Pilih file CSV @table
Tinjau: Total | Valid | Tidak valid @table
Baris tidak valid: Baris | Pesan @table
Batal @muted | Mulai Impor @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| `Unduh Template` | file `template-penetapan-pola.csv` | `GET /api/app/schedule/assignments/import/template` | `schedule:manage` | AC86 |
| Rules block | required headers (the header list of the contract), the row cap and the byte limit (from the preview answer or the Settings value), date format `YYYY-MM-DD`, meaning of `VALID_UNTIL` ("hari pertama pola tidak berlaku lagi; kosong = tanpa akhir"), the target key per level | – | `schedule:manage` | AC101 |
| Upload control | one CSV file; a hidden file input opened by a `Button`; refusal text for a wrong type or size | BFF file route → `POST /api/app/schedule/assignments/import/preview` | `schedule:manage` | AC93, AC101 |
| Preview counts | `total`, `valid`, `invalid` | read from the preview answer (reload: `GET .../preview/{import_id}`) | `schedule:manage` | AC87, AC101 |
| Row error table | `row_number`, fixed message (rendered as text, never as markup or formula) | – | `schedule:manage` | AC88, AC89, AC91, AC92 |
| `Mulai Impor` | `import_id` | `POST /api/app/schedule/assignments/import/execute`; disabled when `valid` is 0 and while the request is pending | `schedule:manage` | AC94, AC97, AC101 |
| Progress loader | state, progress percent | polling `GET .../status/{import_id}`; stops on `completed`, `failed`, 401, 403, 429 | `schedule:manage` | AC102 |
| Result | `total`, `created`, `closed`, `skipped`; skipped rows with number and message | – | `schedule:manage` | AC96, AC102 |
| `Lihat Penetapan` | – | → `/schedule/assignments` (the list reloads once, FD05) | `schedule:read` | AC102 |

States: loading (the upload shows a spinner and disables the control), error (`Alert` with the fixed message of the 400, 413, 404 case), empty (a file with only the header: "File tidak berisi baris data."), expired preview ("Pratinjau sudah kedaluwarsa. Unggah file lagi."), `failed` ("Impor gagal. Baris yang sudah masuk tetap tersimpan. Periksa hasilnya dan ulangi untuk baris yang tersisa."). An unsaved-changes guard is not needed: the wizard holds no form data.

Existing lookups used: `GET /api/app/settings/lookups/companies`, `/locations`, `/reference-lists/{kind}`, and `GET /api/app/organization/lookups/divisions`, `/positions` (`routes.go` of `settings` and `organization`).

### Roster Toko `/schedule/rosters`

Floorplan: list report. Primary action `Buat Roster` (only with `schedule:roster:manage`).

```wireframe
Sidebar @sidebar | Roster Toko @primary
Lokasi | Status | Periode dari | Periode sampai | + Buat Roster @primary
Table @table
< 1 2 3 > @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | Location (first column), period start and end, revision, kind (Revisi, Koreksi), status (Draft, Diajukan, Disetujui, Terkunci), employee count | row → `/schedule/rosters/$id` · `GET /api/app/schedule/rosters` | `schedule:read` | AC16, AC30 |
| Filters | `location_id`, `status`, `period_from`, `period_to`, `company_id` | filter → same | `schedule:read` | AC30 |
| `Buat Roster` panel | `location_id`, `period_start`, `copy_previous` | `POST /api/app/schedule/rosters` | `schedule:roster:manage` | AC16, AC43 |

A Store Head sees only the location of the own placement in the location filter and the list (BR24); HR and approvers see every location of their companies.

### Papan roster `/schedule/rosters/$id`

Floorplan: object page. Header: location, period, revision number and kind, status pill. Key facts (at most 5): company, period, revision, status, last saved by. Footer (DRAFT): `Simpan Draft`, `Ajukan`, `Batal`. One of the first two is primary: `Simpan Draft` while unsaved changes exist, `Ajukan` when none exist (Screen design decisions).

```wireframe
Roster: <lokasi>, <periode> | Revisi 1 | Draft @primary
Pegawai | Sen 8 | Sel 9 | Rab 10 | Kam 11 | Jum 12 | Sab 13 | Min 14 @table
Temuan: BLOCK dan WARN @table
Revisi: No | Jenis | Status | Dikunci oleh @table
Batal @muted | Ajukan (aktif bila tidak ada perubahan) @primary | Simpan Draft (aktif bila ada perubahan)
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, facts | `location`, `period_start`, `period_end`, `revision_no`, `revision_kind`, `status` | `GET /api/app/schedule/rosters/{id}` | `schedule:read` | AC16 |
| Grid | rows: employees with a placement at the location in the period, plus added employees; columns: dates with calendar badges; cell: shift code or `Libur` (select of the shifts of the roster, DRAFT only) | local edit until `Simpan Draft` | `schedule:roster:manage` | AC10, AC17 |
| `Tambah Pegawai` | search by name or number | combobox → `GET /api/app/schedule/rosters/{id}/candidates?search` | `schedule:roster:manage` | AC46 |
| `Simpan Draft` (primary while unsaved changes exist) | whole entry set, `row_version`, `idempotency_key` | `PUT /api/app/schedule/rosters/{id}/entries` | `schedule:roster:manage` | AC17, AC18, AC62, AC64 |
| `Isi Massal` (side panel) | `employee_ids[]` (from the row checkboxes, `Pilih semua`), `weekdays[]`, `value` (shift, `Libur`, `Ikut pola`), range (`Minggu ini saja` or `Sampai tanggal`, at most the Settings limit of periods, seed 13), `dry_run` | preview → `POST /api/app/schedule/rosters/bulk-fill` with `dry_run`, then the save. Preview text: "Akan diubah: N sel, M roster baru. Dilewati: X sudah ada presensi, Y roster bukan Draft, Z shift tidak ada." 422 `EMPLOYEE_NOT_ON_BOARD`: "Data pegawai tidak cocok dengan roster ini. Muat ulang halaman lalu ulangi." (nothing saved) | `schedule:roster:manage` | AC75–AC77 |
| `Salin Minggu Lalu` (in `Lainnya`) | `row_version` | replaces the saved entries of this DRAFT with the entries of the previous period (the server copies, so no unsaved cell is lost silently: the action first asks to save or discard local edits) → `POST /api/app/schedule/rosters/{id}/copy-previous`. At create, `copy_previous` does the same | `schedule:roster:manage` | AC16 |
| Findings panel | rule code label, employee, date (for WEEKLY_OFF_COUNT: the week), severity (BLOCK, WARN), message. WARN shows one row per employee per week and never blocks `Simpan Draft` (CHANGED, decision 3) | read with the roster; refreshed after each save | `schedule:read` | AC18–AC22, AC73 |
| Save error `ATTENDANCE_EXISTS` | the cells with attendance are marked and a page `Alert` says "Tanggal ini sudah punya presensi dan tidak dapat diubah." | from `PUT .../entries`, a lock, or a correction | – | AC69, AC70 |
| `Ajukan` (DRAFT, primary when nothing is unsaved, else disabled with "Simpan perubahan dulu") | `row_version`, a reason per fired WARN rule | dialog → `POST /api/app/schedule/rosters/{id}/submit` | `schedule:roster:manage` | AC18, AC19, AC24, AC27 |
| `Kembalikan` (SUBMITTED) | reason | dialog → `POST /api/app/schedule/rosters/{id}/return` | `schedule:roster:approve` | AC23 |
| `Setujui` (SUBMITTED, primary) | – | `POST /api/app/schedule/rosters/{id}/approve` | `schedule:roster:approve` | AC23, AC27 |
| `Kunci` (APPROVED, primary) | – | confirm → `POST /api/app/schedule/rosters/{id}/lock` | `schedule:roster:lock` | AC24, AC41 |
| `Buat Revisi` (LOCKED head) | – | confirm → `POST /api/app/schedule/rosters/{id}/revisions` | `schedule:roster:lock` | AC25 |
| `Koreksi Entri` (cell menu of a LOCKED head, started dates) | employee, date, shift or day off, reason | dialog → `POST /api/app/schedule/rosters/{id}/corrections` | `schedule:roster:lock` | AC35–AC38 |
| Revision table | `revision_no`, kind, status, locked by, locked at, correction reason | row → `/schedule/rosters/$id` of that revision | `schedule:read` | AC25 |

Cells of a SUBMITTED, APPROVED, or LOCKED roster are read-only. A cell on a date that has a calendar entry OFF shows the badge and an extra mark `Kerja di hari libur` when an entry exists (BR8). Header columns show the day type name of the calendar entry for the location.

### Employee shell layout (BR27, BR29, BR31)

The layout `(employee)` is mobile-only. A top bar shows the page title and a bell with the unread count (BR35, NEW). The bell opens `/me/notifications`. The content is one column. On a wide screen the column stays centered with a maximum width. The bottom nav has three items: `Jadwal` (`/me/schedule`), `Pengumuman` (`/me/announcements`), `Akun` (`/me`). A banner slot sits under the top bar. The landing page `/me/schedule` also has a card slot above the day cards, filled by the `announcement` module (at most 5 rows, announcement BR29). The privacy notice shows there (owned by `privacy-notice`). A web app manifest exists (name, icons, `start_url`, `display: standalone`, colors from `styles.css`). No service worker exists.

### Jadwal Saya `/me/schedule` (employee shell)

Floorplan: overview page. Title "Jadwal Saya". One column; no filter, no paging; 14 day cards from today. A card slot sits above the day cards (NEW, review request d5): another module fills it. The `announcement` module puts at most 5 rows there (announcement BR29). This module only renders the slot and its place. An empty slot takes no space.

```wireframe
Jadwal Saya @primary
Hari ini, Senin 8 Mar | 10.00 - 19.00 | Istirahat 60 menit
Selasa 9 Mar | Libur Nasional @muted
Rabu 10 Mar | Belum ada jadwal @muted
Jadwal @primary | Pengumuman @muted | Akun @muted
```

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Day card | date, weekday, status (Terjadwal, Libur, Belum ada jadwal), local start and end with the zone label (WIB, WITA, WIT), break minutes, day type badge from the calendar | `GET /api/app/me/schedule` | none (own rows) | AC39 |
| Empty state | "Akun ini belum terhubung dengan data karyawan." | – | – | AC40 |

The card never shows a roster that is DRAFT or SUBMITTED (BR22). The status label for NO_SCHEDULE_MATCH is "Belum ada jadwal" for every reason.

### Pemberitahuan `/me/notifications` (employee shell)

Floorplan: overview page. One column, newest first, paged 25 (`page` and `take`). Empty state: "Belum ada pemberitahuan."

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Bell in the top bar | unread count | `GET /api/app/me/notifications/unread-count` (existing) | none (own rows) | AC72 |
| Notification list | title, text with the changed dates, time, unread mark | `GET /api/app/me/notifications` (existing) | none (own rows) | AC72 |
| Item | – | `POST /api/app/me/notifications/{slug}/read`, then link `/me/schedule` | none (own rows) | AC72 |

### Akun `/me` (employee shell)

Floorplan: overview page. Items: `Profil Saya`, `Alamat`, `Ubah Password`, `Pemberitahuan Privasi` (link to `/me/privacy-notice`, owned by `privacy-notice`), `Buka Backoffice` (only when the account has a backoffice destination, BR28), `Keluar`.

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Account summary | profile name and email from `/auth/me` | – | none | AC52 |
| `Profil Saya`, `Alamat`, `Ubah Password` | the existing profile components, moved to `/me`, `/me/address`, `/me/change-password` (photo and signature stay in `Profil Saya`) | existing `me` endpoints (no change) | none (own account) | AC58 |
| `Pemberitahuan Privasi` | – | link `/me/privacy-notice` | none | AC61 |
| `Buka Backoffice` | – | link `/` | none (UX only) | AC52 |
| `Keluar` | – | logout (existing auth action) | none | AC52 |

### Profil Saya for an account without `employee_id` (backoffice, BR30)

The same components open at `/account`, `/account/address`, `/account/change-password` in the backoffice layout. The old backoffice `/me` route is removed. `/me` and `/me/*` redirect an account without `employee_id` to `/account` and the matching path. `/account/*` redirects an account with `employee_id` to the shell `/me/*` (AC58). The forced password change goes to `/me/change-password` with `employee_id`, else `/account/change-password` (AC59).

### Backoffice account menu delta

| Element | Data shown | Action | Permission | AC |
|---|---|---|---|---|
| `Buka Aplikasi Karyawan` | – | link `/me/schedule` | shown when `employee_id` is set | AC52 |
| `Jadwal Saya` | – | link `/me/schedule` | shown when `employee_id` is set | AC52 |

## Permission matrix

Roles come from [README → Actors](README.md#actors-and-permissions). A system position passes every check and is not listed.

| Action (permission) | HR schedule maker (`schedule:manage`) | Schedule viewer (`schedule:read`) | Store Head (`schedule:roster:manage`) | Roster approver (`schedule:roster:approve`) | HR locker (`schedule:roster:lock`) | Employee (no key) |
|---|---|---|---|---|---|---|
| View patterns, assignments, rosters (`schedule:read`) | allow | allow | allow (depends on read) | allow | allow | deny |
| Create or change pattern, version, assignment (`schedule:manage`) | allow | deny | deny | deny | deny | deny |
| Import assignments from CSV: template, preview, execute, status (`schedule:manage`) | allow | deny | deny | deny | deny | deny |
| Create roster, edit, copy, submit own location (`schedule:roster:manage`) | deny | deny | allow | deny | deny | deny |
| Return or approve a roster (`schedule:roster:approve`) | deny | deny | deny | allow | deny | deny |
| Lock, revise, correct a roster (`schedule:roster:lock`) | deny | deny | deny | deny | allow | deny |
| Read own planned work (`GET /api/app/me/schedule`, no key) | allow | allow | allow | allow | allow | allow |

An actor with `schedule:roster:manage` has `schedule:read` through the dependency. `<Can>` hides buttons; the API `RequirePerm` is the authority.

## List loading mode (user decision Q9, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Pola Kerja | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Penetapan Pola | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Roster Toko | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Papan roster | grid, no list mode | – | – | no cache beyond the open page | 2026-12-23, user (Q9) |
| Jadwal Saya | 14-day list, no paging | – | – | 60 s | 2026-12-23, user (Q9) |

## List state in the URL (FD04)

| Screen | URL param | Control | Default |
|---|---|---|---|
| `/schedule/patterns` | `page`, `search`, `pattern_type`, `company_id`, `active` | pager, search, selects | 1, empty, all, all, all |
| `/schedule/assignments` | `page`, `search`, `pattern_id`, `target_level`, `status` | pager, search, selects | 1, empty, all, all, live and future |
| `/schedule/rosters` | `page`, `location_id`, `status`, `period_from`, `period_to`, `company_id` | pager, selects, dates | 1, all, all, empty, empty, all |
| `/schedule/rosters/$id` | `revision` | revision table | head revision |
| `/schedule/assignments/import` | `import_id` (optional, after the preview, so a reload shows the same preview or status; a uuid, no personal data) | wizard | none |

No personal data goes into a URL (FS11).

## Forms

| Form | Fields (form schema in `packages/shared/src/schedule/`) | Idempotency key | Server errors mapped |
|---|---|---|---|
| Pattern create and version add | `name`, `company_id`, `pattern_type`, `valid_from`, `days[]` or `shifts[]`, `substitute_start`, `substitute_end` | yes (FS10) | 409 `PATTERN_NAME_TAKEN` → name; 422 → field by path |
| Assignment | `pattern_id`, `target_level`, `target_id`, `valid_from`, `valid_until` | yes | 409 `ASSIGNMENT_OVERLAP` → valid_from; 422 `START_BEGUN` → valid_from |
| Roster create | `location_id`, `period_start`, `copy_previous` | yes | 409 `ROSTER_EXISTS` → location; 422 → field |
| Entries save | `entries[]`, `row_version` | yes (BR32): a retry after a lost answer returns the stored result | 422 `DUPLICATE_ENTRY` → page `Alert`; 409 `STALE_VERSION` → page `Alert` "Roster berubah" with `Muat Ulang`; 409 `DOUBLE_ASSIGNMENT` → the cell |
| Submit | `row_version`, `warn_reasons[]` | no (state guard answers 409 on a repeat) | 422 `BLOCK_FINDINGS` → findings panel; 422 reason → field |
| Cancel and return | `reason` | no | 422 → field |
| Assignment import | one `file` (BFF file route, no Zod form), then `import_id` | no: the job is unique by `import_id` (BR43) | 400 and 413 → `Alert` at the upload; 409 `IMPORT_RUNNING` → the progress view; rows → the row error table |
| Correction | `employee_id`, `work_date`, `shift_code`, `reason` | yes | 422 `CORRECTION_WINDOW` → date |

Write dialogs follow DS-M07 (uncertain outcome) for the forms with an idempotency key (FS12).

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| Lists | skeleton table | "Belum ada pola kerja." / "Belum ada penetapan." / "Belum ada roster." ; with a filter: "Tidak ada hasil untuk filter ini." | inline retry |
| Detail pola | skeleton | – | `RouteError`; 404 → not-found page |
| Papan roster | skeleton grid | "Belum ada pegawai di roster ini. Tambah pegawai." | inline retry; 404 outside scope or other location |
| Jadwal Saya | skeleton cards | "Akun ini belum terhubung dengan data karyawan." | inline retry |
| Akun hub | – | – | `RouteError` |
| No permission | route guard redirects as the other modules do | – | – |
