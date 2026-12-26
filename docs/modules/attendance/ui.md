# Attendance — UI

Design rules: `docs/DESIGN.md` (DS-W01 to DS-W11 and the Glossary apply). Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md). Flows: [flow.md](flow.md).
Feature code: `apps/web/src/features/attendance/`. Routes: `apps/web/src/app/(employee)/me/attendance/` (employee shell, mobile only, [ADR 0039](../../architecture/0039-employee-shell-minimal.md) on `feature/schedule`) and `apps/web/src/app/(application)/attendance/` (backoffice shell).
QA report (black box per AC): `docs/qa/2026-12-23-attendance.md`, written by the QA group of the plan. Every item below is `planned ([plan](../../plans/2026-12-23-attendance.md))`.

Web paths follow the module name. The browser never calls the API (ADR 0033): each endpoint below is called by a server function of the BFF. The selfie goes through the upload server route of `file-upload`.

The look of the employee app, with these screens (`/me/attendance`, the punch flow, `/me/attendance/history`), is in [DESIGN.md](DESIGN.md). Read it before you change one of them.

## Screen design decisions

The decisions of `frontend-design`, one line each, before any Elements table (L326).

| Decision | Choice | Reason |
|---|---|---|
| Task of `/me/attendance` | The employee records the start and the end of work, and a break, with one tap and a short check | Several times a day, on a phone, often outdoors |
| Phone only | Every employee screen is designed for one phone width (360 to 430 px). There is no desktop layout and no table. On a wide screen the shell keeps one centered column with a maximum width (ADR 0039 §1). The HR screens stay on the backoffice desktop layout | User instruction 2026-12-23; ADR 0039 |
| Floorplan of `/me/attendance` | Fiori **object page** (a one-object page with a status header and sections), phone form: a header block, a "Jadwal Hari Ini" section, a "Waktu Hari Ini" section, and a sticky bottom action bar | DS-F01. One screen, one floorplan. The object is "today" |
| Split shifts (user decision 2026-12-23) | A date can have two or more periods. The section "Jadwal Hari Ini" lists every period as one line: "Periode 1  08:00 - 10:00", with its state (Selesai, Berjalan, Berikutnya, Belum dibuka, Lupa Absen Pulang) and its times. The sticky button acts on the period that the server names in `next_action` (the open period, else the first period whose window is open and that has no Clock In). With no such period the button is off and the reason names the next opening: "Periode 3 dibuka pukul 14:00". The client never sends a period number | S10, AC84. Server picks the period |
| Status header | The top block shows the day and date, the planned work (start to end, break minutes; for a split day the first start to the last end and the number of periods), the work mode chip (WFO or WFA, with the Area WFA name), the location, and the zone state (for WFO: "Titik absen siap", "Titik absen belum diatur", or after a punch the zone result: "Di dalam titik absen", "Di luar titik absen"; for WFA: "Bebas lokasi"). Its look is the hero panel in [DESIGN.md](DESIGN.md) | The employee sees the facts for the next decision at once |
| Message strip | One strip under the header, at most one at a time, for a warning or a block reason (privacy notice, window not open, no network, uncertain answer, MISSING_CLOCK_OUT of yesterday). `Alert` component, one text, at most one link | DS-M02. Fiori message strip |
| Primary action | One primary button in the sticky bottom bar above the bottom navigation: `Absen Masuk` before Clock In, `Absen Pulang` while at work, and none when the day is complete. `Mulai Istirahat` and `Selesai Istirahat` are secondary buttons in the "Waktu Hari Ini" section, not in the bar | DS-B01. The state decides. A thumb reaches the bar |
| Punch steps | One full-screen flow in the same route, a short wizard of phone steps with a progress line "Langkah 1 dari 3": **Lokasi** (location check), **Foto** (selfie), **Konfirmasi** (summary: time to be recorded is the server time, the location result, the photo, and the primary `Kirim Absen`). A fourth step, **Catatan**, opens only when the server answers `NOTE_REQUIRED`: the note field, then `Kirim Absen` again. `Kembali` returns, `Batal` leaves. A step is a state, not a route, so a reload starts again and a challenge is never reused | The camera needs the whole screen. The client cannot know a flag before the server answers (T17), so the note step follows the first send. Decision D7 (plan) |
| GPS step | The screen asks for the challenge first, then reads the position. It shows the accuracy in meters and the text "Akurasi baik" or "Akurasi kurang baik, coba lagi" against the limit that the server returns. `Coba Lagi` repeats the reading | BR6, BR36. The limit is a Settings value: the screen never hard-codes 50 |
| Selfie step | A live camera view and one shutter button. No file input, no gallery. `Ulangi Foto` retakes. The page holds the photo in memory only | BR37, AC49 |
| Suspicious punch note | The server answers `NOTE_REQUIRED`. The same flow opens the fourth step "Catatan Absen" with one required field (10 to 500 characters) and `Kirim Absen`. The text says "Lokasi kamu di luar titik absen" only for OUT_OF_ZONE. Another case says "Tulis catatan sebelum absen dikirim." and names nothing | BR48, T17, AC70. The screen never names a hidden flag |
| Early clock-out | A `ConfirmDialog` before the camera step: "Kamu pulang 30 menit lebih awal dari jadwal. Lanjut Absen Pulang?" with `Lanjut` and `Kembali`. It is a notice with the shortfall. It never says "denda" or "potongan" | Legacy §7.2; BR13, AC24 |
| Lost answer | If the answer of a punch is lost, the screen shows an `Alert` "Absen belum diketahui berhasil atau tidak" with `Kirim Ulang` (same key, same photo) and a link `Ajukan Koreksi` | DS-M07. The idempotency key makes a resend safe (BR4) |
| No network | `Alert` "Absen belum terkirim. Periksa jaringan lalu coba lagi." and the link `Ajukan Koreksi`. Nothing is queued or stored on the phone | BR31, AC42, AC73 |
| Receipt | After success, the "today" card shows the time (local, server time), the work mode, and the zone result for WFO. A toast says "Absen masuk tercatat" | T14. The employee keeps a receipt |
| Button off states | A disabled primary button always shows one reason line under it: no planned work, a day off, the window not open yet ("Absen masuk dibuka pukul 06:00"), no titik absen at the location, notice not acknowledged | BR1, BR3, BR12, BR26, AC14 |
| Privacy gate | A banner in the banner slot "Baca pemberitahuan privasi dulu" links to `/me/privacy-notice` and the primary button is off with the reason | BR26 |
| Month history | Employee shell page `/me/attendance/history`: Fiori **list report**, phone form: a month select (previous and next arrows), three day counts (Lengkap, Terlambat, Lupa Pulang), a one-line month summary, and a simple list with one row per date (date, times, status with late or early minutes, shift bar). A row with one recorded time names it ("Masuk 08:58"). A date with several periods shows one row with one line per period ("P1 08:00 - 10:00"). No table, no filter bar. A tap opens a bottom `Sheet` with the day detail. No paging (at most 62 rows a month) | A phone reads a list, not a table. Decision D2 (plan) |
| Day detail | One block per period: original and effective times, break total, own note, own selfie and map point (while they exist), and the link `Ajukan Koreksi` (to Permohonan). The own selfie is a short presigned URL | BR27, AC38 |
| HR history | List report `/attendance/records`, paged (take 25), URL filters, a table with the identifier first (DS-G02). Above 2,000 matches the table does not show and an `Alert` asks to narrow the filter | BR28, AC39, user answer Q12 |
| Record detail | Object page: key facts, a punches table (original and effective), breaks, corrections history, flags. Evidence opens only on `Lihat Bukti` | BR21, BR27, DS-F03 |
| Correction | Side panel `Ubah Waktu`: kind, new time, reason (10 to 1,000). Few fields, no line items | DS-F04, BR22 |
| Absence | `ConfirmDialog`-style `Dialog` `Tetapkan Tidak Hadir` with one required reason | BR20, BR22 |
| Evidence | `Dialog` "Bukti Absen" with the selfie and the coordinates as text and a link to an external map. The dialog text says "Pembukaan bukti ini dicatat di log aktivitas." It opens only after `Lihat Bukti` | BR27, T10 |
| Anomaly queue | Worklist `/attendance/anomalies`, paged, grouped by the filter "Jenis". Each row shows the employee, the date, the kind, and the count of refused attempts | BR20, BR41 |
| Titik Absen admin | List of locations with the current version. Object page of a location with its versions and the zones of the selected version. A new version is a page (line items: zones) | DS-F04 |
| Pengecualian | List report with a side panel `Tambah Pengecualian` (employee, from, until, reason) | 4 fields, DS-F04 |
| Data pull | One page with a form (range, division). `Unduh CSV` is primary. `Cetak PDF` is secondary and opens the print host | BR29, S18 |
| Correction report | List report for Admin: actor, month, count, kinds | BR44 |
| List loading mode | All HR lists are paged (user answer Q12, A8). The employee history is a month list without paging (decision D2, closed) | `AGENTS.md` → Open decisions |
| Messages | Success: toast (object plus passive verb). Field problem: at the field. A page state: `Alert`. A refused punch: `Alert` with the cause that the employee may know: accuracy, challenge, or "Absen ditolak. Hubungi HR." for any other refusal | DS-M01, T17 |

## Names (DS-W06 to DS-W11)

| Meaning | UI text | Never write | Source |
|---|---|---|---|
| Clock In, Clock Out | Absen Masuk, Absen Pulang (toast "Absen masuk tercatat", "Absen pulang tercatat") | Clock In, Check-in | Glossary term "Absensi". Decision D6 (plan) |
| Break buttons | Mulai Istirahat, Selesai Istirahat | Break | BR14 |
| The module | Absensi | Kehadiran | Glossary |
| A geofence zone (point and radius) | Titik Absen | Zona, Geofence, Area WFA | The schedule glossary keeps "Area WFA" for the WFA label. Decision D6 (plan) |
| Version of the zones of a location | Versi Titik Absen | Revisi | BR11 |
| Correction | Koreksi (`Ubah Waktu`, toast "Waktu diubah") | Edit, Penyesuaian | DS-W01 |
| Absence set by HR | Tidak Hadir (`Tetapkan Tidak Hadir`) | Alpa, Mangkir | BR20 |
| Daily status | Belum Absen, Sedang Bekerja, Lengkap, Lupa Absen Pulang, Tidak Hadir | Pending, Open | BR19 |
| Anomaly kinds | Belum Absen Masuk, Lupa Absen Pulang, Belum Absen Pulang, Terlambat, Pulang Cepat, Di Luar Titik Absen, Istirahat Lebih, Istirahat Belum Selesai, Tidak Hadir | Pelanggaran, Sanksi | BR20 |
| Flags (HR and Atasan only) | Di Luar Titik Absen, Lokasi Lama, Perjalanan Tidak Wajar, Foto Sama, Perangkat Baru, Perangkat Bersama, Bukan Perangkat Seluler | Fraud, Curang, Palsu | BR40. The employee never sees these names except the zone result |
| Evidence | Bukti Absen (foto dan titik lokasi) | Selfie (in a label) | DS-W06 |
| Work mode | WFO, WFA (glossary) with the name of the Area WFA | WFH | schedule glossary |
| The request | Pengajuan Koreksi (`Ajukan Koreksi`) | Request | Permohonan owns the word |

No text on any attendance screen holds "potongan", "denda", or "sanksi" (AC24). Action verbs follow DS-W01.

## Screen flow

Employee shell, mobile only:

```mermaid
flowchart LR
  SC["/me/attendance Absensi"] -->|"Absen Masuk, Absen Pulang"| PF["Punch flow: Lokasi, Foto, Konfirmasi"]
  PF -->|"NOTE_REQUIRED"| NS{{"Step Catatan Absen"}}
  NS -->|"Kirim Absen"| PF
  PF -->|"success"| SC
  PF -->|"error or lost answer"| AL{{"Alert Kirim Ulang or Ajukan Koreksi"}}
  AL -->|"Kirim Ulang"| PF
  SC -->|"Mulai Istirahat, Selesai Istirahat"| SC
  SC -->|"Riwayat"| HI["/me/attendance/history"]
  HI -->|"day row"| DD{{"Sheet Rincian Hari"}}
  DD -->|"Ajukan Koreksi"| PM["Permohonan (other module)"]
  SC -->|"banner"| PN["/me/privacy-notice"]
```

Backoffice shell, sidebar group "Absensi":

```mermaid
flowchart LR
  AQ["/attendance/anomalies"] -->|row| RD["/attendance/records/$id"]
  RH["/attendance/records"] -->|row| RD
  RD -->|"Ubah Waktu"| CP{{"Side panel Koreksi"}}
  RD -->|"Tetapkan Tidak Hadir"| AB{{"Dialog Tidak Hadir"}}
  RD -->|"Lihat Bukti"| EV{{"Dialog Bukti Absen"}}
  GL["/attendance/geofences"] -->|"location row"| GD["/attendance/geofences/$locationId"]
  GD -->|"Buat Versi"| GN["/attendance/geofences/$locationId/versions/new"]
  GX["/attendance/geofence-exceptions"] -->|"Tambah Pengecualian"| XP{{"Side panel Pengecualian"}}
  EX["/attendance/export"] -->|"Cetak PDF"| PH["Print host"]
  CR["/attendance/reports/corrections"]
```

Entry points: an employee opens `/me/attendance` from the bottom navigation item `Absensi`. The bottom nav has five items: `Beranda`, `Jadwal`, `Absensi`, `Permohonan`, `Akun` (user decision 2026-12-25; `Pengumuman` leaves the nav). An Atasan opens `Antrean Anomali` first. HR opens `Antrean Anomali`. Admin opens the same, plus `Laporan Koreksi`.

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/me/attendance` | Today card, punch flow, breaks | none (own rows) | clock in, clock out, breaks (none, own rows) | planned |
| `/me/attendance/history` | Own month history and day detail | none (own rows) | – | planned |
| `/attendance/records` | History with filters | `attendance:read` | open row | planned |
| `/attendance/records/$id` | Record detail | `attendance:read` | correct (`attendance:correct`), set absence (`attendance:correct`), open evidence (`attendance:evidence:read`) | planned |
| `/attendance/anomalies` | Anomaly queue | `attendance:read` | open row | planned |
| `/attendance/geofences` | Locations and their current Versi Titik Absen | `attendance:geofence:manage` | open | planned |
| `/attendance/geofences/$locationId` | Versions and zones of a location | `attendance:geofence:manage` | `Buat Versi`, `Batalkan Versi` (`attendance:geofence:manage`) | planned |
| `/attendance/geofences/$locationId/versions/new` | New version with zones | `attendance:geofence:manage` | save | planned |
| `/attendance/geofence-exceptions` | Exceptions per employee | `attendance:geofence:manage` | add, cancel (`attendance:geofence:manage`) | planned |
| `/attendance/export` | Data pull | `attendance:export` | download CSV, print (`attendance:export`) | planned |
| `/attendance/reports/corrections` | Corrections per actor and month | `attendance:audit:read` | – | planned |

## Elements

### Absensi `/me/attendance`

Floorplan: Fiori object page, phone form (status header, two sections, sticky bottom action bar).

```wireframe
Absensi @primary
Selasa 5 Jan 2027 | WFO · Office 1 | Di dalam titik absen
Pesan: Absen masuk dibuka pukul 06:00 @muted
Jadwal 09:00 - 17:30 | Istirahat 60 menit
Masuk 09:12 | Pulang - | Istirahat 0 menit
Mulai Istirahat @muted | Riwayat @muted
Absen Pulang @primary
Beranda | Jadwal | Absensi | Permohonan | Akun @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Status header and sections | the list of periods (number, planned start and end, state, times), `next_action` (kind, period number, reason when off), work mode, Area WFA name, location name, zone state, status, times of the record, break total, late or early minutes, button state and its reason | load → `GET /api/app/attendance/me/today` | none (own rows) | AC1, AC2, AC14, AC46, AC84 |
| `Absen Masuk` (primary, sticky bottom bar) | – | challenge → `POST /api/app/attendance/me/challenges`, then `POST /api/app/attendance/me/clock-in` | none (own rows) | AC1, AC3, AC4, AC6, AC7, AC11 |
| `Absen Pulang` (primary while at work, sticky bottom bar) | shortfall text from the planned end | `POST /api/app/attendance/me/clock-out` | none (own rows) | AC16, AC19, AC20, AC81 |
| `Mulai Istirahat`, `Selesai Istirahat` | open break time, break total, allowance, BREAK_OVER minutes | `POST /api/app/attendance/me/breaks/start`, `POST /api/app/attendance/me/breaks/end` | none (own rows) | AC17, AC18, AC75 |
| Punch flow, step Lokasi | accuracy, the limit | uses the challenge, no call | – | AC7, AC47 |
| Punch flow, step Foto | camera preview (no file input) | – | – | AC49 |
| Punch flow, step Konfirmasi | server time rule, location result, photo | sends the punch (`POST .../clock-in` or `.../clock-out`) | none (own rows) | AC3, AC6 |
| Punch flow, step Catatan (only after `NOTE_REQUIRED`) | the zone result text for OUT_OF_ZONE only | resend the same punch with `note` | none (own rows) | AC11, AC68, AC69, AC70 |
| Alert no network or lost answer | – | `Kirim Ulang` repeats the call with the same key | none (own rows) | AC4, AC42, AC73 |
| Banner privacy | – | link to `/me/privacy-notice` | none | AC36 |

### Riwayat Absensi saya `/me/attendance/history`

Floorplan: Fiori list report, phone form (a month select and a simple list, no table).

```wireframe
Riwayat Absensi @primary
Januari 2027 | < > @muted
Lengkap 1 | Terlambat 1 | Lupa Pulang 0
2 hari tercatat | Terlambat 12 menit | Istirahat 30 menit @muted
5 Sel | 08:55 - 17:35 WIB | Lengkap
4 Sen | 09:12 - 17:30 WIB | Terlambat 12 menit
Day rows @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Month select | month | filter → `GET /api/app/attendance/me/history?month` | none (own rows) | AC20 |
| Month counts | days that are complete, days with late minutes, days with at least one period in status `MISSING_CLOCK_OUT` (a running period adds nothing; a day counts once); counted from the loaded month | – | none (own rows) | AC20 |
| Day row | work date, status, effective in and out, late and early minutes, break total, anomaly names for BREAK_OVER and MISSING_CLOCK_OUT | open → Sheet | none (own rows) | AC17, AC22 |
| Sheet Rincian Hari | original and effective times, own note, own selfie and point while they exist | `GET /api/app/attendance/me/punches/{id}/evidence` | none (own rows) | AC25, AC38 |
| `Ajukan Koreksi` | – | link to Permohonan (a disabled link with the text "Segera hadir" until Permohonan ships) | none | AC30, AC77 |

### Riwayat Absensi `/attendance/records`

Floorplan: list report.

```wireframe
Sidebar @sidebar | Riwayat Absensi @primary
Bulan | Karyawan | Divisi | Mode Kerja | Lokasi | Terapkan @muted
Table @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | employee number first, employee name, work date, work mode, location, status, effective in and out, late minutes, early-leave minutes, break total, anomaly names | open → `/attendance/records/$id` | `attendance:read` | AC22, AC23 |
| Filters | month, employee, division, work mode, location | filter → `GET /api/app/attendance/records?month&employee_id&division_id&work_mode&location_id&page&take` | `attendance:read` | AC39 |
| Alert too many rows | the count | the filter must be narrower | `attendance:read` | AC39 |
| Employee and division pickers | id, name | `GET /api/app/attendance/lookups/employees`, `GET /api/app/organization/lookups/divisions` (existing) | `attendance:read` | AC37 |

### Rincian Absensi `/attendance/records/$id`

Floorplan: object page.

```wireframe
Sidebar @sidebar | Rincian Absensi @primary
Reffy · 5 Jan 2027 | WFO · Office 1 | Lengkap
Waktu asli | Waktu efektif | Selisih
Absen Masuk | 09:40 | 09:00
Absen Pulang | 17:35 | 17:35
Ubah Waktu @primary | Lihat Bukti @muted | Tetapkan Tidak Hadir @muted
Riwayat Koreksi @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Key facts | employee, work date, work mode, location, Area WFA name, status, late and early minutes, break total, row version | load → `GET /api/app/attendance/records/{id}` | `attendance:read` | AC25, AC62 |
| Punches table | kind, original time, effective time, zone result, flags, note, refused attempts of the day | – | `attendance:read` | AC21, AC25, AC52 |
| Corrections table | kind, value before, value after, reason, actor, time, source | – | `attendance:read` | AC29 |
| `Ubah Waktu` (primary) | – | open panel, then `POST /api/app/attendance/records/{id}/corrections` | `attendance:correct` | AC25 to AC28, AC54 |
| `Tetapkan Tidak Hadir` | reason | `POST /api/app/attendance/absences` | `attendance:correct` | AC28, AC29 |
| `Lihat Bukti` | selfie, coordinates (text) | `GET /api/app/attendance/records/{id}/evidence` | `attendance:evidence:read` | AC37, AC60, AC61 |

### Antrean Anomali `/attendance/anomalies`

Floorplan: worklist.

```wireframe
Sidebar @sidebar | Antrean Anomali @primary
Jenis | Divisi | Tanggal | Terapkan @muted
Table @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | employee number first, name, work date, anomaly name, minutes, refused attempts, since | open → `/attendance/records/$id` | `attendance:read` | AC23, AC52 |
| Filters | kind, division, date range | `GET /api/app/attendance/anomalies?kind&division_id&from&to&page&take` | `attendance:read` | AC23 |
| Sidebar count | open anomalies | `GET /api/app/attendance/anomalies?take=1` (total) | `attendance:read` | AC23 |

### Titik Absen `/attendance/geofences`, `/attendance/geofences/$locationId`, `/attendance/geofences/$locationId/versions/new`

Floorplan: list report, then object page, then a create page with line items.

```wireframe
Sidebar @sidebar | Titik Absen @primary
Lokasi | Versi Aktif | Jumlah Titik | Berlaku Sejak
Table @table
Buat Versi @primary | Nama | Latitude | Longitude | Radius (m)
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Location table | location name, active version start date, zone count | `GET /api/app/attendance/geofences?page&take&company_id` | `attendance:geofence:manage` | AC12 |
| Version list and zones | version start and end, zones (name, latitude, longitude, radius), locked mark | `GET /api/app/attendance/geofences/{locationId}` | `attendance:geofence:manage` | AC12 |
| `Buat Versi` page | start date, zone lines (name, latitude, longitude, radius 1 to 10,000, at most 100) | `POST /api/app/attendance/geofences/{locationId}/versions` | `attendance:geofence:manage` | AC12, AC8 |
| `Batalkan Versi` | – | `POST /api/app/attendance/geofences/{locationId}/versions/{versionId}/cancel` (only an unused version that has not begun) | `attendance:geofence:manage` | AC12 |

### Pengecualian Titik Absen `/attendance/geofence-exceptions`

Floorplan: list report with a side panel.

```wireframe
Sidebar @sidebar | Pengecualian Titik Absen @primary
Karyawan | Status | Tambah Pengecualian @primary
Table @table
Dari | Sampai | Alasan | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | employee, from, until, reason, actor, status | `GET /api/app/attendance/geofence-exceptions?page&take&employee_id&status` | `attendance:geofence:manage` | AC13 |
| `Tambah Pengecualian` | employee, from, until, reason | `POST /api/app/attendance/geofence-exceptions` | `attendance:geofence:manage` | AC12, AC13 |
| `Batalkan` (row menu) | reason | `POST /api/app/attendance/geofence-exceptions/{id}/cancel` | `attendance:geofence:manage` | AC13 |

### Tarik Data `/attendance/export`

Floorplan: initial page with a form.

```wireframe
Sidebar @sidebar | Tarik Data @primary
Dari | Sampai | Divisi
Unduh CSV @primary | Cetak PDF @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Form | from, until (at most 366 days), division | – | `attendance:export` | AC40 |
| `Unduh CSV` | file | `GET /api/app/attendance/export?from&until&division_id` | `attendance:export` | AC40 |
| `Cetak PDF` | the same columns, grayscale | `GET /api/app/attendance/export/print?from&until&division_id` (print data), then the print host | `attendance:export` | AC74 |

### Laporan Koreksi `/attendance/reports/corrections`

Floorplan: list report.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | actor, month, count, kinds, reasons count | `GET /api/app/attendance/reports/corrections?month&page&take` | `attendance:audit:read` | AC57 |

## Permission matrix

Roles come from `README.md` → Actors and permissions. A system position passes every check and is not listed.

| Action (permission) | Employee | Atasan | HR | Admin | Finance, IT |
|---|---|---|---|---|---|
| clock in, clock out, breaks, own history (own rows, no key) | allow | allow (own rows) | allow (own rows) | allow (own rows) | allow (own rows, when `employee_id` exists) |
| read history and anomaly queue (`attendance:read`) | deny | allow (team in scope) | allow | allow | deny |
| open evidence of others (`attendance:evidence:read`) | deny | allow (in scope) | allow | allow | deny |
| correct, set absence (`attendance:correct`) | deny | deny | allow (not own record) | allow (also the record of HR) | deny |
| manage zones and exceptions (`attendance:geofence:manage`) | deny | deny | allow | allow | deny |
| data pull and print (`attendance:export`) | deny | deny | allow | allow | deny |
| correction report (`attendance:audit:read`) | deny | deny | deny | allow | deny |

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/attendance/records` | paged | 25 | – | 30 s | user answer Q12 (all lists paged) |
| `/attendance/anomalies` | paged | 25 | – | 30 s | user answer Q12 |
| `/attendance/geofences` | paged | 25 | – | 60 s | user answer Q12 |
| `/attendance/geofence-exceptions` | paged | 25 | – | 60 s | user answer Q12 |
| `/attendance/reports/corrections` | paged | 25 | – | 60 s | user answer Q12 |
| `/me/attendance/history` | one month list, no paging | – | – | 30 s | decision D2 (plan, closed) |

## List state in the URL (FD04)

| Screen | URL param | Control | Default |
|---|---|---|---|
| records | `month`, `employee_id`, `division_id`, `work_mode`, `location_id`, `page` | month select, pickers | current month |
| anomalies | `kind`, `division_id`, `from`, `until`, `page` | selects, date range | all kinds, last 7 days |
| geofence-exceptions | `employee_id`, `status`, `page` | picker, select | active |
| corrections report | `month`, `page` | month select | current month |
| employee history | `month` | month select | current month |

## Forms

| Form | Fields (form schema in `packages/shared/src/attendance/`) | Server errors mapped | Status |
|---|---|---|---|
| punch note | `note` | 422 `NOTE_REQUIRED` opens the sheet, 422 length at the field | planned |
| correction | `kind`, `new_time`, `reason`, `row_version` | 409 `STALE_VERSION` → Alert "Data sudah berubah. Muat ulang", 422 → fields | planned |
| absence | `employee_id`, `work_date`, `occurrence_no`, `reason` | 409, 422 → fields | planned |
| geofence version | `start_date`, `zones[]` (`name`, `latitude`, `longitude`, `radius_m`) | 409 `VERSION_IN_USE`, 422 → fields | planned |
| exception | `employee_id`, `valid_from`, `valid_until`, `reason` | 409 overlap, 422 → fields | planned |
| data pull | `from`, `until`, `division_id` | 422 range → field | planned |

Every write form holds an `idempotency_key` made once per open form (`frontend-forms`).

## States

| Screen | Empty | Loading | Error | No permission |
|---|---|---|---|---|
| `/me/attendance` | Text per case: "Hari ini libur. Tidak ada jadwal kerja.", "Belum ada jadwal untuk hari ini.", "Absen masuk dibuka pukul 06:00." | Skeleton card | Alert with `Muat Ulang` | the shell guard |
| `/me/attendance/history` | "Belum ada absensi bulan ini." | Skeleton rows | Alert with `Muat Ulang` | the shell guard |
| `/attendance/records` | "Tidak ada absensi untuk filter ini." | Table skeleton | Alert with `Muat Ulang` | route guard, then 403 text |
| `/attendance/anomalies` | "Tidak ada anomali." | Table skeleton | Alert with `Muat Ulang` | same |
| `/attendance/geofences` | "Belum ada titik absen. Buat versi pertama." | Table skeleton | Alert | same |
| Evidence dialog | "Bukti sudah dihapus sesuai masa simpan." (BR25) | Spinner | Alert | `attendance:evidence:read` absent: no button |

The camera and the location can be denied by the browser. The punch flow then shows "Izinkan akses kamera di pengaturan browser." or "Izinkan akses lokasi di pengaturan browser." and `Coba Lagi`.
