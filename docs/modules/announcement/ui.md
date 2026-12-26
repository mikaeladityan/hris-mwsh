# Announcement — UI

Design rules: `docs/DESIGN.md`; for the employee pages (`/me/announcements`) also the [employee app design](../attendance/DESIGN.md). Feature code: `apps/web/src/features/announcement/` (HR) and `apps/web/src/features/me/announcement/` (employee: it pairs with `modules/me` by the parity rule; see the plan, N10). The Markdown renderer is shared by both: `apps/web/src/lib/markdown-lite` (BR28). Routes:
`apps/web/src/app/(application)/announcement/` (HR) and `apps/web/src/app/(employee)/me/announcements/` (employee). The group `(employee)` is the employee shell route group of ADR 0039 (`feature/schedule`, `docs/architecture/0039-employee-shell-minimal.md`; not yet on staging). The final name comes from ADR 0039 when it lands; the plan task T34 confirms it. [changed 2026-12-23: was a placeholder]
The HR screens use the backoffice shell. The two employee screens use the employee shell and are mobile-only: one column, no desktop layout
(user decision 2026-12-23; README Q5 and Clarifications). The `schedule` pipeline owns the shell (see Dependency below). QA report (black box per AC):
`docs/qa/<YYYY-MM-DD>-announcement.md`. Every item is `planned`.

This file comes first (`feature-design` step 3). `api.md` lists the endpoints that the `Elements` tables name; `data.md` holds the
fields they show. Rules: [README](README.md). The web paths follow the module name (`/announcement`, not `/announcements`), as `/employee` does.
The employee page lives under `/me/announcements` (user decision Q5).

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Announcements `/announcement` | HR finds an announcement and sees its state and acknowledgement progress; weekly | List report, paged (Q1) | – | + Buat Pengumuman | DS-F02 |
| Create `/announcement/new` | HR writes a draft with its audience and its acknowledgement rule; weekly | Object page, create mode | Page: three groups (isi, audiens, aturan konfirmasi) fail the one-group test (Q4) | Buat Draf (footer) | DS-F04 |
| Edit `/announcement/$id/edit` | HR changes the draft version before it publishes; weekly | Object page, edit mode | Page, same three groups (Q4) | Simpan (footer) | DS-F04 |
| Detail `/announcement/$id` | HR reads the current version, checks who has acknowledged, publishes, corrects, expires, and archives; weekly | Object page, display, with sections Isi, Audiens, Konfirmasi, Riwayat Versi | Edit: page `/edit` | Terbitkan on a DRAFT; none on other states (secondary actions only) | DS-F03, DS-B01 |
| Publish dialog | A publisher publishes now or schedules, after it sees the number of recipients; weekly | Dialog (one choice, one optional date and time) | Dialog: a confirmation (DS-M) | Terbitkan | DS-B02, DS-M |
| Expire and archive dialogs | A publisher ends or archives a version; rare | Dialog (a confirmation, no field) | Dialog | Akhiri Sekarang, Arsipkan | DS-B02, DS-M |
| My announcements `/me/announcements` | An employee reads what HR sent and sees what still needs an acknowledgement; several times a week | List report, infinite scroll (Q3), pending first | – | none; the row opens the announcement | DS-F02 |
| My announcement `/me/announcements/$id` | An employee reads one announcement and acknowledges it; once per announcement | Object page, display | – | Saya Sudah Membaca (acknowledgement required and pending) | DS-F03, DS-B01 |
| Home card "Pengumuman Wajib Dibaca" (on `/me/home`) [new 2026-12-23, moved 2026-12-25] | An employee sees at a glance the required announcements that it has not acknowledged; every day | A card in the card slot of the landing page of the employee shell (mobile, one column) | – | none; each row opens the announcement, and "Lihat semua" opens the list | DS-F03 |

Recommendation: the create and edit form is one page, not a wizard and not a panel. The reason: it holds three groups (the text of up to
20,000 characters, an audience with up to five filters or a list of employees, and the acknowledgement rule). One panel would be too narrow
for the text and the audience together, and a wizard hides the audience while HR writes the text (Q4, user decision).

Decisions without a question (accepted by the user, 2026-12-23):
- The employee entry is the home card "Pengumuman Wajib Dibaca" on `/me/home` (its "Lihat semua" opens the list), and the link of every notification (it opens `/me/announcements/$id` in the shell). It is not in the backoffice account menu or sidebar. This replaces the earlier account-menu decision (user, 2026-12-23). User decision 2026-12-25: the bottom navigation has five items (`Beranda`, `Jadwal`, `Absensi`, `Permohonan`, `Akun`) and no `Pengumuman` item; the pages under `/me/announcements` mark `Beranda`.
- The HR entry is the item "Pengumuman" in the sidebar group "Karyawan", shown for `announcement:read`.
- Terbitkan is a header action of the detail page. It opens a confirm dialog (data cannot be taken back: a published version never changes, BR3).

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| Announcements `/announcement` | paged | 25 (ADR 0026) | – | 30 s | 2026-12-23, user (Q1) |
| Recipient list in the detail (section Konfirmasi) | paged | 25 | – | 30 s | 2026-12-23, user (Q2) |
| My announcements `/me/announcements` | infinite, with an opaque cursor | 10 per fetch (`take`, at most 20); no `page` | – | 30 s | 2026-12-23, user (Q3); cursor by design review a2-F1 |
| Version history in the detail | full, no paging (a few rows) | – | – | 30 s | 2026-12-23, design (an announcement has few versions) |

Reason for the infinite list of the employee: a phone reads a feed by scrolling, and the page lives in the mobile-only employee shell (ADR 0037).
The order is pending acknowledgement first, then `published_at` descending, then id descending (BR20).

Continuation (design review a2-F1):
- The API answers each fetch with a `next_cursor` (an opaque string, `null` at the end). The cursor encodes the order key of the last row (pending flag, `published_at`, id). The screen never reads it and never builds one (`api.md` #17).
- An empty sentinel element sits after the last row. When it comes into view, an `IntersectionObserver` calls `fetchNextPage` with `next_cursor`. There is no "Muat lagi" button in the normal path, so the label never conflicts with the sentinel. At the end (`next_cursor` is `null`) the screen shows no sentinel.
- A failed fetch shows the standard "Muat lagi" retry state (FU04) in place of the sentinel. The retry sends the same cursor.
- After an acknowledgement (201 or 200 repeat), the screen invalidates the feed query and resets it to the first fetch (no reuse of the old cursors). The row moves from the pending group to the acknowledged group, appears once, and no row is skipped. The `/me/announcements/$id` page and the unread badge refetch too.
- The cursor is not a page number, so a row that changes group between two fetches can never make the next fetch repeat or skip it (AC50).

## Screen flow

Entry points: HR — sidebar group "Karyawan" → "Pengumuman". Employee — the home card on `/me/home`, the notification bell, or Web Push.

```mermaid
flowchart LR
  sidebar(["Sidebar: Pengumuman"]) --> list["/announcement"]
  list -->|"+ Buat Pengumuman"| create["/announcement/new"]
  create -->|"Buat Draf"| detail["/announcement/$id"]
  list -->|"row"| detail
  detail -->|"Ubah"| edit["/announcement/$id/edit"]
  edit -->|"Simpan"| detail
  detail -->|"Terbitkan"| pub{{"Publish dialog"}}
  pub -->|"Terbitkan"| detail
  detail -->|"Buat Koreksi"| edit
  detail -->|"Akhiri Sekarang, Arsipkan"| end{{"Confirm dialog"}}
  end --> detail
```

```mermaid
flowchart LR
  menu(["Home card"]) --> mine["/me/announcements"]
  notice(["Bell, Web Push"]) --> one
  card(["Home card on /me/home"]) -->|"row"| one
  card -->|"Lihat semua"| mine
  mine -->|"row"| one["/me/announcements/$id"]
  one -->|"Saya Sudah Membaca"| one
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/announcement` (`app/(application)/announcement/index.tsx`) | HR list | `announcement:read` | + Buat Pengumuman (`announcement:manage`) | planned |
| `/announcement/new` | Create form | `announcement:manage` | Buat Draf (`announcement:manage`) | planned |
| `/announcement/$id` | Detail | `announcement:read` | Ubah, Buat Koreksi, Hapus Draf (`announcement:manage`); Terbitkan, Batalkan Jadwal, Akhiri Sekarang, Arsipkan (`announcement:publish`) | planned |
| `/announcement/$id/edit` | Edit form of the draft version | `announcement:manage` | Simpan (`announcement:manage`) | planned |
| `/me/home` (card slot of the landing page; the page is owned by `schedule`) | Home card of unread required announcements [new 2026-12-23] | any signed-in account | rows open `/me/announcements/$id`; "Lihat semua" opens `/me/announcements` | planned |
| `/me/announcements` (route group `(employee)`, feature `me/announcement`) | Own list | any signed-in account | – | planned |
| `/me/announcements/$id` | Own announcement | any signed-in account | Saya Sudah Membaca (own recipient row) | planned |

`<Can>`, the sidebar, and the route guards are UX only; the API `RequirePerm` and the own-row check are the authority.
The `/me` routes show a not-found state for an account without an employee or an announcement that is not its own (BR17).

## Elements

### List `/announcement`

Floorplan: list report, paged.

```wireframe
Sidebar @sidebar | Pengumuman @primary | + Buat Pengumuman @primary
Status | Perusahaan
Table: Judul | Versi | Status | Audiens | Konfirmasi | Diterbitkan @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `title`, `current_version.number`, `current_version.status` (badge), `audience_summary` (companies and the mode), `ack_count` and `recipient_count`, `published_at` | `GET /api/app/announcement/announcements?status&company_id&page&take&sortBy&sortOrder`; the row opens the detail | `announcement:read` | AC36, AC12 |
| Status, Perusahaan | Options: the statuses; companies from the lookup | filter → same endpoint; values in the URL | `announcement:read` | AC12 |
| + Buat Pengumuman | – | → `/announcement/new` | `announcement:manage` | AC1 |

The list leaves out an announcement whose audience has a company outside the access list (BR24). The first data column is the title (DS-G02).
The `Konfirmasi` column shows "—" for a version that does not require acknowledgement (A5).

### Create `/announcement/new` and edit `/announcement/$id/edit`

Floorplan: object page, create or edit mode. Titles "Pengumuman Baru" and "Ubah Draf". Three groups. The edit page of a correction shows the
audience group read-only (BR10).

```wireframe
Sidebar @sidebar | Pengumuman Baru @primary
Isi: Judul | Tebal, Daftar, Tautan (toolbar) | Isi pengumuman (Markdown terbatas) | Tab Tulis, Pratinjau | 0 / 20.000
Audiens: Cakupan (Filter, Karyawan tertentu) | Perusahaan | Tipe Karyawan | Divisi | Posisi | Lokasi | Karyawan
Aturan: Wajib konfirmasi baca | Tenggat konfirmasi | Tampil sampai
Batal | Buat Draf @primary
```

| Element | Data shown or sent (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Isi toolbar and preview [new 2026-12-23] | The buttons "Tebal", "Daftar", and "Tautan" insert `**…**`, "- ", and `[teks](https://…)` around the selection of the textarea; the tab "Pratinjau" shows the body with the shared renderer `markdown-lite` (client only, no request). The helper text lists the allowed format (bold, bullets, https links) | none: the toolbar only edits text; the save uses the endpoints of the row below | `announcement:manage` | AC52, AC53 |
| Judul, Isi | `title`, `body` (Markdown subset, BR28; a 422 on `body` shows the message of the rule next to the field) | create → `POST /api/app/announcement/announcements`; edit → `PATCH /api/app/announcement/announcements/{id}/versions/{number}` | `announcement:manage` | AC1, AC2 |
| Cakupan | `audience_mode` (`filters`, `employees`) | the two modes never show together (AC11) | `announcement:manage` | AC11 |
| Perusahaan | `company_ids`, or "Semua Perusahaan" (`all_companies`) | options from `GET /api/app/settings/lookups/companies`; "Semua Perusahaan" shows only for a holder of `company:access:all` | `announcement:manage` | AC12, AC13 |
| Tipe Karyawan, Divisi, Posisi, Lokasi | `employee_type_ids`, `division_ids`, `position_ids`, `location_ids` | options from the Settings lookups (employee type, locations) and the organization lookups (divisions, positions) | `announcement:manage` | AC9, AC10 |
| Karyawan | `employee_ids` (a picker with search) | `GET /api/app/announcement/employee-lookup?search&take` | `announcement:manage` | AC46 |
| Jumlah penerima hari ini | `matching_count` (a number, no names) | `GET /api/app/announcement/audience-count` with the audience in the query | `announcement:manage` | AC15, AC16 |
| Wajib konfirmasi baca, Tenggat konfirmasi, Tampil sampai | `ack_required`, `due_date`, `display_ends_at`; the defaults `ack_required_default` and `default_display_days` come from Settings | defaults → `GET /api/app/announcement/form-config`; values are part of the create and edit body | `announcement:manage` | AC21, AC35 |

The Tenggat field shows only when "Wajib konfirmasi baca" is on. The "Tampil sampai" field shows the default of Settings as a helper text.
The count helps HR check the audience before it publishes. It is not a rule and no number is stored (the snapshot is fixed at the publish, BR8).

### Detail `/announcement/$id`

Floorplan: object page, display. Header: the title, a status badge, the version number, and the actions. Sections: Isi, Audiens, Konfirmasi, Riwayat Versi.

```wireframe
Sidebar @sidebar | Judul pengumuman @primary | Ubah | Terbitkan @primary
Versi 2 | Diterbitkan | Konfirmasi wajib | Tenggat 15 Mar 2027
Isi: (teks polos)
Audiens: Perusahaan A, B | Tipe: Tetap | 340 penerima
Konfirmasi: 300 dari 340 | Semua | Belum konfirmasi
Table: Nomor | Nama | Status | Waktu | Karyawan @table
Riwayat Versi: v1 Digantikan | v2 Diterbitkan
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header, Isi | `title` (plain text), `body` (rendered by `markdown-lite`: bold, bullets, https links; raw HTML shown as text; BR28), `status`, `number`, `published_at`, `display_ends_at` | `GET /api/app/announcement/announcements/{id}` (the current version) | `announcement:read` | AC1, AC45 |
| Audiens | `audience_mode`, companies, filters or `employee_count`, `recipient_count` | same endpoint | `announcement:read` | AC9 |
| Konfirmasi counts | `recipient_count`, `ack_count`, `pending_count` for the shown version | `GET /api/app/announcement/announcements/{id}/versions/{number}` | `announcement:read` | AC36 |
| Recipient table | `employee_number`, `full_name`, `employee_status`, `acknowledged_at`, `overdue` (badge) | `GET /api/app/announcement/announcements/{id}/versions/{number}/recipients?status&page&take`; the filter "Belum konfirmasi" is `status=pending` in the URL | `announcement:read` | AC36 |
| Riwayat Versi | `number`, `status`, `published_at`, `ack_count` | selects the version; the same detail endpoint with a number | `announcement:read` | AC5 |
| Ubah | – | → `/announcement/$id/edit` (a DRAFT only) | `announcement:manage` | AC1 |
| Buat Koreksi | – | `POST /api/app/announcement/announcements/{id}/versions` → edit page | `announcement:manage` | AC5, AC6 |
| Hapus Draf | – | `DELETE /api/app/announcement/announcements/{id}/versions/{number}` | `announcement:manage` | AC1 |
| Terbitkan | – | → Publish dialog | `announcement:publish` | AC3, AC7 |
| Batalkan Jadwal | – | `POST .../versions/{number}/cancel-schedule` | `announcement:publish` | AC19 |
| Akhiri Sekarang | – | `POST .../versions/{number}/expire` | `announcement:publish` | AC20 |
| Arsipkan | – | `POST .../versions/{number}/archive` | `announcement:publish` | AC22 |

Header action rules (DS-B01): a DRAFT shows "Terbitkan" as the one primary action and "Ubah" as a secondary one. A PUBLISHED version shows
"Buat Koreksi" (secondary) and "Akhiri Sekarang" (secondary). An EXPIRED version shows "Arsipkan". A SCHEDULED version shows "Batalkan Jadwal". A
SUPERSEDED or ARCHIVED version shows no action. The section "Konfirmasi" shows only when the version requires acknowledgement (A5).

The header shows the current version: the latest PUBLISHED one. An open correction (a DRAFT or a SCHEDULED version) appears in "Riwayat Versi" with its status and in a notice above the header
("Koreksi versi 2 dijadwalkan terbit pada ..."). Until the correction publishes, employees read and acknowledge the PUBLISHED version (BR4, BR15, AC47).

### Publish dialog

Floorplan: dialog, confirmation with two choices. Title "Terbitkan Pengumuman?".

| Element | Data shown or sent (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Choice | "Terbitkan sekarang" or "Jadwalkan" with `publish_at` (date and time, by the business time zone) | publish now → `POST .../versions/{number}/publish`; schedule → `POST .../versions/{number}/schedule` | `announcement:publish` | AC3, AC18 |
| Recipient count | `matching_count` before the first publish; `recipient_count` for a correction | `GET /api/app/announcement/audience-count` | `announcement:publish` | AC15 |
| Warning text | "Isi tidak dapat diubah setelah terbit. Koreksi dibuat sebagai versi baru." and, for a correction with the flag on, "Penerima harus konfirmasi ulang." | – | – | AC5, AC34 |
| Terbitkan | `idempotency_key` (a new UUID per dialog open, kept on retry) | the endpoint of the choice | `announcement:publish` | AC23 |

A lost answer shows an uncertain outcome with "Kirim Ulang" that sends the same key and body (DS-M07).

### Expire and archive dialogs

Floorplan: dialog, a confirmation with no field. Titles "Akhiri Pengumuman Sekarang?" and "Arsipkan Pengumuman?". The first says that recipients can no longer
acknowledge. The second says that employees no longer see it and HR still reads the history. Each button uses the standard verb and the endpoint of the action row above.

### My announcements `/me/announcements`

Floorplan: list report, infinite scroll, one column, mobile-only. The employee shell gives the page head and the bottom navigation. Two groups, "Perlu Konfirmasi" and "Lainnya", are one card each, not a table [changed 2026-12-25]. The look follows the [employee app design](../attendance/DESIGN.md) → Grouped list.

```wireframe
Top bar | Pengumuman Saya @primary
Perlu Konfirmasi | 2 (badge)
Judul pengumuman | Diterbitkan 15 Mar 2027 | Tenggat 20/03/2027 | > @table
Lainnya
Judul pengumuman | Diterbitkan 7 Mar 2027 | Sudah Dikonfirmasi | > @table
(sentinel: memuat saat terlihat) @muted
Bottom nav | Beranda @primary | Jadwal | Absensi | Permohonan | Akun
```

The bottom nav has no item for this page (user decision 2026-12-25). The pages under `/me/announcements` mark `Beranda`. The back link opens the page before it (AC161): the list for a detail opened from the list, and `/me/home` for a page opened from the card. A page opened first, with no history, goes to `/me/home`.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Row | `title`, `published_at`, `ack_required`, `pending` (the group "Perlu Konfirmasi" with its count), `acknowledged` ("Sudah Dikonfirmasi"), `due_date`, `overdue`, `status` (a PUBLISHED or an EXPIRED version) | `GET /api/app/me/announcements?cursor&take`; the row opens `/me/announcements/$id` | none: self-service | AC37, AC50, AC57 |

The list shows the pending acknowledgements first, then the rest newest first. It shows no draft, scheduled, or archived version.

### My announcement `/me/announcements/$id`

Floorplan: object page, display, one column, mobile-only. The primary action sits at the bottom of the screen above the bottom navigation.

```wireframe
Top bar | Kembali | Judul pengumuman @primary
Versi 2 | Diterbitkan 1 Mar 2027 | Tenggat 15 Mar 2027
Isi: (teks polos)
Saya Sudah Membaca @primary
Bottom nav | Beranda @primary | Jadwal | Absensi | Permohonan | Akun
```

| Element | Data shown or sent (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and text | `title` (plain text), `body` (rendered by `markdown-lite`, BR28), `number`, `published_at`, `due_date`, `status`, `acknowledged_at` | `GET /api/app/me/announcements/{id}` | none: self-service | AC37, AC45 |
| Saya Sudah Membaca | `version_id`, `content_hash` (taken from the response that the screen shows) | `POST /api/app/me/announcements/{id}/acknowledgements` | none: self-service; refused in act-as | AC24 to AC28 |
| Stale notice | "Pengumuman ini sudah diperbarui. Muat ulang untuk membaca versi terbaru." with a "Muat Ulang" button | after a 409 `VERSION_NOT_CURRENT` | none | AC25, AC26 |

The button shows only when the version requires acknowledgement, is PUBLISHED, and the row is pending. In an act-as session the page shows the text and
no button (BR17).

### Home card `Pengumuman Wajib Dibaca` (on `/me/home`) [new 2026-12-23, moved 2026-12-25]

Floorplan: a card in the card slot of the landing page of the employee shell, one column, mobile-only. The `schedule` pipeline provides the slot; this module provides the component `apps/web/src/features/me/announcement/components/required-card.tsx` and the slot mounts it (README BR29, Dependency below).

```wireframe
Top bar | Beranda @primary
Card: Pengumuman Wajib Dibaca (badge 3) @table
Judul pengumuman | Tenggat 20 Mar 2027 | Lewat Tenggat (badge) @muted
Judul pengumuman | Tenggat 22 Mar 2027 @muted
Lihat semua @muted
(isi Beranda) @muted
Bottom nav | Beranda @primary | Jadwal | Absensi | Permohonan | Akun
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Card rows | at most 5 rows: `title`, `due_date`, `overdue` (a badge "Lewat Tenggat"); the badge on the card title shows the number of rows that the fetch returned, and "5+" when `next_cursor` is not `null` ("5+" means at least 6; the badge never shows the total; the source is the number of returned rows and `next_cursor` of the one fetch, no extra count call) | `GET /api/app/me/announcements?filter=pending&take=5`; a row opens `/me/announcements/$id` | none: self-service | AC54 |
| Lihat semua | – | → `/me/announcements` | none | AC54 |

States [changed 2026-12-25: the card was hidden without a row and on an error]: without a row the title is "Pengumuman" and the card shows "Tidak ada pengumuman yang perlu dikonfirmasi." (AC58). The text names the pending rows only, because the list can hold other announcements. Skeleton while it loads. On an error the card shows "Pengumuman gagal dimuat.", and the rest of the landing page stays usable. After an acknowledgement the screen invalidates the card query and the feed query. The card shows no body text. The card query has `staleTime` 30 s and no paging (one fetch of `take` 5, no infinite scroll).

## Dependency: the employee shell

The `schedule` pipeline owns the employee shell: the route group `(employee)`, the layout (top bar and bottom navigation), the landing rule, and the web app manifest (ADR 0039, `docs/architecture/0039-employee-shell-minimal.md` on `feature/schedule`) [changed 2026-12-23: was "ADR 0037 amendment"].
The shell holds Jadwal Saya, Pengumuman Saya, Pemberitahuan Privasi, and Profil Saya. The URL `/me/announcements` does not change, because a route group is not part of the URL.
The card of BR29 needs one more thing from `schedule`: a card slot on the landing page `/me/home` (schedule BR64). `schedule` documents it. Until it does, the card task stops.
The frontend part B of this module (the two employee pages and the card; the bottom navigation item was removed 2026-12-25) depends on ADR 0039 and the shell being on staging. The plan states this. The backend and contract tracks and the HR screens do not depend on it.
There is no service worker and no offline cache now; they come with attendance (#54). The screens must not rely on them.

## Permission matrix

Roles come from `README.md` → Actors and permissions. The three keys are decided (A7, user, 2026-12-23): `announcement:read`, `announcement:manage`, and `announcement:publish`. The action rows below match the permission column of `api.md`. A system position passes every check; it is not listed.

| Action (permission) | Viewer (`announcement:read`) | Author (`announcement:manage`) | Publisher (`announcement:publish`) | Employee (self-service) |
|---|---|---|---|---|
| list and read the detail, counts, and the recipient list (`announcement:read`; `api.md` #1, #3, #4, #13) | allow | allow | allow | deny |
| create, edit, delete a draft, create a correction draft, audience count, employee lookup, form defaults (`announcement:manage`; `api.md` #2, #5, #6, #7, #14, #15, #16) | deny | allow | allow | deny |
| publish, schedule, cancel the schedule, expire, archive (`announcement:publish`; `api.md` #8 to #12) | deny | deny | allow | deny |
| read an own announcement and see the home card (none, own row; `filter=pending`) | allow | allow | allow | allow |
| acknowledge an own announcement (none, own row, not in act-as) | allow | allow | allow | allow |
| acknowledge for another employee | deny | deny | deny | deny |

A role holds the keys by the `depends_on` chain (`announcement:publish` depends on `announcement:manage`, which depends on `announcement:read`). The rows
about an own announcement apply only to an account that has an employee and is a recipient (BR17). The "deny" cells of the Employee column mean that the account has no HR key; an
employee who also holds an HR key gets the cells of that key column too.

## List state in the URL (FD04)

| Screen | URL param | Control | Default |
|---|---|---|---|
| `/announcement` | `status`, `company_id`, `page`, `take`, `sortBy`, `sortOrder` | selects, paging | all, 1, 25, `updated_at`, `desc` |
| `/announcement/$id` | `version`, `ack_status`, `ack_page`, `ack_take` | version select, the filter "Belum konfirmasi", paging | current, all, 1, 25 |
| `/me/announcements` | none (infinite: no filter, no sort; the cursor is never in the URL) | – | – |
| `/me/home` (home card) | none (the card state is not in the URL) | – | – |

No personal data is in a URL (FS11): the params hold ids, filters, and paging only.

## Forms

| Form | Fields (from `packages/shared/src/announcement/`) | Server errors mapped | Status |
|---|---|---|---|
| create and edit | `title`, `body`, `audience_mode`, `all_companies`, `company_ids`, `employee_type_ids`, `division_ids`, `position_ids`, `location_ids`, `employee_ids`, `ack_required`, `due_date`, `display_ends_at` | 404 on an out-of-scope id → a field note without a detail, 409 `NOT_DRAFT` → a message and reload, 422 → fields | planned |
| publish | `mode` (`now`, `schedule`), `publish_at`, `idempotency_key` | 409 → message, 422 `NO_RECIPIENTS` or `AUDIENCE_TOO_LARGE` → dialog text | planned |
| acknowledge | `version_id`, `content_hash` | 409 `VERSION_NOT_CURRENT` → the stale notice | planned |

## States

- Loading: skeleton rows on the lists, a skeleton text block on the detail pages (FU04).
- Empty: HR list "Belum ada pengumuman." with the action "Buat Pengumuman". Recipient list with the filter "Tidak ada penerima yang belum konfirmasi." Employee list "Belum ada pengumuman untuk Anda."
- Error: the standard "Muat lagi" state (FU04); a 404 shows the not-found page, never a hint about another company.
- A SCHEDULED version shows the publish time. A page of a version that left DRAFT shows no edit action; a stale tab that sends an edit gets 409 and a reload message.
- No permission: the sidebar item and the buttons are hidden (UX only); a direct route shows the no-permission state.
- Act-as: `/me/announcements/$id` shows the text and no acknowledge button; `/announcement` follows the keys of the target.
