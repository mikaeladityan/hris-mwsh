# Organization — UI

All screens are backoffice screens (ADR 0037). Every item is `implemented`, except a row that says `planned`. The web paths follow the module name (user decision 2026-12-22, parity rule): `/employee/...` for the employee page and `/organization/contracts/expiring` for the worklist. API paths under `/api/app` are unchanged. Rules: [README](README.md). Employee screens that host these tabs: [`employee/ui.md`](../employee/ui.md).

## Screen design decisions

| Decision | Choice | Reason |
|---|---|---|
| Where assignments and contracts live | Tabs `Penempatan` and `Kontrak` on the employee object page `/employee/$id` | The user works on one employee at a time; no separate menu |
| Add an assignment | Page `/employee/$id/assignments/new` | Seven required fields and a preview; too big for a dialog (DS-F) |
| Add a contract | Side panel on the `Kontrak` tab | Six fields; HR keeps the history in view |
| Cancel a row | Confirm dialog with a required reason | Destructive-like action needs a reason (BR10) |
| Change in place | None. Rows have no edit action (BR8) | Rows are history |
| History lists | Shown in full, no paging | One employee has few rows |
| Worklist `Kontrak Segera Habis` | Paged list, page size 25, URL filters | Grows with the workforce (list mode answer of design batch 1) |
| Contract type master data | Tab `Jenis Kontrak` of the Data Master submenu `Kontrak & Status` at `/master-data/contract-types`; implemented (`docs/plans/2026-12-23-data-master-menu.md`) | The user asked for a small Data Master screen; settings BR39 gives it a menu entry |
| Primary action per screen | One per screen: `Tambah Penempatan`, `Tambah Kontrak`, `Simpan`, `Tambah Jenis Kontrak` | DS-F |

## Screen flow

```mermaid
flowchart LR
    EMP[Employee page tabs] -->|Penempatan| ASG[Assignment tab]
    ASG -->|Tambah Penempatan| NEW[Assignment page]
    ASG -->|Batalkan| CAN[Cancel dialog]
    EMP -->|Kontrak| CON[Contract tab]
    CON -->|Tambah Kontrak| PAN[Contract panel]
    CON -->|Batalkan| CAN
    WL[Kontrak Segera Habis] -->|row| EMP
    DM[Jenis Kontrak] -->|Tambah / Ubah| TYP[Type panel]
```

Entry point: HR opens `/employee/$id` or `/organization/contracts/expiring`. An administrator opens Data Master › Kontrak & Status in the sidebar, then the tab `Jenis Kontrak`.

## Screens

| Route | Screen | Status |
|---|---|---|
| `/employee/$id` (tab `Penempatan`) | Assignment history | implemented |
| `/employee/$id/assignments/new` | Add assignment page | implemented |
| `/employee/$id` (tab `Kontrak`) | Contract history and panel | implemented |
| `/organization/contracts/expiring` | Worklist `Kontrak Segera Habis` | implemented |
| `/master-data/contract-types` | Data Master `Jenis Kontrak` | implemented (`docs/plans/2026-12-23-data-master-menu.md`): new path and tabs |

## Elements

### Tab `Penempatan`

| Element | Data shown or sent | Action | Endpoint | Permission | AC |
|---|---|---|---|---|---|
| Table | Type, division, position, location, employee type, work arrangement, manager, period, status label from the dates of the API only: Berlaku, Ditutup, Dibatalkan | – | `GET /api/app/organization/employees/{id}/assignments` | `employee:read` | AC1, AC4, AC14 |
| Date filter `Per tanggal` | `as_of` (empty by default: the table shows the full history, newest start first, including closed and cancelled rows) | With a date: show only the non-cancelled rows that apply on that date | same, `as_of` | `employee:read` | AC14, AC44 |
| Button `Tambah Penempatan` (primary) | – | Open the page | – | `employee:manage` | AC1 |
| Row action `Batalkan` | Reason | Open the cancel dialog | `POST /api/app/organization/assignments/{id}/cancel` | `employee:manage` | AC13 |

### Page `Tambah Penempatan`

| Element | Data sent | Action | Endpoint | Permission | AC |
|---|---|---|---|---|---|
| Fields | Type, division, position, location, employee type, work arrangement, manager (optional), start date, end date (optional) | `Simpan` | `POST /api/app/organization/employees/{id}/assignments` | `employee:manage` | AC1–AC9, AC11, AC12, AC15, AC18, AC21, AC39 |
| Lookups | Active divisions and positions | Fill selects | `GET /api/app/organization/lookups/divisions`, `/positions` | active account | AC35 |
| Lists | Types, locations, employee types, work arrangements | Fill selects | `GET /api/app/settings/lookups/locations` and `/lookups/reference-lists/{kind}` (existing, `routes.go:123-125`) | active account | AC21 |
| Form hint | Closing date of the previous row | Show the BR8 effect | – (client text) | – | AC1 |

The existing Settings lookups need no permission key. Kinds `assignment_type`, `work_arrangement`, and `employee_type` come through `/lookups/reference-lists/{kind}`. Employee types are a reference list kind (`employee_type_kind` default `'employee_type'` in `apps/api/migrations/00003_settings.sql:140`), so they use this route.

### Tab `Kontrak`

| Element | Data shown or sent | Action | Endpoint | Permission | AC |
|---|---|---|---|---|---|
| Table | Contract number, type, category, start, last day, status label from the dates of the API only: Berlaku, Ditutup, Dibatalkan | – | `GET /api/app/organization/employees/{id}/contracts` | `employee:read` | AC24, AC25 |
| Button `Tambah Kontrak` (primary) | – | Open the panel | – | `employee:manage` | AC24 |
| Panel | Type (options from `GET /api/app/organization/lookups/contract-types`, active only), number, start date, end date (autofilled, BR18) | `Simpan` | `POST /api/app/organization/employees/{id}/contracts` | `employee:manage` | AC24–AC29, AC40 |
| Row action `Batalkan` | Reason | Open the cancel dialog | `POST /api/app/organization/contracts/{id}/cancel` | `employee:manage` | AC13 |

### Worklist `Kontrak Segera Habis`

| Element | Data shown | Action | Endpoint | Permission | AC |
|---|---|---|---|---|---|
| Table | Employee number, name, contract type, last day, days left | Open the employee | `GET /api/app/organization/contracts/expiring` | `employee:read` | AC30–AC32 |
| Filters | Window in days (default W), company | Filter | same | `employee:read` | AC32 |

### Data Master `Jenis Kontrak`

Floorplan: list report without a filter row, because the screen keeps its one lookup page of up to 100 types, active and inactive (DS-F01, DS-F02). The title is `Kontrak & Status`, with the tabs of settings BR39 below it. The button `Tambah Jenis Kontrak` stays beside the title. The link back to Pengaturan is removed.

| Element | Data shown or sent | Action | Endpoint | Permission | AC |
|---|---|---|---|---|---|
| Table | Name, category, default months, active | – | `GET /api/app/organization/lookups/contract-types` | active account (no key) | AC22, AC43 |
| Panel | Name, category, default months, active | `Simpan` | `POST` and `PATCH /api/app/organization/contract-types` | `master-data:manage` | AC22, AC23 |
| Row action `Hapus` | – | Confirm dialog | `DELETE /api/app/organization/contract-types/{id}` | `master-data:manage` | AC23 |

## Permission matrix

| Action | HR operator (`employee:manage`) | Reader (`employee:read`) | Data master admin (`master-data:manage`) | Active account, no key |
|---|---|---|---|---|
| View assignments and contracts | allow | allow | deny | deny |
| Add or cancel assignment or contract | allow | deny | deny | deny |
| View `Kontrak Segera Habis` | allow | allow | deny | deny |
| View contract types (lookup, no key) | allow | allow | allow | allow |
| Change contract types | deny | deny | allow | deny |
| Division and position lookups | allow | allow | allow | allow |

`<Can>` hides buttons; `RequirePerm` in the API is the authority.

## Import (Jenis Kontrak) — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). The page, the four steps, the loader, the template button, and the result follow [`settings/ui.md`](../settings/ui.md) → Import (Data Master). Only the differences are here.

| Item | Value |
|---|---|
| Entry | Button "Impor CSV" in the title row of the tab `Jenis Kontrak`, left of "+ Tambah Jenis Kontrak". Shown with `master-data:manage` (AC48) |
| Route | `/master-data/import/contract-types`, a static file route beside `/master-data/import/$list`; the same guard `master-data:manage` |
| Title and back link | "Impor Jenis Kontrak"; the back button "Kembali" (platform text) goes to the Jenis Kontrak tab |
| Hint | none |
| Template columns | `name`, `category`, `default_months` (BR28) |
| Review (Pratinjau) | The shared review of `settings/ui.md`: counts, sample rows (columns `Nama`, `Kategori`, `Bulan Standar`), and the issue table `Baris`, `Kolom`, `Pesan`, `Tingkat` (20 per page). Execute needs the confirm with the valid and invalid counts (BR59) |
| Mode radio | shown (BR27) |
| API | `/api/app/organization/contract-types/import/…` (`api.md` → Import of contract types) |
| After `completed` | invalidate the query key of `GET /api/app/organization/lookups/contract-types` once per `import_id` (the list reads this lookup) |

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Button "Impor CSV" | – | navigate to `/master-data/import/contract-types` | `master-data:manage` | AC48 |
| Template, upload, review, mode, confirm, loader, result | as `settings/ui.md` with the columns above | the four routes of `api.md` | `master-data:manage` | AC45, AC46, AC47 |

Permission matrix row: "Import contract types (`master-data:manage`)": master data admin `allow`; HR viewer, HR operator, settings maker, other account `deny`.

## URL list state

| Screen | Param | Type | Default |
|---|---|---|---|
| `/organization/contracts/expiring` | `page` | number | 1 |
| `/organization/contracts/expiring` | `within_days` | number | W from Settings |
| `/organization/contracts/expiring` | `company_id` | id | all in scope |
| `/employee/$id` | `tab`, `as_of` | text, date | `summary`, today |

No personal data goes into a URL (FS11).

## Forms

| Form | Schema (`packages/shared/src/organization/`) | Idempotency key | Server error map |
|---|---|---|---|
| Assignment | `assignment.schema.ts` | yes | 409 overlap → start date field; 422 → field |
| Contract | `contract.schema.ts` | yes | 409 overlap → start date; 422 cap → end date |
| Contract type | `contract-type.schema.ts` | no | 409 `name` → name field |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| Tabs | skeleton rows | "Belum ada penempatan." / "Belum ada kontrak." | inline retry |
| Worklist | skeleton table | "Tidak ada kontrak yang segera habis." | inline retry |
| Jenis Kontrak | skeleton table | "Belum ada jenis kontrak." | inline retry |
