# Settings — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/settings/`. Routes:
`apps/web/src/app/(application)/system-settings/` and `apps/web/src/app/(application)/master-data/`.
Company access dialog: `apps/web/src/features/rbac/`
(module `rbac`, `docs/modules/rbac/ui.md`). QA report (black box per AC): `docs/qa/<YYYY-MM-DD>-settings.md`.

This file comes first (`feature-design` step 3). `api.md` lists the endpoints that the `Elements`
tables name; `data.md` holds the fields they show. Every item is `implemented (`docs/plans/2026-12-22-settings.md`)`,
except a row that names another plan. The menu "Data Master" (BR38–BR40) is implemented (`docs/plans/2026-12-23-data-master-menu.md`).

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Settings shell `/system-settings` | Any Settings actor picks an area; daily to monthly | Tabs over child routes; each tab is its own screen | – | none | DS-F01, D3 |
| Parameters `/system-settings/parameters` | A viewer or maker finds one parameter in the catalog; weekly | List report | – (catalog is read-only, BR2) | none | DS-F02 |
| Parameter detail `/system-settings/parameters/$key` | A maker reads the versions and the history of one parameter, then adds a version; monthly | Object page (display) | Version form is a page | + Tambah Versi | DS-F03 |
| Version form `/system-settings/parameters/$key/versions/new` and `…/$versionId/edit` | A maker sets scope, value, start date, and reason, and reads the impact first; monthly | Object page (create and edit mode) | Page: 4 groups, and the value group grows with the JSON Schema of the entry (D4) | Simpan or Ajukan (footer) | DS-F04 (fails the one-group test) |
| Approvals `/system-settings/approvals` | A checker processes pending changes one by one; a maker follows its own | Worklist: status tabs with counts, no filter row | – | none | DS-F02 |
| Approval detail `/system-settings/approvals/$changeId` | A checker compares old and new values, reads the impact, then decides; per change | Object page (display) with a decision footer | – | Setujui / Tolak pair | DS-F03, DS-B03 |
| Workflows `/system-settings/workflows` | A maker finds the workflow of one process; rarely | List report | – (processes come from seeds, like the catalog) | none | DS-F02 |
| Workflow detail `/system-settings/workflows/$key` | A maker reads the versions and their steps; rarely | Object page (display) | Version form is a page | + Tambah Versi | DS-F03 |
| Workflow version form `/system-settings/workflows/$key/versions/new` | A maker writes ordered steps; rarely | Object page (create mode) | Page: line items (steps) | Ajukan (footer) | DS-F04 (line items) |
| Templates `/system-settings/templates` | A maker finds one template; rarely | List report | – (template keys come from seeds) | none | DS-F02 |
| Template detail `/system-settings/templates/$key` | A maker reads the versions, then adds one | Object page (display) | Side panel: 4 fields, one group | + Tambah Versi | DS-F04 |
| Master data `/master-data/$list` | A master data administrator keeps companies, locations, and reference list items; monthly | List report; the lists of one group are tabs, and each tab is its own route | Side panel: at most 6 fields, one group | + Tambah <Objek>, beside the title | DS-F02, DS-F04, DS-L06; implemented (`docs/plans/2026-12-23-data-master-menu.md`) |
| Company access dialog (Struktur Organisasi) | An account administrator sets the companies of one account; when staff join or move | Dialog with one multi-select field | Dialog by user decision D2; the editor opens from inside the Jabatan side panel, so a second side panel would stack | Simpan | D2; precedent `docs/modules/act-as/ui.md` → Dialog "Atur act-as" |

Recommendation: keep the route `/system-settings`, rename its sidebar entry to "Pengaturan" (D3), and
give each tab its own child route. The reason: `/settings` is already Struktur Organisasi, and a child
route per tab gives each tab its own permission guard, loader, and URL state (FD04).

### Delta: tab "Perapian Nama" (implemented, job `name-tidy-up`)

The shell gets a tab "Perapian Nama". Its route is `/system-settings/name-tidy` with the guard `settings:read` (user, 2026-12-24). The screen belongs to the job `name-tidy-up`: its floorplan, elements, states, and permission matrix are in `docs/modules/employee/ui.md` → Name tidy-up page. The page saves through the existing version route of Settings, so `api.md` and the contract do not change. Another job adds the tab "Jam Tenang" in parallel; the shared file is `apps/web/src/features/settings/settings-access.ts` (employee README, open item O5). Elements row of the shell:

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tab "Perapian Nama" | – | navigate to `/system-settings/name-tidy` | `settings:read` | AC169 |

### Delta: tab "Jam Tenang" (implemented, plan `docs/plans/2026-12-24-notification-quiet-hours.md`)

The shell gets a fifth tab, "Jam Tenang", after "Template". Its route is `/system-settings/quiet-hours`
with the guard `settings:read` (user, 2026-12-24). The screen belongs to module `notification`:
its floorplan, elements, states, and permission matrix are in `docs/modules/notification/ui.md` →
Quiet hours page. The tab count and the other tabs do not change. The page saves through the existing
version route of Settings, so `api.md` and the contract do not change. Elements row of the shell:

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tab "Jam Tenang" | – | navigate to `/system-settings/quiet-hours` | `settings:read` | AC101 |

## Screen flow

### Maker and viewer: parameters

Entry point: sidebar "Pengaturan" opens the first tab that the account may see (order Parameter,
Persetujuan, Workflow, Template).

```mermaid
flowchart LR
  sidebar(["Sidebar: Pengaturan"]) --> params["/system-settings/parameters"]
  params -->|"row"| detail["Parameter detail"]
  detail -->|"+ Tambah Versi"| form["Version form (new)"]
  detail -->|"row menu 'Koreksi' (future version)"| edit["Version form (edit)"]
  detail -->|"row menu 'Batalkan Versi'"| cancel{{"Cancel version dialog"}}
  form -->|"Simpan (not sensitive)"| detail
  form -->|"Ajukan (sensitive)"| change["Approval detail"]
  edit -->|"Simpan or Ajukan"| detail
  cancel -->|"Batalkan Versi or Ajukan Pembatalan"| detail
```

### Checker: approvals

Entry point: the notification of a new pending change (BR25), or the tab "Persetujuan".

```mermaid
flowchart LR
  notif(["Notification: perubahan menunggu"]) --> change["Approval detail"]
  tab(["Tab: Persetujuan"]) --> list["/system-settings/approvals"]
  list -->|"row"| change
  change -->|"Setujui"| approve{{"Approve dialog (password)"}}
  change -->|"Tolak"| reject{{"Reject dialog"}}
  approve -->|"Setujui"| list
  reject -->|"Tolak"| list
```

### Maker: workflows and templates

```mermaid
flowchart LR
  wtab(["Tab: Workflow"]) --> wlist["/system-settings/workflows"]
  wlist -->|"row"| wdetail["Workflow detail"]
  wdetail -->|"+ Tambah Versi"| wform["Workflow version form"]
  wform -->|"Ajukan"| change["Approval detail"]
  ttab(["Tab: Template"]) --> tlist["/system-settings/templates"]
  tlist -->|"row"| tdetail["Template detail"]
  tdetail -->|"+ Tambah Versi"| tpanel[["Template version panel"]]
  tpanel -->|"Ajukan"| change
```

### Master data administrator and account administrator

```mermaid
flowchart LR
  menu(["Sidebar: Data Master"]) --> g1["Perusahaan & Lokasi"]
  menu --> g2["Penempatan"]
  menu --> g3["Kontrak & Status"]
  g1 -->|"tab"| mlist["/master-data/$list"]
  g2 -->|"tab"| mlist
  g3 -->|"tab"| mlist
  g3 -->|"tab Jenis Kontrak"| ctype["/master-data/contract-types (module organization)"]
  mlist -->|"+ Tambah or row 'Ubah'"| mpanel[["Master data panel"]]
  mpanel -->|"Tambah or Simpan"| mlist
  mlist -->|"row 'Nonaktifkan', 'Hapus'"| mconfirm{{"Confirm dialog"}}
  org(["Sidebar: Struktur Organisasi"]) --> role[["Jabatan side panel"]]
  role -->|"account row 'Akses Perusahaan'"| access{{"Company access dialog"}}
  access -->|"Simpan"| role
```

## Screens

| Route | Purpose | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/system-settings` (`app/(application)/system-settings/route.tsx`) | Shell: title "Pengaturan" and the tabs; the index redirects to the first allowed tab | `settings:read` (BR40) | – | implemented (`docs/plans/2026-12-23-data-master-menu.md`): Data Master leaves the shell |
| `/system-settings/parameters` | Catalog list | `settings:read` | – | implemented |
| `/system-settings/parameters/$key` | Parameter detail: versions and change history | `settings:read` | Tambah Versi, Koreksi, Batalkan Versi (`settings:manage`) | implemented |
| `/system-settings/parameters/$key/versions/new` | Version form, create mode | `settings:manage` | Simpan or Ajukan (`settings:manage`) | implemented |
| `/system-settings/parameters/$key/versions/$versionId/edit` | Version form, correction of a future version | `settings:manage` | Simpan or Ajukan (`settings:manage`) | implemented |
| `/system-settings/approvals` | Pending changes and decided changes | `settings:read` | – | implemented |
| `/system-settings/approvals/$changeId` | Approval detail | `settings:read` | Setujui, Tolak (`settings:approve`) | implemented |
| `/system-settings/workflows` | Workflow list | `settings:read` | – | implemented |
| `/system-settings/workflows/$key` | Workflow detail: versions and steps | `settings:read` | Tambah Versi (`settings:manage`) | implemented |
| `/system-settings/workflows/$key/versions/new` | Workflow version form | `settings:manage` | Ajukan (`settings:manage`) | implemented |
| `/system-settings/templates` | Template list | `settings:read` | – | implemented |
| `/system-settings/templates/$key` | Template detail and the version panel | `settings:read` | Tambah Versi (`settings:manage` + `company:access:all`: a template is global, BR27) | implemented |
| `/master-data/$list` | One master data list with the tabs of its group (BR39) | `master-data:manage` | Tambah, Ubah, Nonaktifkan, Aktifkan, Hapus (`master-data:manage`; Tambah and Hapus of a company also need `company:access:all`) | implemented (`docs/plans/2026-12-23-data-master-menu.md`): new path, tabs instead of the select |
| `/master-data/contract-types` (module `organization`) | Jenis Kontrak, a tab of Kontrak & Status | `master-data:manage` | `docs/modules/organization/ui.md` | implemented (`docs/plans/2026-12-23-data-master-menu.md`) |
| `/settings` (module `rbac`, existing) | Jabatan side panel, account rows: Company access dialog | `system:account:assign` | Simpan (`system:account:assign`) | implemented |

`$list` takes one of `companies`, `locations`, `location-types`, `employee-types`, `work-arrangements`,
`assignment-types`, `status-change-reasons`. Every list except the first two is a reference list kind (BR30).

The sidebar entry "Pengaturan" shows with `settings:read`. The sidebar entry "Data Master" shows with
`master-data:manage`. Each tab shows only with its read permission. `<Can>`, the sidebar, and the route
guards are UX only; the API `RequirePerm` is the authority.

## Elements

### Shell `/system-settings`

Floorplan: page title with tabs; each tab is a child route.

```wireframe
Sidebar @sidebar | Pengaturan @primary
Parameter | Persetujuan (n) | Workflow | Template
Tab content @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tab "Parameter", "Workflow", "Template" | – | navigate to the child route | `settings:read` | AC1 |
| Tab "Persetujuan" with count | `total` of pending changes that wait for the actor | `GET /api/app/settings/changes?status=pending&assigned_to_me=true&page=1&take=1` | `settings:read` | AC31 |

### Sidebar entry "Data Master"

Place: group Administrasi, directly above Pengaturan. One branch level under the group label (DS-L06).

```wireframe
ADMINISTRASI @sidebar | Perusahaan & Lokasi | + Tambah Lokasi @primary
v Data Master @sidebar | Perusahaan | Tipe Lokasi | Lokasi
Perusahaan & Lokasi @sidebar | Cari kode atau nama | Status | Perusahaan
Penempatan @sidebar | Table @table
Kontrak & Status @sidebar | memuat lagi saat gulir @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Entry "Data Master" | – | opens and closes the three submenus | `master-data:manage` | AC52, AC53 |
| Submenu "Perusahaan & Lokasi" | – | navigate to `/master-data/companies` | `master-data:manage` | AC54, AC56 |
| Submenu "Penempatan" | – | navigate to `/master-data/assignment-types` | `master-data:manage` | AC52, AC59, AC60 |
| Submenu "Kontrak & Status" | – | navigate to `/master-data/contract-types` | `master-data:manage` | AC55 |

A submenu is active on every list of its group. "Cari menu" finds it by the name of each list (AC59).

### List `/system-settings/parameters`

Floorplan: list report, infinite. No primary action: the catalog is read-only (BR2).

```wireframe
Pengaturan › Parameter @primary
Cari kunci atau nama | Modul | Sensitif
Toolbar: n parameter | Muat Ulang @muted
Table: Kunci | Nama | Modul | Tipe | Satuan | Batas | Level Cakupan | Sensitif @table
memuat lagi saat gulir @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `key`, `name`, `owner_module`, `value_type`, `unit`, `limits` (min, max, allowed values), `scope_levels`, `sensitive` | `GET /api/app/settings/parameters?search&owner_module&sensitive&page&take`; row opens the detail | `settings:read` | AC1 |
| Search, Modul, Sensitif | – | filter → same endpoint | `settings:read` | AC1 |
| Toolbar count | `total` | – | `settings:read` | – |

### Detail `/system-settings/parameters/$key`

Floorplan: object page, display mode. Two sections with tabs: "Versi" and "Riwayat Perubahan".

```wireframe
‹ Parameter | test.max_items · Bilangan bulat · Sensitif @primary | + Tambah Versi @primary
Modul | Satuan | Batas | Level Cakupan
Versi | Riwayat Perubahan
Level | Target | Status | Cari target
Table: Cakupan | Nilai | Berlaku Mulai | Berlaku Sampai | Status | Diubah Oleh | ⋮ @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and key facts | `key`, `name`, `value_type`, `sensitive`, `owner_module`, `unit`, `limits`, `scope_levels` | `GET /api/app/settings/parameters/:key` | `settings:read` | AC1 |
| Versi table row | `scope.level`, `scope.target_name`, `value` (formatted by type and unit), `effective_from`, `effective_to` (empty = "Tanpa batas"), `status` (Terjadwal, Berlaku, Berakhir), `created_by.name`, `pending_change_id` (badge "Menunggu persetujuan") | `GET /api/app/settings/parameters/:key/versions?scope_level&scope_id&status&page&take` | `settings:read` | AC16, AC18, AC19, AC20 |
| Level, Target, Status filters | Level options from `scope_levels`, including "Karyawan" (a company-bound level); Target from the scope target search | filter → same endpoint; Target: `GET /api/app/settings/scope-targets?level&search&page&take` | `settings:read` | AC32 |
| + Tambah Versi | – | → Version form (new) | `settings:manage` | AC19 |
| Row menu "Koreksi" (status Terjadwal only, no pending change) | – | → Version form (edit) | `settings:manage` | AC17 |
| Row menu "Batalkan Versi" (status Terjadwal only, no pending change) | – | → Cancel version dialog | `settings:manage` | AC18 |
| Badge "Menunggu persetujuan" | `pending_change_id` | open → Approval detail | `settings:read` | AC20 |
| Riwayat Perubahan row | `action` (Buat, Koreksi, Batalkan), `scope`, `old_value`, `new_value`, `effective_from`, `effective_to`, `reason`, `maker.name`, `checker.name` (empty when not sensitive), `created_at`, `decided_at` | `GET /api/app/settings/history?target_type=parameter&target_key=:key&page&take` | `settings:read` | AC19, AC23 |

A row with status Berlaku or Berakhir has no row menu (BR11). A row at a scope that is not bound to one
company (global, division, position, employee type) shows its menu only when the account holds
`company:access:all` (`flow.md` → Scope write rule); the API refuses otherwise (AC33).

### Version form `/system-settings/parameters/$key/versions/new` and `…/$versionId/edit`

Floorplan: object page in create or edit mode. Title "Versi Baru — <key>" or "Koreksi Versi — <key>".

```wireframe
‹ test.max_items | Versi Baru @primary
Cakupan: Level | Target
Nilai: field per JSON Schema (satuan di samping)
Periode: Berlaku Mulai | Alasan
Dampak: n akun · versi yang diakhiri atau diganti @table
Batal @muted | Simpan or Ajukan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Level (select) | the entry's `scope_levels`; "Global", "Divisi", "Posisi", and "Tipe Karyawan" only with `company:access:all` (`flow.md` → Scope write rule); "Karyawan" is shown (a company-bound level, like "Perusahaan" and "Lokasi") | – | `settings:manage` | AC5, AC33, AC44 |
| Target (combobox, server search) | `id`, `name`, `company_name` of the scope targets in the actor's access list | `GET /api/app/settings/scope-targets?level&search&page&take` | `settings:read` | AC32 |
| Nilai (fields from the JSON Schema of the entry) | `value_schema`, `unit`; one control per type: number input, text input, switch, select for `enum`, a field group for an object | – | `settings:manage` | AC3, AC4 |
| Berlaku Mulai (date picker) | earliest allowed date `earliest_effective_from` (the latest local "today" over the active locations) | – | `settings:manage` | AC14, AC15 |
| Alasan (textarea, required) | – | – | `settings:manage` | AC26 |
| Dampak (read-only section) | `account_count` (division and position scopes), or `employee_count` (company, location, employee type scopes); `affected_versions[]` (`effective_from`, `effective_to`, `value`, `change`: Diakhiri or Diganti) | `GET /api/app/settings/parameters/:key/impact?scope_level&scope_id&effective_from&version_id` | `settings:manage` | AC39, AC40 |
| Simpan (entry not sensitive) | `scope_level`, `scope_id`, `value`, `effective_from`, `reason` | new: `POST /api/app/settings/parameters/:key/versions`; edit: `PUT /api/app/settings/parameters/:key/versions/:versionId`; body `idempotency_key` | `settings:manage` | AC16, AC19 |
| Ajukan (entry sensitive) | same body | same endpoints; the reply is a pending change, and the screen opens its Approval detail | `settings:manage` | AC20 |
| Batal | – | leave; "Buang perubahan?" when the form changed (DS-O05) | – | – |

The Dampak section loads when Level, Target, and Berlaku Mulai hold values, and again after each change
of these three. It is not a gate: Simpan stays enabled (DS-O04).

### Dialog "Batalkan versi"

Floorplan: `ConfirmDialog` with one required field. Title: "Batalkan versi mulai <tanggal>?". Body for an
entry that is not sensitive: "Versi sebelumnya berlaku lagi tanpa batas akhir." Body for a sensitive
entry: "Pembatalan menunggu persetujuan."

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Alasan (required) | – | – | `settings:manage` | AC26 |
| Batalkan Versi (not sensitive) or Ajukan Pembatalan (sensitive) | `reason` | `POST /api/app/settings/parameters/:key/versions/:versionId/cancel`; body `idempotency_key` | `settings:manage` | AC18 |
| Kembali | – | close | – | – |

### Worklist `/system-settings/approvals`

Floorplan: worklist, infinite. Tabs with counts; no filter row (DS-F02).

```wireframe
Pengaturan › Persetujuan @primary
Menunggu Saya (n) | Diajukan Saya (n) | Semua Menunggu (n) | Selesai
Table: Perubahan | Jenis | Cakupan | Berlaku Mulai | Pengaju | Langkah | Batas Waktu @table
memuat lagi saat gulir @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Tab "Menunggu Saya" | changes whose current step the actor may decide, made by another account | `GET /api/app/settings/changes?status=pending&assigned_to_me=true&page&take` | `settings:approve` | AC21, AC31 |
| Tab "Diajukan Saya" | the actor's own changes, every status | `GET /api/app/settings/changes?made_by_me=true&page&take` | `settings:manage` | AC20 |
| Tab "Semua Menunggu" | every pending change in the actor's access list | `GET /api/app/settings/changes?status=pending&page&take` | `settings:read` | AC32, AC46 |
| Tab "Selesai" | approved, rejected, and expired changes | `GET /api/app/settings/changes?status=decided&page&take` | `settings:read` | AC25 |
| Table row | `target_type` (Parameter, Workflow, Template), `target_key`, `target_name`, `action` (Buat, Koreksi, Batalkan), `scope`, `effective_from`, `maker.name`, `submitted_at`, `current_step` of `step_count`, `step_due_at`, `status` (Tab Selesai: Disetujui, Ditolak, Kedaluwarsa) | open → Approval detail | `settings:read` | AC28 |

Each tab shows only with its permission. The first visible tab is the default.

### Detail `/system-settings/approvals/$changeId`

Floorplan: object page, display mode, with the decision pair in the footer (DS-B03).

```wireframe
‹ Persetujuan | Perubahan test.rate · Menunggu (Langkah 1 dari 2) @primary
Jenis | Cakupan | Berlaku Mulai | Pengaju | Diajukan
Perubahan: Nilai Lama → Nilai Baru · Alasan
Dampak: n akun · versi yang diakhiri atau diganti @table
Langkah Persetujuan: Penyetuju | Status | Diputuskan Oleh | Batas Waktu @table
Tolak @danger | Setujui @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and key facts | `target_type`, `target_key`, `target_name`, `action`, `status`, `current_step`, `step_count`, `scope`, `effective_from`, `maker.name`, `submitted_at` | `GET /api/app/settings/changes/:changeId` | `settings:read` | AC20, AC32 |
| Perubahan | `old_value`, `new_value`, `reason`; a workflow change shows old and new steps; a template change shows old and new text as plain text | same endpoint | `settings:read` | AC23 |
| Dampak | `impact.account_count` or the Employee record note, `impact.affected_versions[]`, computed at submit | same endpoint | `settings:read` | AC39 |
| Langkah Persetujuan | per step of the workflow version used at submit: `approver_permission`, `status`, `decided_by.name`, `decided_at`, `due_at`, `note` | same endpoint | `settings:read` | AC28 |
| Setujui (status pending; actor may decide the current step; actor is not the maker) | – | → Approve dialog | `settings:approve` | AC21, AC23 |
| Tolak (same condition) | – | → Reject dialog | `settings:approve` | AC24 |
| Alert "Anda yang mengajukan perubahan ini" (actor is the maker, status pending) | – | – | `settings:read` | AC21 |
| Alert "Perubahan kedaluwarsa" (status expired) | `expired_at` | – | `settings:read` | AC25 |

The footer shows the decision pair only when `can_decide` of the reply is true. The API stays the
authority: a maker who sends approve gets 403 (AC21).

### Dialog "Setujui perubahan?"

Floorplan: decision dialog. Body: "<target_key> berlaku mulai <tanggal> untuk <cakupan>. Masukkan
password Anda untuk menyetujui."

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Password (required) | – | – | `settings:approve` | AC22 |
| Catatan (optional) | – | – | `settings:approve` | – |
| Setujui | `password`, `note` | `POST /api/app/settings/changes/:changeId/approve` | `settings:approve` | AC22, AC23, AC24, AC25 |
| Batal | – | close | – | – |

401 shows "Password salah. Masukkan password yang benar." at the field and keeps the dialog open
(AC22). 409 shows "Perubahan ini sudah diputuskan atau kedaluwarsa." as a toast, closes the dialog, and
reloads the detail (AC24, AC25). 429 shows "Terlalu banyak percobaan. Coba lagi nanti." at the field (AB9).

### Dialog "Tolak perubahan?"

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Catatan (optional) | – | – | `settings:approve` | – |
| Tolak | `note` | `POST /api/app/settings/changes/:changeId/reject` | `settings:approve` | AC24 |
| Batal | – | close | – | – |

### List `/system-settings/workflows`

Floorplan: list report, infinite. No primary action: processes come from seeds.

```wireframe
Pengaturan › Workflow @primary
Cari proses
Table: Proses | Nama | Versi Berlaku | Jumlah Langkah | Menunggu Persetujuan @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `key`, `name`, `current_version.effective_from`, `current_version.step_count`, `has_pending_change` | `GET /api/app/settings/workflows?search&page&take`; row opens the detail | `settings:read` | AC28 |

### Detail `/system-settings/workflows/$key`

Floorplan: object page, display mode. A version list, and the steps of the selected version.

```wireframe
‹ Workflow | settings.change_approval @primary | + Tambah Versi @primary
Versi: Berlaku Untuk | Berlaku Mulai | Berlaku Sampai | Status | Diubah Oleh @table
Langkah: Urutan | Penyetuju | Kondisi | Batas Waktu | Eskalasi Ke @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Versi row | `company` ("Semua perusahaan" or the company name), `effective_from`, `effective_to`, `status`, `created_by.name`, `pending_change_id` | `GET /api/app/settings/workflows/:key/versions?company_id&page&take`; only companies in scope and the all-companies versions | `settings:read` | AC28, AC47 |
| Langkah row (selected version) | `order`, `approver_permission`, `condition` (empty = "Selalu"), `time_limit_hours`, `escalation_permission` | `GET /api/app/settings/workflows/:key/versions/:versionId` | `settings:read` | AC28, AC29 |
| + Tambah Versi | – | → Workflow version form | `settings:manage` | AB5 |

### Workflow version form `/system-settings/workflows/$key/versions/new`

Floorplan: object page, create mode, with a line item table of steps.

```wireframe
‹ settings.change_approval | Versi Baru @primary
Berlaku Untuk | Berlaku Mulai | Alasan
Langkah: Urutan | Penyetuju | Kondisi | Batas Waktu (jam) | Eskalasi Ke | Keluarkan @table
+ Tambah Langkah @muted
Batal @muted | Ajukan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Penyetuju, Eskalasi Ke (select) | permission keys the process allows as approvers | `GET /api/app/settings/workflows/:key` (`approver_permissions`, `conditions`) | `settings:read` | AC28 |
| Kondisi (select, optional) | the conditions the process registers | same endpoint | `settings:read` | AC28 |
| Berlaku Untuk (select) | "Semua perusahaan" (only with `company:access:all`) or one company in scope | `GET /api/app/settings/lookups/companies` | `settings:manage` | AC48 |
| Berlaku Mulai, Alasan | `earliest_effective_from` | – | `settings:manage` | AC14, AC26 |
| + Tambah Langkah, Keluarkan, order arrows | – | change the unsaved step list | `settings:manage` | – |
| Ajukan | `company_id` (null = all companies), `effective_from`, `reason`, `steps[]` | `POST /api/app/settings/workflows/:key/versions`; body `idempotency_key`; the reply is a pending change | `settings:manage` | AB5 |

### List `/system-settings/templates`

Floorplan: list report, infinite. No primary action: template keys come from seeds.

```wireframe
Pengaturan › Template @primary
Cari template | Jenis
Table: Kunci | Nama | Jenis | Versi Berlaku | Menunggu Persetujuan @table
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `key`, `name`, `kind` (Notifikasi), `current_version.effective_from`, `has_pending_change` | `GET /api/app/settings/templates?search&kind&page&take`; row opens the detail | `settings:read` | AC30 |
| Search, Jenis | – | filter → same endpoint | `settings:read` | AC30 |

### Detail `/system-settings/templates/$key` and the template version panel

Floorplan: object page, display mode; the version form is a side panel.

```wireframe
‹ Template | settings.change_submitted · Notifikasi @primary | + Tambah Versi @primary
Versi: Berlaku Mulai | Berlaku Sampai | Status | Judul | Diubah Oleh @table
Isi versi terpilih (teks biasa)
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Versi row | `effective_from`, `effective_to`, `status`, `title`, `body`, `created_by.name`, `pending_change_id` | `GET /api/app/settings/templates/:key/versions?page&take` | `settings:read` | AC30 |
| Panel fields: Judul, Isi, Berlaku Mulai, Alasan | `allowed_placeholders` shown under Isi as read-only help | `GET /api/app/settings/templates/:key` | `settings:manage` + `company:access:all` | AC30 |
| Panel "Ajukan" | `title`, `body`, `effective_from`, `reason` | `POST /api/app/settings/templates/:key/versions`; body `idempotency_key`; the reply is a pending change | `settings:manage` + `company:access:all` | AC30 |

The screen renders the title and the body as plain text, never as HTML (AB10).

### List `/master-data/$list`

Floorplan: list report, infinite. The title is the group name, also in the topbar and the browser title. The tabs switch `$list` and keep no filter of the
previous list. The primary action names the object, because "Tambah" beside the title "Penempatan" would read as
"add an assignment" (DS-F02, DS-W01).

```wireframe
Perusahaan & Lokasi | + Tambah Lokasi @primary
Perusahaan | Tipe Lokasi | Lokasi
Cari kode atau nama | Status | Perusahaan (Lokasi only)
Table: Kode | Nama | (Perusahaan | Tipe Lokasi | Zona Waktu) | Status | ⋮ @table
memuat lagi saat gulir @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row, companies | `code`, `legal_name`, `active` | `GET /api/app/settings/companies?search&active&page&take` | `master-data:manage` | AC32, AC34 |
| Table row, locations | `code`, `name`, `company.name`, `location_type.name`, `time_zone`, `active` | `GET /api/app/settings/locations?search&company_id&active&page&take` | `master-data:manage` | AC35, AC45 |
| Table row, reference list | `code`, `name`, `sort_order`, `active` | `GET /api/app/settings/reference-lists/:kind/items?search&active&page&take` | `master-data:manage` | AC36 |
| Tabs of the group | list names (BR39) | navigate to `/master-data/<list>` | `master-data:manage` | AC54, AC55, AC56, AC60, AC61 |
| + Tambah <Objek> | – | → Master data panel (create) | `master-data:manage`; on `companies` also `company:access:all` | AC33 |
| Row menu "Ubah" | – | → Master data panel (edit) | `master-data:manage` | – |
| Row menu "Nonaktifkan" / "Aktifkan" | – | `PATCH` on the item with `active` | `master-data:manage` | AC37 |
| Row menu "Hapus" (bottom, separated) | – | `ConfirmDialog` "Hapus <objek> <kode>?" → `DELETE` on the item | `master-data:manage`; on `companies` also `company:access:all` | AC37 |

### Master data panel (side panel)

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Company fields | `code`, `legal_name` | create `POST /api/app/settings/companies`; edit `PATCH /api/app/settings/companies/:id` | `master-data:manage` + `company:access:all` to create | AC33, AC34 |
| Location fields | `company_id` (combobox), `code`, `name`, `location_type_id` (select), `time_zone` (combobox of IANA zones, Indonesian zones first) | `POST /api/app/settings/locations`; `PATCH /api/app/settings/locations/:id`; company options from `GET /api/app/settings/lookups/companies`; type options from `GET /api/app/settings/lookups/reference-lists/location_type` | `master-data:manage` | AC35 |
| Reference list item fields | `code`, `name`, `sort_order` | `POST /api/app/settings/reference-lists/:kind/items`; `PATCH /api/app/settings/reference-lists/:kind/items/:id` | `master-data:manage` | AC36 |
| Tambah (create) or Simpan (edit) | the fields above; body `idempotency_key` on create | as above | `master-data:manage` | AC36 |

409 on a duplicate code shows "Kode sudah dipakai. Gunakan kode lain." at the Kode field (AC36). 409 on
"Hapus" of an item in use shows the toast "<Objek> masih dipakai. Nonaktifkan saja." (AC37).

### Company access dialog (Struktur Organisasi, module `rbac`)

Floorplan: dialog with one field (D2). It opens from the row menu "Akses Perusahaan" of an account in
the Akun section of the Jabatan side panel (`features/rbac/role/components/role-account-section.tsx`).

```wireframe
Akses Perusahaan — <nama> @primary
Perusahaan (pilih beberapa) @table
Info: Jabatan ini punya akses semua perusahaan
Batal @muted | Simpan @primary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Account row badge | `company_access`: "Semua perusahaan", "<n> perusahaan", or "Belum ada perusahaan" | `GET /api/app/rbac/accounts?role_id&page&take` (adds `company_access`) | `system:account:assign` | AC38 |
| Perusahaan (multi-select) | every active company: `id`, `code`, `legal_name`; current `company_ids` | `GET /api/app/rbac/accounts/:id/companies` | `system:account:assign` | AC38 |
| Info "Jabatan ini punya akses semua perusahaan" | `has_all_companies` (the Jabatan holds `company:access:all`); the list stays editable and applies when the key is removed | same endpoint | `system:account:assign` | AC34 |
| Simpan | `company_ids` | `PUT /api/app/rbac/accounts/:id/companies` | `system:account:assign` | AC38 |

The company list of this dialog shows every company, because an account administrator assigns access
across companies (ADR 0035 decision 2). The change applies on the next request of the account.

## Permission matrix

Actors from `README.md` → Actors and permissions. "Maker" holds `settings:read` and `settings:manage`;
"Checker" holds `settings:read` and `settings:approve`; "Group" adds `company:access:all` to its other
keys. A system position passes every check; it is not listed.

| Action (permission) | Viewer | Maker | Checker | Master data admin | Group maker | Account admin | Other account |
|---|---|---|---|---|---|---|---|
| Open Parameter, Workflow, Template tabs (`settings:read`) | allow | allow | allow | deny | allow | deny | deny |
| Read values of own companies (`settings:read`) | allow | allow | allow | deny | allow | deny | deny |
| Read values of other companies | deny | deny | deny | deny | allow | deny | deny |
| Add, correct, cancel a version at a company or location scope of own companies (`settings:manage`) | deny | allow | deny | deny | allow | deny | deny |
| Add, correct, cancel a global, division, position, or employee type version (`settings:manage` + `company:access:all`) | deny | deny | deny | deny | allow | deny | deny |
| Submit a workflow version for a company in own scope (`settings:manage`) | deny | allow | deny | deny | allow | deny | deny |
| Submit a template version (`settings:manage` + `company:access:all`: a template is global, BR27) | deny | deny | deny | deny | allow | deny | deny |
| Submit an all-companies workflow version (`settings:manage` + `company:access:all`) | deny | deny | deny | deny | allow | deny | deny |
| Any Settings write that starts or decides an approval during act-as | deny | deny | deny | deny | deny | deny | deny |
| Open Persetujuan, tabs "Semua Menunggu" and "Selesai" (`settings:read`) | allow | allow | allow | deny | allow | deny | deny |
| Tab "Diajukan Saya" (`settings:manage`) | deny | allow | deny | deny | allow | deny | deny |
| Tab "Menunggu Saya" (`settings:approve`) | deny | deny | allow | deny | deny | deny | deny |
| Approve or reject another account's change (`settings:approve`) | deny | deny | allow | deny | deny | deny | deny |
| Approve or reject own change | deny | deny | deny | deny | deny | deny | deny |
| Open Data Master; add, edit, deactivate, delete locations and list items of own companies (`master-data:manage`) | deny | deny | deny | allow | deny | deny | deny |
| Edit, deactivate, or activate a company in own scope (`master-data:manage`) | deny | deny | deny | allow | deny | deny | deny |
| Add or delete a company (`master-data:manage` + `company:access:all`) | deny | deny | deny | deny | deny | deny | deny |
| Set the company access list of an account (`system:account:assign`) | deny | deny | deny | deny | deny | allow | deny |
| Read companies, locations, and reference list items through lookups (no key: an active session only, ADR 0036 decision 8) | allow | allow | allow | allow | allow | allow | allow |

"Add or delete a company" is `deny` for every listed actor because none of them holds both keys. An account with
`master-data:manage` and `company:access:all` gets `allow` (BR27, AC33).

## List loading mode (user decision, FD04)

Every Settings list is infinite (Q18). Page size 50 follows the notification list
(`docs/modules/notification/ui.md`); the list window cap is `MAX_LIST_WINDOW`.

| Screen | Mode | Page size | `maxPages` (modes 2, 3) | `staleTime` | Decided |
|---|---|---|---|---|---|
| Parameters | infinite | 50 | default of `nextListPage` (`MAX_LIST_WINDOW`) | 30 s | 2026-12-22, user (Q18) |
| Parameter detail: Versi, Riwayat Perubahan | infinite | 50 | default of `nextListPage` | 30 s | 2026-12-22, user (Q18) |
| Approvals, each tab | infinite | 50 | default of `nextListPage` | 30 s; the tab count polls every 60 s | 2026-12-22, user (Q18) |
| Workflows, workflow versions | infinite | 50 | default of `nextListPage` | 30 s | 2026-12-22, user (Q18) |
| Templates, template versions | infinite | 50 | default of `nextListPage` | 30 s | 2026-12-22, user (Q18) |
| Master data, each `$list` | infinite | 50 | default of `nextListPage` | 30 s | 2026-12-22, user (Q18) |
| Scope target and lookup comboboxes | infinite, server search | 20 | default of `nextListPage` | 30 s | 2026-12-22, user (Q18) |

## List state in the URL (FD04)

Modes 2 and 3 strip `page` and `take` from the URL (`frontend-route/references/list-modes.md`).

| Screen | URL param | Control | Default |
|---|---|---|---|
| Parameters | `search`, `owner_module`, `sensitive` | search input, text input (no module list endpoint), select | empty, all, all |
| Parameter detail | `section` (`versions`, `history`), `scope_level`, `scope_id`, `status` | section tabs, selects, combobox | `versions`, all, all, all |
| Approvals | `tab` (`mine`, `submitted`, `pending`, `decided`) | tabs | the first visible tab |
| Workflows | `search` | search input | empty |
| Templates | `search`, `kind` | search input, select | empty, all |
| Master data | `search`, `active` (and `company_id` on `locations`) | search input, select | empty, `true` |

## Forms

| Form | Fields (from `packages/shared/src/settings/`) | Server errors mapped | Status |
|---|---|---|---|
| Version form | `scope_level`, `scope_id`, `value`, `effective_from`, `reason` | 422 → fields (`value`, `effective_from`, `scope_level`, `reason`); 403 scope not bound to one company → `scope_level`; 404 → toast "Target tidak ditemukan atau di luar akses Anda."; 409 → toast and reload | implemented (`docs/plans/2026-12-22-settings.md`) |
| Cancel version | `reason` | 422 → field; 409 → toast and reload | implemented (`docs/plans/2026-12-22-settings.md`) |
| Approve | `password`, `note` | 401 → `password`; 429 → `password`; 409 → toast, close, reload | implemented (`docs/plans/2026-12-22-settings.md`) |
| Reject | `note` (optional) | 409 → toast, close, reload | implemented (`docs/plans/2026-12-22-settings.md`) |
| Workflow version | `company_id`, `effective_from`, `reason`, `steps[]` (`approver_permission`, `condition`, `time_limit_hours`, `escalation_permission`) | 422 → fields, per step row | implemented (`docs/plans/2026-12-22-settings.md`) |
| Template version | `title`, `body`, `effective_from`, `reason` | 422 unknown placeholder → `body` | implemented (`docs/plans/2026-12-22-settings.md`) |
| Company | `code`, `legal_name` | 409 → `code`; 403 → toast | implemented (`docs/plans/2026-12-22-settings.md`) |
| Location | `company_id`, `code`, `name`, `location_type_id`, `time_zone` | 409 → `code`; 422 → fields | implemented (`docs/plans/2026-12-22-settings.md`) |
| Reference list item | `code`, `name`, `sort_order` | 409 → `code`; 422 → fields | implemented (`docs/plans/2026-12-22-settings.md`) |
| Company access | `company_ids` | 422 → field; 404 → toast | implemented (`docs/plans/2026-12-22-settings.md`) |

The value field of the version form comes from the JSON Schema of the entry (D4). The browser checks
only types and required fields for a fast answer; the server validates the full schema (BR3). A save
whose answer was lost follows DS-M07 with "Kirim Ulang" and the same `idempotency_key` (AB7).

## States

| Screen | Loading | Empty | Error | No permission |
|---|---|---|---|---|
| Parameters | table skeleton | "Belum ada parameter" + "Parameter ditambahkan oleh modul fitur." (no action); with a filter: "Parameter tidak ditemukan" + reset | "Parameter gagal dimuat." + "Coba Lagi" | route guard |
| Parameter detail, Versi | table skeleton | "Belum ada versi" + "Tambahkan versi pertama untuk parameter ini." + "+ Tambah Versi" when `settings:manage` | section `Alert` + "Coba Lagi" | route guard |
| Parameter detail, Riwayat | table skeleton | "Belum ada riwayat perubahan" | section `Alert` + "Coba Lagi" | route guard |
| Version form, Dampak | section skeleton | "Isi Level, Target, dan Berlaku Mulai untuk melihat dampak." | "Dampak gagal dimuat. Perubahan tetap bisa disimpan." | route guard |
| Approvals, Menunggu Saya | table skeleton | "Tidak ada perubahan yang menunggu Anda" | "Persetujuan gagal dimuat." + "Coba Lagi" | tab hidden |
| Approvals, other tabs | table skeleton | "Belum ada perubahan" | same | tab hidden |
| Workflows | table skeleton | "Belum ada workflow" + "Workflow ditambahkan oleh modul fitur."; with a search: "Workflow tidak ditemukan" + reset | "Workflow gagal dimuat." + "Coba Lagi" | route guard |
| Templates | table skeleton | "Belum ada template" + "Template ditambahkan oleh modul fitur."; with a search or Jenis: "Template tidak ditemukan" + reset | "Template gagal dimuat." + "Coba Lagi" | route guard |
| Master data | table skeleton | "Belum ada <objek>" + "+ Tambah" when allowed; with a filter: "<Objek> tidak ditemukan" + reset | "… gagal dimuat." + "Coba Lagi" | route guard |
| Company access dialog | field skeleton | "Belum ada perusahaan. Tambahkan perusahaan di Data Master › Perusahaan & Lokasi." | "Akses perusahaan gagal dimuat." + "Coba Lagi" | row menu hidden; a 403 on open or save closes the dialog with the toast "Anda tidak punya akses untuk mengatur akses perusahaan." |

Success toasts (DS-W03): "Versi dijadwalkan", "Versi dikoreksi", "Versi dibatalkan", "Perubahan diajukan",
"Perubahan disetujui", "Perubahan ditolak", "<Objek> ditambahkan", "<Objek> disimpan", "<Objek> diaktifkan", "<Objek>
dinonaktifkan", "<Objek> dihapus", "Akses perusahaan disimpan".

## Import (Data Master) — planned

Status: `planned` ([plan](../../plans/2026-12-23-master-data-import.md)). Rules: `README.md` BR41–BR59. The same page serves the lists of `organization` (Jenis Kontrak, [`ui.md`](../organization/ui.md) → Import) and, with another route, the lists of `rbac` ([`ui.md`](../rbac/ui.md) → Import). The shared parts come from `apps/web/src/components/import/` (platform: `ImportWizard`, `TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`; need N7 of `flow.md`).

### Screen design decisions

The page body `ImportWizard`, its parts (`TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`, `ImportSteps`), and the step logic (`deriveImportStep`) come from the platform (`apps/web/src/components/import/`; docs: [`import-platform`](../import-platform/README.md)). The module supplies the config, the hooks, and the slots of `ImportWizard`.

| Decision | Choice | Reason |
|---|---|---|
| Page or dialog | A page: `/master-data/import/$list` | The review needs the width for the summary, the sample rows, and the issue table (DS-F). The user can change this at the start bundle |
| Where the entry sits | A secondary button "Impor CSV" in the title row of each tab, left of the primary "+ Tambah <Objek>" | One primary action per screen (DS-F02). The button opens the page of the open tab |
| Floorplan | A wizard of four steps on one page, with `ImportSteps`: 1. Unggah → 2. Pratinjau → 3. Jalankan → 4. Hasil | One import has one flow; the step names show where the user is |
| Review before execute | The Pratinjau step is the review. Nothing is written before the user presses "Jalankan Impor" and confirms | Decision 2026-12-23; BR59 |
| Primary action per step | Unggah: "Unggah Berkas". Pratinjau: "Jalankan Impor". Jalankan: none. Hasil: "Impor Berkas Baru". At most one primary button per step (DS-B) | Platform `ui.md` |
| Confirm | `ConfirmDialog` after "Jalankan Impor" (the shared wizard text, one wording for every import): "Impor {valid} baris valid? {invalid} baris tidak valid tidak akan diimpor." Buttons "Impor" and "Batal". With 0 valid rows the primary button is disabled and the review says "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang." | BR59 |
| Template | `TemplateDownloadButton` "Unduh Templat CSV" next to the file chooser | User requirement |
| Mode choice | A radio group in the Pratinjau step: "Lewati data yang sudah ada" (default), "Perbarui data yang sudah ada". Divisi and Posisi show no radio | BR45 |
| Loader | `ImportProgress`: a progress bar with `aria-live`, the label "Impor sedang berjalan.", the line "Diproses 480 dari 1.000 baris.", and the percent ("40%"), as the platform shows them; the page can reload | User requirement; BR42 |
| Reload during the run | `import` (the `import_id`) is a URL search param after execute; a reload resumes the polling | A run must survive a reload |
| Result | Counts "dibuat", "diperbarui", "dilewati", "ditolak", and "gagal" when above 0; the table of the issues of the failed rows (`ImportRowErrors`) | BR51 |
| Message channel | The review and the result stay inline (alerts and tables). A toast only for "Impor dimulai" (DS-M) | `docs/DESIGN.md` message channel |
| List mode | The issue table is paged in the browser, 20 rows per page, with a count line ("Menampilkan 200 dari 450 masalah"). The data is already loaded (at most 200 issues); no server paging | User decision 2026-12-23 (HR screens are paged); AC85 |

### Screen flow

```mermaid
flowchart LR
    L["/master-data/$list (tab)"] -->|"Impor CSV"| U["Step 1 Unggah"]
    U -->|"Unduh Templat CSV"| T[CSV file]
    U -->|"Unggah Berkas"| P["Step 2 Pratinjau (review)"]
    P -->|"Unggah Ulang"| U
    P -->|"Jalankan Impor + confirm"| R["Step 3 Jalankan (loader)"]
    R -->|"completed or failed"| D["Step 4 Hasil"]
    D -->|"Impor Berkas Baru"| U
    D -->|"Kembali"| L
```

Entry point: the master data administrator, from any tab of Data Master. The tab `Perusahaan` shows the button only with `company:access:all` too (BR53).

### Import page `/master-data/import/$list`

Floorplan: wizard page. Title "Impor <Objek>" (for example "Impor Lokasi"), a back button "Kembali" (the platform text; it goes to the list of the object), the four steps of `ImportSteps`.

```wireframe
Impor Lokasi | Kembali @secondary
Unggah > Pratinjau > Jalankan > Hasil
Impor Perusahaan dan Tipe Lokasi lebih dulu. @muted
Unduh Templat CSV @secondary
Upload: Pilih berkas CSV atau seret ke sini (batas ukuran dan jumlah baris dari server)
Kolom wajib: company_code, code, name, location_type_code, time_zone @muted
Unggah Berkas @primary
```

```wireframe
Impor Lokasi | Jalankan Impor @primary
Unggah > [Pratinjau] > Jalankan > Hasil
Baris: 120 | Valid: 112 | Tidak valid: 8
Peringatan: 3 @muted
Baris valid: 90 dibuat, 15 diperbarui, 7 dilewati (menurut mode) @muted
( ) Lewati data yang sudah ada   (x) Perbarui data yang sudah ada
Sampel baris valid (10) @table
Masalah baris: Baris | Kolom | Pesan | Tingkat @table
45 masalah | Sebelumnya | Halaman 1 dari 3 | Berikutnya @muted
Unggah Ulang @secondary
```

```wireframe
Impor Lokasi
Unggah > Pratinjau > [Jalankan] > Hasil
Impor sedang berjalan.
Diproses 480 dari 1.000 baris. @muted
Progress bar 40% @primary
```

```wireframe
Impor Lokasi | Impor Berkas Baru @primary
Unggah > Pratinjau > Jalankan > [Hasil]
Impor selesai. Dibuat 90 | Diubah 15 | Dilewati 7 | Gagal 0
Baris ditolak dan tidak diimpor: 8 @muted
Masalah baris dari hasil: Baris | Kolom | Pesan | Tingkat @table
Kembali @secondary
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Button "Impor CSV" (on each tab) | – | navigate to `/master-data/import/<list>` | `master-data:manage` (companies also `company:access:all`) | AC62 |
| Hint per list | text per list ("Impor Perusahaan dan Tipe Lokasi lebih dulu." on Lokasi) | – | – | – |
| `TemplateDownloadButton` | file name `template-impor-<list>.csv` | `GET /api/app/settings/master-data/import/{list}/template` (BFF download route) | same | AC63 |
| `CsvUploadPanel` | file name, size; limits | `POST /api/app/settings/master-data/import/{list}/preview` (BFF file route) | same | AC64, AC76 |
| Review summary | `total_rows`, `valid_rows`, `error_rows`, `warning_rows`, `actions` | from the preview reply | same | AC73, AC85 |
| Mode radio | `skip` or `update` | – (sent at execute) | same | AC65, AC66 |
| Sample rows | `headers`, `sample_rows` (at most 10) | from the preview reply | same | AC73 |
| `ImportRowErrors` (review) | `row_number`, `column`, `code` as an Indonesian message, `severity` ("Kesalahan", "Peringatan"); paged 20 per page; count line | from the preview reply; the page switch is local | same | AC70, AC71, AC85 |
| Button "Jalankan Impor" and its confirm | counts `valid_rows` and `error_rows` in the text | `POST /api/app/settings/master-data/import/{list}/execute` | same | AC74, AC83 |
| `ImportProgress` | `state`, `progress`, `total_rows` | `GET /api/app/settings/master-data/import/{list}/status/{import_id}` every 1 s until `completed` or `failed` | same | AC78 |
| Result counts and `ImportRowErrors` | `created`, `updated`, `skipped`, `failed`, `rejected`; `result.issues` | from the status reply | same | AC72, AC73, AC79 |
| Notice for `assignment-types` | text of BR58 | – | – | AC79 |
| Buttons "Unggah Ulang", "Impor Berkas Baru", "Kembali" | – | navigate or reset the wizard | – | – |

States: Unggah "Belum ada berkas."; uploading shows "Memproses…" on the button; an upload error (400, 413) shows an inline alert with the message and keeps the Unggah step; a 409 on execute shows "Impor ini sudah dijalankan."; a `failed` run shows the fixed reason (from `failed_code`) and says "Sebagian baris mungkin sudah tersimpan." (the shared wizard text; the result is empty, so no counts show); an execute error 500 keeps the Pratinjau step and the button works again (AC86); an expired review (400) shows "Pratinjau kedaluwarsa. Unggah berkas lagi." A status error shows `RetryAlert` ("Status impor tidak dapat dimuat…") and polling stops on 401, 403, and 429.

Texts are Indonesian (DS-W); the exact wording follows `docs/DESIGN.md` → Screen Patterns (DS-W) at build time.

Permission matrix (rows added to the Data Master matrix). It covers the pages `/master-data/import/$list` and `/master-data/import/contract-types` and the settings and organization API routes. The division and position import (`/settings/import/$target`, module `rbac`) has its own matrix with the keys `system:division:manage` and `system:position:manage`: [`rbac/ui.md`](../rbac/ui.md) → Import.

| Action (permission) | Master data admin | Master data admin without `company:access:all` | Settings maker or checker | Other account |
|---|---|---|---|---|
| Open the import page, download the template, upload, execute, read the status of a settings list or contract types except companies (`master-data:manage`) | allow | allow | deny | deny |
| The same for companies: the page, and each of the four API routes (`master-data:manage` and `company:access:all`, checked by the route guard and by a service check as the manual create, AC88) | allow | deny | deny | deny |

`<Can>` and the route guard hide the button and refuse the page; `RequirePerm` in the API is the authority.
