# CSV Import Platform

Status: planned ([2026-12-23-csv-import-platform](../../plans/2026-12-23-csv-import-platform.md))
Owner modules: backend `apps/api/internal/platform/csvimport/` (parse, limits, template) and `apps/api/internal/platform/importrun/` (run record, chunk runner, cleanup job); contract `packages/contract/openapi/components/import.yaml` (shared schemas only, no paths); frontend `apps/web/src/components/import/` and `apps/web/src/lib/` (BFF helpers)
Base path: none. The platform has no route and no permission key. Each module mounts its own import routes.
Plans: [2026-12-23-csv-import-platform](../../plans/2026-12-23-csv-import-platform.md)

Design: [UI](ui.md), [API](api.md), [data](data.md), [flow](flow.md).

Tier: Standard. The module folder holds the delta of this platform. It is a new platform area with no module of its own.

## Purpose

Several HRIS modules read rows from a CSV file: calendar, schedule, Data Master, and employee. Each module needs the same parts. These are a safe CSV reader, a template download, a queue job with progress, and upload and progress screens. This platform holds only those shared parts. Each module keeps its own columns, row rules, and database writes.

## Problem and impact

- Without a platform, each import writes its own parser. Each parser must enforce the byte limit, the row cap, the BOM, the separator, and the formula check. A missed check is a security gap (CSV injection, memory use).
- The user sees a different upload screen and a different loader in each module.
- The user requirement of 2026-12-23: every module that can import CSV gets the feature. A heavy import runs in a queue. The screen shows a loader. The user can download a CSV template.
- Non-goals: XLSX, a generic import wizard that hides module rules, a column mapping screen, the approval flow of employee import, and an export writer (the export skill adopts the template writer later).
- Affected: `import-pipeline` skill, `calendar`, `schedule`, Data Master (all not yet built), and `employee` (its import is on branch `feature/employee-import`, not merged).

## Codebase findings

- [Certain] No CSV code exists in the Go API (`rg` for BOM, CSV, `encoding/csv` in `apps/api/internal`: no hit). The web has `apps/web/src/components/ui/table/export.ts:88` for export only.
- [Certain] `apps/web/src/components/import/` already holds `import-steps.tsx`, `csv-rules-alert.tsx`, `import-run-alerts.tsx`, `import-load-failed-alert.tsx`, and `import-messages.ts`. `apps/web/src/lib/import-status-poll.ts` holds `importStatusPollInterval`. This platform reuses them and adds four parts.
- [Certain] The River pattern to copy is `apps/api/internal/modules/activitylog/jobs.go` (`InsertOpts`, `JobCancel`, `RegisterJobs`). `apps/api/internal/platform/jobs/jobs.go` holds the kind constants. River keeps no progress, so the run record needs its own table (skill rule J10, `import-pipeline/references/backend.md` → Known gap).
- [Certain] The BFF file route for images is `apps/web/src/features/me/file-route.server.ts`. Its `FILE_RULES` and `IMAGE_TYPES` are image-only. `session-call.server.ts` and `api.server.ts` have no raw-body path (no hit for raw, blob, or stream), so a CSV template download needs a new one.
- [Certain] The employee import (branch `feature/employee-import`, docs in `docs/modules/employee/`) has its own staging tables, approval states, and a one-transaction publish job. It does not fit a generic run record. It fits the reader, the template writer, the issue shape, and the web parts. Facts it fixes: separator comma or semicolon from the header line (BR24); comment rows that start with `#` are skipped (BR24, BR27); file-level error codes `IMPORT_FILE_INVALID`, `IMPORT_HEADER_INVALID`, `IMPORT_FILE_TOO_LARGE`, `IMPORT_ROW_LIMIT`; an issue is `{severity, column, code}` with the message mapped on the web; row cap from a Settings parameter; 5 MiB file limit.
- Recommendation: one reader package, one small run record for the three simple imports, four web parts. [Likely] This is the smallest design that two or more imports use.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| Module import user | Upload, preview, execute, read status of an import of that module | The key of the importing module (`<module>:...:import` or its write key) | Own runs only: a run of another account is 404 | planned |

The platform defines no key. Each module chain is `Authenticate` → `RequireActive` → `RequirePerm` → `Validate` (S01). The platform helpers check the owner and the module (BR10).

## Scope

In scope:
- Go `csvimport`: upload read, limits, BOM, separator, header check, comment rows, formula check, row issue list, template writer and server.
- Go `importrun`: run record table, store, chunk runner with progress, final-failure handler, cleanup job.
- Contract: shared schemas for issue, state, preview, enqueue, status, result.
- Web: `TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`, `deriveImportStep`, the composed page `ImportWizard` (all parts in one flow, with feature slots), and the BFF helpers for a CSV upload route and a raw download route.
- Update of the `import-pipeline` skill. PRD follow-up row: employee import adopts the platform after its merge.

Out of scope:
- Any module import (calendar, schedule, Data Master, employee). Each has its own plan.
- The module row rules, the module columns, the module bulk write, and the module Settings parameters.
- XLSX, column mapping, export CSV.

## Business rules

| ID | Rule | Source | Enforced in | Status |
|---|---|---|---|---|
| BR1 | The platform holds only what two or more imports use. Module columns, row rules, and writes stay in the module. | User requirement 2026-12-23; `AGENTS.md` → Coding guidelines 3 | review | planned |
| BR2 | The reader enforces `MaxBytes` and `MaxRows` from the module. The platform ceilings are 10 MiB and 5,000 rows, and a module value above them is a programmer error that fails at start-up. The reader also enforces 100 columns and 4,096 bytes per cell. The check order is: size, text type, format, header, row count. Over a limit: 413 `IMPORT_FILE_TOO_LARGE` or `IMPORT_ROW_LIMIT`. | S06, S19; employee BR24; user requirement (limits as Settings) | `csvimport.Read` | planned |
| BR3 | The reader strips a UTF-8 BOM. It reads the separator (comma or semicolon) from the header line, outside quotes. A header line with neither, or with the same count of both, uses a comma. | Employee BR24 | `csvimport.Read` | planned |
| BR4 | A header cell is trimmed and matched without case to the canonical names of the module. A duplicate header, a missing required header, or an unknown header (unless the module allows unknown) gives 400 `IMPORT_HEADER_INVALID` with the header name in `details`. | Employee BR26; skill checklist | `csvimport.Read` | planned |
| BR5 | A blank line is skipped. A row whose first cell starts with `#` is a comment row and is skipped, also when that cell is quoted. A record whose cells are all empty is skipped too, also when its cell count differs from the header, as long as it keeps the limit of 100 columns of BR2: a record of 101 empty cells gives 413 `IMPORT_FILE_TOO_LARGE` (a spreadsheet export adds such rows and no data is lost). A row with a wrong cell count gives 400 `IMPORT_FILE_INVALID` with the line number. A parse error, a NUL byte, or no data row gives the same error. | Employee BR24, BR27 | `csvimport.Read` | planned |
| BR6 | `row_number` is the source line of the file. The header line is row 1. Skipped rows keep their line numbers. | L405 | `csvimport.Read` | planned |
| BR7 | The order is fixed: the reader first trims each cell (all Unicode white space, at both ends, including space, tab, CR, and the no-break space) and stores the trimmed value. The formula check then runs on the trimmed value, so leading spaces or a leading tab never hide a formula. `CheckFormula` also checks its own input as given (it never assumes a trim). A cell that starts with `=`, `@`, a tab, or a carriage return gives the row issue `FORMULA_CHARACTER`. A cell that starts with `+` or `-` gives the same issue, unless its column is declared a number or phone column (`Spec.SignedColumns`) and the whole cell is a number or a phone number (digits, spaces, and `.,-()` after one optional sign). | OWASP CSV injection; decision 2026-12-23 (Q3) | `csvimport.CheckFormula` | planned |
| BR8 | A row issue is `{row_number, column, code, severity}`. Severity is `ERROR` or `WARNING`. The API keeps the first 200 issues, sorted by `row_number` and then by arrival order (a module checks the columns from left to right), and the exact counts. The sample is the first 10 valid rows in file order (`sample_rows`, never more; the web shows all it receives, at most 10, with no pager). The issue table pages on the client over the loaded issues: 20 per page, so 200 issues make 10 pages and 21 issues make 2 pages of 20 and 1. The pager starts at page 1, the previous control is disabled on page 1, the next control is disabled on the last page, and the page resets to 1 when a new preview or result loads. The pager shows only when the loaded issues are more than 20. It sits below the table and has three parts: the indicator "Halaman {x} dari {y}", the button "Sebelumnya", and the button "Berikutnya". It has no page numbers. The count line sits above the table whenever there is at least one issue: "{total} masalah" when every issue is loaded, and "Menampilkan {loaded} dari {total} masalah" when `issues_total` is more than the loaded issues. With 0 issues nothing renders. Invariant: the API never sends more issues than `issues_total`, so `issues_total` is never less than the loaded count (the `Issues` type enforces it and the API tests assert it). The web needs only the two count formats; it adds no third format for a smaller total. It sends no free text. The web maps `code` to an Indonesian message. | Employee design (issues with code and message map); E04 | `csvimport.Issues`, `ImportRowErrors` | planned |
| BR9 | The template is UTF-8 with a BOM and CRLF line ends. It has the header row, then comment rows (a `#` marker row, an example row). The first cell of each comment row starts with `#`, so an unedited template never imports its example. The template route needs the import key and writes no activity line. | User requirement; employee BR27 | `csvimport.WriteTemplate`, module route | planned |
| BR10 | A run belongs to one module, one import type, and one owner account id (never the email: an email can change and another account can take it). A read or execute of a run with another owner, module, or type is 404. | S05 | `importrun.Store.Get` | planned |
| BR11 | Execute always runs in a River job. The platform has no synchronous path. The job is unique by `import_id`, and `InsertTx` commits it with the run state change and the activity line. A module that wants a synchronous path proves the row cap in its own design. | User requirement; skill J01–J03 | module service, `importrun.Store.Enqueue` | planned |
| BR12 | The run state is `previewed`, `queued`, `active`, `completed`, or `failed`. The contract shows `queued`, `active`, `completed`, `failed`. The status of a `previewed` run is 404. Progress is 0 to 100 and equals the finished chunks of the total. | Skill contract; J10 | `importrun` | planned |
| BR13 | A span write and its progress update commit in one transaction. A retried job starts at `chunks_done`, so a span never writes twice. The module builds the spans from the stored payload in a fixed order; the platform stores only the span count. | Skill: resume; D03 | `importrun.RunChunks` | planned |
| BR14 | A job that cannot succeed (`INVALID_PAYLOAD`) is cancelled at once. Another error retries. The last attempt marks the run `failed` with a fixed `failed_code`. The API never returns the raw error. | J05; E04 | `importrun.HandleWorkError` | planned |
| BR15 | The row payload (valid rows as JSON) is stored in the run row, never in the job args. The job args hold `import_id` and the actor account id only. The payload is set to null at `completed` and at `failed`. | J04 | `importrun` | planned |
| BR16 | A `previewed` run expires after 30 minutes. A finished run is kept 7 days, so the user can read the result later. A daily periodic job deletes both. | J10; [Guessing] the two durations are proposals | `importrun` cleanup job | planned |
| BR17 | Business limits (row cap, file size) are Settings parameters of the module, with defaults. The module reads them and passes them to the reader. The platform reads no parameter. | User requirement; `hris-tanpa-hardcode` | module | planned |
| BR18 | The web parts call no API. The module passes the data and the callbacks. The browser reaches the Go API only through a BFF file route (upload), a BFF raw download route (template), and server functions (the rest). | ADR 0033 | web | planned |
| BR19 | The loader polls the status every 1,000 ms. It stops at `completed` and `failed`, and on 401, 403, and 429. | `import-status-poll.ts` | `ImportProgress`, query factory | planned |
| BR20 | The employee import keeps its own batch tables and states. It adopts only the reader, the template writer, the issue shape, and the web parts. The adoption is a follow-up row in the PRD. | Task decision | PRD row | planned |
| BR21 | Review before execute. Every import has a review step after the upload: the preview with every row error and warning (paged, 20 rows per page). Execute is a separate, explicit action. Execute processes the valid rows only. The review shows the count of valid and invalid rows. The confirm text names both counts. The user may fix the file and upload again instead. Execute is refused when the valid count is 0. | User decision 2026-12-23 | module service, `ImportPreview` counts, review step | planned |
| BR24 | The chunk of a run is a span of payload rows. `FixedSpans(total, size)` is the default. A module whose unit is a group (calendar: one request per calendar) builds one span per group from the payload sorted by group. Spans are deterministic from the stored payload, so a retry rebuilds them. The platform stores the span count and the done count only. | Calendar design gap F1 (2026-12-23) | `importrun.RunChunks`, `Span` | planned |
| BR25 | A module may send named text fields (for example `reason`) with the file. `ReadUpload` returns only the fields the module declares in `UploadOptions`, each trimmed and at most 2,048 bytes. Any other or repeated field is 400 `IMPORT_FILE_INVALID`. The BFF upload route forwards only the fields its rule declares. | Calendar gap F2 | `csvimport.ReadUpload`, `handleCsvUpload`, `uploadCsv` | planned |
| BR26 | A row issue may carry `params` (at most 4 string entries, each at most 64 bytes). A web message may hold `{name}` placeholders. The web fills them from `params`. `params` hold limits, counts, or column names, never cell text. An issue with no `params` shows its message as written. | Calendar gap F3 | `ImportRowIssue`, `ImportRowErrors` | planned |
| BR27 | The platform answers a refused file with 400 or 413 only. A module whose endpoint has another body (calendar source CSV: 422 with `errors[]` of `line` and `code`) maps the error itself. It reads `FileError.Code`, `Detail`, `Line`, and `FileError.Issue()`. Reason: the status and body of an existing endpoint belong to its contract (H06), and the employee import fixes 400 and 413. | Calendar gap F4 | module handler | planned |
| BR28 | A `Spec` may name `Choose`, a function of the trimmed header cells. `Read` calls it once, at the header line, before the header match. When it returns true, the returned spec replaces the spec for the header match and the rows. A module with two file formats (the employee import: HRIS template and Talenta export) picks its format there, so every header error keeps the line and the name sanitizing of `Read`. A spec without `Choose` reads as before. | Employee adoption, DESIGN review r1 (`docs/reviews/2026-12-24-employee-import-platform-design-r1.md`) | `csvimport.Read` | implemented (`docs/plans/2026-12-24-employee-import-platform.md`) |
| BR23 | The import pages of Data Master, calendar, and schedule are one shared composition, `ImportWizard`: template download, upload, review, execute, progress loader, and result. The module passes data, callbacks, labels, and feature slots for its own columns, mode choice, and result extras. A module page holds no step logic of its own: the wizard offers no way to set the step or to call execute outside the review (AC23). The employee import keeps its own wizard; it adopts only the reader, the template writer, the issue shape, and the upload parts (BR20, employee BR65). | User decision 2026-12-23 | `ImportWizard` | planned |
| BR22 | The preview (parse and checks) runs in the request, bounded by the row cap. The execute always runs in a River job with progress. One pattern for every import. | Decision 2026-12-23 (Q2) | BR11 | planned |

## Acceptance criteria

| ID | Rule | Given / when / then | Screen | Covered by |
|---|---|---|---|---|
| AC1 | BR3 | Given a file with a BOM and a semicolon header, when the reader runs, then the headers read without the BOM and the cells split on `;` | – | Go test `TestReadSeparatorAndBOM` |
| AC2 | BR2 | Given `MaxRows` 100 and a file of 101 data rows, when the reader runs, then it returns 413 `IMPORT_ROW_LIMIT` before any row issue | – | Go test |
| AC3 | BR2 | Given a file one byte over `MaxBytes`, when the upload is read, then 413 `IMPORT_FILE_TOO_LARGE` and no parse | – | Go test |
| AC4 | BR4 | Given a file without a required header, when the reader runs, then 400 `IMPORT_HEADER_INVALID` and the header name in `details` | upload step | Go test; UI test of the message |
| AC5 | BR5, BR6 | Given a file with a `#` row and a blank line before a bad row, when the reader runs, then the bad row keeps its source line number | – | Go test |
| AC6 | BR5 | Given a row with one cell too few, when the reader runs, then 400 `IMPORT_FILE_INVALID` with the line number | upload step | Go test |
| AC7 | BR7 | Given a cell `=SUM(A1)`, when the module checks the row, then the issue `FORMULA_CHARACTER` for that column | preview | Go test |
| AC8 | BR7 | Given the cell `-5` in a declared number column, when the module checks the row, then no issue; given `-5` in a text column, then `FORMULA_CHARACTER` | – | Go test |
| AC9 | BR9 | Given a template download, when the file is read, then it starts with the BOM, uses CRLF, and every extra row starts with `#` | upload step | Go test; QA black box |
| AC10 | BR10 | Given a run of account A, when account B reads its status, then 404 | – | Go test |
| AC11 | BR11 | Given two parallel execute calls of one `import_id`, when both finish, then one job exists | – | Go test (in each module plan) and `importrun` test |
| AC12 | BR13 | Given a job that failed after chunk 2 of 5, when River retries, then chunks 3 to 5 write and chunks 1 and 2 do not write again | – | Go test with a forced error |
| AC13 | BR14 | Given a job with a cancelled payload, when it runs, then the run is `failed` with `INVALID_PAYLOAD` and no retry | – | Go test |
| AC14 | BR16 | Given a `previewed` run older than 30 minutes, when the cleanup job runs, then the run row is deleted | – | Go test |
| AC15 | BR19 | Given a status `active`, when the loader polls, then it shows the progress bar with `aria-live`, the percent, and "Memproses {total} baris." (no count of rows done: the percent counts chunks, AC25); given `completed`, then polling stops and the counters show | execute and result steps | UI test; logic test of the poll |
| AC16 | BR8 | Given 450 row issues, when the preview shows, then the API sent the first 200 and `issues_total` 450; the table pages those 200 as 10 pages of 20; the count line above the table reads "Menampilkan 200 dari 450 masalah"; the pager below shows "Halaman 1 dari 10"; on page 10 it shows "Halaman 10 dari 10", the table holds issues 181 to 200, and "Berikutnya" is disabled | preview | UI test |
| AC31 | BR8 | Given any run of `Issues` (0, 1, 199, 200, 201, 450 added issues, with `keep` 200), then `len(Items())` equals `min(Total(), 200)` and never exceeds `Total()`; given a preview and a result response of a module, then `issues_total` is at least the length of `issues` | – | Go test of `Issues`; each module API test asserts it on its preview and status |
| AC32 | BR28 | Given a `Spec` whose `Choose` returns a second spec for the header `a,b`, then `Read` matches the header and reads the rows with the second spec, and the `SignedColumns` of the second spec apply to its rows, not those of the first spec; given `Choose` returns false, the first spec applies; a refused header of the chosen spec answers 400 `IMPORT_HEADER_INVALID` with its line and a name cut to 64 runes; a spec without `Choose` reads as before. | - | Go test (employee AC152) |
| AC30 | BR8 | Given 12 valid rows in the file, then `sample_rows` holds the first 10 in file order and the sample table shows 10 rows without a pager; given 5 valid rows, then 5 rows show; given 0 valid rows, then the sample table is hidden. Given 45 issues, then 3 pages hold 20, 20, and 5 issues, the pager shows "Halaman 1 dari 3", "Sebelumnya" is disabled on page 1, "Berikutnya" is disabled on page 3 ("Halaman 3 dari 3"), and the count line above the table reads "45 masalah"; given 20 issues, then no pager shows and the count line reads "20 masalah"; given 1 issue, then the count line reads "1 masalah"; given 0 issues, then no count line and no table | preview | Go test in each module plan (the module fills `sample_rows`); UI test of the table and the pager (T16) |
| AC17 | BR18 | Given a CSV file over the client limit, when the user picks it, then the panel shows the limit message and sends nothing | upload step | UI test |
| AC18 | BR21 | Given a preview of 120 rows with 112 valid and 8 invalid, when the review shows, then the counts show 112 and 8, and the confirm text reads "Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor." | review | UI test |
| AC19 | BR21 | Given a preview with 0 valid rows, when the user views the review, then "Jalankan Impor" is disabled; an execute call returns 400 | review | UI test; Go test in each module plan |
| AC20 | BR21 | Given a run with 112 valid and 8 invalid rows, when execute finishes, then only the 112 valid rows were written and the result counts agree | result | Go test in each module plan |
| AC22 | BR21, BR23 | Given an `ImportWizard` with no file, when it renders, then the Unggah step shows the template button, the rules, and a disabled "Unggah Berkas". Given a preview of 120 rows (112 valid, 8 invalid, 10 sample rows), then the Pratinjau step shows: the counts card (112, 8, 120), the sample table with the headers and the 10 sample rows, the first 20 issues with the pager, "Unggah Ulang", and "Jalankan Impor". When the user presses "Jalankan Impor", then a confirm dialog shows "Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor." and `onExecute` is not called yet; when the user presses the confirm button, then `onExecute` is called once; when the user cancels, then it is not called. When the user presses "Unggah Ulang", then `onRestart` is called and the Unggah step shows again. Given a `queued` or `active` status, then the loader shows; given `completed` or `failed`, then the result shows | wizard | UI test of each step and each action |
| AC23 | BR23 | The wizard owns the step logic. (a) Given the slots `uploadExtra`, `previewSummary`, and `renderResult`, when each step renders, then each slot content shows in its own step only. (b) The wizard has no `step` prop and no `onStep` callback: the step comes only from `deriveImportStep` of `preview` and `status`. (c) Given a preview, then the review step always shows, and `onExecute` is reachable only through the confirm button of its dialog: a test renders with a preview and a slot that tries to call `onExecute` through props it receives (none exist) and finds no other control that calls it. (d) Given a preview with 0 valid rows, then "Jalankan Impor" is disabled and the dialog cannot open. (e) Given a status, then the review controls are gone and the loader or the result shows | wizard | UI test of (a) to (e); logic test of `deriveImportStep` for the same inputs |
| AC25 | BR24 | Given a payload of 3 calendar groups with 10, 4, and 6 rows and module spans `[0,10)`, `[10,14)`, `[14,20)`, when the job fails after span 2, then the retry writes only span 3 and progress shows 33, 67, then 100 | – | Go test with a forced error |
| AC26 | BR24 | Given 25 rows and `FixedSpans(25, 10)`, then the spans are `[0,10)`, `[10,20)`, `[20,25)` | – | Go test |
| AC27 | BR25 | Given an upload with the file and the text field `reason`, when `ReadUpload` allows `reason`, then the value returns trimmed; given an undeclared field, a repeated `reason`, or a value over 2,048 bytes, then 400 `IMPORT_FILE_INVALID` | – | Go test |
| AC28 | BR26 | Given an issue with `params {"max": "100"}` and the message `Maksimal {max} baris`, when the table shows, then the text reads "Maksimal 100 baris"; given an issue with no `params` and a message without a placeholder, then the text shows as it is | review, result | UI test |
| AC29 | BR27 | Given a refused file (a missing header at line 1), when a module with a 422 contract calls `FileError.Issue()`, then it gets `{Row: 1, Code: IMPORT_HEADER_INVALID}` to map into its own body; the platform `AppError` stays 400 | – | Go test |
| AC24 | BR7 | Given the cells `  =1+1` (leading spaces), `<tab>=1+1`, `   -5` in a text column, and ` +62 812` in a signed column, when the reader and `CheckRow` run, then the stored cells are `=1+1`, `=1+1`, `-5`, and `+62 812`; the first three give `FORMULA_CHARACTER`; the last gives none. Given the cell `<tab>abc`, then the stored cell is `abc` and no issue | – | Go test `TestTrimThenFormulaCheck` (reader and `CheckRow`) |
| AC21 | BR7 | Given a signed column (`SignedColumns`) and the cell `+62 812-555`, then no issue; given the same cell in a text column, then `FORMULA_CHARACTER` | – | Go test |

QA scope: a QA report is needed once a module adopts the platform. The platform plan has no endpoint or screen of its own. It records `QA report: n/a — the platform has no route or screen; the first adopting module covers the black box cases (AC4, AC9, AC15)`. See the plan.

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | CSV injection | A cell `=cmd|' /C calc'!A0` in a text column | Row issue `FORMULA_CHARACTER`; the row is never written | BR7 | Go test | planned |
| AB2 | Foreign run | Account B sends the `import_id` of account A to status, preview, or execute | 404, same body as an unknown id | BR10 | Go test | planned |
| AB3 | Double execute | Two execute calls at once | One job, one chunk write | BR11, BR13 | Go test | planned |
| AB4 | Large input | A 1 GiB body; a 10 MiB file of one cell; 100,000 rows; 10,000 columns | The body limit, `MaxBytes`, `MaxCellBytes`, `MaxRows`, and `MaxColumns` stop the read before the memory grows | BR2 | Go test with small limits | planned |
| AB5 | Binary file | A ZIP or XLSX file named `.csv` | 400 `IMPORT_FILE_INVALID` (NUL byte or bad text) | BR5 | Go test | planned |
| AB6 | Ceiling bypass | A Settings value of 10,000,000 rows | The ceiling fails the module at start-up, never at the user | BR2 | Go test | planned |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| A08 | `platform/csvimport` and `platform/importrun` import no module | Platform never imports `modules/` |
| D01, D11 | One new table `import_runs`; rows are deleted by the cleanup job (a run is a transient record, not a business record) | Smallest store that gives owner scope, progress, and result retention (J10) |
| D03, D09 | One transaction per chunk; the module writes one statement per chunk | Rule of the skill |
| J03 | `import_id` is the unique key of the job (`river:"unique"` on the args) | One job per run |
| J04 | Args hold ids only | No rows in `river_job` |
| S06, S19 | The upload read checks size, text type, and field count before it parses | Shared by every import |
| E04 | Fixed codes, never the raw error | No internal text leaks |
| H01 | Shared schemas live in `components/import.yaml`; the web has no local type | Contract is the single source |
| DS-N03 | A hidden file input opened by a shadcn `Button`; no visible native input | `frontend-ui` rule |

## Clarifications

User decisions in the requirement (2026-12-23): all importing modules use a queue when heavy; the screen shows a loader; a CSV template downloads next to the upload control; limits are Settings parameters; the platform is shared. See `/tmp/next/import-common.md`.

Decisions of 2026-12-23 (user and ARC). They close the design questions Q1 to Q7. They bind every import.

| ID | Decision | Rule |
|---|---|---|
| Q1 | The run store is the Postgres table `import_runs`. | BR10, BR15 |
| Q2 | The preview (parse and checks) runs in the request, bounded by the row cap. Execute always runs in a River job with progress. No synchronous execute. | BR11, BR22 |
| Q3 | A cell that starts with `+` or `-` is refused unless its column is a number or phone column (formula guard). | BR7 |
| Q4 | The shared preview carries up to 10 sample rows (`headers`, `sample_rows`). Decided by ARC. | `ImportPreview` |
| Q5 | The row error table is paged: 20 rows per page, on the client (the API keeps 200 issues). | BR8, `ImportRowErrors` |
| Q6 | A preview is kept 30 minutes. A finished run is kept 7 days. | BR16 |
| Q7 | The platform holds the pure function `deriveImportStep`. A thin shared hook is added only when two imports use the same code. None in this plan. Decided by ARC. | `ui.md` |
| R1 | Review before execute: execute processes valid rows only, and the confirm text names the valid and invalid counts. | BR21 |
| M1 | The migration number of `import_runs` is 00029. | plan T5 |

