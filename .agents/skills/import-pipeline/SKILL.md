---
name: import-pipeline
description: File import end to end, backend and frontend in one skill — upload a CSV, parse and validate it in the API, cache the preview in Redis per owner, execute it in a BullMQ worker behind a Redis lock, and poll status, progress, and result; plus the @hris/shared contract, the upload → preview → execute → result wizard, the polling query, permission keys, tests, and plan task rows. Use when you add or change any file import (preview/execute/status endpoints, *-import.queue.ts, *-import.worker.ts, bulk/bulk.upsert.ts, features/**/import/, an import wizard route), when a plan needs import task rows, or when the user says "import CSV", "import Excel", "upload file data", "bikin fitur import", "tambah import", "preview import", "progress import", "import macet", "import gagal".
---

# Import Pipeline (backend + frontend)

Every row import into Postgres uses one pipeline: **preview → execute → status**. A synchronous
`createMany` in a request is forbidden. Large files hit the HTTP timeout, a retry is not
idempotent, and the user sees no progress.

```
FE upload (multipart "file") → POST /import/preview   → parse + zod + batched DB checks → Redis cache (owner, TTL) → 201
FE preview table             → GET  /import/preview/:import_id → owner only, else 404
FE execute (mode)            → POST /import/execute   → Redis lock → cache check → enqueue (jobId = import_id) → 202
worker (src/worker.ts)       → parse payload → read cache → chunked bulk upsert → progress → result
FE polling                   → GET  /import/status/:import_id → state + progress + result, owner only
```

**Outlet JSON variant.** The outlet Sales/BARDAT upload (`apps/api/src/modules/application/outlet/upload/`)
is the one exception. It is **preview → execute without a worker or a status step**: the API
reads a JSON file (`GetUploadedJsonFile`), keeps the preview session in Redis per owner, and
`execute` writes the rows synchronously to local JSON storage (`src/lib/outlet-json-storage.ts`,
`atomic-json-file.ts`: Redis period lease, file mutex, revision and master recheck, atomic
rename, replay receipt). It writes no Postgres rows. Use it as the reference only for a new
upload into that storage; the CSV, BullMQ, and status rules below do not apply to it.

**File types.** The CSV pipeline accepts **CSV only** today (`GetUploadedFile` MIME allowlist in
`apps/api/src/lib/get.file.ts`; tests assert that `.xlsx` gets 400). XLSX import is not
built. If a user needs it, it is an open decision: parse in the worker, never in the API (C01).

## 1. When to use

Use it for:
- A new import of rows into one module (master data, stock, issuance, recipe).
- A change to an import contract, header, row rule, mode, lock, worker, or wizard.
- A plan that has an import feature.

Do not use it for:
- A single-file document upload (PO term documents, attachments) → `file-upload`. The outlet
  Sales/BARDAT JSON upload is a data import (Outlet JSON variant above) and stays in this skill;
  `file-upload` owns only the multipart helper it shares (`src/lib/get.file.ts`).
- A CSV or print download → `export-csv`.
- A Google Sheets mirror after the import → `sheet-sync` (the worker only enqueues one resync-all).

**Tier:** `references/cross-track-common.md` → Tier. An import with its wizard is **Full**.

## 2. Shared contract

Both tracks import these from `packages/shared/src/<module>/<scope>/import/import.schema.ts`.
Template: `templates/import.schema.md`.

| Item | Standard | Example |
|---|---|---|
| Header map | `<X>_IMPORT_HEADERS` (UPPERCASE, space-exact); also the export headers. Before a design names a new column, read the existing header list of that import (L515) | `SUPPLIER_IMPORT_HEADERS` |
| Required headers | `<X>_IMPORT_REQUIRED_HEADERS` array, shown in the upload step | `FG_RECIPE_IMPORT_REQUIRED_HEADERS` |
| Row schema | `<X>ImportRowSchema`, keys = header strings, no `z.coerce` (H02) | `FGRecipeImportRowSchema` |
| Preview response | `Response<X>ImportPreviewSchema`: `import_id` (uuid), counts, `rows[]` with `row_number` and `errors[]` | `ResponseFGRecipeImportPreviewSchema` |
| Execute body | `Request<X>ImportSchema`: `{ import_id: z.uuid(), mode }` | `RequestFGRecipeImportSchema` |
| Param | `Param<X>ImportSchema`: `{ import_id: z.uuid() }` | `ParamFGRecipeImportSchema` |
| Mode enum | `<X>ImportModeSchema` (`skip`/`update`, or `replace`/`append`) | `RecipeImportModeSchema` |
| State enum | `queued` \| `active` \| `completed` \| `failed` | `RecipeImportStateSchema` |
| Enqueue response | `{ import_id, state }`, status 202 | `ResponseEnqueueFGRecipeImportSchema` |
| Status response | `{ import_id, state, progress 0–100, attempts_made, failed_reason, result }` | `ResponseFGRecipeImportStatusSchema` |
| Result | counters + per-row or per-group reasons | `ResponseFGRecipeImportResultSchema` |
| Permission key | `<module>:<scope>:import`, or the module `write`/`create` key | `inventory:fg-issuance:import` |

Backend-only (not in `@hris/shared`): the queue name in `QUEUES` (`apps/api/src/config/queue.ts`),
the job payload schema (ids, mode, actor email, hash, counts; J04), the Redis key prefix, and
`IMPORT_MAX_ROWS`.

Error codes the wizard handles: 400 bad file, header, or expired preview; 403; 404 foreign or
expired `import_id`; 409 lock held or different request; 413 file or rows over the limit
(when the route uses `GetUploadedFile(c, 413)`).

**Contract-lock order** (flow §6.2, `references/plan-rows.md` T1). The `contract` task commits,
before any `fe` task starts:
1. The migration, for any change that needs one: a Prisma schema change (table, column, index, constraint) or SQL only (`CHECK`, backfill; D01).
   Add `schema.prisma` when it changes. Both go in the one contract-lock commit.
2. `import.schema.ts` and `import.schema.test.ts` in `packages/shared`.
3. The permission key in `packages/shared/src/rbac/permissions.ts` (and the RBAC seed).

The `be` track mounts `import.route.ts` (plan-rows T4; `references/cross-track-common.md` → Contract lock).

## 3. Backend

Details and code: `references/backend.md`. Order:

| Layer | File | Skill |
|---|---|---|
| Schema re-export | `<scope>/import/import.schema.ts` (`export *` from shared + payload schema) | `backend-module` |
| Parse + preview | `import.service.ts` → `preview`, `getPreview` | `backend-endpoint` |
| Execute + status | `import.service.ts` → `execute` (lock, enqueue), `getStatus` | `backend-jobs` |
| Controller + route | `import.controller.ts` (201/200/202/200), `import.route.ts` | `backend-endpoint`, `backend-auth` |
| Queue + worker | `queue/<x>-import.queue.ts`, `queue/<x>-import.worker.ts`, `src/worker.ts` | `backend-jobs` |
| Bulk write | `bulk/bulk.upsert.ts` (one SQL statement per chunk of 500) | `backend-database` |
| Tests | `apps/api/src/test/<module>/<scope>/import/` | `backend-testing` |

## 4. Frontend

Details and code: `references/frontend.md`.

| Layer | File | Skill |
|---|---|---|
| Service | `features/<module>/<scope>/import/import.service.ts`: `preview(file)` (FormData), `getPreview`, `execute`, `getStatus`; parse each response with the shared schema | `frontend-api-client` |
| Queries | `import.queries.ts`: `preview(id)`, `status(id)` with `skipToken` and `refetchInterval` | `frontend-api-client` |
| Hooks | `use.import.ts`: `useAction<X>Import`, `use<X>ImportStatus`, `use<X>ImportWizard` | `frontend-api-client` |
| Route | `app/(application)/<module>/<scope>/import/index.tsx` with `requirePermission` | `frontend-route`, `frontend-auth` |
| Components | `import/components/index.tsx` + `sections/{upload,preview,execute,result}-section.tsx` | `frontend-ui` |
| Entry button | `<Can perm={…import}>` + `Link` to the import route on the list page | `frontend-auth` |
| Tests | `apps/web/src/test/<module>/<scope>/import/` | `frontend-testing` |

Wizard states: `idle` (no file) → `uploading` (preview pending) → `previewing` (rows shown,
mode chosen) → `executing` (polling) → `done` (completed or failed, result shown). `error` is
a message on any step. The wizard never leaves `previewing` when `valid` is 0.

After `completed` (and after `failed`, because a chunk can already be written), invalidate the
module root keys once per `import_id` (FD05).

## 5. Tests

Common rules: `references/cross-track-common.md` → Tests and QA. List: `references/tests.md`.

- BE: preview happy path, invalid rows, row cap, header missing, foreign owner 404, execute lock
  409, execute without cache 400 or 404, two parallel executes → one job, status 404, worker
  process function with a fake job, bulk upsert against the test database. Never mock Prisma (T04).
- Shared: row schema parse and reject, boundary values, header constants.
- FE logic: service request mapping (FQ07), `skipToken` gate, polling stops at terminal states
  and on 401/403/429, wizard state transitions, invalidation after `completed`.
- QA black box (`docs/qa/`, plan row T10): the cases of `references/tests.md` → QA black box cases.
  No new UIT document (`feature-plan` rule 5).

## 6. Plan task rows

Copy and adapt: `references/plan-rows.md`.

## 7. Checklist

- [ ] Contract in `@hris/shared` only; BE re-exports; FE has no local header or DTO mirror (H01, FD01, FT02).
- [ ] Every route has its own `requirePerm`; the FE route guard uses the execute key (S01, FS01).
- [ ] Upload passes `GetUploadedFile` (multipart, 10 MB, CSV MIME) before parse (S06, S19).
- [ ] Row cap checked before row validation; DB checks batched with `in` (D09).
- [ ] A row matches its record by a unique, non-null column; add the record id when the code can be null (L248).
- [ ] Preview cache and job status are owner-scoped; foreign id → 404 (S05).
- [ ] Execute: lock `SET … EX … NX`, released on every error; `jobId = import_id` (J03).
- [ ] Payload holds ids, mode, actor email only; worker parses it first (J04, J06).
- [ ] Bulk write uses `Prisma.sql` + `Prisma.join`, chunked, one transaction per chunk (D04, D03).
- [ ] `executeHandler` calls `logActivity` (S02).
- [ ] FE polling stops at `completed`/`failed` and on 401/403/429; uses `skipToken` (FD10, FS08).
- [ ] FE shows loading, error, and empty states; submit disabled while pending (FU04).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| `createMany` in the request | Enqueue a job; return 202 |
| Rows or file content in the job payload | Rows stay in the Redis cache; payload holds the id (J04) |
| `prisma.x.upsert()` in a loop | One `INSERT … ON CONFLICT` per chunk (D09) |
| `Prisma.raw` with string concatenation | `Prisma.sql` + `Prisma.join` (D04) |
| Read `job.returnvalue` without an owner check | Compare the payload actor email; else 404 (S05) |
| Return `job.failedReason` raw | Return a fixed Indonesian message (E04) |
| Local `ImportMode` type or header array in `apps/web` | Import from `@hris/shared` (FD01) |
| `enabled: !!id` in the query factory | `queryFn: id ? … : skipToken` (FD10) |
| `useEffect` to copy status into a step state | Derive the step during render (FT05) |
| Native `<progress>`; a visible native file input | `@/components/ui/progress`; a hidden `type="file"` input opened by a shadcn `Button` (`file-upload` frontend, FU01) |

Canonical implementations and the drift between the nine imports: `references/reference-implementations.md`.
