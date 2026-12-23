# CSV Import Platform — API

Status: planned ([plan](../../plans/2026-12-23-csv-import-platform.md)). Rules: [README](README.md). Tables: [data.md](data.md).

The platform has **no HTTP route** and no permission key. It gives a module three things: Go packages, shared contract schemas, and web parts. The names below are the design. A signature may change in the `be` task if the compiler or a test shows a need. The behavior stays.

## 1. Go package `apps/api/internal/platform/csvimport`

Imports the standard library and `platform/httpx` only. No module import (A08).

| Symbol | Purpose | Rule |
|---|---|---|
| `Limits{MaxBytes int64, MaxRows int}` and `Limits.Check() error` | The values come from the module Settings. `Check` fails when a value is zero, negative, or above the ceilings `CeilingBytes` (10 MiB) and `CeilingRows` (5,000). A module calls it at start-up or when it loads the parameters | BR2, BR17 |
| `Spec{Required, Optional, SignedColumns []string; AllowUnknown bool; Choose func(header []string) (Spec, bool)}` | Canonical header names of one import (UPPERCASE or the module style; the match ignores case and outer spaces). `SignedColumns` names the number and phone columns where a leading `+` or `-` is allowed (BR7). `Choose` (optional, planned for the employee adoption) runs once on the trimmed header cells before the header match; a true result replaces the spec for the header match and the rows (BR28) | BR4, BR7, BR28 |
| `ReadUpload(r *http.Request, spec Spec, lim Limits, opt UploadOptions) (*Table, map[string]string, error)` | Reads the multipart field `file` (exactly one), checks size and text type, then calls `Read`. `UploadOptions{Fields []string, MaxFieldBytes int}` names the text fields that may travel with the file (for example `reason`; default `MaxFieldBytes` 2,048; none by default). It returns the trimmed values of those fields. Any other field, a repeated field, or a value over the limit gives 400 `IMPORT_FILE_INVALID` | BR2, BR24, S06, S19 |
| `Read(src io.Reader, spec Spec, lim Limits) (*Table, error)` | Strip BOM, read the separator, check the header, skip blank and `#` rows, check cell counts, count rows against the cap. Wraps `src` in a limit reader of `MaxBytes+1` | BR2–BR6 |
| `Table{Headers []string, Rows []Row, Separator rune}` and `Table.Col(name string) int` | `Headers` hold the canonical names in file order. `Col` returns the index or -1 | BR4 |
| `Row{Number int, Cells []string}` | `Number` is the source line (BR6). `Cells` hold the trimmed values: `Read` trims all Unicode white space at both ends of every cell before it stores the cell. `CheckRow` and `CheckFormula` then see the trimmed value (BR7) | BR6 |
| `CheckFormula(cell string) bool` | True when the cell breaks BR7 | BR7 |
| `CheckRow(t *Table, row Row, issues *Issues)` | Runs `CheckFormula` on every cell and adds a `FORMULA_CHARACTER` issue per cell. A cell in a `SignedColumns` column may start with `+` or `-` when it is a number or phone number. A module calls it first, then runs its own rules | BR7, BR8 |
| `Issue{Row int, Column string, Code string, Severity}` | `Column` is the canonical header name or empty. `Severity` is `SeverityError` or `SeverityWarning` | BR8 |
| `Issues` with `NewIssues(keep int)`, `Add(Issue)`, `Items() []Issue`, `Total() int`, `ErrorRows() int`, `WarningRows() int`, `Truncated() bool` | Keeps the first `keep` (default 200) issues, so `len(Items()) == min(Total(), keep)` and `len(Items()) <= Total()` always hold. The counters are exact. `ErrorRows` counts distinct rows | BR8 |
| `WriteTemplate(w io.Writer, headers []string, noteRows [][]string) error` | BOM (the `\uFEFF` escape, L187), CRLF, header row, then each note row. Fails when the first cell of a note row does not start with `#` | BR9 |
| `ServeTemplate(w http.ResponseWriter, filename string, headers []string, noteRows [][]string) error` | Sets `Content-Type: text/csv; charset=utf-8`, `Content-Disposition: attachment`, `Cache-Control: no-store`, then calls `WriteTemplate` | BR9 |
| `*FileError` with `Code`, `Detail`, `Line`, `FileError.AppError() *httpx.AppError`, and `FileError.Issue() Issue` | `AppError` maps to the codes below (400 and 413). `Issue` gives `{Row: Line, Code}` so a module with its own 422 body maps the error itself (BR27) | BR2–BR5, BR27 |

File-level errors (the whole request fails; no row list):

| Status | Code | Case | Rule |
|---|---|---|---|
| 400 | `IMPORT_FILE_INVALID` | Not a text CSV, NUL byte, parse error, no data row, wrong cell count (line in `details`), not exactly one `file` field | BR5 |
| 400 | `IMPORT_HEADER_INVALID` | Missing required, duplicate, or unknown header (name in `details`) | BR4 |
| 413 | `IMPORT_FILE_TOO_LARGE` | Over `MaxBytes`, over 100 columns, or a cell over 4,096 bytes | BR2 |
| 413 | `IMPORT_ROW_LIMIT` | Data rows over `MaxRows` | BR2 |

The codes equal the codes of the employee import design, so that import adopts the package without a contract change.

Row issue code of the platform: `FORMULA_CHARACTER`. A module adds its own codes.

## 2. Go package `apps/api/internal/platform/importrun`

Uses `pgx` and sqlc (`platform/importrun/queries.sql`, entry in `apps/api/sqlc.yaml`). Imports `platform/jobs` for the cleanup kind, and the generated contract types. No module import (A08).

| Symbol | Purpose | Rule |
|---|---|---|
| `Store` with `NewStore(pool)` | All queries take a `store.DBTX`, so a module service can pass a transaction | D03 |
| `Store.Create(ctx, q, CreateParams) (Run, error)` | Insert a `previewed` run: `Module`, `ImportType`, `OwnerAccountID`, `TotalRows`, `ChunkTotal` (the number of spans of BR13), `Preview`, `Payload` (raw JSON of the valid rows), `PayloadHash`. Sets `expires_at` to now + 30 minutes | BR10, BR15, BR16 |
| `Store.Get(ctx, q, Scope{Module, ImportType, OwnerAccountID}, id) (Run, error)` | Returns `ErrNotFound` for a missing id, another owner, another module, or another type | BR10 |
| `Store.Enqueue(ctx, tx, scope, id, mode) (Run, error)` | Conditional `previewed → queued`. Returns `ErrNotPreviewed` when the run is in another state, `ErrExpired` when `expires_at` passed, `ErrNoValidRows` when `total_rows` is 0 (BR21, 400). The module calls it in the same transaction as `Jobs.InsertTx` and `audit.LogTx` | BR11 |
| `Store.Start(ctx, id)` | `queued → active`; `active` stays | BR12 |
| `RunChunks(ctx, pool, store, run, spans []Span, write ChunkWriter) error` | Loops from `run.ChunksDone` to the last span. Per span: `db.InTx` → `write(ctx, tx, span)` → `AdvanceTx(tx, id, chunksDone+1, progress)`. Progress is `chunksDone * 100 / ChunkTotal`. The module builds `spans` from the stored payload in a fixed order, so a retry rebuilds the same spans. Stops with the context error and leaves the run `active` for the retry | BR13, BR24 |
| `Span{From, To int}` and `FixedSpans(total, size int) []Span` | A span is a half-open range `[From, To)` of the payload rows. `FixedSpans` is the default (one span per `size` rows). A module that must write one unit per group (calendar: one request per calendar) builds its own spans, one per group, from the payload sorted by group | BR24 |
| `ChunkWriter` = `func(ctx, tx pgx.Tx, span Span) error` | The module writes the rows of the span, one statement per span | D09 |
| `Store.Complete(ctx, id, result json.RawMessage)` | `active → completed`, progress 100, payload null | BR15 |
| `HandleWorkError(ctx, store, runID, job attempt info, err) error` | Maps a work error. A `river.JobCancel` error or `INVALID_PAYLOAD` → `Fail` now, return the cancel. Another error on a non-final attempt → return it (River retries). Final attempt → `Fail(INTERNAL)`, return the error | BR14 |
| `ToStatus(Run) contract.ImportRunStatus` | Builds the shared status body. Returns `ErrNotFound` for `previewed` | BR12 |
| `RegisterCleanup(workers *river.Workers, pool, log) []*river.PeriodicJob` | The daily job `import_run_cleanup` (kind `jobs.KindImportRunCleanup`). It deletes expired `previewed` runs and finished runs older than 7 days, in batches | BR16 |

A module keeps: its job args (`ImportID`, `ActorAccountID`; `river:"unique"` on `ImportID`; the kind in `platform/jobs/jobs.go`), its worker, and its bulk write. The worker pattern:

1. Refuse empty `ImportID` or `ActorAccountID` with `river.JobCancel`.
2. `Store.Get` with the actor account id; `Start`.
3. Decode `run.Payload` into the module row type. A bad payload is `INVALID_PAYLOAD`.
4. `RunChunks` with the module spans (`FixedSpans`, or one span per group) and the module writer.
5. `Complete` with the module result. Insert one sheet resync job when the module mirrors to Sheets.
6. Return `HandleWorkError` for any error.

Errors the module maps: `ErrNotFound` → `httpx.NotFound`; `ErrNotPreviewed` and a second execute with another mode → 409; `ErrExpired` → 400 `IMPORT_PREVIEW_EXPIRED`.

## 3. Shared contract schemas

File: `packages/contract/openapi/components/import.yaml` (planned, `contract` task). No path. A module path file references them with `$ref`. The generated TypeScript types reach the web through `apps/web/src/lib/contract-types.ts`.

| Schema | Fields |
|---|---|
| `ImportIssueSeverity` | enum `ERROR`, `WARNING` |
| `ImportRowIssue` | `row_number` (integer ≥ 2), `column` (string, nullable), `code` (string), `severity`, `params` (object, string to string, optional; at most 4 entries, each value at most 64 bytes; values are limits, counts, or names of columns, never cell text) |
| `ImportRunState` | enum `queued`, `active`, `completed`, `failed` |
| `ImportSampleRow` | `row_number`, `cells` (object, string to string) |
| `ImportPreview` | `import_id` (uuid), `total_rows`, `valid_rows`, `error_rows`, `warning_rows`, `issues` (`ImportRowIssue`, at most 200), `issues_total` (never less than the number of `issues` sent), `headers` (string array), `sample_rows` (the first 10 valid rows in file order, at most 10), `expires_at` (date-time). A module may extend it with `allOf` |
| `ImportEnqueued` | `import_id`, `state` (`ImportRunState`) |
| `ImportRunResult` | `created`, `updated`, `skipped`, `failed` (integers, 0 or more), `issues` (`ImportRowIssue`, at most 200), `issues_total` (never less than the number of `issues` sent). A module may extend it with `allOf` |
| `ImportRunStatus` | `import_id`, `state`, `progress` (0 to 100), `total_rows`, `failed_code` (string, nullable; values `INVALID_PAYLOAD`, `INTERNAL`), `result` (`ImportRunResult`, nullable) |

Compatibility: all schemas are new. The employee import keeps its own `EmployeeImport*` schemas. It may switch `issues` to `ImportRowIssue` later. Its issue has the same three fields; `params` is optional.

Each module owns these paths (the skill's four routes, plus the template route):

| Method | Path | Body or result | Status |
|---|---|---|---|
| GET | `/api/app/<module>/import/<type>/template` | CSV file (`ServeTemplate`) | 200 / 401 / 403 |
| POST | `/api/app/<module>/import/<type>/preview` | multipart `file` → `ImportPreview` | 201 / 400 / 401 / 403 / 413 |
| POST | `/api/app/<module>/import/<type>/execute` | `{import_id, mode?}` → `ImportEnqueued` | 202 / 400 / 401 / 403 / 404 / 409 |
| GET | `/api/app/<module>/import/<type>/status/{import_id}` | `ImportRunStatus` | 200 / 401 / 403 / 404 |

Every route uses one key (the import key or the module write key), chain S01, and the preview route adds `middleware.BodyLimit` and a path in `uploadPaths`. Execute writes the activity line (S02). Template and preview write none.

## 4. Web parts

All in `apps/web/src/components/import/` unless noted. Details of each state: [ui.md](ui.md).

| Part | Props (summary) | Rule |
|---|---|---|
| `TemplateDownloadButton` | `href` (BFF download route), `filename`, `label?` | BR9, BR18 |
| `CsvUploadPanel` | `rules {maxBytes, maxRows, requiredHeaders}`, `templateHref`, `templateFilename`, `onFile(file)`, `pending`, `error`, `uploadExtra?`, and (implemented, `docs/plans/2026-12-24-employee-import-platform.md`) `onSelect?(file)` and `blockReason?`. The panel checks the file on the client. The module hook uploads the file (it calls `uploadCsv`) and owns the preview mutation | BR18 |
| `ImportProgress` | `status` (`ImportRunStatus`), `isError`, `onRetryStatus`, `renderResult?` | BR12, BR19 |
| `ImportRowErrors` | `issues`, `total`, `messages` (code to Indonesian text), `columnLabels?` | BR8 |
| `IMPORT_FILE_ERROR_MESSAGES` in `import-error-messages.ts` (implemented, `docs/plans/2026-12-24-employee-import-platform.md`) | The Indonesian text of the four file codes of §1. A module upload error shows it instead of the English API message | BR4, BR5 |
| `importConfirmText(valid, invalid)` in `import-messages.ts` | The one confirm text of the review step: "Impor {valid} baris valid? {invalid} baris tidak valid tidak akan diimpor." (no second clause when `invalid` is 0) | BR21 |
| `ImportWizard` in `import-wizard.tsx` | The composed page body for Data Master, calendar, and schedule. It renders the title, "Kembali", `ImportSteps`, and one `Card` with the active step, built from `CsvUploadPanel` (with `TemplateDownloadButton`), the review step (counts card, sample table, `ImportRowErrors`, confirm dialog with `importConfirmText`), and `ImportProgress` (with the result). It calls `deriveImportStep`. See the props below | BR23 |
| `deriveImportStep(input)` in `import-step.ts` | Pure function: `{file, preview, importId, status}` → `idle` ∣ `uploading` ∣ `previewing` ∣ `executing` ∣ `done` | FT05 |

`ImportWizard` props (the module page maps its hooks to these; the generated types come from the shared schemas):

| Group | Props | Purpose |
|---|---|---|
| Frame | `title`, `onBack` or `backHref` | Header and "Kembali" |
| Upload | `template {href, filename}`, `rules {maxBytes, maxRows, requiredHeaders}`, `onFile(file)`, `isUploading`, `uploadError` | `CsvUploadPanel` |
| Review | `preview` (`ImportPreview`, or none), `messages` (issue code to text), `columnLabels?`, `onExecute()`, `isExecuting`, `executeError`, `onRestart()` | Counts, paged issues, confirm, "Unggah Ulang" |
| Run | `status` (`ImportRunStatus`, or none), `statusError`, `onRetryStatus()` | `ImportProgress` and the result |
| Slots | `uploadExtra?` (above the file chooser: for example a company or location choice), `previewSummary?(preview)` (extra counts or the mode choice), `sampleColumnLabels?`, `renderResult?(result)` (module extras in the result) | Feature-specific columns and labels |

The wizard holds no server state and owns the step logic: it has no `step` prop and no step callback, the step comes only from `deriveImportStep` of `preview` and `status`, and `onExecute` is called only by the confirm button of the dialog in the review step. A module cannot skip the review. The module hook owns the mutations and the status query (`importStatusPollInterval`) and invalidates its list keys once per `import_id`. A slot never changes the step. The employee import does not use the wizard (BR20). Its adoption (employee README → Import platform adoption delta) uses `CsvUploadPanel`, `TemplateDownloadButton`, and the message helpers only.

BFF helpers (new, FE track):

| File | Purpose |
|---|---|
| `apps/web/src/lib/import-file-route.server.ts` | `handleCsvUpload(deps, request, rule)`: CSRF, session, declared length, one `file`, size, `.csv` name or `text/csv`, forward the file and only the text fields that the route rule `fields` lists (each at most 2,048 bytes; any other field is refused with 400). `handleCsvDownload(deps, request, rule)`: GET a raw body and stream it with the API headers (`Content-Disposition`, `Content-Type`). Both reuse `isCsrfAllowed`, `callAsSession`, and the `respond` and `refuse` helpers of `features/me/file-route.server.ts` (an additive export) |
| `apps/web/src/lib/session-call.server.ts` | One new raw-body call that the download helper uses. The file has none today |
| `apps/web/src/lib/import-upload.ts` | `uploadCsv<TData>(path, file, fields?)`: the browser side, like `postFile` of `features/me/file-upload.ts`, but generic over the success data. `fields` is an optional map of text fields that travel with the file (BR25) |
| `apps/web/src/app/api/files/<module>-import*.ts` | One thin route file per module upload and download (module tracks write them) |

The `me` file route stays as it is. Its `FILE_RULES` are image-only, so the CSV route is a sibling that shares the helpers (surgical change, Coding guidelines 6).

## 5. Wiring owned by the platform plan

- `apps/api/internal/platform/jobs/jobs.go`: constant `KindImportRunCleanup`.
- `apps/api/cmd/worker/jobs.go`: call `importrun.RegisterCleanup` in `buildJobs`.
- `apps/api/sqlc.yaml`: entry for `internal/platform/importrun/queries.sql`.
- A module plan owns its own kind constant, `RegisterJobs` call, `uploadPaths` entry, and route mount.
