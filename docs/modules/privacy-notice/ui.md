# Privacy notice — UI

Design rules: `docs/DESIGN.md`. Feature code: `apps/web/src/features/privacy-notice/`. Routes: `apps/web/src/app/(application)/privacy-notice/` (backoffice) and the employee page `Pemberitahuan Privasi` in the employee shell route group of the schedule pipeline (URL `/me/privacy-notice`; the shell pipeline fixes the group name and the URL prefix).
Every item is `planned`. Rules: [README](README.md). Endpoints: [api.md](api.md). Fields: [data.md](data.md).
The HR and reviewer screens are in the backoffice shell. The employee page `Pemberitahuan Privasi` is in the employee shell and is mobile only (user decision 2026-12-23): one column, no desktop layout, designed for phones. The schedule pipeline owns the employee shell (ADR 0037 amendment, layout, landing rule, web app manifest). **FE dependency:** the frontend task of the employee page depends on the employee shell being on `staging`; the plan states it. The API does not change. QA report: `docs/qa/<YYYY-MM-DD>-privacy-notice.md`.

## Screen design decisions

| Screen | Task (who, what, how often) | Floorplan | Create or edit | Primary action | Rule |
|---|---|---|---|---|---|
| Pemberitahuan Privasi `/privacy-notice` | HR and reviewers find a version and its status; weekly | List report, paged, page size 20 (user, design round 1) with tabs Semua and Menunggu Saya | – | + Buat Versi | DS-F02 |
| Versi baru `/privacy-notice/new` | HR writes a new draft; a few times a year | Object page, create mode | Page: title, long body, audience; too large for a panel | Simpan (footer) | DS-F03, DS-F04 |
| Detail versi `/privacy-notice/$id` | HR edits a draft and submits it; a reviewer reads and decides; anyone reads the history and the acknowledgement count | Object page. Draft: edit mode. Other statuses: display with a decision footer | Page | Ajukan (draft); Setujui (reviewer) | DS-F03, DS-B03 |
| Pemberitahuan Privasi `/me/privacy-notice` (employee shell, mobile only) | An employee reads the required version on a phone and acknowledges it; once per material version | Single-column page, display, one action; the primary button sits in a sticky bottom bar; no table, no side panel | – | Saya Sudah Membaca dan Memahami | DS-F03 (mobile) |
| Shell banner | An employee who must acknowledge sees a banner in the shell | `Alert` that floats over the top of the page, with a link and `Tutup` [changed 2026-12-25] | – | – | DS-M01 |
| Change categories (Data Master) | A master data administrator keeps the list `privacy_change_category`; rarely | The existing master-data list with a new `$list` value (Settings delta) | The existing side panel | + Tambah | DS-F02 |

Recommendations and reasons:

| Decision | Choice | Reason |
|---|---|---|
| Version number on a draft | The page shows "Draf" until the first submit | BR1: the number is assigned at the first submit, so a deleted draft leaves no gap |
| Delete | Only a draft that was never submitted, from the header menu "Hapus Draf" with a confirm dialog | A draft that was submitted and rejected stays, because its history is evidence (BR22) |
| Acknowledge | One button after the full text, with a confirm-free action | A single clear action; the server records the version and the hash (BR13) |
| Publishing | The last approval publishes; no separate publish button | BR7: one atomic step |
| Review decision | A pair Setujui and Tolak in the footer; Tolak opens a dialog with a required reason | DS-B03 and BR4 |
| Name of the module in the UI (2026-12-23, orchestrator decision) | "Pemberitahuan Privasi" for the sidebar item, the list title, the permission group, and all UI text. The word "Aviso" is not used | "Aviso" is not Indonesian; the UI uses plain business words (DS-W). The sidebar item sits in the group "Privasi" |
| Tab "Menunggu Saya" | Shown only to a holder of `privacy-notice:review:security`, `privacy-notice:review:legal`, or `privacy-notice:approve`. A `scope=waiting_me` URL without such a key shows "Semua" and requests `all` | Elements row "Tab Menunggu Saya"; the tab is the worklist of a reviewer |

## Screen flow

```mermaid
flowchart LR
  side(["Sidebar: Pemberitahuan Privasi"]) --> list["/privacy-notice"]
  list -->|"+ Buat Versi"| form["/privacy-notice/new"]
  list -->|"row"| detail["/privacy-notice/$id"]
  form -->|"Simpan"| detail
  detail -->|"Ajukan"| submit{{"Submit dialog"}}
  detail -->|"Setujui"| approve{{"Approve dialog"}}
  detail -->|"Tolak"| reject{{"Reject dialog"}}
  banner(["Shell banner"]) --> me["/me/privacy-notice"]
  push(["Notification"]) --> me
  me -->|"Acknowledge"| done["Success state"]
```

Entry points. HR: the sidebar item "Pemberitahuan Privasi" (group "Privasi"). A reviewer: the notification of a version in review opens `/privacy-notice/$id`. An employee: the publish notification or the banner of the employee shell opens `/me/privacy-notice`. Navigation entry: the item "Pemberitahuan Privasi" in the bottom navigation or the menu of the employee shell (the shell pipeline owns the navigation; the employee pages are Jadwal Saya, Pengumuman Saya, Pemberitahuan Privasi, and Profil Saya).

## Screens

| Route | Screen | Read permission | Actions (permission) | Status |
|---|---|---|---|---|
| `/privacy-notice` | Version list | `privacy-notice:read` | + Buat Versi (`privacy-notice:manage`) | planned |
| `/privacy-notice/new` | New version | `privacy-notice:manage` | Simpan (`privacy-notice:manage`) | planned |
| `/privacy-notice/$id` | Version detail | `privacy-notice:read` | Ubah, Ajukan, Hapus Draf (`privacy-notice:manage`); Setujui, Tolak (the step key) | planned |
| `/me/privacy-notice` | Employee acknowledgement | active account; no key | Acknowledge (own employee only) | planned |

## Elements

### List `/privacy-notice`

Floorplan: list report, paged. Tabs: "Semua" and "Menunggu Saya" (with a count).

```wireframe
Sidebar @sidebar | Pemberitahuan Privasi | + Buat Versi @primary
Tab: Semua | Menunggu Saya (1)
Cari judul | Status | Perusahaan
Table: Versi | Judul | Status | Material | Perusahaan | Langkah | Dipublikasikan | Pengakuan @table
< 1 2 3 > @muted
```

| Element | Data shown (names) | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Table row | `version_no` (or "Draf"), `title`, `status`, `material`, `companies[]`, `current_step`, `published_at`, `ack_count` and `audience_count` for a published version | open → `/privacy-notice/$id`; `GET /api/app/privacy-notice/versions?scope&search&status&company_id&page&take` | `privacy-notice:read` | AC1, AC2 |
| Tab "Menunggu Saya" | `counts.waiting_me` | `scope=waiting_me` | the holder of a review key | AC4 |
| + Buat Versi | – | → `/privacy-notice/new` | `privacy-notice:manage` | AC1 |

### Page `/privacy-notice/new` and draft edit

Floorplan: object page, edit mode. Footer: Simpan (secondary on a draft that can be submitted), Ajukan (primary, only on a saved draft), Batal.

```wireframe
Sidebar @sidebar | Versi Baru | Draf
Judul
Isi (teks biasa, maksimal 20.000 karakter)
Perusahaan | Tipe Karyawan (opsional) | Kategori Perubahan
Alur peninjauan: 1 Keamanan > 2 Hukum > 3 Persetujuan @muted
Batal | Simpan | Ajukan @primary
```

| Element | Data sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Fields | `title` (1 to 200), `body` (1 to 20,000 plain text), `company_ids[]` (at least 1), `employee_type_ids[]` (optional), `category_ids[]` (at least 1 to submit) | create `POST /api/app/privacy-notice/versions`; edit `PATCH /api/app/privacy-notice/versions/{id}`; 404 for a company out of scope | `privacy-notice:manage` | AC1, AC9, AC11, AC31 |
| Option sources | companies, employee types, change categories | existing lookups `companies`, `reference-lists/employee_type`, `reference-lists/privacy_change_category` | active account | AC9 |
| Approval flow preview | the steps of the effective workflow, with `NO_ACTIVE_HOLDER` warnings | `GET /api/app/privacy-notice/versions/{id}` field `approval_flow` | `privacy-notice:read` | AC6 |
| Ajukan | `idempotency_key` | `POST /api/app/privacy-notice/versions/{id}/submit`; 422 `WORKFLOW_STEP_NO_APPROVER` names the step in an `Alert` | `privacy-notice:manage` | AC2, AC6, AC9, AC34 |

The body field shows a character counter. A guard asks "Buang perubahan?" before the page is left with changes (DS-O05). After a lost answer to Ajukan, the form is read-only with "Kirim Ulang" (DS-M07, same key).

### Page `/privacy-notice/$id` (display)

Floorplan: object page, display. Header: the title, the version number, and the status badge. Key facts (5): Perusahaan, Material, Penulis, Diajukan, Dipublikasikan. Sections: Isi, Alur Peninjauan, Riwayat, Pengakuan.

```wireframe
Sidebar @sidebar | Versi 4 — Kebijakan Privasi 2027 | Dalam Peninjauan | Lainnya ▾
Perusahaan | Material | Penulis | Diajukan | Dipublikasikan
Isi (teks biasa)
Langkah: # | Peninjau | Status | Batas Waktu | Keputusan @table
Riwayat: Waktu | Langkah | Pelaku | Keputusan | Alasan @table
Tolak | Setujui @primary
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Header and key facts | `version_no`, `title`, `status`, `companies[]`, `material`, `author`, `submitted_at`, `published_at` | `GET /api/app/privacy-notice/versions/{id}` | `privacy-notice:read` | AC1, AC10 |
| Body | `body` as escaped plain text | – | `privacy-notice:read` | AC31 |
| Steps table | `step_order`, step label, `status`, `due_at`, `decided_by`, `decided_at` | same | `privacy-notice:read` | AC2, AC3 |
| History table | `decided_at`, `step_order`, `actor`, `decision`, `reason` (all rounds, full, no paging) | same | `privacy-notice:read` | AC33 |
| Acknowledgement summary (published only) | `ack_count`, `audience_count`, `not_acknowledged_count` | same | `privacy-notice:read` | AC27 |
| Button Setujui (primary, success) | – | → Approve dialog | the key of the current step; hidden for the author | AC2, AC4, AC10 |
| Button Tolak | – | → Reject dialog | same | AC3 |
| Header menu "Ubah" | – | → draft edit | `privacy-notice:manage`; status DRAFT | AC1 |
| Header menu "Hapus Draf" | – | `DELETE /api/app/privacy-notice/versions/{id}`; confirm dialog; 409 `ALREADY_SUBMITTED` when it was submitted shows an `Alert` inside the dialog, which stays open (same channel as the decision dialogs) | `privacy-notice:manage`; never submitted | AC1 |
| Alert "Menunggu keputusan <langkah>" | – | while IN_REVIEW | – | – |

### Dialogs

| Dialog | Content | Action → endpoint | AC |
|---|---|---|---|
| "Setujui langkah ini?" | The step label. At the last step it adds "Versi akan dipublikasikan dan karyawan diberi tahu." | `Setujui` → `POST /api/app/privacy-notice/versions/{id}/steps/approve`; 403 for the author; 409 `STEP_NOT_CURRENT` | AC4, AC5, AC10 |
| "Tolak versi ini?" | Field `reason` (required, 1 to 500) | `Tolak` → `POST /api/app/privacy-notice/versions/{id}/steps/reject` | AC3 |
| "Ajukan versi ini?" | The step labels and the warning that the text becomes read-only | `Ajukan` → submit | AC2 |
| "Hapus draf ini?" | The title | `Hapus Draf` → delete; the other button is "Kembali" | AC1 |

### Page `/me/privacy-notice`

Floorplan: employee shell, mobile only, one column, no desktop layout. The text scrolls; the primary button sits in a sticky bottom bar above the bottom navigation. The look follows the [employee app design](../attendance/DESIGN.md) [changed 2026-12-25]. One action. No permission gate: any active account may open it (the server answers by the employee of the account).

```wireframe
Header | Pemberitahuan Privasi
Versi 4 | Berlaku sejak <tanggal> @muted
Isi (teks biasa, satu kolom, gulir)
Bottom bar: Saya Sudah Membaca dan Memahami @primary
Bottom navigation @muted
```

| Element | Data shown or sent | Action → endpoint | Permission | AC |
|---|---|---|---|---|
| Content | `applicable`, `required`, `compliant`, `required_version_id`, `version` (`id`, `version_no`, `title`, `body`, `published_at`, `content_hash`; the latest published version), `acknowledged_at` | `GET /api/app/me/privacy-notice` | active account; own employee | AC12, AC13, AC21 |
| Button "Saya Sudah Membaca dan Memahami" (primary), shown only when `required` is true and `compliant` is false | `version_id`, `content_hash` | `POST /api/app/me/privacy-notice/acknowledgements`; 201 first, 200 repeat; 409 `VERSION_NOT_CURRENT` reloads the page with an `Alert` "Pemberitahuan diperbarui. Baca versi terbaru."; 403 in act-as; 404 without an employee | active account; own employee | AC18 to AC23 |

States: an account with no employee (`applicable` false) sees "Akun ini tidak terhubung ke karyawan." and no button. An employee with nothing required sees "Tidak ada pemberitahuan baru yang perlu Anda baca." and, when a version is published, its text in read-only form. An employee who acknowledged the current version (`acknowledged_at` is set) sees the page title, "Pemberitahuan versi <nomor> sudah Anda akui pada <tanggal>.", the read-only text, and no button. The grace period (BR11): while the business date is inside [published date, published date + D), the reader answers `required` true and `compliant` true, because the older acknowledgement still counts. The employee shell banner and the button follow `compliant`, so during grace the banner and the button are hidden (they show only when `compliant` is false). The page shows a softer reminder instead: the read-only text and an `Alert` (not the banner) "Pemberitahuan versi <nomor> mulai wajib diakui pada <tanggal>." The date is the published date plus D days, the first date with `compliant` false. When that date comes, `compliant` turns false, the banner shows on every employee page, and the button shows on this page. With D = 0 the grace is empty, so no reminder state exists. After success the page shows "Terima kasih. Pengakuan Anda tercatat pada <tanggal>." with no button.

### Employee shell banner

The acknowledgement is a banner in the employee shell, not a blocking screen. Reason: the emergency attendance path must stay reachable (README Problem and impact), and the module only reports the status; attendance enforces it (BR15). An `Alert` that floats over the top of every employee page [changed 2026-12-25: was in the content] shows "Ada pemberitahuan privasi baru yang perlu Anda baca." with a link "Baca Sekarang" to `/me/privacy-notice`. It shows when `GET /api/app/me/privacy-notice` answers `required` true and `compliant` false. The alert lies on the page head, so it has the action "Tutup" [changed 2026-12-25: had no dismiss action]. "Tutup" hides it until the app loads again or a newer version is required (schedule AC166). It records nothing, and attendance still refuses the punch until the employee acknowledges. The banner is the one-line form; its link opens the full page. A backoffice user who is also an employee sees the page in the employee shell through the link or the shell switch that the shell pipeline defines.

## Permission matrix

| Action (permission) | Notice author (`privacy-notice:manage`) | Security reviewer (`review:security`) | Legal reviewer (`review:legal`) | Approver (`approve`) | Notice viewer (`read`) | Employee (no key) |
|---|---|---|---|---|---|---|
| View versions and history (`privacy-notice:read`) | allow | allow | allow | allow | allow | deny |
| Create, edit, submit, delete a draft (`privacy-notice:manage`) | allow | deny | deny | deny | deny | deny |
| Decide the Security step (`review:security`) | deny | allow | deny | deny | deny | deny |
| Decide the Legal step (`review:legal`) | deny | deny | allow | deny | deny | deny |
| Decide the approval step (`approve`) | deny | deny | deny | allow | deny | deny |
| Read and acknowledge the own notice (self-service) | allow | allow | allow | allow | allow | allow |
| Acknowledge for another employee | deny | deny | deny | deny | deny | deny |

Every reviewer key depends on `privacy-notice:read`. The author of a version never decides its steps, even with the key (BR4). A deployment can map steps to other keys in Settings. `<Can>` hides controls; `RequirePerm` in the API is the authority.

## List loading mode (user decision, FD04)

| Screen | Mode | Page size | `maxPages` | `staleTime` | Decided |
|---|---|---|---|---|---|
| `/privacy-notice` | paged | 20 | – | 30 s | 2026-12-22, user |
| Steps, history | full (no paging) | – | – | 30 s | 2026-12-22, user |

## List state in the URL (FD04)

| Screen | Param | Type | Default |
|---|---|---|---|
| `/privacy-notice` | `scope`, `search`, `status`, `company_id`, `page` | enum, text, enum, id, number | `all` (`waiting_me` when the account holds a review key), empty, all, all, 1 |

## Forms

| Form | Schema (`packages/shared/src/privacy-notice/`) | Idempotency key | Server error map |
|---|---|---|---|
| Version | `version.schema.ts` | no | 422 → fields; 409 → an `Alert` |
| Submit | `submit.schema.ts` | yes | 422 `WORKFLOW_STEP_NO_APPROVER` → an `Alert` with the step |
| Decision | `decision.schema.ts` (`reason`) | no | 403 and 409 → an `Alert` in the dialog |
| Acknowledgement | `acknowledgement.schema.ts` (`version_id`, `content_hash`) | no (the server is idempotent per BR14) | 409 → reload |

## States

| Screen | Loading | Empty | Error |
|---|---|---|---|
| `/privacy-notice` | skeleton rows | "Belum ada versi pemberitahuan privasi." and "+ Buat Versi" for an author | inline retry |
| `/privacy-notice/$id` | skeleton page | – | "Versi tidak ditemukan." (404 for an out-of-scope id) |
| `/me/privacy-notice` | skeleton page | see the states above | inline retry |
