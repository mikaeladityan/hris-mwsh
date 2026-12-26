# Permohonan — UI

Design rules: `docs/DESIGN.md` (DS-W01 to DS-W11 and the Glossary apply). Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md). Flows: [flow.md](flow.md).
Feature code: `apps/web/src/features/permohonan/`. Routes: `apps/web/src/app/(employee)/me/permohonan/` (employee shell, mobile only, [ADR 0039](../../architecture/0039-employee-shell-minimal.md)) and `apps/web/src/app/(application)/permohonan/` (backoffice shell, mobile-first per DS-L02).
QA report (black box per AC): `docs/qa/<date>-time-off.md`, written by the QA group of the plan. Every item below is `implemented` ([plan](../../plans/2026-12-24-time-off.md)).

The browser never calls the API (ADR 0033): a server function of the BFF calls each endpoint. The sibling screens of `leave` and `overtime` share the same employee page: the bottom-nav item `Permohonan` has three tabs (Pengajuan, Saldo Cuti, Lembur). This file owns the shell page and the tab Pengajuan. The tabs Saldo Cuti and Lembur are in [`leave`](../leave/ui.md) and [`overtime`](../overtime/ui.md).

## Screen design decisions

| Decision | Choice | Reason |
|---|---|---|
| Task of the employee screens | An employee asks for time off, a day off, new hours for one day, or an attendance fix, and follows the status | A few times a month, on a phone |
| Entry (user decision, design batch 1 Q4) | A bottom-nav item `Permohonan` (the fourth of five, after `Absensi`) opens `/me/permohonan` with three tabs: `Pengajuan`, `Saldo Cuti`, `Lembur`. The default tab is `Pengajuan` | One door for the time-off area. Staging added `Beranda` (employee home redesign). User decision 2026-12-25: the bottom nav has five items (`Beranda`, `Jadwal`, `Absensi`, `Permohonan`, `Akun`); `Pengumuman` leaves the nav and opens from the card on `Beranda`. The item width follows its label |
| Floorplan `/me/permohonan` | Fiori **list report**, phone form: a title, the tabs, a status filter (chips: Semua, Menunggu, Disetujui, Ditolak), one card per request. The primary action `Buat Permohonan` sits beside the title (DS-F02). No table | DS-F01, DS-F02. Phone reads cards |
| List loading mode (user decision 2026-12-24, Q1) | Infinite scroll, no virtualization, at most 100 rows loaded, like `Pengumuman` | `AGENTS.md` → Open decisions |
| Floorplan `/me/permohonan/baru` | **Object page in create mode**, one column. First field "Jenis Permohonan" (radio group of up to 4: Cuti dan Izin, Ubah Hari Kerja, Perbaikan Absensi; cancellation starts from a detail page). Fields change with the kind | DS-F03, DS-O02. The kind decides the fields, so the user chooses it first |
| Create as page, not a side panel | The form has more than 8 fields in the worst case (type, dates, part, reason, attachments) and a file picker | DS-F04 |
| Finishing action | One primary button `Ajukan` in the sticky bottom bar (`success` variant); `Batal` beside it. A changed form asks `Buang perubahan?` before leaving (DS-O05) | DS-B01, DS-B02, DS-W01 |
| Balance hint | For a type that deducts a balance, a line under the date fields shows "Sisa saldo 18 hari. Pengajuan ini memakai 3 hari." and updates when the dates change. The count comes from the server (`POST /me/requests/preview`), never from the client | BR16. The client never counts days (S10) |
| Attachment | A file field for JPG, PNG, PDF up to 5 MiB, up to 3 files. It shows when the preview says `attachment_required` (the form asks for a file and blocks `Ajukan` without one) or `attachment_allowed` (the type has a document rule, the field is optional and labeled so, before the threshold is met). Without both, the field is hidden (to3-s2-F10) | BR13 |
| Backdate refusal | If the start date is past the limit, the field shows "Tanggal mulai melewati batas. Hubungi HR untuk membuat permohonan ini." No HR-on-behalf action shows on the employee page | BR11, BR12 |
| Detail `/me/permohonan/$id` | **Object page, display**: header (kind and status chip), key facts (at most 5: Jenis, Tanggal, Bagian Hari, Hari, Saldo), a "Persetujuan" section (steps with status, approver name, time, note), "Lampiran". Actions in the sticky bar: `Batalkan Permohonan` (PENDING), `Ajukan Pembatalan` (only for an APPROVED `TIME_OFF` or `DAY_CHANGE` that still has future active dates; never for `ATTENDANCE`), `Ajukan Ulang` (REJECTED, once) | DS-F03, BR7, BR9, BR17 |
| Cancel confirmations | `ConfirmDialog` "Batalkan permohonan cuti 11 sampai 15 Januari 2027?" with `Batalkan Permohonan` and `Kembali` (business cancellation, DS-W04). A cancellation request of an approved leave opens a small form (future days to cancel as checkboxes, reason) in a `Sheet` from the right (DS-F04; on a phone it fills the width) | DS-W04, DS-F04 |
| Approver view | One **worklist** in the backoffice at `/permohonan/persetujuan` for the Atasan and HR (user decision 2026-12-24, Q2). Tabs with counts: `Menunggu Saya`, `Tim Saya` (the whole subordinate tree, read only, with filters), no filter row on the first tab (DS-F02). `Tim Saya` is a list report with filters. Both counts come from one `GET /inbox` response. `Menunggu Saya` also lists overtime order items (user decision (4), `platform/approvalinbox`); an overtime row opens `/permohonan/persetujuan/lembur/$id`. The queue route and its guard accept any of `permohonan:approve`, `permohonan:hr-step:approve`, `overtime:order:approve`, or `overtime:hr-step:approve`. Each source shows only the rows of its own keys, so an approver with only an overtime key sees only overtime rows and counts. The tab `Tim Saya` shows only for a holder of `permohonan:approve`, and the server enforces it: `tab=team` answers 403 for another caller and `team_count` is `null` (to3-s2-F4, to3-s3-F2). An account with `permohonan:hr-step:approve` alone opens the queue, sees its HR step rows, opens the detail and the attachment of a request whose HR step waits for it, and decides (to3-s3-F1). The pager shows page numbers inside the window (`page × take ≤ 1,000`) and, after the last page of the window, a button `Berikutnya` that sends `cursor` (only when the response has `next_cursor`; a partial page, with `partial = true` and no cursor, shows the message "Sebagian tugas belum dapat dimuat" and the action `Coba lagi`) (`next_cursor` of the response), so the oldest task stays reachable behind more than 1,000 newer ones (to4-s1-F6) | BR20 |
| Decision | In the detail page of the queue (`/permohonan/persetujuan/$id`): the request, the balance snapshot, the attachment, the earlier steps, and the change the approver decides on, per kind: `TIME_OFF` type, dates, part, units, balance; `DAY_CHANGE` the new hours or the day off; `ATTENDANCE` the proposed in and out and the sub-kind; `CANCELLATION` the dates to cancel. Two buttons in the header: `Setujui` (`success`) and `Tolak` (`destructive`). Each opens a `Dialog` with an optional note. A decision pair has no other primary action (DS-B03). A request that is not for the viewer shows read only with the reason "Menunggu persetujuan <nama>" | DS-B01, DS-B03, AC25 |
| HR list `/permohonan` | List report, **paged** (page, take 25, URL state), filters in a filter dialog (Status, Jenis, Karyawan, Periode), identifier first (`Nomor Permohonan`), row action menu. Primary action `Buat untuk Karyawan` beside the title | DS-F02, DS-G01, DS-G02, DS-G04 |
| HR on behalf `/permohonan/buat` | Object page, create mode: employee combobox (server search), kind, the same fields as the employee form, and a required "Alasan HR" (10 to 1,000 characters). Primary `Buat Permohonan` | BR11, AC11 |
| Messages | Success: toast (object plus passive verb: "Permohonan diajukan", "Permohonan disetujui", "Permohonan ditolak", "Permohonan dibatalkan"). Field problem: at the field. Page state: `Alert`. Lost answer: DS-M07 pattern with the same idempotency key | DS-M01, DS-M07, DS-W11 |
| Empty states | `Pengajuan`: "Belum ada permohonan" with `Buat Permohonan`. Filter empty: "Tidak ada permohonan untuk filter ini" with `Reset Filter`. Queue: "Tidak ada permohonan yang menunggu kamu" | DS-G06, DS-W05 |

## Names (DS-W06 to DS-W11)

| Meaning | UI text | Never write | Source |
|---|---|---|---|
| The module and one request | Permohonan | Request, Pengajuan for the object | Glossary term to add; `docs/prd/README.md` row 110 |
| The verb "send for approval" | Ajukan (toast "Permohonan diajukan") | Kirim, Submit | DS-W01 |
| Approver relation | Atasan Langsung | Manager, Supervisor | `docs/product-context.md` term to add |
| Approve, reject | Setujui, Tolak ("Permohonan disetujui", "Permohonan ditolak") | Approve, Reject | DS-W11 |
| Statuses | Menunggu, Disetujui, Ditolak, Dibatalkan, Kedaluwarsa | Pending, Expired | BR7 |
| The kinds | Cuti dan Izin, Ubah Hari Kerja, Perbaikan Absensi | Time Off, Day Change | BR1 |
| Attendance sub-kinds | Lupa Absen Masuk, Lupa Absen Pulang, Absen Gagal (Perangkat atau Jaringan), Alasan Terlambat, Alasan Pulang Awal, Tinjauan Di Luar Titik Absen | the enum codes | attendance ports |
| Resubmit | Ajukan Ulang | Banding, Appeal | BR9; legacy removed rows #27 |
| Cancel | Batalkan Permohonan, Ajukan Pembatalan | Hapus | DS-W04 |
| HR on behalf | Buat untuk Karyawan | Proxy | BR11 |

No text says "potongan", "denda", or "sanksi". New terms go to the Glossary in a plan task.

## Screen flow

```mermaid
flowchart LR
  tab["/me/permohonan tab Pengajuan"] -->|"Buat Permohonan"| new["/me/permohonan/baru"]
  new -->|"Ajukan"| detail["/me/permohonan/$id"]
  tab -->|"card"| detail
  detail -->|"Batalkan"| cancelDlg{{"Cancel dialog"}}
  detail -->|"Ajukan Pembatalan"| cancelSheet{{"Cancel sheet"}}
  detail -->|"Ajukan Ulang"| new
  inbox["/permohonan/persetujuan"] -->|"row"| dec["/permohonan/persetujuan/$id"]
  dec -->|"Setujui or Tolak"| decDlg{{"Decision dialog"}}
  hr["/permohonan"] -->|"Buat untuk Karyawan"| onbehalf["/permohonan/buat"]
  hr -->|"row"| hrDetail["/permohonan/$id"]
```

Entry points: an employee opens the bottom nav `Permohonan`. An Atasan and HR open the sidebar item `Persetujuan` (group "Cuti dan Lembur") that shows the queue first. HR also opens `Daftar Permohonan`.

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/me/permohonan` (`app/(employee)/me/permohonan/index.tsx`) | Own requests, infinite scroll | none (own rows) | create, open | implemented |
| `/me/permohonan/baru` | Create (also resubmit with `?ulang=<id>`) | none | submit | implemented |
| `/me/permohonan/$id` | Own request detail | none | cancel, request cancellation, resubmit | implemented |
| `/permohonan/persetujuan` | Worklist for the Atasan and HR | any of `permohonan:approve`, `permohonan:hr-step:approve`, `overtime:order:approve`, `overtime:hr-step:approve` | open | implemented |
| `/permohonan/persetujuan/$id` | Decide one request | `permohonan:read`, `permohonan:approve`, or `permohonan:hr-step:approve` (the last one reads only a request whose HR step waits for the caller, inside the company access list; 404 otherwise) | approve, reject (`permohonan:approve` for an `ATASAN` step, `permohonan:hr-step:approve` for an HR step) | implemented |
| `/permohonan/persetujuan/lembur/$id` | Decide one overtime order. The screen is specified in [`overtime/ui.md`](../overtime/ui.md); the route lives in this queue and calls `/inbox/overtime-orders/{id}` | `overtime:order:approve` or `overtime:hr-step:approve` | approve, reject (`overtime:order:approve` or `overtime:hr-step:approve`, checked by the overtime source) | implemented |
| `/permohonan` | HR list of every request in scope | `permohonan:read` | create for an employee (`permohonan:create:onbehalf`) | implemented |
| `/permohonan/$id` | HR detail, read only | `permohonan:read` | none | implemented |
| `/permohonan/buat` | HR creates for an employee | `permohonan:create:onbehalf` | submit | implemented |

## Elements

### Own list `/me/permohonan`

Floorplan: list report, phone, infinite scroll.

```wireframe
Top bar | Permohonan | Bell
Tabs | Pengajuan @primary | Saldo Cuti | Lembur
Buat Permohonan @primary
Chips | Semua | Menunggu | Disetujui | Ditolak
Card | Cuti Tahunan | 11-15 Jan 2027 | Menunggu
Card | Alasan Terlambat | 5 Jan 2027 | Disetujui
Bottom nav | Beranda | Jadwal | Absensi | Permohonan @primary | Akun
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Card | `reference`, `kind`, `type_name`, `start_date`, `end_date`, `status` | open → `/me/permohonan/$id` | none | AC1 |
| Status chips | – | filter → `GET /api/app/permohonan/me/requests?status` | none | AC1 |
| Buat Permohonan | – | → `/me/permohonan/baru` | none | AC1 |

### Create `/me/permohonan/baru`

Floorplan: object page, create mode.

```wireframe
Top bar | Buat Permohonan
Radio | Jenis Permohonan | Cuti dan Izin | Ubah Hari Kerja | Perbaikan Absensi
Select | Jenis Cuti/Izin
Date | Mulai | Sampai
Radio | Bagian Hari | Penuh | Pagi | Siang
Hint | Sisa saldo 18 hari. Pengajuan ini memakai 3 hari.
Textarea | Alasan
File | Lampiran
Bar | Batal | Ajukan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Kind, type, dates, part, reason | `kind`, `leave_type_id`, `start_date`, `end_date`, `day_part`, `reason` | preview → `POST /api/app/permohonan/me/requests/preview` | none | AC1, AC12 |
| Form options | `types` with limits, `attendance_kinds`, `day_change_allowed` | load → `GET /api/app/permohonan/me/form-options` | none | AC11 |
| Balance hint | `units`, `available_units`, `attachment_required`, `attachment_allowed` | from the preview | none | AC1, AC13, AC30 |
| Lampiran | `files` (JPG, PNG, PDF, 5 MiB, 3). Shown when the preview says `attachment_required` (required) or `attachment_allowed` (optional, labeled so) | part of submit | none | AC13, AC30 |
| Ajukan | – | `POST /api/app/permohonan/me/requests` (multipart, `idempotency_key`) | none | AC1, AC4, AC10, AC12, AC13, AC15, AC16 |
| Attendance fix fields | `work_date`, `attendance_kind`, `proposed_in`, `proposed_out` | same submit | none | AC9, AC10 |
| Day change fields | `date`, `day_change_kind` (Libur or jam kerja), `custom_start`, `custom_end` | same submit | none | AC19 |

### Own detail `/me/permohonan/$id`

Floorplan: object page, display.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, key facts | `reference`, `kind`, `status`, `type_name`, `start_date`, `end_date`, `day_part`, `units` | load → `GET /api/app/permohonan/me/requests/{id}` | none | AC1 |
| Persetujuan | `steps` (`order`, `status`, `approver_name`, `decided_at`, `note`) | – | none | AC2, AC23 |
| Lampiran | `attachments` (`name`, `size`) | open → `GET /api/app/permohonan/me/requests/{id}/attachments/{aid}` | none | AC13 |
| Batalkan Permohonan | – | `POST /api/app/permohonan/me/requests/{id}/cancel` | none | AC24 |
| Ajukan Pembatalan | `days` of the future days | `POST /api/app/permohonan/me/requests/{id}/cancellations` | none | AC17 |
| Ajukan Ulang | – | → `/me/permohonan/baru?ulang=id` then submit with `previous_request_id` | none | AC8 |

### Queue `/permohonan/persetujuan`

Floorplan: worklist (tab `Menunggu Saya`, no filter row) and list report (tab `Tim Saya`, paged).

```wireframe
Sidebar @sidebar | Persetujuan @primary
Tabs | Menunggu Saya (3) @primary | Tim Saya
Table @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Menunggu Saya rows | `reference`, `employee_name`, `kind`, `type_name`, `start_date`, `end_date`, `submitted_at`, `due_at` | open → `/permohonan/persetujuan/$id` | `permohonan:approve` (an `ATASAN` step) or `permohonan:hr-step:approve` (an HR step) | AC2, AC3 |
| Tim Saya rows | same plus `status`, `level` (direct or indirect) | filter → `GET /api/app/permohonan/inbox?tab=team&status&kind&employee_id&from&to&page&take`. The filters are Status, Jenis, Karyawan, and Periode. The employee picker reads `GET /api/app/permohonan/lookups/employees`, which needs `permohonan:create:onbehalf`: a holder of `permohonan:approve` alone sees no `Karyawan` filter until the contract has a lookup for approvers (open point for ARC) | `permohonan:approve` | AC20 |
| Tab counts | `waiting_count` (`null` whenever `partial = true`, for any failed source operation: the tab shows no number until `Coba lagi` succeeds), `team_count` | from the `GET /api/app/permohonan/inbox` response (one call; counts only the sources the caller may see) | any queue key | AC2, AC34 |
| Overtime order rows | `reference`, `employee_name`, `kind` = `OVERTIME_ORDER`, window, `due_at` | open → `/permohonan/persetujuan/lembur/$id` (`GET /api/app/permohonan/inbox/overtime-orders/{id}`) | `overtime:order:approve` or `overtime:hr-step:approve` | overtime AC5 |

### Decision `/permohonan/persetujuan/$id`

Floorplan: object page, display, with a header decision pair.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and facts | `reference`, `employee_name`, `status`, `kind`, `type_name`, dates, `units` | load → `GET /api/app/permohonan/requests/{id}` | `permohonan:read`, `permohonan:approve`, or `permohonan:hr-step:approve` (an HR-step holder reads only a request whose HR step waits for them; 404 otherwise, same as api.md) | AC20, AC37 |
| Lampiran | `files` (name, type) of the request | open → `GET /api/app/permohonan/requests/{id}/attachments/{aid}` (60 s URL) | same three keys, same scope | AC37 |
| Change details | per kind: `type_name`, `start_date`, `end_date`, `day_part`, `units`; `custom_start`, `custom_end`, `change_kind`; `proposed_in`, `proposed_out`, `attendance_kind`; `cancel_dates` | – | same | AC2, AC17, AC19 |
| Balance snapshot | `balance_units`, `available_units` (read from `leave`) | – | same | AC1 |
| Steps | `steps` | – | same | AC3 |
| Setujui, Tolak | `note` (optional, 1 to 500 characters) | `POST /api/app/permohonan/requests/{id}/decisions` (`decision`, `step_order`, `note`, `idempotency_key`) | `permohonan:approve` or `permohonan:hr-step:approve` by step | AC2, AC3, AC5, AC6, AC7, AC25, AC29 |

### HR list `/permohonan`

Floorplan: list report, paged. Filter dialog: Status, Jenis, Karyawan, Periode. Columns: `Nomor`, `Karyawan`, `Jenis`, `Tanggal`, `Hari`, `Status`, `Langkah Saat Ini`.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | `reference`, `employee_name`, `type_name`, `start_date`, `end_date`, `units`, `status`, `current_step` | open → `/permohonan/$id` | `permohonan:read` | AC20 |
| Filters | – | `GET /api/app/permohonan/requests?status&kind&employee_id&from&to&page&take` | `permohonan:read` | AC20 |
| Buat untuk Karyawan | – | → `/permohonan/buat` | `permohonan:create:onbehalf` | AC11 |

### HR create `/permohonan/buat`

Same fields as the employee form plus `employee_id` (combobox, `GET /api/app/permohonan/lookups/employees?search`, one lookup per module like `attendance` and `schedule`) and `on_behalf_reason`. After the employee is chosen, the form loads the options of that employee with `GET /api/app/permohonan/form-options?employee_id` and previews with `POST /api/app/permohonan/requests/preview`, so types, limits, and the balance hint are those of the chosen employee, not of the HR account. Submit: `POST /api/app/permohonan/requests`. A request with no file goes as JSON through the server function `createOnBehalf`. A request with files goes as multipart through the server route `/api/permohonan/requests` of this app. The attachment field follows the preview like the own form (BR13): shown when `attachment_allowed` or `attachment_required`, and the create waits for the preview of the values on screen. A file never goes from the browser to the API. A lost answer keeps `Kirim Ulang` open even when the next preview finds a clash. An account with `permohonan:create:onbehalf` and without `permohonan:read` goes home after the success toast, because the detail page needs `permohonan:read`. AC11.

## Permission matrix

| Action (permission) | Employee | Atasan | HR | Admin |
|---|---|---|---|---|
| create own, cancel own, read own (none) | allow | allow | allow | allow |
| read the tree (`permohonan:approve`) | deny | allow | allow | allow |
| decide an `ATASAN` step that names the viewer (`permohonan:approve`) | deny | allow | allow | allow |
| decide an HR step (`permohonan:hr-step:approve`) | deny | deny | allow | allow |
| read all in company scope (`permohonan:read`) | deny | deny | allow | allow |
| create for an employee (`permohonan:create:onbehalf`) | deny | deny | allow | allow |

An employee who is also an Atasan has both rows. A holder of `permohonan:approve` who is not the resolved approver reads but cannot decide (the buttons are hidden, the API answers 403).

## List loading mode (user decision 2026-12-24, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/me/permohonan` | infinite scroll, no virtualization | 25 | 4 (100 rows) | 30 s | 2026-12-24, user (Q1) |
| `/permohonan/persetujuan` (both tabs) | paged | 25 | – | 15 s | 2026-12-24, user (Q1) |
| `/permohonan` | paged | 25 | – | 30 s | 2026-12-24, user (Q1) |

## List state in the URL (FD04)

| Route | URL params | Default |
|---|---|---|
| `/me/permohonan` | `status` | all |
| `/permohonan/persetujuan` | `tab`, `page`, `take`, `status`, `kind`, `employee_id`, `from`, `to` | `waiting`, 1, 25 |
| `/permohonan` | `page`, `take`, `status`, `kind`, `employee_id`, `from`, `to` | 1, 25 |

## Forms

| Form | Fields (from `packages/shared/src/permohonan/`) | Server errors mapped | Status |
|---|---|---|---|
| time off | `leave_type_id`, `start_date`, `end_date`, `day_part`, `reason`, `files` | 422 `INSUFFICIENT_BALANCE` → banner, `BACKDATE_LIMIT` → `start_date`, `ATTACHMENT_REQUIRED` → `files`, `OVERLAP` → dates, `TYPE_NOT_ALLOWED` → type, `NO_WORK_DAY` → dates | implemented |
| day change | `date`, `day_change_kind`, `custom_start`, `custom_end`, `reason` | 422 `PATTERN_NOT_ALLOWED` → banner, `OVERLAP` → date | implemented |
| attendance fix | `work_date`, `attendance_kind`, `proposed_in`, `proposed_out`, `reason` | 422 `DEADLINE_PASSED` → `work_date`, `DUPLICATE_REQUEST` → banner | implemented |
| decision | `note` | 409 `STALE_STEP` → `Alert` "Langkah persetujuan sudah berubah. Muat ulang halaman ini lalu putuskan lagi."; any other 409 → `Alert` "Permohonan sudah berubah. Muat ulang halaman ini lalu putuskan lagi."; both load the request again (AC29) | implemented |
| cancellation | `days`, `reason` | 422 `DAY_PASSED` → days | implemented |
| HR on behalf | the fields above plus `employee_id`, `on_behalf_reason` | 403 for the own account | implemented |

## States

- Loading: a skeleton card list or table region. Empty: see Screen design decisions.
- Error: an `Alert` with "Permohonan tidak dapat dimuat. Coba lagi." and `Muat Ulang`.
- A request out of scope: the standard "Halaman tidak ditemukan" (404, never 403).
- A lost answer on submit: the DS-M07 pattern; `Kirim Ulang` sends the same `idempotency_key` and files.
- No network: `Alert` "Permohonan belum terkirim. Periksa jaringan lalu coba lagi." Nothing is queued on the phone.
