# Activity log — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/activity-log/`. Route:
`apps/web/src/app/(application)/activity-log/`. QA report: `docs/qa/2026-11-24-data-retention.md` (planned).

The retention change touched only the clean dialog. The bounded list count change
([2026-11-25-activity-log-bounded-count](../../plans/2026-11-25-activity-log-bounded-count.md)) touches only the list footer: the total text and the
window info text. The rest of the list keeps its legacy design.

## Screen flow

```mermaid
flowchart LR
  list["/activity-log list"] -->|"Bersihkan Log (activity_log:clean)"| clean{{"Bersihkan Log Aktivitas dialog"}}
  clean -->|"Bersihkan"| confirm{{"ConfirmDialog: Hapus log lebih lama dari N hari?"}}
  confirm -->|"Bersihkan"| status{{"same dialog: status of the job"}}
  confirm -->|"Batal"| clean
  status -->|"Tutup"| list
```

Entry: the sidebar item "Log Aktivitas" (`activity_log:read`).

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/activity-log` (`app/(application)/activity-log/index.tsx`) | List and filter. List mode: paged (README BR11, user 2026-11-25) | `activity_log:read` | open the clean dialog (`activity_log:clean`) | implemented |
| Clean dialog (`features/activity-log/components/clean-dialog.tsx`) | Start a manual clean and watch its job | – | clean (`activity_log:clean`) | implemented |

## Elements

### List `/activity-log` (legacy screen; footer change implemented)

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `email`, `activity`, `description`, `created_at` | – | `activity_log:read` | – |
| Filter bar | – | filter → `GET /api/app/activity-logs?search&email&activity&date_from&date_to&page&take` | `activity_log:read` | – |
| Bersihkan Log | – | → Clean dialog | `activity_log:clean` | AC11 |
| Pagination footer total (AC24, AC25 for `take` 30 and 500) | `total`, `total_capped`, `page`, `take`. Capped: "Menampilkan 1-20 dari 10.000+" and the info text "Hanya 10.000 data pertama yang bisa dibuka. Persempit pencarian atau filter untuk melihat data lain." Exact: "Menampilkan 1-20 dari 25" | page buttons → same `GET` with `page`; "Halaman terakhir" opens the last page inside the window | `activity_log:read` | AC21, AC22 |

```wireframe
Log Aktivitas @title
[Filter bar]
| Email | Aktivitas | Deskripsi | Waktu |
MENAMPILKAN 1-20 DARI 10.000+ | Baris [20] | |< < 1 / 500 > >|
Hanya 10.000 data pertama yang bisa dibuka. Persempit pencarian atau filter untuk melihat data lain. @muted
```

The footer is the shared `DataTablePagination`. It gets an optional capped flag. `total_capped` decides the capped text and the info text for every `take` (1–500): `isListWindowCapped(10000, take)` is false when `take` divides 10,000 (20, 25, 500). Other lists pass no flag and keep the raw total.

### Clean dialog "Bersihkan Log Aktivitas"

Floorplan: form dialog with one destructive action (`frontend-design`). The dialog keeps its
asynchronous status part (processing, completed with the deleted count).

```wireframe
Bersihkan Log Aktivitas @title
Pembersihan berjalan asinkron di latar belakang. @muted
Hapus log lebih lama dari:
[365 hari] [730 hari] [1095 hari]
Atau jumlah hari kustom
Input number (range: README BR5)
Log 365 hari terakhir selalu disimpan. @muted
Batal | Bersihkan @destructive
```

The input range of the wireframe follows [README BR5](README.md#business-rules); a wireframe block renders no link.

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Preset buttons 365, 730, 1095 hari | `days` | set `days` | `activity_log:clean` | AC11 |
| Custom days input | `days` | set `days`; below 365 shows "Minimal 365 hari" | `activity_log:clean` | AC11 |
| Retention note | fixed text "Log 365 hari terakhir selalu disimpan." | – | – | AC11 |
| Bersihkan | – | validates the form, then opens the ConfirmDialog | `activity_log:clean` | AC11 |
| ConfirmDialog (`components/ui/dialog/dialog.confirm.tsx`, variant destructive): "Hapus log lebih lama dari N hari?", buttons "Batal" and "Bersihkan" | `days` | confirm → `POST /api/app/activity-logs/clean` with `{ mode: "olderThan", days }`; cancel → back to the form, no request | `activity_log:clean` | AC8, AC11 |
| Status part | `status`, `deleted` | poll `GET /api/app/activity-logs/clean/:jobId` | `activity_log:clean` | AC8 |

The ConfirmDialog step comes from the fe security review (finding 1, 2026-11-24): a bulk delete needs a
confirmation (DS-M01, FF08). It replaces the removed typed confirmation.

Removed: the mode cards "Lebih lama dari" and "Semua log", the "Purge total" warning, and the
typed confirmation `PURGE_CONFIRM`. The dialog has one mode, so it sends `mode: "olderThan"`
always.

## Permission matrix

| Action (permission) | Holder of `activity_log:read` only | Holder of `activity_log:read` and `activity_log:clean` |
|---|---|---|
| read list (`activity_log:read`) | allow | allow |
| open clean dialog and clean (`activity_log:clean`) | deny | allow |

## Forms

| Form | Fields (from `@hris/shared`) | Server errors mapped | Status |
|---|---|---|---|
| clean | `days` (the form sends `mode` itself) | 422 → `days`; 409 → toast "Pembersihan log sedang berjalan di latar belakang." | implemented |

## States

Unchanged: processing (spinner and job state), completed (deleted count), and error toast.

List footer: empty → "Menampilkan 0-0 dari 0" (unchanged); exact total → raw number; capped total → "10.000+" with the info text (AC21).

## Delta: company access scope (implemented, design 2026-12-22)

Screen: `/activity-log` (legacy list, paged, unchanged mode). Feature code: `apps/web/src/features/activity-log/`.
User decision (design Q2, 2026-12-22): a column "Perusahaan", and no new filter. This design adds no list screen, so it asks
no list-mode question.

### Screen design decisions (company access scope)

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| List `/activity-log` | A reader checks what happened in own companies; a group reader tells twin rows of two companies apart; weekly | List report, paged (unchanged) | – | none (the clean button stays a secondary action) | DS-F02, DS-G03 |

### Elements (company access scope)

```wireframe
Log Aktivitas @title
[Filter bar] | Bersihkan Log (hanya administrator grup)
| Email | Aktivitas | Deskripsi | Perusahaan | Waktu |
MENAMPILKAN 1-20 DARI 10.000+ | Baris [20] | |< < 1 / 500 > >|
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Column "Perusahaan" (between Deskripsi and Waktu; text, left-aligned per DS-G03) | `company_code`; "-" when `null` | – | `activity_log:read` | AC-L14 |
| Table rows | `email`, `activity`, `description`, `company_code`, `created_at` | `GET /api/app/activity-logs` | `activity_log:read` | AC-L2 |
| Bersihkan Log | – | → Clean dialog; shown only with `activity_log:clean` and `company:access:all` (DS-O03) | `activity_log:clean` and `company:access:all` | AC-L9 |
| Empty state | – | "Tidak ada log pada perusahaan Anda." when the scoped list is empty and no filter is active (DS-G06) | `activity_log:read` | AC-L2 |

The column header has `meta.label` "Perusahaan" (FU09). The filter bar and the footer stay as in the sections above.

### Permission matrix (company access scope)

| Action (permission) | Reader in own companies | Group reader |
|---|---|---|
| read the list (`activity_log:read`) | allow (own companies only) | allow (every row) |
| open the clean dialog and clean (`activity_log:clean` and `company:access:all`) | deny (hidden) | allow |

States: loading, error, and the capped total text are unchanged (AC21 to AC25 of the base rules).
