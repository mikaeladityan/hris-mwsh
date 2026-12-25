# Schedule — UI

Design rules: `docs/DESIGN.md`; for each employee page (`/me/*`) also the [employee app design](../attendance/DESIGN.md) (DS-W01 to DS-W11 and the Glossary apply). Rules and examples: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md). Research and options of the UX delta: [discovery-ux.md](discovery-ux.md).
Feature code: `apps/web/src/features/schedule/`. Routes: `apps/web/src/app/(application)/schedule/` (backoffice shell) and `apps/web/src/app/(employee)/` (employee shell, [ADR 0039](../../architecture/0039-employee-shell-minimal.md)).
QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-schedule.md`, written by the plan. Every item below is `planned`. Items marked **UX delta** change or add to the first design (2026-12-23); the frontend tasks T25–T32 are built, so each such item that touches a built screen is a rework task in the plan.

Web paths follow the module name (parity rule of `organization/ui.md`), so a path says `rosters` where the UI says "Jadwal Mingguan". The word "roster" never shows in UI text (BR58). API paths are under `/api/app/schedule`, except the self-service route of `me`.

## Screen design decisions

The decisions of `frontend-design`, one line each, before any Elements table (L326).

| Decision | Choice | Reason |
|---|---|---|
| Task of the pattern list | HR finds a work pattern and opens it | List report, paged (user Q9) |
| **UX delta** Pattern create | The quick form "Atur Jam Kerja" at `/schedule/patterns/new`: one page, one or more groups, hours and break together, a target and a start date per group. The full form stays as "Pengaturan Lanjutan" (`?form=lanjutan`) for FLEXIBLE patterns and many weekday rows | UX-Q1. Job 1 needs 46 actions today; the target is 8 or fewer. A group is a short form (DS-F04: line items make it a page) |
| Pattern version add | Object page `/schedule/patterns/$id/versions/new`, as built | It copies the days of the current version |
| Pattern detail | Object page, one layout (DS-F03): key facts (type, company, status, current version) and a list of versions | Few facts, many rows |
| Assignment create | Side panel `Tambah Penetapan`, five fields, one group, as built | DS-F04: 8 fields or fewer, no line items |
| Assignment import | Object page `/schedule/assignments/import`, one wizard column: Unggah → Tinjau → Berjalan → Hasil, as designed | A file upload with a preview is a page, not a panel (DS-F04) |
| Import loader | `ImportProgress` with the percent and the text "Impor sedang berjalan. Jangan tutup halaman ini." | The user sees the process |
| Import result | Counts, then a table of skipped rows, then `Lihat Penetapan` (primary) | DS-M01 |
| Assignment end and cancel | `Dialog` with one date or one reason field | Decision with a small input (DS-F04) |
| **UX delta** Entry to Jadwal Mingguan | The sidebar item opens the grid of the **next period of the own location** for an account with `schedule:roster:manage` and a placement. The own location comes from `own_location_id` of `GET /lookups/start-date` (BR55, AC156); a null value opens the list. Another account opens the list, filtered by key (BR55) | UX-Q2, UX-Q11. A Store Head repeats a week in 4 actions |
| **UX delta** Roster list | List report "Daftar Jadwal Mingguan", paged, URL filters, default status by key, the same page for history. No `Buat` button: the grid creates the Konsep at the first save (BR54) | The list is for approvers and history now |
| **UX delta** The grid | One object page for shifts and WFO/WFA: rows are employees, columns are the days of the period. Week navigator, location select, palette (paint mode), cell menu, footer counts | UX-Q2, UX-Q3, UX-Q8. The company form FRM-IT-07 and a store roster are the same shape |
| **UX delta** Cell value | One of: a shift of the roster, `Libur`, `WFO`, `WFA` (with an optional Area WFA), `Ikut Pola Kerja` (removes the entry, BR37). A shift and a mode never share a cell (BR46) | BR46 |
| **UX delta** Team filter | A filter bar above the grid: `Divisi`, `Siklus` (the members of a Siklus act as a team), and a search by name or number. With a filter only the matching rows show and only they can be edited, painted, filled, copied, or saved: the save is scoped (BR60). The header says "Menampilkan 4 dari 10 karyawan" and offers `Tampilkan Semua`. The filter is a view choice, not a permission | UX2-Q3 ("tetap fleksibel"): a team lead never touches the rows of another team |
| **UX delta** Mixed grid | Shift cells and WFO/WFA cells stand side by side in one grid and one palette. A mode chip skips a row whose pattern type is SHIFT or none and the screen counts the skipped rows; the cell menu of that row offers no WFO or WFA. A shift chip may paint any row | BR46, BR60, A-U11 |
| **UX delta** Holiday cell | A date with a calendar entry OFF shows the day type badge in the column header and a holiday mark in each empty cell of that date. The generation leaves it empty; no warning for it. A team lead may still type a value (then "Kerja di hari libur", BR8) | UX2-Q1 |
| **UX delta** Split shifts (BR62) | A cell shows its periods side by side: "07:00–11:00 · 17:00–21:00" for a pattern day, or two shift chips "P · S" for a shift cell; a cell with three periods shows three. The cell menu has `Tambah Periode` (up to 3; the new period is empty and must be filled) and `Hapus Periode` (the last period). A paint of a shift or a mode writes period 1 unless the palette has "Periode 2" or "Periode 3" selected; `Libur` and `Ikut Pola` clear every period. An overlap of two periods shows the error "Periode 1 dan Periode 2 saling tumpang tindih" on the cell and saves nothing (422 `PERIOD_OVERLAP`). The header and footer count dates, not periods. Jadwal Saya lists the periods of a day as separate lines with the break of each | User decision 2026-12-23; BR62, AC147, AC148, AC149 |
| **UX delta** Paint mode | The palette sets the value; a click or a drag over cells (a run in a row, or a block) paints them locally. An empty palette means select mode: a click opens the cell menu. The cell menu is the keyboard path: arrow keys move the focus, `Enter` opens the menu. `Urungkan` reverts the last local edit | UX-Q3. Drag has an equal keyboard path (a11y) |
| **UX delta** Marks | A cell with a finding shows an icon and a border: `destructive` for "Harus Diperbaiki" (BLOCK), `warning` for "Perlu Dicek" (WARN), from the findings of the last save (DS-C08). The icon and the text carry the meaning, not only the color. The header shows the two counts | UX-Q5 (option 1) |
| **UX delta** Footer counts | A row under the grid shows, for each day, "WFO n · WFA n". A column at the right shows, for each employee, "n WFO · n WFA" and "Libur n". They are computed in the browser from the cells and have no rule (BR51) | The company form has the same recap (IV and III of FRM-IT-07) |
| **UX delta** Phone | Under the phone breakpoint (DS-L07) the grid becomes a one-day view: a strip of the 7 days, arrows for the previous and next day, a swipe changes the day, and a tap on an employee row opens a bottom `Sheet` with the cell values. No paint mode on a phone. The footer holds the same primary action | UX-Q12. Swipe has a button path (a11y) |
| Board save | One `Simpan Konsep` saves the whole period with a row version check, and creates the Konsep at the first save. Edits stay local until then. An unsaved-changes guard asks before leaving (DS-O05) | Atomic save, one row version (D12); BR54 |
| Board primary action | One primary per state and per edit status. Konsep with unsaved changes: `Simpan Konsep` is primary and `Ajukan` is disabled with the reason "Simpan perubahan dulu". Konsep without unsaved changes (and with a saved roster): `Ajukan` is primary and `Simpan Konsep` is secondary and disabled. Diajukan: `Setujui`. Disetujui: `Kunci Jadwal`. Terkunci: none | DS-B01; the state and the edit status decide |
| **UX delta** Copy | `Salin dari Minggu Lain` in `Lainnya`: a `Dialog` with the source period (default: the previous one), then it replaces the local cells. The dialog asks first to save or discard local edits | UX-Q4, BR56 |
| Bulk fill | Side panel `Isi Sekaligus`: employees (checkboxes), days (chips with "Semua" and "Sen–Jum"), one value (shift, Libur, WFO, WFA with area, Ikut Pola Kerja), range, preview. "Minggu ini saja" fills the screen cells; "Sampai tanggal" is disabled while unsaved edits exist (BR36) | Few fields, no line items (DS-F04) |
| **UX delta** Fill from a Siklus | Side panel `Isi dari Siklus`: the Siklus, the range ("Minggu ini saja" fills the screen cells in the browser; "Sampai tanggal" calls the bulk fill with `cycle_id`, disabled while unsaved edits exist), a preview with counts, then `Isi Jadwal` | BR53, UX-Q8 |
| **UX delta** Siklus | Object page `/schedule/cycles/new` and `/schedule/cycles/$id`: header fields, then one grid per week (tabs "Minggu 1" to "Minggu N") with the same paint mode, and a recap table of totals per member for the whole cycle. List: `/schedule/cycles` | The same grid component; the company form has a "siklus 4 minggu" |
| Findings | A panel under the grid: "Harus Diperbaiki" first, then "Perlu Dicek", each row names the employee, the date, and the rule in words | The user decides from the facts |
| Submit with WARN | `Dialog` with one required reason field per fired WARN rule | BR15 |
| Lock | `ConfirmDialog` "Kunci jadwal mingguan …?" with `Kunci Jadwal` and `Batal` (irreversible: only a revision or a correction changes it) | DS-M03, DS-W04 |
| Approve, return | No confirm for `Setujui`; `Kembalikan` asks a reason in a dialog | Routine step; a return needs a reason |
| Revision and correction | `Buat Revisi`: `ConfirmDialog`. `Ubah Satu Hari`: `Dialog` with the cell value and a required reason, also for a date that has not begun (BR18) | UX-Q6 |
| **UX delta** Approval list | The list opens on "Menunggu Persetujuan" for the approve key and "Siap Dikunci" for the lock key only. The sidebar item shows a count badge. No button publishes in one step | UX-Q11, BR55 |
| Jadwal Saya | Employee shell, read-only list of 14 days without paging. Floorplan: overview page. Each day card also shows the Tempat Kerja and the Area WFA name. A day with split shifts (BR62) shows one line for each occurrence: the window, the break, the Tempat Kerja, and the Area WFA (`occurrences` of the day) | Phone first; BR47 |
| Empty cases | Own text per case (DS-G06) | See States |
| Calendar days | A badge in the column header (grid) or on the day card (Jadwal Saya) with the day type name and the effect | BR8, BR22 |
| Messages | Success: toast ("Jadwal mingguan disimpan"). Field problem: at the field. A page state: `Alert` (uncertain save: DS-M07) | DS-M01, DS-W11 |

## Names (DS-W06 to DS-W11)

| Meaning | UI text | Never write | Source |
|---|---|---|---|
| The grid of employees × days | Jadwal Mingguan | Roster, Roster Toko, Papan roster | BR58, user answer UX-Q10 |
| The pattern, the assignment | Pola Kerja, Penetapan Pola | Pola, Template | BR58 |
| Unsaved plan | Konsep (`Simpan Konsep`, status "Konsep") | Draft | DS-W06, answer UX-Q10 |
| Employee | Karyawan (`Tambah Karyawan`, column "Karyawan") | Pegawai | DS-W07 |
| The repeating template | Siklus | Rotasi, Template | Glossary |
| Day value | Tempat Kerja: WFO, WFA | Lokasi Kerja, WFH | Glossary |
| Person value | Mode Kerja (existing Data Master list) | Tempat Kerja for it | A-U6 |
| Allowed area of a WFA day | Area WFA | Zona | Glossary |
| Findings | Masalah Jadwal; groups "Harus Diperbaiki" and "Perlu Dicek" | BLOCK, WARN, Temuan | DS-W08 |
| Lock, correction | `Kunci Jadwal`, `Ubah Satu Hari` (toast "Jadwal dikunci", "Hari diubah") | Koreksi Entri, entri | DS-W08, DS-W11 |

Action verbs follow DS-W01: `Buat` for a process object (`Buat Revisi`), `Tambah` for a master-data record or an item in a list (`Tambah Pola Kerja`, `Tambah Siklus`, `Tambah Kelompok`, `Tambah Karyawan`), `Simpan` for an existing object, `Ajukan` for the approval flow. Titles and buttons use title case; messages use sentence case (DS-W02).

## Screen flow

```mermaid
flowchart LR
  PL["/schedule/patterns"] -->|"Tambah Pola Kerja"| PN["/schedule/patterns/new Atur Jam Kerja"]
  PN -->|"Pengaturan Lanjutan"| PA["/schedule/patterns/new?form=lanjutan"]
  PL -->|row| PD["/schedule/patterns/$id"]
  PD -->|"Tambah Versi"| PV["/schedule/patterns/$id/versions/new"]
  PD -->|"Batalkan Versi"| PC{{"Cancel version dialog"}}
  AL["/schedule/assignments"] -->|"Tambah Penetapan"| AP{{"Assignment panel"}}
  AL -->|"Akhiri / Batalkan"| AD{{"End or cancel dialog"}}
  AL -->|"Impor CSV"| AI["/schedule/assignments/import"]
  AI -->|"Lihat Penetapan"| AL
  SB["Sidebar Jadwal Mingguan"] -->|"manage key and placement"| RW["/schedule/rosters/week grid"]
  SB -->|"other accounts"| RL["/schedule/rosters list"]
  RL -->|row| RB["/schedule/rosters/$id grid"]
  RW -->|"Lainnya: Salin, Isi dari Siklus, Isi Sekaligus"| RP{{"Panels and dialogs"}}
  RW -->|"Ajukan"| RS{{"Submit dialog"}}
  RB -->|"Setujui / Kunci Jadwal / Revisi / Ubah Satu Hari"| RD{{"Confirm or correction dialog"}}
  RW -->|"Kelola Siklus"| CL["/schedule/cycles"]
  CL -->|"Tambah Siklus"| CN["/schedule/cycles/new"]
  CL -->|row| CE["/schedule/cycles/$id"]
```

Entry point of a backoffice account: the sidebar group "Jadwal Kerja": HR opens `Pola Kerja` and `Penetapan Pola`; a Store Head or team lead opens `Jadwal Mingguan` (the grid); an approver or HR opens `Jadwal Mingguan` (the list).

Employee shell, mobile-only (BR26 to BR31):

```mermaid
flowchart LR
  LG["/login"] -->|"has backoffice destination"| BO["/ backoffice"]
  LG -->|"employee_id only"| ME["/me/home Beranda"]
  LG -->|"must change password and employee_id"| CP["/me/change-password"]
  LG -->|"must change password and no employee_id"| CB["/account/change-password"]
  ME -->|"bottom nav Jadwal"| JS["/me/schedule Jadwal Saya"]
  ME -->|"bottom nav Absensi, Absen Masuk, Absen Pulang"| AB["/me/attendance"]
  ME -->|"bottom nav Permohonan"| PM["/me/permohonan"]
  ME -->|"home card Pengumuman, Lihat semua"| AN["/me/announcements"]
  ME -->|"top bar bell"| NT["/me/notifications"]
  ME -->|"bottom nav Akun"| AC["/me Akun"]
  AC --> PR["Profil Saya, Alamat, Ubah Password, Pemberitahuan Privasi"]
  AC -->|"Buka Backoffice (if allowed)"| BO
  BO -->|"Buka Aplikasi Karyawan (if employee_id)"| ME
  OM["old backoffice /me"] -->|"with employee_id"| AC
  OM -->|"without employee_id"| BA["/account"]
```

Entry point of an employee: the login landing of BR26. An account without `employee_id` opens the same profile components at `/account/*` in the backoffice layout (BR30). The URL `/me` is one path: with `employee_id` it shows the shell Akun page, without it redirects to `/account`. The bottom nav item `Akun` always opens the shell `/me`. `/me/announcements` (opened from the Beranda card) and `/me/privacy-notice` belong to other pipelines ([ADR 0039](../../architecture/0039-employee-shell-minimal.md)).

## Screens

| Route | Screen | Floorplan | Read permission | Status |
|---|---|---|---|---|
| `/schedule/patterns` | Pola Kerja (list) | list report | `schedule:read` | planned (built T30; strings change) |
| `/schedule/patterns/new` | Atur Jam Kerja (quick form) | object page (create) | `schedule:manage` | **UX delta**, rework of built T30 |
| `/schedule/patterns/new?form=lanjutan` | Tambah Pola Kerja, Pengaturan Lanjutan (the built full form) | object page (create) | `schedule:manage` | planned (built T30) |
| `/schedule/patterns/$id` | Detail pola and versions | object page | `schedule:read` | planned (built T31) |
| `/schedule/patterns/$id/versions/new` | Tambah Versi | object page (create) | `schedule:manage` | planned (built T31) |
| `/schedule/patterns/$id/versions/$versionId/edit` | Ubah Versi (unbegun version, same form) | object page (edit) | `schedule:manage` | planned (built T31) |
| `/schedule/assignments` | Penetapan Pola (list and panel) | list report | `schedule:read` | planned (built T32) |
| `/schedule/assignments/import` | Impor Penetapan (wizard) | object page | `schedule:manage` | planned |
| `/schedule/rosters` | Daftar Jadwal Mingguan | list report | `schedule:read` | planned (T33 content changes) |
| `/schedule/rosters/week` | Jadwal Mingguan (grid of a location and period; URL `location_id`, `period_start`) | object page | `schedule:read` (edit: `schedule:roster:manage`) | **UX delta** |
| `/schedule/rosters/$id` | Jadwal Mingguan of a saved revision (same component) | object page | `schedule:read` | planned |
| `/schedule/cycles` | Siklus (list) | list report | `schedule:read` | **UX delta** |
| `/schedule/cycles/new`, `/schedule/cycles/$id` | Siklus (create, edit) | object page | `schedule:read` (write: `schedule:roster:manage`) | **UX delta** |
| `/me/home` (employee shell) | Beranda | overview page | none (own rows) | implemented |
| `/me/schedule` (employee shell) | Jadwal Saya | overview page | none (own rows) | planned |
| `/me` (employee shell) | Akun (hub) | overview page | none | planned |
| `/me/notifications` (employee shell) | Pemberitahuan (own notifications, BR35) | overview page (list) | none (own rows) | planned |
| `/me/address`, `/me/change-password` (employee shell) | Alamat, Ubah Password (moved components) | existing | none | planned |
| `/account`, `/account/address`, `/account/change-password` (backoffice) | Profil Saya for an account without `employee_id` (same components) | existing | none | planned |
| old backoffice `/me` | removed: redirect by `employee_id` (with: shell `/me`, without: `/account`) | redirect | none | planned |

Sidebar (D1, CHANGED): group "Jadwal Kerja" with `Pola Kerja` (perm `schedule:read`), `Penetapan Pola` (`schedule:read`), `Jadwal Mingguan` (`schedule:read`; count badge by BR55). "Jadwal Saya" is not in this sidebar: the backoffice account menu gets `Jadwal Saya` and `Buka Aplikasi Karyawan` (BR28). Search aliases: "jadwal", "shift", "pola kerja", "wfo", "wfa", "siklus". Sidebar config: `apps/web/src/components/layout/sidebar.config.ts`.

> The user answer D1 puts "Jadwal Saya" under the account group "Akun Saya". With the employee shell (D2) the entry for an account that uses the backoffice is the account menu item `Jadwal Saya` (links to `/me/schedule`), next to `Buka Aplikasi Karyawan`. Both items show only when `employee_id` is set.

## Target action counts (QA counts them after the build)

One action is one click, one typed field, or one choice (a select costs 2). The first design was counted in [discovery-ux.md](discovery-ux.md) section 4.

| Job | Today (first design) | Target | Path in this design |
|---|---|---|---|
| Set office hours for everyone (Monday–Friday 09:00–17:30 with a break, whole company) | 46 | **≤ 8** (≤ 12 with a different Saturday) | Sidebar (1), `Tambah Pola Kerja` (1), Nama Pola (1), Jam Mulai (1), Jam Selesai (1), `Tambah Pola Kerja` (1). The break, the days, the target, and the start date come from defaults |
| Repeat last week for a store | 16 | **≤ 4** (+2 per changed cell) | Sidebar (1), `Salin dari Minggu Lain` (1) and `Salin` in the dialog (1), `Simpan Konsep` (1); `Ajukan` (1) is the fifth action and belongs to the submit |
| Plan a week from nothing (10 employees, 3 shifts) | about 95 to 150 | **≤ 45** | Palette (about 8 changes) and drags (about 30 runs), save, submit. With a Siklus: `Isi dari Siklus` (3) |
| Change one person's day in a LOCKED plan | 18 (4 people) or 8 | **≤ 8, 1 person** | Sidebar (1), cell (1), `Ubah Satu Hari` (1), value (2), reason (1), `Kirim` (1) |

## Elements

### Pola Kerja `/schedule/patterns`

Floorplan: list report. Title "Pola Kerja". Primary action `Tambah Pola Kerja` beside the title.

```wireframe
Sidebar @sidebar | Pola Kerja @primary
Cari nama | Tipe | Perusahaan | Status | + Tambah Pola Kerja @primary
Table @table
< 1 2 3 > @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | Name (first column, bold), type, company, status, current version start date | row → `/schedule/patterns/$id` · `GET /api/app/schedule/patterns` | `schedule:read` | AC1 |
| Search, Tipe, Perusahaan, Status | `search`, `pattern_type`, `company_id`, `active` | filter → same, query | `schedule:read` | AC30 |
| `Tambah Pola Kerja` | – | → `/schedule/patterns/new` | `schedule:manage` | AC123 |
| Row action `Duplikat` | opens the quick form with the hours of that pattern in a new group | → `/schedule/patterns/new?from=$id` | `schedule:manage` | AC123 |
| Row action `Nonaktifkan` or `Aktifkan` | – | `PATCH /api/app/schedule/patterns/{id}` | `schedule:manage` | AC1 |

### Atur Jam Kerja `/schedule/patterns/new` (UX delta)

Floorplan: object page (create). Title "Atur Jam Kerja". A group is a card. Footer: `Tambah Pola Kerja` (primary), `Batal`. Link "Pengaturan Lanjutan" under the title opens the full form.

```wireframe
Atur Jam Kerja @primary
Perusahaan (hidden when one) | Pengaturan Lanjutan @muted
Kelompok 1: Nama Pola | Tipe (Jam Tetap, Shift) @table
Berbeda per minggu (switch) | Berulang setiap: 2 3 4 minggu | Senin Minggu ke-1 @muted
Minggu 1 | Minggu 2 | Minggu 3 | Minggu 4 (tabs, shown when the switch is on)
Hari Kerja: Sen Sel Rab Kam Jum Sab Min | Jam Mulai | Jam Selesai | Istirahat (menit) | Berbayar
+ Tambah Hari Berbeda @muted
Berlaku untuk: Seluruh Perusahaan, Lokasi, Divisi, Posisi, Tipe Karyawan, Karyawan | Target | Mulai Berlaku
+ Tambah Kelompok @muted
Batal @muted | Tambah Pola Kerja @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Perusahaan | active companies in the access list; hidden and preset when there is one | `GET /api/app/settings/lookups/companies` (existing) | active account | AC30 |
| Group fields | `name`, `pattern_type` FIXED or SHIFT, work days (chips; default Monday to Friday), `start_time`, `end_time`, `break_minutes`, `break_paid`. The break default comes from Settings `schedule.pattern.default_break` (BR59) and shows at once | – | `schedule:manage` | AC123, AC125 |
| `Berbeda per minggu` (BR61) | A switch for a group of type Jam Tetap (not Shift). Off: one set of days, `cycle_weeks` 1, as before. On: a choice "Berulang setiap" 2, 3, or 4 minggu (the bound of the contract is 4), the date "Senin Minggu ke-1" (a Monday; default: the Monday on or after the start date; any other weekday is refused with "Tanggal minggu ke-1 harus hari Senin"), and one tab for each week ("Minggu 1" to "Minggu 4"). Each tab holds the work days and the different-day rows of that week. `Salin dari Minggu 1` fills a tab from week 1. A tab with an error shows a mark. Turning the switch off after the user filled week 2 asks to confirm ("Isi minggu lain akan dihapus."). The page names the rule once: "Pola ini berulang setiap N minggu, mulai Senin dd/mm/yyyy." Under the start date the form shows which week the date falls in, for example "Senin 03/05/2027 jatuh di Minggu 2" (the shared function `scheduleCycleWeekOf`, the same rule as the reader; AC143). The rotation never resets per month. The form of a new version and the in-place edit prefill "Senin Minggu ke-1" with the anchor of the previous live version, so the phase continues; HR may pick another Monday. A new version may change the hours, change N, or set the switch off (N = 1, no alternation; AC143) | – | `schedule:manage` | AC138, AC139 |
| `Tambah Periode` (BR62) | On a work day row (and on a different-day row): one more period of the same day, for example 17:00–21:00 after 07:00–11:00. Up to 3 periods for a day. Each period has its own start, end, and break; a period must start at or after the end of the previous one, else "Periode harus mulai setelah periode sebelumnya selesai". `Hapus Periode` removes the last. A day off has no `Tambah Periode`. A FLEXIBLE pattern (full form) uses the core hours for the order and the overlap | – | `schedule:manage` | AC147, AC148 |
| `Tambah Hari Berbeda` | one more row: day chips, start, end, break (for example Saturday 09:00–15:30). A day belongs to one row only | – | `schedule:manage` | AC123 |
| Shift list (type Shift) | per shift: code, name, start, end, ends next day, break minutes, break paid; `Tambah Shift`. Hours and break are in the same row | – | `schedule:manage` | AC3, AC123 |
| Berlaku untuk | level and one or more targets (multi-select combobox; none for the company level); the lookups of "Penetapan Pola" | same lookups as the assignment panel | active account; employees: `schedule:manage` | AC123 |
| Mulai Berlaku | date, default `earliest_valid_from` | `GET /api/app/schedule/lookups/start-date` | active account | AC125 |
| `Tambah Kelompok` | another card. At most 10 groups | – | `schedule:manage` | AC123 |
| `Tambah Pola Kerja` | the BFF server function: per group `POST /patterns`, then `POST /assignments` for each target, in order, with stable idempotency keys (BR57) | `POST /api/app/schedule/patterns`, `POST /api/app/schedule/assignments` | `schedule:manage` | AC123, AC124 |
| Result view | per group and target: "Dibuat" or the cause; `Coba Lagi untuk yang Gagal` repeats only the failed targets; a pattern that has no assignment shows "Pola kerja dibuat, tetapi belum dipakai karyawan." | – | `schedule:manage` | AC124 |

Unsaved-changes guard on `Batal` and navigation (DS-O05). Messages follow DS-W03: for example "Penetapan untuk Toko A tidak dapat dibuat karena periodenya bertabrakan. Ubah tanggal mulai, lalu coba lagi."

### Tambah Pola Kerja, Pengaturan Lanjutan `/schedule/patterns/new?form=lanjutan`

The form that the first design specified and T30 built: header fields, the weekday table for FIXED and FLEXIBLE, the shift list for SHIFT, and substitute hours. Footer: `Tambah Pola Kerja` (primary, renamed from `Simpan`), `Batal`. A button `Samakan Senin–Jumat` in the day table copies the first work day to the other work days (a convenience for this form only). Elements and AC as built (AC1–AC3, AC13).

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
| Row action `Ubah Versi` (menu, unbegun versions only) | – | → `/schedule/patterns/$id/versions/$versionId/edit` (`PATCH /api/app/schedule/patterns/{id}/versions/{version_id}`) | `schedule:manage` | AC74, AC79 |
| Row action `Batalkan Versi` | reason | dialog → `POST /api/app/schedule/patterns/{id}/versions/{version_id}/cancel` | `schedule:manage` | AC54, AC55 |
| `Nonaktifkan`, `Aktifkan` | – | `PATCH /api/app/schedule/patterns/{id}` | `schedule:manage` | AC1 |

A version row that has begun shows no edit and no cancel action (BR2, AC33). In the edit form, a shift that is used (BR38) shows its fields read-only with the hint "Shift ini sudah dipakai. Buat shift baru." and cannot be removed; a save that changes it answers `SHIFT_IN_USE` at the row.

### Tambah Versi `/schedule/patterns/$id/versions/new`

Same form as the full pattern form without name, company, and type. The days or shifts start as a copy of the current version. Primary `Tambah Versi`: `POST /api/app/schedule/patterns/{id}/versions` (`schedule:manage`, AC32). Field `valid_from` must be after today in the zone of every active location of the company (BR2); the default is `earliest_valid_from` (BR57); a violation answers 422 at the field.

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

Floorplan: object page (wizard). Title "Impor Penetapan Pola". Entry: `Impor CSV` on `/schedule/assignments` (`schedule:manage`, shown by `<Can>`). The route guard uses `schedule:manage`. The page uses the shared parts of `apps/web/src/components/import/`: `ImportWizard` (the steps), `CsvUploadPanel`, `TemplateDownloadButton`, `ImportRowErrors`, and `ImportProgress` (real names on `staging`, A16 closed). The limits and the required headers come from `GET /assignments/import/config`. This screen is unchanged by the UX delta.

```wireframe
Impor Penetapan Pola @primary
Unduh Template @muted | Aturan: kolom wajib, maks. baris, maks. ukuran
Pilih file CSV @table
Tinjau: Total | Valid | Tidak valid @table
Baris tidak valid: Baris | Pesan @table
Batal @muted | Jalankan Impor @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| `Unduh Template` | file `template-penetapan-pola.csv` | `GET /api/app/schedule/assignments/import/template` | `schedule:manage` | AC86 |
| Rules block | required headers (the header list of the contract), the row cap and the byte limit (from the preview answer or the Settings value), date format `YYYY-MM-DD`, meaning of `VALID_UNTIL` ("hari pertama pola tidak berlaku lagi; kosong = tanpa akhir"), the target key per level | – | `schedule:manage` | AC101 |
| Upload control | one CSV file; a hidden file input opened by a `Button`; refusal text for a wrong type or size | BFF file route → `POST /api/app/schedule/assignments/import/preview` | `schedule:manage` | AC93, AC101 |
| Preview counts | `total`, `valid`, `invalid` | read from the preview answer; the preview is not stored on the page, so a reload during the review returns to step 1 (limits and headers: `GET /api/app/schedule/assignments/import/config`) | `schedule:manage` | AC87, AC101 |
| Row error table | `row_number`, fixed message (rendered as text, never as markup or formula) | – | `schedule:manage` | AC88, AC89, AC91, AC92 |
| `Jalankan Impor` | `import_id` | `POST /api/app/schedule/assignments/import/execute`; disabled when `valid` is 0 and while the request is pending | `schedule:manage` | AC94, AC97, AC101 |
| Progress loader | state, progress percent | polling `GET .../status/{import_id}`; stops on `completed`, `failed`, 401, 403, 429 | `schedule:manage` | AC102 |
| Result | `total`, `created`, `closed`, `skipped`; skipped rows with number and message | – | `schedule:manage` | AC96, AC102 |
| `Lihat Penetapan` | – | → `/schedule/assignments` (the list reloads once, FD05) | `schedule:read` | AC102 |

States: loading (the upload shows a spinner and disables the control), error (`Alert` with the fixed message of the 400, 413, 404 case), empty (a file with only the header: "File tidak berisi baris data."), expired preview ("Pratinjau sudah kedaluwarsa. Unggah file lagi."), `failed` ("Impor gagal. Baris yang sudah masuk tetap tersimpan. Periksa hasilnya dan ulangi untuk baris yang tersisa."). An unsaved-changes guard is not needed: the wizard holds no form data.

Existing lookups used: `GET /api/app/settings/lookups/companies`, `/locations`, `/reference-lists/{kind}` (also kind `wfa_area`), and `GET /api/app/organization/lookups/divisions`, `/positions` (`routes.go` of `settings` and `organization`).

### Daftar Jadwal Mingguan `/schedule/rosters`

Floorplan: list report. Title "Jadwal Mingguan". No primary `Buat` button (BR54): the grid creates the Konsep. A secondary link `Buka Jadwal Minggu Depan` opens the grid for the own location (shown with `schedule:roster:manage` and a placement).

```wireframe
Sidebar @sidebar (badge) | Jadwal Mingguan @primary
Status (Menunggu Persetujuan, Siap Dikunci, Semua) | Lokasi | Periode dari | Periode sampai
Table @table
< 1 2 3 > @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table | Location (first column), period start and end, revision, kind (Revisi, Koreksi), status (Konsep, Diajukan, Disetujui, Terkunci), employee count | row → `/schedule/rosters/$id` · `GET /api/app/schedule/rosters` | `schedule:read` | AC16, AC30, AC122 |
| Filters | `status` (default by key, BR55), `location_id`, `period_from`, `period_to`, `company_id` | filter → same | `schedule:read` | AC30, AC122 |
| Sidebar badge | the total of `GET /api/app/schedule/rosters?status=…&take=1`: SUBMITTED for the approve key, APPROVED for the lock key, the sum for both; stale time 60 s | – | `schedule:read` | AC122 |
| Row action `Setujui` (status Diajukan, approve key) | goes through the grid page so the approver sees the plan; no approve from the row | → `/schedule/rosters/$id` | `schedule:roster:approve` | AC23 |

A Store Head sees only the location of the own placement (BR24); HR and approvers see every location of their companies.

### Jadwal Mingguan (grid) `/schedule/rosters/week` and `/schedule/rosters/$id`

Floorplan: object page. One component for both routes. Header: title "Jadwal Mingguan: <lokasi>, <periode>", the status pill (Konsep, Diajukan, Disetujui, Terkunci), the revision number and kind, and the two finding counts. Key facts (at most 5): company, period, revision, status, last saved by. Page actions: `Lainnya` menu (`Salin dari Minggu Lain`, `Isi dari Siklus`, `Isi Sekaligus`, `Kelola Siklus`, `Tambah Karyawan`). Footer (Konsep): `Simpan Konsep`, `Ajukan`, `Batal`; one of the first two is primary.

```wireframe
Jadwal Mingguan: <lokasi>, <periode> | Revisi 1 | Konsep @primary
‹ Minggu sebelumnya | 21–26 Des 2026 | Minggu berikutnya › | Lokasi | 2 Harus Diperbaiki | 3 Perlu Dicek
Palet: [I] [II] [III] [WFO] [WFA + Area] [Libur] [Ikut Pola Kerja] | Urungkan
Karyawan | Sen 21 | Sel 22 | Rab 23 | Kam 24 | Jum 25 | Sab 26 | Total @table
Rekap per hari: WFO n · WFA n @muted
Masalah Jadwal: Harus Diperbaiki, Perlu Dicek @table
Revisi: No | Jenis | Status | Dikunci oleh @table
Batal @muted | Ajukan (aktif bila tidak ada perubahan) @primary | Simpan Konsep (aktif bila ada perubahan)
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, facts | `location`, `period_start`, `period_end`, `revision_no`, `revision_kind`, `status` | `GET /api/app/schedule/rosters/board` (week route) or `GET /api/app/schedule/rosters/{id}` | `schedule:read` | AC16, AC118 |
| Week navigator | arrows and a date picker move `period_start` by one period (Settings length) | URL `period_start` | `schedule:read` | AC118 |
| Filter bar | `Divisi` select (from the board employees), `Siklus` select (active Siklus of the location), search; `Tampilkan Semua`. The rows in view are the scope of every edit and save | URL `division_id`, `cycle_id`, `q`; the board read | `schedule:read` (edit: `schedule:roster:manage`) | AC133, AC136 |
| Mixed rows | a mode chip skips SHIFT and no-pattern rows: "1 baris dilewati: pola kerja shift tidak memakai WFO atau WFA."; the holiday mark shows in empty cells of a calendar OFF date | local | `schedule:roster:manage` | AC136, AC137 |
| Location select | locked to the own location for a Store Head or team lead; free inside the access list for HR | URL `location_id` | `schedule:read` | AC43 |
| Grid | rows: employees on the board list plus added employees; columns: dates with calendar badges; cell: the shift code, `Libur`, "WFO", or "WFA" (with the area name in a second line), or empty ("Ikut Pola Kerja") | local edit until `Simpan Konsep` | `schedule:roster:manage` | AC10, AC17, AC103 |
| Palette | one chip per shift of the roster, `WFO`, `WFA` (with an `Area WFA` select: optional, remembers the last item), `Libur`, `Ikut Pola Kerja` (eraser). No chip selected means select mode. Without a shift list (BR50) the shift chips are absent | local | `schedule:roster:manage` | AC130 |
| Paint | click or drag (a run in a row, or a block) sets the chip value in the cells; `Esc` clears the chip. A cell of a read-only state does not paint. The cell menu (`Enter` on a focused cell) holds the same values | local | `schedule:roster:manage` | AC130 |
| `Urungkan` | reverts the last local edit (a stack; cleared at save) | local | `schedule:roster:manage` | AC130 |
| Cell marks | icon and border from the findings of the last save; a `Popover` on focus or tap shows the message (no `title` tooltip) | – | `schedule:read` | AC18, AC109, AC110 |
| Footer counts | per day "WFO n · WFA n"; per employee "n WFO · n WFA" and "Libur n"; display only (BR51) | computed from the cells | `schedule:read` | AC132 |
| `Tambah Karyawan` | search by name or number | combobox → `GET /api/app/schedule/rosters/{id}/candidates?search` (before the first save: the board list of `rosters/board`) | `schedule:roster:manage` | AC46 |
| `Simpan Konsep` (primary while unsaved changes exist) | whole entry set, `row_version`, `idempotency_key`; at the first save the BFF calls `POST /rosters` first (BR54). With a filter the request carries `scope_employee_ids` (the rows in view) and `scope_versions` (from `employee_versions` of the board read) and sends only their entries; a 422 `OUT_OF_SCOPE` shows "Baris di luar tim yang difilter tidak dapat diubah. Muat ulang halaman."; a 409 `STALE_SCOPE` shows an `Alert` "Jadwal tim ini diubah orang lain: Reffy, Ragel. Muat ulang baris tersebut, lalu ubah lagi." with `Muat Ulang Baris` (it reloads the board, keeps the local cells of the other rows, and shows the saved values for the clashing rows) (BR60, AC135) | `POST /api/app/schedule/rosters`, `PUT /api/app/schedule/rosters/{id}/entries` | `schedule:roster:manage` | AC17, AC18, AC62, AC64, AC118 |
| `Isi Sekaligus` (side panel) | `employee_ids[]` (row checkboxes, `Pilih semua`), `weekdays[]` (chips with "Semua" and "Sen–Jum"), `value`, range (`Minggu ini saja` or `Sampai tanggal`, at most the Settings limit of periods), `dry_run`. Preview text: "Akan diubah: N sel, M jadwal baru. Dilewati: X sudah ada absensi, Y bukan Konsep, Z shift tidak ada." 422 `EMPLOYEE_NOT_ON_BOARD`: "Data karyawan tidak cocok dengan jadwal ini. Muat ulang halaman lalu ulangi." (nothing saved) | `POST /api/app/schedule/rosters/bulk-fill` with `dry_run`, then the save | `schedule:roster:manage` | AC75–AC77 |
| Versions in the panels | `Isi Sekaligus`, `Isi dari Siklus` ("Sampai tanggal"), and `Salin dari Minggu Lain` with a filter send `scope_versions`: the preview (dry run) returns the version pairs and the save sends them back; a 409 `STALE_SCOPE` shows the same `Alert` and `Muat Ulang Baris` as the save (BR60, AC135) | `POST .../bulk-fill`, `POST .../copy-previous` | `schedule:roster:manage` | AC135 |
| `Isi dari Siklus` (side panel) | Siklus select (active, of the location), range. "Minggu ini saja": the browser fills the screen cells from the cycle cells (local edit). "Sampai tanggal": disabled while unsaved edits exist; preview "Akan diubah: N sel. Dilewati: A sudah ada absensi, B hari libur kalender, C shift tidak ada, D karyawan tidak ada di jadwal."; then `Isi Jadwal` | `POST /api/app/schedule/rosters/bulk-fill` with `cycle_id` | `schedule:roster:manage` | AC115–AC117 |
| `Salin dari Minggu Lain` (in `Lainnya`) | source period (default the previous one), `row_version`; first asks to save or discard local edits | `POST /api/app/schedule/rosters/{id}/copy-previous` with `source_period_start` (before the first save: `POST /rosters` with `copy_previous`) | `schedule:roster:manage` | AC57, AC119 |
| Findings panel | rule in words, employee, date (for the weekly day-off count: the week), group "Harus Diperbaiki" or "Perlu Dicek". A warning never blocks `Simpan Konsep` (decision 3). The work-mode rules of BR51 appear here too | read with the roster; refreshed after each save | `schedule:read` | AC18–AC22, AC73, AC106, AC107, AC109, AC110 |
| Save error `ATTENDANCE_EXISTS` | the cells with attendance are marked and a page `Alert` says "Tanggal ini sudah punya absensi dan tidak dapat diubah." | from `PUT .../entries`, a lock, or a correction | – | AC69, AC70 |
| `Ajukan` (Konsep, primary when nothing is unsaved, else disabled with "Simpan perubahan dulu") | `row_version`, a reason per fired WARN rule. The dialog title asks "Ajukan jadwal mingguan Office 1 untuk 10 karyawan?" and names all employees of the roster even when a filter shows a team (BR60) | dialog → `POST /api/app/schedule/rosters/{id}/submit` | `schedule:roster:manage` | AC18, AC19, AC24, AC27 |
| `Kembalikan` (Diajukan) | reason | dialog → `POST /api/app/schedule/rosters/{id}/return` | `schedule:roster:approve` | AC23 |
| `Setujui` (Diajukan, primary) | – | `POST /api/app/schedule/rosters/{id}/approve` | `schedule:roster:approve` | AC23, AC27 |
| `Kunci Jadwal` (Disetujui, primary) | – | confirm → `POST /api/app/schedule/rosters/{id}/lock` | `schedule:roster:lock` | AC24, AC41 |
| `Buat Revisi` (Terkunci, head) | – | confirm → `POST /api/app/schedule/rosters/{id}/revisions` | `schedule:roster:lock` | AC25 |
| `Ubah Satu Hari` (cell menu of a Terkunci head, any date of the period within the window) | employee, date, value (shift, `Libur`, WFO, WFA with area, `Ikut Pola Kerja`), reason | dialog → `POST /api/app/schedule/rosters/{id}/corrections` | `schedule:roster:lock` | AC35–AC38, AC120 |
| Revision table | `revision_no`, kind, status, locked by, locked at, correction reason | row → `/schedule/rosters/$id` of that revision | `schedule:read` | AC25 |

Cells of a Diajukan, Disetujui, or Terkunci jadwal are read-only (the cell menu of a Terkunci head offers `Ubah Satu Hari`). A cell on a date that has a calendar entry OFF shows the badge, and the mark "Kerja di hari libur" when an entry exists (BR8). Header columns show the day type name of the calendar entry for the location.

#### Phone day view (UX-Q12, AC131)

Under the phone breakpoint the page shows one day. A strip of the seven days (a `ToggleGroup`) sits under the title; `Hari Sebelumnya` and `Hari Berikutnya` buttons and a horizontal swipe change the day. The list shows one row per employee: the name and the value badge (shift code, `Libur`, WFO, WFA with the area name). A tap opens a bottom `Sheet` with the cell values (the same as the cell menu); it saves into the local edit set. No paint mode and no drag on a phone. The footer holds `Simpan Konsep` or `Ajukan` (one primary), and `Lainnya` holds the copy, the Siklus fill, and the bulk fill. The footer counts show for the selected day: "WFO n · WFA n". The findings panel is a `Collapsible` under the list.

### Siklus `/schedule/cycles`, `/schedule/cycles/new`, `/schedule/cycles/$id` (UX delta)

Floorplan: list report for the list; object page for the form. Title "Siklus". Primary action on the list: `Tambah Siklus`. Footer of the form: `Simpan` (primary; the edit form uses `Simpan`, the create form `Tambah Siklus`), `Batal`.

```wireframe
Siklus @primary
Cari nama | Lokasi | Status | + Tambah Siklus @primary
Table @table
Nama | Lokasi | Jumlah Minggu | Tanggal Mulai | Anggota | Status @table
Form: Nama | Lokasi | Jumlah Minggu | Tanggal Mulai Minggu 1 | Anggota
Minggu 1 | Minggu 2 | Minggu 3 | Minggu 4 @muted
Karyawan | Sen | Sel | Rab | Kam | Jum | Sab | Min | Total @table
Rekap Siklus: Karyawan | WFO | WFA | Libur @table
Batal @muted | Simpan @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| List table | name (first column), location, weeks, anchor date, member count, status (Aktif, Nonaktif) | row → `/schedule/cycles/$id` · `GET /api/app/schedule/cycles` | `schedule:read` | AC113 |
| Filters | `search`, `location_id`, `active` | filter → same | `schedule:read` | AC113 |
| Header fields | `name`, `location_id` (own location for a team lead), `weeks` (1 to the Settings maximum), `anchor_date` ("Hari pertama minggu 1"), `members[]` (combobox from the board candidates) | – | `schedule:roster:manage` | AC112 |
| Week tabs and grid | one grid per week (7 columns from the anchor weekday) with the same palette and paint mode as the board; the shifts in the palette are the codes of the SHIFT version that applies today (a cell stores the code, BR52) | local until `Simpan` | `schedule:roster:manage` | AC112, AC130 |
| Footer counts | per day "WFO n · WFA n" for the shown week; per member "n WFO · n WFA" for the shown week | computed | `schedule:read` | AC132 |
| Rekap Siklus | per member: total WFO, WFA, and Libur days for the whole cycle (the recap IV of FRM-IT-07) | computed | `schedule:read` | AC112 |
| `Simpan` or `Tambah Siklus` | header, members, cells, `row_version` | `POST /api/app/schedule/cycles`, `PUT /api/app/schedule/cycles/{id}` | `schedule:roster:manage` | AC112 |
| Row action `Nonaktifkan` or `Aktifkan` | – | `PATCH /api/app/schedule/cycles/{id}` | `schedule:roster:manage` | AC129 |

States: empty list "Belum ada siklus." with the action `Tambah Siklus`; with a filter: "Tidak ada hasil untuk filter ini."; 409 `CYCLE_NAME_TAKEN` at the name field "Nama siklus sudah dipakai di lokasi ini."; a member who left the board shows a mark and the hint "Karyawan ini tidak lagi ada di lokasi ini. Hapus dari siklus atau ubah lokasi." A Siklus changes no plan by itself; the form says so: "Siklus mengisi jadwal mingguan. Jadwal tetap perlu diajukan dan disetujui."

### Employee shell layout (BR27, BR29, BR31)

The layout `(employee)` is mobile-only. A page head shows the title and a bell with the unread count (BR35, NEW). The head is transparent and scrolls with the page [changed 2026-12-25: was a white bar with a border]. A page below a menu item has a back link in the head. On Beranda the head lies on the dark panel and shows the bell only (AC161). The bell opens `/me/notifications`. The content is one column. On a wide screen the column stays centered with a maximum width. The bottom nav has five items: `Beranda` (`/me/home`), `Jadwal` (`/me/schedule`), `Absensi` (`/me/attendance`), `Permohonan` (`/me/permohonan`), `Akun` (`/me`) [changed 2026-12-25, user decision: `Pengumuman` leaves the nav; the card on Beranda opens `/me/announcements`, and the pages under it mark `Beranda`]. The banner slot floats over the top of the page and moves nothing (AC166) [changed 2026-12-25: was under the head]. The landing page `/me/home` also has a card slot, filled by the `announcement` module (at most 5 rows, announcement BR29). The privacy notice shows there (owned by `privacy-notice`). A web app manifest exists (name, icons, `start_url`, `display: standalone`, colors from `styles.css`). No service worker exists.

### Kartu Pasang Aplikasi (employee shell, BR63)

Task: an employee who opens the app in a browser tab learns once that the app can be installed, so that the employee opens the app from the home screen and does not open and close the browser. Pattern: an inline message strip (Fiori "message strip", HRIS block `Alert`, variant info) on Beranda, below the shortcuts [changed 2026-12-25: was above the panel]. The strip is dismissible (it states no lasting status). One strip per page: the card shows only when the banner slot of the shell is empty (the privacy notice banner wins).

```wireframe
Beranda @primary
Pasang aplikasi di layar utama agar jadwal terbuka lebih cepat, tanpa membuka peramban. | Pasang Aplikasi @muted | Tutup @muted
Ratna Wulandari | Staf Gudang
Beranda @primary | Jadwal @muted | Absensi @muted | Permohonan @muted | Akun @muted
```

iOS Safari shows the steps instead of a button:

```wireframe
Beranda @primary
Pasang aplikasi di layar utama: 1. Ketuk Bagikan (ikon kotak dengan panah ke atas). 2. Pilih Tambah ke Layar Utama (ikon tanda plus dalam kotak). 3. Ketuk Tambah. | Tutup @muted
Ratna Wulandari | Staf Gudang
```

| Element | Data shown or sent | Action | Condition | AC |
|---|---|---|---|---|
| Card (Android Chrome, Edge) | text "Pasang aplikasi di layar utama agar jadwal terbuka lebih cepat, tanpa membuka peramban."; the button `Pasang Aplikasi` | the button calls `prompt()` on the saved `beforeinstallprompt` event. "accepted": the card goes away. "dismissed": the card counts as closed for 14 days | the browser fired `beforeinstallprompt`, the display mode is not standalone, the card is not closed | AC151, AC152 |
| Card (iOS Safari) | text "Pasang aplikasi di layar utama." and three numbered steps with two icons: Bagikan (share) and Tambah ke Layar Utama (plus in a square); no button, because iOS has no install prompt | none | iPhone or iPad with Safari (not another browser), display mode not standalone (`navigator.standalone` false), the card is not closed | AC153 |
| `Tutup` (close icon, label "Tutup") | – | the card goes away and the app saves "closed until" = now + 14 days in `localStorage`. After that time the card can show again | – | AC154 |
| Hide rules | – | the card never renders when `display-mode: standalone` matches or `navigator.standalone` is true; it hides at once on the event `appinstalled` and clears the saved "closed until" | – | AC152, AC154 |
| Fallback | text "Buka menu peramban, lalu pilih Pasang aplikasi atau Tambahkan ke layar utama." | none | a Chromium browser (Chrome or Edge, on Android or on a computer) where `beforeinstallprompt` did not fire within the first 3 seconds of the page; the card is dismissible as above | AC155 |
| Item "Pasang Aplikasi" on `/me` (Akun) | a row with the same action (the button on Android, the steps in a `Sheet` on iOS) | same as the card | the same conditions, except that it ignores "closed until" so an employee who closed the card can still find the action | AC154 |

Where it shows: the landing page `/me/home` (below the shortcuts) [changed 2026-12-25: was `/me/schedule`] and the item on `/me`. It does not show on other pages. The card renders after the page mounts on the client (no server markup, so no hydration mismatch and no flash on the installed app). The "closed until" value is the only data it stores: no account data, no token. The text is Indonesian (DS-W06 to DS-W11): the object "aplikasi", the verb "pasang". States: no loading state; no error state (a failed `prompt()` leaves the card as it was).

### Beranda `/me/home` (employee shell, BR64)

Task: an employee opens the app several times a day to see the hours of today, to punch, and to read what is required.
Floorplan: overview page. One column, no filter, no paging. The look follows [attendance DESIGN.md](../attendance/DESIGN.md).

```wireframe
Beranda @primary | Lonceng @muted
Ratna Wulandari | Staf Gudang
Senin 28 Des 2026 | 09:00 - 17:30 | WFO | Kantor Contoh (Monas) | Absen Masuk @primary
Riwayat Absensi | Alamat | Tanda Tangan | Privasi
Pengumuman Wajib Dibaca | Aturan jam masuk gudang | Tenggat 30 Des 2026 | Lihat semua
Beranda @primary | Jadwal @muted | Absensi @muted | Permohonan @muted | Akun @muted
```

| Element | Data shown or sent | Action | Condition | AC |
|---|---|---|---|---|
| Panel (dark) | `profile.first_name`, `profile.last_name`, `position.name` of `/auth/me` | none | the position hides when it is absent | AC157 |
| Card "Jadwal Hari Ini" | `GET /api/app/attendance/me/today`: date, first start to last end, number of periods, work mode, location, shift bar of the period of BR64. On a WFA day the location is the area name | `Absen Masuk` or `Absen Pulang` opens `/me/attendance` | the link shows only when `next_action` has a kind and no reason, and the notice is acknowledged. Otherwise the reason line shows. The hours and the bar hide without a period | AC157, AC158 |
| Shortcuts | four links: icon and text | Riwayat Absensi, Alamat, Tanda Tangan (`/me/signature`), Privasi | – | AC160 |
| Pengumuman Wajib Dibaca | the component of `announcement` (BR29) | a row opens the announcement; `Lihat semua` | a placeholder without a pending row [changed 2026-12-25] | AC159 |
| Install card | BR63 | BR63 | hidden while the privacy notice banner shows (applicable, required, not compliant) | AC152 to AC155 |

Bottom navigation: five items share the width by the length of their label. At 360 px every label shows whole. At 200% text a label
may be cut with an ellipsis, but labels never overlap and the page never scrolls sideways. The accessible name stays whole.

States: the name comes from the session, so it needs no loading state. The card of today and the announcements each have a skeleton. A failed read of today shows "Absensi gagal dimuat." and `Muat Ulang` in its card only.
An account without an `employee_id` goes to `/account` (BR64, AC160). The page has one primary action: the punch link. The API sends no company name, so the panel shows none.

### Jadwal Saya `/me/schedule` (employee shell)

Floorplan: overview page. Title "Jadwal Saya". One column; no filter, no paging; a date strip and 14 day cards from today. The look follows the [employee app design](../attendance/DESIGN.md) → Day cards [changed 2026-12-25]. The card slot and the install card moved to Beranda (BR64) [changed 2026-12-25].

```wireframe
Jadwal Saya @primary
Sen 8 | Sel 9 | Rab 10 | Kam 11 | Jum 12 | Sab 13 | Min 14
Hari ini, Senin 8 Mar | 10:00 - 19:00 WIB | Istirahat 60 menit @primary
Selasa 9 Mar | Libur | Libur Nasional @muted
Kamis 11 Mar | WFA | 09:00 - 17:30 WIB | Istirahat 60 menit, Dekat Office 1 dan Manukan
Rabu 10 Mar | Belum ada jadwal @muted
Beranda @muted | Jadwal @primary | Absensi @muted | Permohonan @muted | Akun @muted
```

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Day card | date, weekday, status (Terjadwal, Libur, Belum ada jadwal), local start and end with the zone label (WIB, WITA, WIT), break minutes, day type badge from the calendar; **UX delta**: the Tempat Kerja badge ("WFO" or "WFA") when the answer has `work_mode`, and the Area WFA name under a WFA badge | `GET /api/app/me/schedule` | none (own rows) | AC39, AC128, AC165 |
| Date strip | [new 2026-12-25] the first seven days: weekday, date, and a dot on a planned day | moves to the card; no request | none | AC165 |
| Periods of a split day | [new 2026-12-25] `occurrences`: hours, break, and area of each period. Before, the card showed the first period only | – | none | AC165 |
| Empty state | "Akun ini belum terhubung dengan data karyawan." | – | – | AC40 |

The card never shows a roster that is Konsep or Diajukan (BR22). The status label for NO_SCHEDULE_MATCH is "Belum ada jadwal" for every reason. The employee only reads the Tempat Kerja; there is no control to change it (AB18).

### Pemberitahuan `/me/notifications` (employee shell)

Floorplan: overview page. One column, newest first, paged 25 (`page` and `take`). The look follows the [employee app design](../attendance/DESIGN.md) [changed 2026-12-25]. Empty state: "Belum ada pemberitahuan."

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Bell in the top bar | unread count | `GET /api/app/me/notifications/unread-count` (existing) | none (own rows) | AC72 |
| Notification list | title, text with the changed dates, time, unread mark | `GET /api/app/me/notifications` (existing) | none (own rows) | AC72 |
| Item | – | `POST /api/app/me/notifications/{slug}/read`, then link `/me/schedule` | none (own rows) | AC72 |

### Akun `/me` (employee shell, BR65)

Floorplan: overview page, a menu without a form. The look follows [attendance DESIGN.md](../attendance/DESIGN.md) [changed 2026-12-25: the page held every profile card].

```wireframe
Akun @primary | Lonceng @muted
RW | Ratna Wulandari | Staf Gudang | ratna@example.com @muted
Data Saya: Profil Saya | Alamat | Tanda Tangan
Pengaturan: Ubah Password | Perangkat Aktif | Pemberitahuan Privasi | Pasang Aplikasi | Buka Backoffice
Keluar @danger
```

| Element | Data shown | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Account summary | photo or initials, name, email of `GET /api/app/me`; position of `/auth/me`. The API sends no company name | – | none | AC162 |
| `Profil Saya` | – | link `/me/profile`: photo, then one form: name, phone, WhatsApp, username, and `Simpan` → `PATCH /api/app/me`, then `PUT /api/app/me/username` when the username changed | none (own account) | AC162, AC163, AC164 |
| `Alamat`, `Ubah Password` | – | links `/me/address`, `/me/change-password` | none (own account) | AC58 |
| `Tanda Tangan` | – | link `/me/signature` | none (own account) | AC163 |
| `Perangkat Aktif` | – | link `/me/devices` | hidden during an act-as session | AC162, AC163 |
| `Pemberitahuan Privasi` | – | link `/me/privacy-notice`, owned by `privacy-notice` | none | AC61 |
| `Pasang Aplikasi` | – | BR63 | BR63 | AC154 |
| `Buka Backoffice` | – | link `/` | none (UX only) | AC52 |
| `Keluar` | – | logout (existing auth action) | none | AC52 |

The pages below Akun use the components of `/account` in one column, except the form of Profil Saya (`EmployeeProfileForm`). A page under the shell has no second title below the head.

The labels "Ubah Password" and "Profil Saya" follow the existing profile components; the copywriting refactor of existing screens (PRD idea row) renames them ("Kata Sandi") and is not part of this module.

### Profil Saya for an account without `employee_id` (backoffice, BR30)

The same components open at `/account`, `/account/address`, `/account/change-password` in the backoffice layout. The old backoffice `/me` route is removed. `/me` and `/me/*` redirect an account without `employee_id` to `/account` and the matching path. `/account/*` redirects an account with `employee_id` to the shell `/me/*` (AC58). The forced password change goes to `/me/change-password` with `employee_id`, else `/account/change-password` (AC59).

### Backoffice account menu delta

| Element | Data shown | Action | Permission | AC |
|---|---|---|---|---|
| `Buka Aplikasi Karyawan` | – | link `/me/home` [changed 2026-12-25] | shown when `employee_id` is set | AC52 |
| `Jadwal Saya` | – | link `/me/schedule` | shown when `employee_id` is set | AC52 |

## Permission matrix

Roles come from [README → Actors](README.md#actors-and-permissions). A system position passes every check and is not listed.

| Action (permission) | HR schedule maker (`schedule:manage`) | Schedule viewer (`schedule:read`) | Store Head or team lead (`schedule:roster:manage`) | Roster approver (`schedule:roster:approve`) | HR locker (`schedule:roster:lock`) | Employee (no key) |
|---|---|---|---|---|---|---|
| View patterns, assignments, jadwal mingguan, Siklus (`schedule:read`) | allow | allow | allow (depends on read) | allow | allow | deny |
| Create or change pattern, version, assignment (`schedule:manage`) | allow | deny | deny | deny | deny | deny |
| Atur Jam Kerja (the quick form calls the pattern and assignment routes: `schedule:manage`) | allow | deny | deny | deny | deny | deny |
| Import assignments from CSV: template, preview, execute, status (`schedule:manage`) | allow | deny | deny | deny | deny | deny |
| Edit, copy, fill, submit jadwal mingguan of the own location (`schedule:roster:manage`) | deny | deny | allow | deny | deny | deny |
| Add, edit, or deactivate a Siklus of the own location (`schedule:roster:manage`) | deny | deny | allow | deny | deny | deny |
| Return or approve a jadwal mingguan (`schedule:roster:approve`) | deny | deny | deny | allow | deny | deny |
| Lock, revise, change one day (`schedule:roster:lock`) | deny | deny | deny | deny | allow | deny |
| Read own planned work (`GET /api/app/me/schedule`, no key) | allow | allow | allow | allow | allow | allow |

An actor with `schedule:roster:manage` has `schedule:read` through the dependency. `<Can>` hides buttons; the API `RequirePerm` is the authority.

## List loading mode (user decision Q9, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Pola Kerja | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Penetapan Pola | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Daftar Jadwal Mingguan | paged | 25 | – | 30 s | 2026-12-23, user (Q9) |
| Siklus | paged | 25 | – | 30 s | 2026-12-23, ARC (same as the other lists; UX delta) |
| Jadwal Mingguan (grid) | grid, no list mode | – | – | no cache beyond the open page | 2026-12-23, user (Q9) |
| Jadwal Saya | 14-day list, no paging | – | – | 60 s | 2026-12-23, user (Q9) |

## List state in the URL (FD04)

| Screen | URL param | Control | Default |
|---|---|---|---|
| `/schedule/patterns` | `page`, `search`, `pattern_type`, `company_id`, `active` | pager, search, selects | 1, empty, all, all, all |
| `/schedule/patterns/new` | `form` (`lanjutan` for the full form), `from` (a pattern id to duplicate) | link | quick form |
| `/schedule/assignments` | `page`, `search`, `pattern_id`, `target_level`, `status` | pager, search, selects | 1, empty, all, all, live and future |
| `/schedule/rosters` | `page`, `status`, `location_id`, `period_from`, `period_to`, `company_id` | pager, selects, dates | 1, by key (BR55), all, empty, empty, all |
| `/schedule/rosters/week` | `location_id`, `period_start`, `division_id`, `cycle_id`, `q` | location select, week navigator, filter bar | the own location, the next period, no filter |
| `/schedule/rosters/$id` | `revision` | revision table | head revision |
| `/schedule/cycles` | `page`, `search`, `location_id`, `active` | pager, search, selects | 1, empty, all, active |
| `/schedule/assignments/import` | `import_id` (optional, set after the execute answers 202, so a reload shows the loader or the result; a uuid, no personal data) | wizard | none |

No personal data goes into a URL (FS11).

## Forms

| Form | Fields (form schema in `packages/shared/src/schedule/`) | Idempotency key | Server errors mapped |
|---|---|---|---|
| Atur Jam Kerja (UX delta) | `company_id`, `groups[]` (`name`, `pattern_type`, `cycle_weeks`, `cycle_anchor`, `days[]` with `week_no` and `period_no`, `shifts[]`, `target_level`, `target_ids[]`, `valid_from`) | yes: one form key; the BFF derives a key per group and per step (BR57) | per group: 409 `PATTERN_NAME_TAKEN` → name; 409 `ASSIGNMENT_OVERLAP` and 422 `START_BEGUN` → the group start date; 422 → field by path |
| Pattern create (Pengaturan Lanjutan) and version add | `name`, `company_id`, `pattern_type`, `valid_from`, `days[]` or `shifts[]`, `substitute_start`, `substitute_end` | yes (FS10) | 409 `PATTERN_NAME_TAKEN` → name; 422 → field by path |
| Assignment | `pattern_id`, `target_level`, `target_id`, `valid_from`, `valid_until` | yes | 409 `ASSIGNMENT_OVERLAP` → valid_from; 422 `START_BEGUN` → valid_from |
| Entries save | `entries[]` (each with `work_mode` and `wfa_area_id` when set), `row_version` | yes (BR32): a retry after a lost answer returns the stored result | 422 `DUPLICATE_ENTRY` → page `Alert`; 422 `NO_SHIFT_LIST` → the cell; 409 `STALE_VERSION` → page `Alert` "Jadwal berubah" with `Muat Ulang`; 409 `DOUBLE_ASSIGNMENT` → the cell; 409 `ROSTER_EXISTS` at the first save → reload the board |
| Siklus | `name`, `location_id`, `weeks`, `anchor_date`, `members[]`, `cells[]` | yes for create; the replace uses `row_version` | 409 `CYCLE_NAME_TAKEN` → name; 422 → field by path |
| Isi Sekaligus, Isi dari Siklus | the request of `bulk-fill` | yes (not for a dry run) | 422 `EMPLOYEE_NOT_ON_BOARD`, `RANGE_TOO_LONG` → the panel `Alert`; 422 `CYCLE_INACTIVE` → the Siklus field |
| Submit | `row_version`, `warn_reasons[]` | no (state guard answers 409 on a repeat) | 422 `BLOCK_FINDINGS` → findings panel; 422 reason → field |
| Cancel and return | `reason` | no | 422 → field |
| Assignment import | one `file` (BFF file route, no Zod form), then `import_id` | no: the job is unique by `import_id` (BR43) | 400 and 413 → `Alert` at the upload; 409 `IMPORT_RUNNING` → the progress view; rows → the row error table |
| Ubah Satu Hari | `employee_id`, `work_date`, `value` (shift code, day off, `work_mode` with `wfa_area_id`, or follow pattern), `reason` | yes | 422 `CORRECTION_WINDOW` → date |

Write dialogs follow DS-M07 (uncertain outcome) for the forms with an idempotency key (FS12).

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| Lists | skeleton table | "Belum ada pola kerja." / "Belum ada penetapan." / "Belum ada jadwal mingguan." / "Belum ada siklus."; with a filter: "Tidak ada hasil untuk filter ini." | inline retry |
| Atur Jam Kerja | skeleton while the lookups load | – | a lookup error: `Alert` "Daftar lokasi tidak dapat dimuat. Muat ulang halaman."; a save error: the result view per group |
| Detail pola | skeleton | – | `RouteError`; 404 → not-found page |
| Jadwal Mingguan (grid) | skeleton grid | "Belum ada karyawan di jadwal ini. Tambah karyawan atau isi dari siklus." | inline retry; 404 outside scope or other location |
| Siklus form | skeleton | "Belum ada anggota. Tambah karyawan." | inline retry; 404 outside scope |
| Jadwal Saya | skeleton cards | "Akun ini belum terhubung dengan data karyawan." | inline retry |
| Akun hub | – | – | `RouteError` |
| No permission | route guard redirects as the other modules do | – | – |
