# CSV Import Platform — UI

Status: planned ([plan](../../plans/2026-12-23-csv-import-platform.md)). Rules: [README](README.md). API: [api.md](api.md). Visual rules: `docs/DESIGN.md`.

The platform has no route and no screen. It has shared parts. Each importing module builds its wizard page from them. The page, route, and guard belong to the module (`frontend-route`, `frontend-auth`). The parts live in `apps/web/src/components/import/`.

## Screen design decisions

| Decision | Choice | Reason |
|---|---|---|
| Floorplan | One wizard page per module: title, "Kembali", four-step list (`ImportSteps`), one `Card` with the active step | Existing `import-steps.tsx` (Unggah, Pratinjau, Jalankan, Hasil) and `import-pipeline` → Components |
| Page or dialog | Page, one per import type | A preview table and a progress bar need the width. A dialog loses state on close |
| Primary action per step | Unggah: "Unggah Berkas" (after a file is chosen). Pratinjau: "Jalankan Impor". Jalankan: none (loader only). Hasil: "Impor Berkas Baru". At most one primary button per step (DS-B) | DS-B |
| Template link | "Unduh Templat CSV", an outline button next to the file chooser, always visible on the Unggah step | User requirement: template next to the upload control |
| File chooser | A hidden `<input type="file" accept=".csv,text/csv">` opened by a shadcn `Button`, plus a drop zone | DS-N03; Do's and Don'ts row "Input file tersembunyi" |
| Loader | `@/components/ui/progress` with percent text and a state line, `aria-live="polite"`. It shows from the moment execute returns 202 | User requirement: the user sees the process |
| Row errors | A bounded table (20 per page, client paging) with one count line above it and a pager below it (indicator "Halaman x dari y", "Sebelumnya", "Berikutnya") | Decision Q5 (2026-12-23): paged, 20 rows |
| Message channel | An `Alert` with `role="alert"` inside the card for upload, preview, and status errors. No toast for these | `import-pipeline` → Error mapping: one channel per wizard |
| Dark mode | Not used | `AGENTS.md` → Open decisions |

Glossary terms to add to `docs/DESIGN.md` before the parts use them (DS-W07; plan task T4):

| Meaning | Use | Do not use |
|---|---|---|
| Import (the action, the feature) | Impor | Import |
| The CSV file the user uploads | Berkas | File |
| The sample file with headers | Templat | Template |
| One line of the file | Baris | Row, Record |

"CSV" stays as the name of the format (a loanword like Email). The existing `csv-rules-alert.tsx` says "file CSV". The FE task changes that text to "berkas CSV" in the same commit (DS-W07; surgical: one text).

## Screen flow

```mermaid
flowchart LR
    A[Unggah: pilih berkas, unduh templat] -->|berkas valid| B[Pratinjau: hitungan, masalah baris, sampel]
    A -->|berkas ditolak| A
    B -->|Jalankan Impor| C[Jalankan: bilah progres]
    B -->|Unggah ulang| A
    C -->|completed| D[Hasil: hitungan, masalah baris]
    C -->|failed| D
    D -->|Impor Berkas Baru| A
```

Entry: the module list page (`<Can perm="<module import key>">` plus a link). The wizard state comes from `deriveImportStep` (FT05): `idle` and `uploading` are the Unggah step, `previewing` is Pratinjau, `executing` is Jalankan, `done` is Hasil.

## Parts

### TemplateDownloadButton

Wireframe: `[ ⬇ Unduh Templat CSV ]` (outline `Button asChild` around an `<a href download>`; icon `aria-hidden`).

| Element | Data | Action | Endpoint (through the BFF) | Key | AC |
|---|---|---|---|---|---|
| Button | label (default "Unduh Templat CSV"), `filename` | GET the template file | `GET /api/files/<module>-import-template` → `GET /api/app/<module>/import/<type>/template` | the module import key | AC9 |

### CsvUploadPanel

```
┌ Unggah berkas CSV ─────────────────────────────────────────┐
│ [Alert info: Aturan berkas CSV (CsvRulesAlert)]            │
│ Kolom wajib: NAMA, TANGGAL, JENIS                          │
│ Maksimal 5 MB dan 1.000 baris.                             │
│ ┌ zona seret ───────────────────────────┐                  │
│ │  Seret berkas CSV ke sini, atau        │ [Pilih Berkas]  │
│ └────────────────────────────────────────┘                 │
│ [Unduh Templat CSV]                  [Unggah Berkas]       │
│ [Alert error: pesan]                                       │
└────────────────────────────────────────────────────────────┘
```

| Element | Data | Action | Endpoint | Key | AC |
|---|---|---|---|---|---|
| Rules text | `rules.requiredHeaders`, `rules.maxBytes`, `rules.maxRows` (the module reads them from the config or its Settings parameters) | none | module config call | module key | AC4 |
| Drop zone and "Pilih Berkas" | the chosen file name and size | choose a file; client checks: `.csv` name, size over 0, size within `maxBytes` | none (UX only, FF05) | – | AC17 |
| "Unduh Templat CSV" | – | see `TemplateDownloadButton` | see above | module key | AC9 |
| "Unggah Berkas" | – | calls `onFile(file)`; the module hook uploads through `uploadCsv` | `POST /api/files/<module>-import` → `.../preview` | module key | AC1–AC6 |
| Error alert | message mapped from the status: 400 server message, 413 "Berkas melebihi batas {limit}.", 404 not used here | none | – | – | AC3, AC4 |

States: `idle` (button disabled until a file is chosen), `file chosen`, `uploading` (button text "Memproses…", disabled), `error` (alert, file kept).

Optional props (implemented, `docs/plans/2026-12-24-employee-import-platform.md`, employee README BR65): `onSelect?(file: File | null)` is called when the chosen file changes, after the client check: the file when it passes, null when the check refuses it or a refused second file replaces it. `blockReason?: string | null` keeps "Unggah Berkas" disabled and shows the text under the button; the module sets it, for example while it reads the first line of the file. A module that passes neither sees the panel as before (employee AC150). The employee import uses both for its Talenta hint.

Upload error text (planned, same job): `IMPORT_FILE_ERROR_MESSAGES` in `import-error-messages.ts` maps `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, and `IMPORT_ROW_LIMIT` to the Indonesian texts that schedule and calendar use today; the `IMPORT_FILE_TOO_LARGE` text also names the 100 columns and the cell length, because the same code covers them. The API message of these codes is English (`csvimport.FileError.AppError`), so a module shows the mapped text. The Data Master screens still show the API message; a PRD row records it.

### Pratinjau step (module composes `ImportRowErrors` and `ImportPreview` data)

```
┌ Pratinjau ─────────────────────────────────────────────────┐
│ Baris: 120   Valid: 112   Masalah: 8                        │
│ [Alert warning: 8 baris punya masalah dan tidak diimpor]    │
│ Sampel baris valid (10): tabel kecil dari headers+cells     │
│ Masalah baris (ImportRowErrors)                             │
│ [Unggah Ulang]                         [Jalankan Impor]     │
└────────────────────────────────────────────────────────────┘
```

The module owns the counts card and the mode choice (module rule). The platform gives the table of issues and, in the plan, a small sample table built from `headers` and `sample_rows`. "Jalankan Impor" is disabled when `valid_rows` is 0. The sample table shows every row of `sample_rows` (at most 10, no pager). The issue table pages the loaded issues, 20 per page (BR8, AC30).

This step is the review of BR21. It is separate from the upload and from the execute. The counts card shows the valid and the invalid count. "Jalankan Impor" opens a `ConfirmDialog` with the text of `importConfirmText(valid, invalid)`: "Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor." Only the confirm button calls execute. "Unggah Ulang" returns to the Unggah step: the user fixes the file instead.

| Element | Data | Action | Endpoint | Key | AC |
|---|---|---|---|---|---|
| Counts card | `valid_rows`, `error_rows`, `total_rows` | none | – | – | AC18 |
| "Jalankan Impor" and its confirm dialog | `importConfirmText(valid, invalid)` | execute (valid rows only) | `POST .../execute` | module key | AC18, AC19 |
| "Unggah Ulang" | – | back to Unggah | – | – | AC18 |

### ImportRowErrors

| Column | Data | Source |
|---|---|---|
| Baris | `row_number` | `ImportRowIssue.row_number` |
| Kolom | `columnLabels[column]` or the column name; "—" when null | `column` |
| Pesan | `messages[code]`; the fallback is "Baris tidak valid. Perbaiki baris ini, lalu unggah ulang." (DS-W09) | `code` |
| Tingkat | `StatusPill`: "Kesalahan" (`ERROR`) or "Peringatan" (`WARNING`) | `severity` |

The count line sits above the table whenever there is at least one issue (the loaded count is never more than `issues_total`, BR8, AC31): "{total} masalah" when every issue is loaded, and "Menampilkan {loaded} dari {total} masalah" when `issues_total` is more than the loaded issues. With 0 issues nothing renders (no headline, no table). The table pages on the client, 20 rows per page (Q5). The pager sits below the table and shows only when the loaded issues are more than 20: the indicator "Halaman {x} dari {y}" (with `aria-live="polite"`), the button "Sebelumnya", and the button "Berikutnya". It has no page numbers. "Sebelumnya" is disabled on page 1 and "Berikutnya" on the last page. `messages` is a prop. The module owns its map and a test asserts that every code of its enum has a text (AC16).

| Element | Action | Endpoint | Key | AC |
|---|---|---|---|---|
| Table, pager, count line | see the count line; page with "Sebelumnya" and "Berikutnya" | none (data already loaded) | – | AC16 |

### ImportProgress

```
┌ Jalankan ──────────────────────────────────────────────────┐
│ Impor sedang berjalan.                                      │
│ [██████████░░░░░░░░░░]  54%        (aria-live="polite")     │
│ Memproses 100 baris.                                        │
└────────────────────────────────────────────────────────────┘
┌ Hasil (completed) ─────────────────────────────────────────┐
│ Impor selesai.                                              │
│ Dibuat 90   Diubah 10   Dilewati 2   Gagal 0                │
│ Masalah baris (ImportRowErrors, from result.issues)         │
│ [Impor Berkas Baru]   [Kembali]                             │
└────────────────────────────────────────────────────────────┘
```

| State | Condition | Text | Control |
|---|---|---|---|
| queued | `state = queued` | "Impor menunggu giliran." and a 0% bar | none |
| active | `state = active` | "Impor sedang berjalan." percent and "Memproses {total} baris." The percent counts finished chunks, and chunks differ in size, so the screen shows no count of rows done (AC15, AC25) | none |
| completed | `state = completed` | "Impor selesai." counters in a `dl`; `renderResult` for module extras | "Impor Berkas Baru", "Kembali" |
| failed | `state = failed` | "Impor tidak dapat diselesaikan." plus the text of `failed_code` ("Data impor tidak valid. Unggah ulang berkas." for `INVALID_PAYLOAD`; "Terjadi gangguan pada sistem. Coba lagi. Jika tetap gagal, hubungi administrator." for `INTERNAL`). It also says that earlier baris may be saved | "Impor Berkas Baru", "Kembali" |
| status error | the status query fails | `role="alert"`: "Status impor tidak dapat dimuat." | "Periksa Status" (`onRetryStatus`) |

| Element | Data | Action | Endpoint | Key | AC |
|---|---|---|---|---|---|
| Progress bar | `status.progress` | none; polls every 1,000 ms through the module query factory (`importStatusPollInterval`) | `GET .../status/{import_id}` | module key | AC15 |
| Counters | `result.created`, `updated`, `skipped`, `failed` | none | same | module key | AC15 |

The loader shows an indeterminate bar before the first status answer.

### ImportWizard (the composed page)

Data Master, calendar, and schedule use the same page. `ImportWizard` renders the floorplan of "Screen design decisions" (title, "Kembali", `ImportSteps`, one `Card`) and the step that `deriveImportStep` returns. It calls the parts above and holds no server state ([api.md](api.md) §4 lists the props).

| Step | Content (from the parts) | Slot |
|---|---|---|
| Unggah | `CsvUploadPanel` with `TemplateDownloadButton` and the rules | `uploadExtra` above the file chooser |
| Pratinjau | Counts card (valid, invalid, total), sample table, `ImportRowErrors`, "Unggah Ulang", "Jalankan Impor" with the confirm dialog | `previewSummary` for module counts or the mode choice; `sampleColumnLabels` |
| Jalankan | `ImportProgress` (queued or active) | none |
| Hasil | `ImportProgress` result: counters, `ImportRowErrors`, "Impor Berkas Baru", "Kembali" | `renderResult` |

| Element | Data | Action | Endpoint | Key | AC |
|---|---|---|---|---|---|
| Whole wizard | `preview`, `status`, callbacks of the module | steps, restart | through the module hook only | module key | AC22, AC23 |

A module page is then one file: it builds the hook, passes its `messages` and labels, and sets the slots. The route guard and the entry button stay in the module (`frontend-route`, `frontend-auth`).

## Permission matrix

The parts check no permission. The module route guard and `<Can>` decide (`frontend-auth`). The API `RequirePerm` is the authority (`AGENTS.md` → Frontend rules).

| Role | See the wizard and run the steps | Download the template |
|---|---|---|
| Holder of the module import key | allow | allow |
| Account without the key | deny (route guard; API 403) | deny |

## Tests (logic and UI)

- Logic: `deriveImportStep` for every state, `uploadCsv` error mapping (a non-JSON answer, 413), the CSV route refusals, the poll stop rule.
- UI: `ImportWizard` for each step and each slot (AC22, AC23); the four parts for each state above, the client limit message (AC17), the count line and the pager (AC16, AC30), the `aria-live` region, and a hidden file input opened by a `Button`.
- Visual: one check per part state (plan tasks T15 and T16).
