---
name: import-pipeline
description: 'File import in the Go API and the web BFF: upload and validate a CSV, cache the preview, execute in a River job behind a unique job, poll the status, and the import wizard. Use to add or change an import; "import CSV", "preview import", "import macet".'
---

# Import Pipeline (backend + frontend)

**Pattern (no HRIS implementation yet).** No HRIS module has an import. This skill describes the
target design for the Go API and the BFF. The first import becomes the reference
(`references/reference-implementations.md`). Do not invent a symbol: copy the real primitives
that `references/reference-implementations.md` lists.

**Shared platform (planned, plan `docs/plans/2026-12-23-csv-import-platform.md`).** A new import
does not write its own parser, template writer, progress record, or upload screen. It uses the
platform that `docs/modules/import-platform/README.md` designs:

| Need | Platform part (names only; the paths come with the platform branch) |
|---|---|
| Read the file: limits, BOM, separator, header, `#` comment rows, formula check, row issues | Go package `csvimport`: `ReadUpload`, `Read`, `CheckRow`, `Issues` |
| Template download (BOM, CRLF, header, `#` example row) | `csvimport.ServeTemplate` |
| Preview snapshot, state, progress, result, chunk resume, cleanup | Go package `importrun`: `Store`, `RunChunks`, `HandleWorkError`, `ToStatus` |
| Wire types of issue, preview, enqueue, status, result | Spec schemas `ImportRowIssue`, `ImportPreview`, `ImportEnqueued`, `ImportRunStatus`, `ImportRunResult` |
| Upload, template button, loader with result, row error table | Web parts `CsvUploadPanel`, `TemplateDownloadButton`, `ImportProgress`, `ImportRowErrors` in `apps/web/src/components/import/` |

A module keeps its columns, row rules, bulk write, job args, worker, routes, and permission key.
The platform always queues; a module that wants a synchronous path proves its row cap in its own
design. The employee import keeps its own batch tables and adopts the reader, the template writer,
the issue shape, and the web parts only. Until the platform merges, the sections below are the
pattern. After it merges, `references/reference-implementations.md` names the real symbols.

Every row import into Postgres uses one pipeline: **preview → execute → status**. A synchronous
bulk insert in a request is forbidden. Large files hit the HTTP timeout, a retry is not
idempotent, and the user sees no progress.

```
Browser upload (multipart "file") → BFF file route → POST /import/preview → parse + validate + batched DB checks → cache (owner, TTL) → 201
Browser preview table            → BFF server function → GET /import/preview/{import_id} → owner only, else 404
Browser execute (mode)           → BFF server function → POST /import/execute → River InsertTx (unique by import_id) → 202
River worker (apps/api/cmd/worker) → read cache → chunked bulk upsert → progress → result
Browser polling                  → BFF server function → GET /import/status/{import_id} → state + progress + result, owner only
```

**File types.** The pipeline accepts **CSV only**. XLSX import is an open decision. If a user
needs it, parse it in the worker, never in the API request (C01).

## 1. When to use

Use it for:
- A new import of rows into one module (master data, employees, attendance, balances).
- A change to an import contract, header, row rule, mode, worker, or wizard.
- A plan that has an import feature.

Do not use it for:
- A single-file document upload (contract documents, attachments) → `file-upload`.
  `file-upload` owns the multipart rules that this skill reuses.
- A CSV or print download → `export-csv`.
- A Google Sheets mirror after the import → `sheet-sync`.

**Tier:** `references/cross-track-common.md` → Tier. An import with its wizard is **Full**.

## 2. Shared contract

Both tracks read these from the OpenAPI spec in `packages/contract/openapi/` (ADR 0032).
Template: `templates/import.schema.md`. The BFF and the wizard import generated types through
`apps/web/src/lib/contract-types.ts`. No local copy of a wire type exists.

| Item | Standard | Example (pattern) |
|---|---|---|
| Header list | One ordered list per import (UPPERCASE, space-exact). The export uses the same list. Read the existing list before you add a column (L515) | `EMPLOYEE_IMPORT_HEADERS` |
| Required headers | A subset, shown in the upload step | `required_headers` |
| Preview response | `import_id` (uuid), counts, `rows[]` with `row_number` and `errors[]` | `ResponseEmployeeImportPreview` |
| Execute body | `{ import_id, mode }` | `RequestEmployeeImport` |
| Mode enum | `skip`/`update`, or `replace`/`append` | `EmployeeImportMode` |
| State enum | `queued` \| `active` \| `completed` \| `failed` | `EmployeeImportState` |
| Enqueue response | `{ import_id, state }`, status 202 | `ResponseEnqueueEmployeeImport` |
| Status response | `{ import_id, state, progress 0–100, attempts_made, failed_reason, result }` | `ResponseEmployeeImportStatus` |
| Result | counters + per-row or per-group reasons | `ResponseEmployeeImportResult` |
| Permission key | `<module>:<scope>:import` in `packages/contract/permissions.yaml`, or the module `write` key | `employee:import` |

Go-only (not in the spec): the job kind constant in `apps/api/internal/platform/jobs/jobs.go`,
the River args struct (ids, mode, actor email, hash; J04), the cache key prefix, and the row cap.

Error codes the wizard handles: 400 bad file, header, or expired preview; 403; 404 foreign or
expired `import_id`; 409 an import already runs or another mode; 413 file or rows over the limit.

**Contract-lock order** (flow §6.2, `references/plan-rows.md` T1). The `contract` task commits,
before any `fe` task starts:
1. The goose migration in `apps/api/migrations/`, when the import needs a table (for example a result table; D01).
2. The OpenAPI paths and schemas, and the permission key.
3. `bun run --cwd packages/contract gate`. Commit the generated files with the spec.

The `be` track mounts the routes (`references/cross-track-common.md` → Contract lock).

## 3. Backend

Details and code: `references/backend.md`. Order:

| Layer | File | Skill |
|---|---|---|
| Routes | `apps/api/internal/modules/<module>/routes.go` (four import routes) | `backend-endpoint`, `backend-auth` |
| Parse + preview | `import_preview.go`: upload, parse, validate, cache | `backend-endpoint` |
| Execute + status | `import_execute.go`: `InsertTx`, unique job, status from `JobGet` | `backend-jobs` |
| Job | `import_job.go`: args, `InsertOpts`, worker, `RegisterJobs` | `backend-jobs` |
| Bulk write | `queries.sql` (one `INSERT … ON CONFLICT` per chunk of 500), sqlc `store/` | `backend-database` |
| Wiring | `apps/api/cmd/worker/jobs.go` (add the `RegisterJobs` call), `uploadPaths` in `apps/api/internal/app/app.go` | `backend-jobs` |
| Tests | `apps/api/internal/modules/<module>/*_test.go` | `backend-testing` |

## 4. Frontend

Details and code: `references/frontend.md`.

| Layer | File | Skill |
|---|---|---|
| BFF file route | `apps/web/src/app/api/files/<import>.ts`: CSRF, session, limits, forward the file (pattern of `file-upload`) | `frontend-api-client` |
| Server functions | `features/<module>/import/import.functions.ts`: `getPreview`, `execute`, `getStatus` through `bffCall` | `frontend-api-client` |
| Service | `import.service.ts`: `preview(file)` through the file route; the others call the server functions | `frontend-api-client` |
| Queries | `import.queries.ts`: `preview(id)`, `status(id)` with `skipToken` and `refetchInterval` | `frontend-api-client` |
| Hooks | `use.import.ts`: `useAction<X>Import`, `use<X>ImportStatus`, `use<X>ImportWizard` | `frontend-api-client` |
| Route | `apps/web/src/app/(application)/<module>/import/` with `requirePermission` | `frontend-route`, `frontend-auth` |
| Components | `features/<module>/import/components/` with `apps/web/src/components/import/` parts | `frontend-ui` |
| Entry button | `<Can perm={…import}>` + `Link` to the import route on the list page | `frontend-auth` |
| Tests | `apps/web/src/test/<module>/import/` | `frontend-testing` |

Wizard states: `idle` (no file) → `uploading` (preview pending) → `previewing` (rows shown,
mode chosen) → `executing` (polling) → `done` (completed or failed, result shown). `error` is
a message on any step. The wizard never leaves `previewing` when `valid` is 0.

After `completed` (and after `failed`, because a chunk can already be written), invalidate the
module root keys once per `import_id` (FD05).

## 5. Tests

Common rules: `references/cross-track-common.md` → Tests and QA. List: `references/tests.md`.

- Go: preview happy path, invalid rows, row cap, header missing, foreign owner 404, execute with a
  running import 409, execute without cache 400 or 404, two parallel executes → one job, status 404,
  worker `Work` with a fake job, bulk upsert on the test database. Never mock the database (T04).
- BFF: the file route refusals, the server function arguments (FQ07), the `skipToken` gate, polling
  stops at terminal states and on 401/403/429, wizard transitions, invalidation after `completed`.
- QA black box (`docs/qa/`, plan row T10): the cases of `references/tests.md` → QA black box cases.

## 6. Plan task rows

Copy and adapt: `references/plan-rows.md`.

## 7. Checklist

- [ ] The contract lives in the OpenAPI spec only. The BFF has no local header list or DTO mirror (H01, FD01, FT02).
- [ ] Every route has its own `RequirePerm`; the FE route guard uses the execute key (S01, FS01).
- [ ] The upload route has a `BodyLimit` and a path in `uploadPaths` (S06, S19).
- [ ] Row cap checked before row validation; DB checks batched with `= ANY($1)` (D09).
- [ ] A row matches its record by a unique, non-null column; add the record id when the code can be null (L248).
- [ ] Preview cache and job status are owner-scoped; foreign id → 404 (S05).
- [ ] Execute: `InsertTx` with a unique job by `import_id`; a duplicate gives 409 or the retained job (J03).
- [ ] River args hold ids, mode, actor email only; the worker validates them first (J04, J06).
- [ ] Bulk write uses one statement per chunk, one `db.InTx` per chunk (D03, D09).
- [ ] The execute handler writes the activity log (S02).
- [ ] The BFF polling stops at `completed`/`failed` and on 401/403/429; it uses `skipToken` (FD10, FS08).
- [ ] The wizard shows loading, error, and empty states; submit is disabled while pending (FU04).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Bulk insert in the request | Insert a River job; return 202 |
| Rows or file content in the job args | Rows stay in the cache; args hold the id (J04) |
| One upsert per row in a loop | One `INSERT … ON CONFLICT` per chunk (D09) |
| A SQL string built from input | A `queries.sql` statement with parameters |
| Read a job without an owner check | Compare the args actor email; else 404 (S05) |
| Return the raw River error text | Return a fixed Indonesian message (E04) |
| Browser code that calls the Go API | A BFF file route and server functions (ADR 0033) |
| Local `ImportMode` type or header array in `apps/web` | Import the generated type (FD01) |
| `enabled: !!id` in the query factory | `queryFn: id ? … : skipToken` (FD10) |
| `useEffect` to copy status into a step state | Derive the step during render (FT05) |
| Native `<progress>`; a visible native file input | `@/components/ui/progress`; a hidden `type="file"` input opened by a shadcn `Button` |

Primitives and the target list: `references/reference-implementations.md`.
