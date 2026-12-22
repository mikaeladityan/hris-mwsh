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
- Web: `TemplateDownloadButton`, `CsvUploadPanel`, `ImportProgress`, `ImportRowErrors`, `deriveImportStep`, and the BFF helpers for a CSV upload route and a raw download route.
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
| BR5 | A blank line is skipped. A row whose first cell starts with `#` is a comment row and is skipped. A row with a wrong cell count gives 400 `IMPORT_FILE_INVALID` with the line number. A parse error, a NUL byte, or no data row gives the same error. | Employee BR24, BR27 | `csvimport.Read` | planned |
| BR6 | `row_number` is the source line of the file. The header line is row 1. Skipped rows keep their line numbers. | L405 | `csvimport.Read` | planned |
| BR7 | A cell that starts with `=`, `@`, a tab, or a carriage return gives the row issue `FORMULA_CHARACTER`. A cell that starts with `+` or `-` gives the same issue, unless the whole cell is a number or a phone number (digits, spaces, and `.,-()` after one optional sign). | OWASP CSV injection; user brief | `csvimport.CheckFormula` | planned |
| BR8 | A row issue is `{row_number, column, code, severity}`. Severity is `ERROR` or `WARNING`. The API keeps the first 200 issues and the exact counts. It sends no free text. The web maps `code` to an Indonesian message. | Employee design (issues with code and message map); E04 | `csvimport.Issues`, `ImportRowErrors` | planned |
| BR9 | The template is UTF-8 with a BOM and CRLF line ends. It has the header row, then comment rows (a `#` marker row, an example row). The first cell of each comment row starts with `#`, so an unedited template never imports its example. The template route needs the import key and writes no activity line. | User requirement; employee BR27 | `csvimport.WriteTemplate`, module route | planned |
| BR10 | A run belongs to one module, one import type, and one owner email. A read or execute of a run with another owner, module, or type is 404. | S05 | `importrun.Store.Get` | planned |
| BR11 | Execute always runs in a River job. The platform has no synchronous path. The job is unique by `import_id`, and `InsertTx` commits it with the run state change and the activity line. A module that wants a synchronous path proves the row cap in its own design. | User requirement; skill J01–J03 | module service, `importrun.Store.Enqueue` | planned |
| BR12 | The run state is `previewed`, `queued`, `active`, `completed`, or `failed`. The contract shows `queued`, `active`, `completed`, `failed`. The status of a `previewed` run is 404. Progress is 0 to 100 and equals the finished chunks of the total. | Skill contract; J10 | `importrun` | planned |
| BR13 | A chunk write and its progress update commit in one transaction. A retried job starts at `chunks_done`, so a chunk never writes twice. | Skill: resume; D03 | `importrun.RunChunks` | planned |
| BR14 | A job that cannot succeed (`INVALID_PAYLOAD`) is cancelled at once. Another error retries. The last attempt marks the run `failed` with a fixed `failed_code`. The API never returns the raw error. | J05; E04 | `importrun.HandleWorkError` | planned |
| BR15 | The row payload (valid rows as JSON) is stored in the run row, never in the job args. The job args hold `import_id` and the actor email only. The payload is set to null at `completed` and at `failed`. | J04 | `importrun` | planned |
| BR16 | A `previewed` run expires after 30 minutes. A finished run is kept 7 days, so the user can read the result later. A daily periodic job deletes both. | J10; [Guessing] the two durations are proposals | `importrun` cleanup job | planned |
| BR17 | Business limits (row cap, file size) are Settings parameters of the module, with defaults. The module reads them and passes them to the reader. The platform reads no parameter. | User requirement; `hris-tanpa-hardcode` | module | planned |
| BR18 | The web parts call no API. The module passes the data and the callbacks. The browser reaches the Go API only through a BFF file route (upload), a BFF raw download route (template), and server functions (the rest). | ADR 0033 | web | planned |
| BR19 | The loader polls the status every 1,000 ms. It stops at `completed` and `failed`, and on 401, 403, and 429. | `import-status-poll.ts` | `ImportProgress`, query factory | planned |
| BR20 | The employee import keeps its own batch tables and states. It adopts only the reader, the template writer, the issue shape, and the web parts. The adoption is a follow-up row in the PRD. | Task decision | PRD row | planned |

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
| AC8 | BR7 | Given the cells `-5` and `+62 812-555`, when the module checks the row, then no issue | – | Go test |
| AC9 | BR9 | Given a template download, when the file is read, then it starts with the BOM, uses CRLF, and every extra row starts with `#` | upload step | Go test; QA black box |
| AC10 | BR10 | Given a run of account A, when account B reads its status, then 404 | – | Go test |
| AC11 | BR11 | Given two parallel execute calls of one `import_id`, when both finish, then one job exists | – | Go test (in each module plan) and `importrun` test |
| AC12 | BR13 | Given a job that failed after chunk 2 of 5, when River retries, then chunks 3 to 5 write and chunks 1 and 2 do not write again | – | Go test with a forced error |
| AC13 | BR14 | Given a job with a cancelled payload, when it runs, then the run is `failed` with `INVALID_PAYLOAD` and no retry | – | Go test |
| AC14 | BR16 | Given a `previewed` run older than 30 minutes, when the cleanup job runs, then the run row is deleted | – | Go test |
| AC15 | BR19 | Given a status `active`, when the loader polls, then it shows the progress bar with `aria-live`; given `completed`, then polling stops and the counters show | execute and result steps | UI test; logic test of the poll |
| AC16 | BR8 | Given 450 row issues, when the preview shows, then the table shows the first 200, the exact count of 450, and the line "Menampilkan 200 dari 450 masalah" | preview | UI test |
| AC17 | BR18 | Given a CSV file over the client limit, when the user picks it, then the panel shows the limit message and sends nothing | upload step | UI test |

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

ASSUMPTION rows (design choices of the author; the user may change them):

| ID | Assumption | Status |
|---|---|---|
| A1 | The platform always queues. No synchronous path. | Open: Q2 |
| A2 | State and payload live in Postgres table `import_runs`, not in Redis. | Open: Q1 |
| A3 | The leading `+` and `-` rule of BR7. | Open: Q3 |
| A4 | The preview holds up to 10 sample rows in the shared schema. | Open: Q4 |
| A5 | Retention of 30 minutes (preview) and 7 days (finished run). | Open: Q6 |
| A6 | The issue table is bounded (200) and paged on the client. | Open: Q5 |

## Open design questions

The user decides these. The text gives the recommendation and its reason.

| ID | Question | Recommendation | Why |
|---|---|---|---|
| Q1 | Where does the preview payload and the run state live? 1 = Postgres `import_runs` (one table, owner scope, progress, result for 7 days). 2 = Redis for the payload with a TTL, and the result in River output. | 1 | Survives a restart, gives J10 retention, one place to read. A 10 MiB file stays a few MiB of JSON for a capped row count |
| Q2 | Does any import get a synchronous path for a very small file? 1 = no, always queue. 2 = yes, below a row cap that the module design proves. | 1 | One screen flow and one test path. A queue job on a small file ends in about one poll |
| Q3 | A cell that starts with `+` or `-`: 1 = reject unless it is a number or phone number. 2 = reject always. | 1 | Phone numbers (`+62…`) and negative numbers are valid data |
| Q4 | Does the shared preview carry sample rows? 1 = up to 10 rows (`headers` + `sample_rows`). 2 = counts and issues only. | 1 | A generic preview table needs no module code. The employee import keeps its own row list |
| Q5 | List loading mode of the issue table (`AGENTS.md` → Open decisions). 1 = client paging, 20 per page (default). 2 = infinite scroll. 3 = infinite plus virtual list. | 1 | The list is capped at 200 items |
| Q6 | Retention: previewed run 30 minutes, finished run 7 days. Change? | Keep | Short enough to bound storage, long enough to read a result next day |
| Q7 | Should the platform also hold a shared `useImportWizard` hook? 1 = no, only the pure `deriveImportStep` function. 2 = a full hook. | 1 | The hook ties to the module mutations; the pure function removes the duplicated step logic only |
