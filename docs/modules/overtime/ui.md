# Overtime — UI

Design rules: `docs/DESIGN.md` (DS-W01 to DS-W11 and the Glossary apply). Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md). Flows: [flow.md](flow.md).
Feature code: `apps/web/src/features/overtime/`. Routes: `apps/web/src/app/(employee)/me/permohonan/lembur` (employee shell, tab of the `Permohonan` page, [ADR 0039](../../architecture/0039-employee-shell-minimal.md)) and `apps/web/src/app/(application)/lembur/` (backoffice shell, mobile-first per DS-L02).
QA report (black box per AC): `docs/qa/<date>-time-off.md`, written by the QA group of the plan. Every item below is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

The browser never calls the API (ADR 0033): a server function of the BFF calls each endpoint. The employee tab `Lembur` lives in the shell page that [`permohonan` ui.md](../permohonan/ui.md) owns.

## Screen design decisions

| Decision | Choice | Reason |
|---|---|---|
| Task of the employee tab | An employee sees the overtime orders given to them, and accepts or declines an approved order before the window | A few times a month, on a phone. PP 35/2021 Pasal 28 (consent) |
| Floorplan `/me/permohonan/lembur` | Fiori **list report**, phone form: chips (Semua, Perlu Diterima = `APPROVED` and the window not started, Aktif = `ACTIVE` and the window not ended, Selesai = every other order: `ACTIVE` after the window end, `DECLINED`, `REJECTED`, `CANCELLED`, `EXPIRED`, and a `PENDING` or `APPROVED` order whose window start has passed (the server tests the time, so the result is the same before and after the expiry job runs). A `PENDING` order with a future start shows only under `Semua`. The chip is the URL param `chip` (default `all`), and the server applies the filter and sorts `Perlu Diterima` first before the cursor), one card per order. No primary action on this tab (the employee does not create an order) | DS-F02, DS-B01 |
| List loading mode (user decision 2026-12-24, Q1) | Infinite scroll, no virtualization, max 100 rows loaded, like `Pengumuman` | `AGENTS.md` → Open decisions |
| Order card of the employee | `Perlu Diterima` orders sort first and show a warning-colored chip (DS-C08 state map). Others sort by date, newest first | The action that waits is first |
| Floorplan `/me/permohonan/lembur/$id` | **Object page, display**: header (reference and status chip), key facts (Tanggal, Jam, Durasi, Jenis Hari, Kompensasi), the reason, "Persetujuan" steps. For `APPROVED` while `window_start` is in the future: two sticky-bar buttons `Terima` (`success`) and `Tolak` (`destructive`). After the start the bar is empty. A dialog that was open when the time passed gets 409 and the page shows "Perintah sudah dimulai. Terima atau tolak tidak lagi tersedia." and reloads. Both calls carry `expected_version` | DS-F03, DS-B03 |
| Accept and decline | `Terima` opens `ConfirmDialog` "Terima perintah lembur 8 Maret 2027, 18.00 sampai 20.00?" with `Terima` and `Kembali`. `Tolak` opens a `Dialog` with an optional note and `Tolak Perintah` | DS-W04, DS-M02 |
| Floorplan `/lembur/perintah` | Fiori **list report**, **paged** (page, take 25, URL state). No tabs: the orders that wait for an approver are in the Antrean Persetujuan. A search field (employee name or number, applied on the server before paging, kept in the page state and never in the URL, because a name would reach the history and a shared link: FS11) and a filter dialog (Status, Karyawan, Periode, Jenis Hari). A list with no filter and no search that is empty shows "Belum ada perintah lembur" without `Reset Filter`. Identifier first (`Nomor Perintah`). Primary action `Buat Perintah` beside the title (key `overtime:order:create`) | user decision 2026-12-24, Q1; DS-F02, DS-G01, DS-G02 |
| Scope of the order list | An Atasan reads the whole subordinate tree and creates only for direct reports. An approver reads the orders that wait for them. HR reads all inside the company access list | user decision Q12; BR15 |
| Create as a side panel | `Buat Perintah` opens a side panel with 7 fields: Tanggal Mulai (first, it decides the list of direct reports), Karyawan (direct reports of that date, searched on the server, shows the work location time zone), Jam Mulai, Tanggal Selesai, Jam Selesai, Alasan, Kompensasi. An overnight order picks the end date on the next day. A live line shows the day type, both dates, the duration, and the cap check ("Hari kerja. Hari ini 3 jam dari 4 jam. Minggu ini 12 jam dari 18 jam."; the totals show with minute precision, for example "3 jam 59 menit dari 4 jam") from the server preview. The times are shown in the zone of the work location. The form converts them to UTC and sends UTC for both the preview call and the create call (one conversion point). The server validates `work_date` against the local date of `window_start` in the effective placement zone (to3-s1-F8) | DS-F04; the user keeps the list context |
| Kompensasi field | Shown only when the day type is a rest day or a holiday (then radio `Uang Lembur` or `Cuti Pengganti`). On a workday it is fixed `Uang Lembur` and read only | BR1, BR11 |
| Floorplan `/lembur/perintah/$id` | **Object page, display**: header, key facts, reason, "Persetujuan" steps, "Realisasi" section when it exists. The only header action is `Batalkan Perintah` (a secondary action) for the **creator** of the order, while the status is `PENDING`, `APPROVED`, or `ACTIVE` and the window has not started. An approver sees a link "Buka di Antrean Persetujuan" when a step waits for them. Admin has no cancel | DS-F03, DS-B03 |
| Floorplan `/lembur/verifikasi` | **List report**, **paged**, tabs `Perlu Verifikasi` and `Selesai`. Identifier first (`Nomor Perintah`). Columns: `Karyawan`, `Tanggal`, `Jam Perintah`, `Usulan (menit)`, `Status`. No primary action | DS-F02, DS-G01 |
| Floorplan `/lembur/verifikasi/$id` | **Object page, display with one decision form**: order facts, punches (Absen Masuk, Absen Pulang), the proposed minutes, and the form `Menit Terverifikasi` plus `Alasan`. The reason is required whenever the value differs from the proposal and for every correction of an earlier verification, also when the value goes back up to the proposal. The page shows every attendance pair that the proposal used, so HR sees the breaks. Primary `Simpan Verifikasi`. The form sends the revision it loaded. HR may only lower the value (the field has a maximum) | DS-F03, DS-B01; BR8 |
| Floorplan `/lembur/hari-libur` | **List report**, **paged**, tabs `Perlu Divalidasi` and `Selesai`. Row action `Setujui` and `Tolak` open a `Dialog` with a note. The credit shows as "1 hari", "0,5 hari", or "0 hari". HR cannot edit the credit | user decision Q10; BR11, BR12 |
| Messages | Success: toast ("Perintah lembur dibuat", "Perintah disetujui", "Perintah diterima", "Verifikasi disimpan", "Kerja hari libur disetujui"). Field problem: at the field. Cap and overlap problems (`OVERTIME_DAILY_LIMIT` and others): `Alert` in the panel above the fields. Lost answer: DS-M07 with the same idempotency key | DS-M01, DS-M07, DS-W11 |
| Empty states | Employee tab: "Belum ada perintah lembur". Order list with a filter or a search: "Tidak ada perintah untuk filter ini" with `Reset Filter` (shown only when a filter or a search is active). Order list with none: "Belum ada perintah lembur". Verification: "Tidak ada lembur yang perlu diverifikasi". Holiday work: "Tidak ada kerja hari libur yang perlu divalidasi" | DS-G06, DS-W05 |
| Approval of an order (user decision 2026-12-24) | The order approver decides in the same Antrean Persetujuan `/permohonan/persetujuan` as the requests. Orders are items with source `OVERTIME_ORDER` in the tab `Menunggu Saya`; the detail page is `/permohonan/persetujuan/lembur/$id` and has `Setujui` and `Tolak`. The queue reads and decides them through the platform port `approvalinbox.Source` (modules cannot import each other). The `Tim Saya` tab lists requests only; the orders of the tree are in `/lembur/perintah` | user decision 2026-12-24 (4) |

## Names (DS-W06 to DS-W11)

| Meaning | UI text | Never write | Source |
|---|---|---|---|
| The order | Perintah Lembur | Surat Perintah Lembur (SPL) as the title, Overtime order | Glossary term to add |
| The order statuses | Menunggu, Disetujui, Aktif, Ditolak, Ditolak Karyawan, Dibatalkan, Kedaluwarsa | Pending, Active | BR4 |
| Employee accepts, declines | Terima, Tolak ("Perintah diterima", "Perintah ditolak") | Konfirmasi, Reject | DS-W11 |
| Approver decides | Setujui, Tolak | Approve | DS-W11 |
| The result after the work | Realisasi | Actual | BR8 |
| HR checks | Verifikasi ("Verifikasi disimpan") | Validasi for overtime | BR8 |
| Holiday work | Kerja Hari Libur | Holiday work, Lembur hari libur | BR11 |
| HR agrees with the credit | Setujui (toast "Kerja hari libur disetujui") | Validasi as a button | BR11, user Q10 |
| Day types | Hari Kerja, Hari Istirahat Mingguan, Hari Libur Resmi | `WORKDAY`, `WEEKLY_REST` | BR1 |
| Compensation | Uang Lembur, Cuti Pengganti | `PAY`, `COMP_LEAVE` | BR1 |

The words "tarif", "upah lembur", and "dibayar" do not show on screen (payroll owns pay). New terms go to the Glossary in a plan task.

## Screen flow

```mermaid
flowchart LR
  tab["/me/permohonan/lembur"] -->|"card"| mine["/me/permohonan/lembur/$id"]
  mine -->|"Terima or Tolak"| acc{{"Accept or decline dialog"}}
  ord["/lembur/perintah"] -->|"Buat Perintah"| panel{{"Create side panel"}}
  ord -->|"row"| det["/lembur/perintah/$id"]
  det -->|"Setujui or Tolak"| dec{{"Decision dialog"}}
  ver["/lembur/verifikasi"] -->|"row"| vdet["/lembur/verifikasi/$id"]
  hol["/lembur/hari-libur"] -->|"Setujui or Tolak"| hdlg{{"Holiday work dialog"}}
```

Entry points: an employee opens the bottom nav `Permohonan`, then the tab `Lembur`. An Atasan and an approver open the sidebar group "Cuti dan Lembur", item `Perintah Lembur`. HR opens `Verifikasi Lembur` and `Kerja Hari Libur`.

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/me/permohonan/lembur` | Own orders, infinite scroll | none (own rows) | open | implemented |
| `/me/permohonan/lembur/$id` | Own order, accept or decline | none (own rows) | accept, decline | implemented |
| `/lembur/perintah` | Orders of the tree, of the approver, or all (HR) | `overtime:order:create`, `overtime:order:approve`, or `overtime:read` | create (`overtime:order:create`) | implemented |
| `/lembur/perintah/$id` | One order, steps, realization | same as the list | cancel (`overtime:order:create`, creator only). Approve and reject are in `/permohonan/persetujuan/lembur/$id` | implemented |
| `/permohonan/persetujuan/lembur/$id` | Decide one overtime order in the shared queue (screen owned by [`permohonan` ui.md](../permohonan/ui.md)) | `overtime:order:approve` or `overtime:hr-step:approve` (the detail route needs one of these two; the merged queue list also opens for the two `permohonan` keys, but `permohonan:approve` alone shows no overtime item, to3-s1-F6) | approve, reject (`overtime:order:approve` opens, the step rule decides; the HR step needs `overtime:hr-step:approve`) | implemented |
| `/lembur/verifikasi` | Realizations to verify | `overtime:verify` or `overtime:read` | open | implemented |
| `/lembur/verifikasi/$id` | Verify one realization | `overtime:verify` or `overtime:read` | verify (`overtime:verify`) | implemented |
| `/lembur/hari-libur` | Holiday work records | `overtime:holiday-work:validate` or `overtime:read` | approve, refuse (`overtime:holiday-work:validate`) | implemented |

## Elements

### Own orders `/me/permohonan/lembur`

Floorplan: list report, phone, infinite scroll.

```wireframe
Top bar | Permohonan | Bell
Tabs | Pengajuan | Saldo Cuti | Lembur @primary
Chips | Semua | Perlu Diterima | Aktif | Selesai
Card | 8 Mar 2027 | 18.00-20.00 | Perlu Diterima
Card | 1 Mar 2027 | 18.00-19.30 | Aktif
Bottom nav | Beranda | Jadwal | Absensi | Permohonan @primary | Akun
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Card | `reference`, `work_date`, `window_start`, `window_end`, `status`, `day_type` | load → `GET /api/app/overtime/me/orders?chip&cursor` | none | AC6 |
| Chips | – | filter, same call | none | AC6 |

### Own order detail `/me/permohonan/lembur/$id`

Floorplan: object page, display.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, key facts, reason, steps | `reference`, `status`, `work_date`, `window_*`, `minutes`, `day_type`, `compensation`, `reason`, `steps`, `row_version` | load → `GET /api/app/overtime/me/orders/{id}` | none | AC6, AC7 |
| Terima | `expected_version` = the `row_version` of the loaded detail | `POST /api/app/overtime/me/orders/{id}/accept` | none | AC6, AC7 |
| Tolak | `note`, `expected_version` = the `row_version` of the loaded detail | `POST /api/app/overtime/me/orders/{id}/decline` | none | AC6 |

### Order list `/lembur/perintah`

Floorplan: list report, paged.

```wireframe
Title | Perintah Lembur | Buat Perintah @primary
Toolbar | Cari | Filter
Table | Nomor Perintah | Karyawan | Tanggal | Jam | Jenis Hari | Status | Aksi
Pager | 1 2 3
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `reference`, `employee_name`, `work_date`, `window_start`, `window_end`, `day_type`, `status` | load → `GET /api/app/overtime/orders?page&take&search&status&employee_id&from&to&day_type` | `overtime:order:create`, `overtime:order:approve`, or `overtime:read` (`RequireAnyPerm`) | AC19 |
| Buat Perintah | – | opens the create panel | `overtime:order:create` | AC1 |
| Row action `Lihat` | – | → `/lembur/perintah/$id` | as the list | AC19 |

### Create panel

```wireframe
Panel | Buat Perintah Lembur
Date | Tanggal Mulai
Select | Karyawan
Time | Jam Mulai
Date | Tanggal Selesai
Time | Jam Selesai
Info | Hari kerja. Minggu ini 12 dari 18 jam.
Textarea | Alasan
Radio | Kompensasi | Uang Lembur | Cuti Pengganti
Bar | Batal | Buat Perintah @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Karyawan | `id`, `employee_number`, `name`, `time_zone` of direct reports on the chosen start date | search → `GET /api/app/overtime/lookups/employees?work_date` | `overtime:order:create` | AC19 |
| Day type and cap line | `day_type`, `window_minutes`, `week_minutes_used`, `week_minutes_max`, `day_minutes_max` | preview → `POST /api/app/overtime/orders/preview` (`employee_id`, `window_start`, `window_end` in UTC). The form converts the local times with `time_zone` once, and the preview and the create call send the same UTC values | `overtime:order:create` | AC1, AC2, AC4, AC22, AC29 |
| Buat Perintah | `employee_id`, `window_start`, `window_end` (UTC, converted by the form), `reason`, `compensation`, `idempotency_key` (the server derives `work_date`; a `work_date` in the body must match) | `POST /api/app/overtime/orders` | `overtime:order:create` | AC1, AC2, AC4, AC8, AC9 |

### Order detail `/lembur/perintah/$id`

Floorplan: object page, display.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, facts, steps, realization | `reference`, `status`, `employee_name`, `creator_name`, `window_*`, `day_type`, `compensation`, `steps`, `row_version`, `realization` (`proposed_minutes`, `verified_minutes`) | load → `GET /api/app/overtime/orders/{id}` | as the list | AC5, AC19 |
| Link "Buka di Antrean Persetujuan" | `step` of the caller | → `/permohonan/persetujuan/lembur/$id`, shown when the caller holds `overtime:order:approve` or `overtime:hr-step:approve` and the `step` waiting for the caller is theirs. An HR holder with `overtime:read` and `overtime:hr-step:approve` sees the link for the HR step. The decision itself is `POST /api/app/permohonan/inbox/overtime-orders/{id}/decisions` ([`permohonan` ui.md](../permohonan/ui.md)) | `overtime:order:approve` or `overtime:hr-step:approve` | AC5 |
| Batalkan Perintah | `expected_version` = the `row_version` of the loaded detail | `POST /api/app/overtime/orders/{id}/cancel` (creator only) | `overtime:order:create` | AC18 |

### Verification `/lembur/verifikasi` and `/lembur/verifikasi/$id`

Floorplan: list report (paged) and object page with one decision form.

```wireframe
Title | Verifikasi Lembur
Tabs | Perlu Verifikasi @primary | Selesai
Table | Nomor Perintah | Karyawan | Tanggal | Jam Perintah | Usulan (menit) | Status
Detail | Pasangan 1: Absen Masuk 08.30 | Absen Pulang 19.30 | Usulan 90 menit
Input | Menit Terverifikasi | Alasan
Bar | Kembali | Simpan Verifikasi @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `order_reference`, `employee_name`, `work_date`, `window_*`, `proposed_minutes`, `status` | load → `GET /api/app/overtime/realizations?page&take&tab` | `overtime:verify` or `overtime:read` (`RequireAnyPerm`) | AC10 |
| Detail | `worked_intervals` (one row per attendance pair: Absen Masuk, Absen Pulang), `proposed_minutes`, `revision_no`, `verifications` (history) | load → `GET /api/app/overtime/realizations/{id}` | same | AC10, AC11 |
| Simpan Verifikasi | `verified_minutes`, `reason`, `expected_revision` = the `revision_no` of the loaded detail (0 for the first verification), `idempotency_key` | `POST /api/app/overtime/realizations/{id}/verifications` | `overtime:verify` | AC11 |

### Holiday work `/lembur/hari-libur`

Floorplan: list report, paged.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `employee_name`, `work_date`, `source`, `reference_minutes`, `worked_minutes`, `proposed_units`, `status` | load → `GET /api/app/overtime/holiday-work?page&take&tab` | `overtime:holiday-work:validate` or `overtime:read` | AC14 |
| Setujui, Tolak | `decision`, `note`, `expected_proposal_revision` (the `proposal_revision` the row showed), `idempotency_key`. A record that is not `ready` shows "Menunggu realisasi perintah lain" and both buttons stay off. `proposal_revision` and `ready` come from the row of `GET /api/app/overtime/holiday-work`. On 409 `STALE_PROPOSAL` or `REALIZATION_PENDING` the list row reloads (one list call) and the dialog shows the current units and state | `POST /api/app/overtime/holiday-work/{id}/decisions` | `overtime:holiday-work:validate` | AC14, AC15, AC16, AC17 |

## Permission matrix

| Role | Own orders (see, accept, decline) | Create an order | Read orders | Decide an order step | Verify a realization | Decide holiday work |
|---|---|---|---|---|---|---|
| Employee | allow (own rows) | deny | deny | deny | deny | deny |
| Atasan | allow (own rows) | allow (direct reports) | allow (subordinate tree) | deny | deny | deny |
| Approver (key holder or Atasan of the creator) | allow (own rows) | deny | allow (orders with a step for them, company access list) | allow in the Antrean Persetujuan (the current step) | deny | deny |
| HR (holds `overtime:hr-step:approve`) | allow (own rows) | deny | allow (company access list) | allow the HR step in the Antrean Persetujuan, inside the company access list (not an own order) | allow (not own record) | allow (not own record) |
| Admin | allow (own rows) | deny (an Admin creates only for direct reports, as any Atasan with the key) | allow (company access list) | allow only for a step that resolves to them or names a key they hold | allow (also HR), but not the own realization (403) | allow (also HR; Admin may decide the own holiday work record) |

## Forms

| Form | Fields (names) | Validation | Source of the rule |
|---|---|---|---|
| Create order | `employee_id`, `work_date`, `window_start`, `window_end`, `reason`, `compensation` | `work_date` not in the past. `window_end` after `window_start`. `reason` 10 to 1,000 characters. The server derives the day type and checks the caps | BR1, BR5, BR6 |
| Decline note, decision note | `note` | optional, 1 to 500 characters | BR2, BR4 |
| Verify | `verified_minutes`, `reason`, `expected_revision` | integer, 0 up to `proposed_minutes`. `reason` 10 to 1,000 characters when the value differs from the proposal or the revision loaded is above 0 (also for a value that returns to the proposal). `expected_revision` is the loaded `revision_no`, 0 for the first verification | BR8 |
| Holiday work decision | `decision`, `note` | `note` required for `REFUSE` (10 to 500 characters) | BR11 |

Form schemas live in `packages/shared/src/overtime/`. The form holds clock times in the zone of the work location, and the call holds UTC (no `z.coerce`).

## URL state

| Route | Search params |
|---|---|
| `/lembur/perintah` | `page`, `take` (25), `status`, `employee_id`, `from`, `to`, `day_type` (no `search`: the text of the search field stays in the page state, FS11) |
| `/lembur/verifikasi` | `page`, `take` (25), `tab` |
| `/lembur/hari-libur` | `page`, `take` (25), `tab` |
| `/me/permohonan/lembur` | `chip` (`all`, `to_accept`, `active`, `done`; default `all`) |

## List loading modes

| Screen | Mode | Decided |
|---|---|---|
| `/me/permohonan/lembur` | Infinite scroll, no virtualization, max 100 rows | user, 2026-12-24, Q1 |
| `/lembur/perintah`, `/lembur/verifikasi`, `/lembur/hari-libur` | Paged, take 25, in the URL | user, 2026-12-24, Q1 |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| Employee tab and detail | Skeleton cards | "Belum ada perintah lembur" | `Alert` with `Coba Lagi`. A 404 shows "Perintah tidak ditemukan" |
| Order list and detail | Table skeleton | A list with no filter and no search that is empty: "Belum ada perintah lembur" with no `Reset Filter`. A list with a filter or a search that is empty: "Tidak ada perintah untuk filter ini" with `Reset Filter` (only in this case) | `Alert`. 404 for an order out of scope (detail only) |
| Create panel | Busy button | – | Field errors at the field. `OVERTIME_DAILY_LIMIT`, `OVERTIME_WEEKLY_LIMIT`, `OVERLAP`, and `NOT_ELIGIBLE` show as an `Alert` in the panel |
| Verification | Table skeleton | "Tidak ada lembur yang perlu diverifikasi" | `Alert`. 409 (already verified in parallel) shows "Realisasi sudah diverifikasi. Muat ulang halaman." |
| Holiday work | Table skeleton | "Tidak ada kerja hari libur yang perlu divalidasi" | `Alert`. A failed credit shows "Kredit cuti gagal. Coba lagi." and the record stays |
