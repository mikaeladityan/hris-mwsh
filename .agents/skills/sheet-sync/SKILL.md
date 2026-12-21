---
name: sheet-sync
description: 'One-way Google Sheets mirror (DB → sheet) across backend and frontend — GoogleSheetsClient (src/lib/google-sheets.ts, googleapis), the <X>_SHEET_SYNC_ENABLED kill switch, the sheet BullMQ queue and worker (per-record upsert/delete, resync-all with chunked writes and progress), the header contract shared with the import headers, the <X>SheetSyncFailure table, the four /sheet endpoints (resync/:slug, resync-failed, resync-all, resync-all/status), and the frontend Sheet link button, sync drawer, polled progress bar, and 503/409/404 handling. Use when you add a sheet mirror to a module, change sheet columns, debug a stuck or failed resync, or when the user says "sync ke Google Sheet", "spreadsheet", "resync sheet", "sheet tidak update", "header sheet mismatch", "tombol Sheet", "Sync Sheet".'
---

# Google Sheets Mirror

The sheet is a read copy of the database for users who work in Google Sheets. Data flows one way:
DB → sheet. The sheet never writes back. A sheet failure never fails the business change.

| Reference | Read when |
|---|---|
| `references/backend.md` | You add or change the queue, worker, service, routes, failure table, or env |
| `references/frontend.md` | You add or change the Sheet link button, the sync drawer, or the hooks |
| `references/implementations.md` | You need the canonical files, the drift list, and the test files |

## 1. When to use

Use this skill for:
- a new mirror for a module (today: FG, RM, suppliers, fragrance suppliers);
- a new, removed, or renamed sheet column;
- a stuck resync, a header mismatch, or open sync failures.

Do not use it for:
- a CSV import from a sheet export → `import-pipeline`;
- a CSV download → `export-csv`;
- a generic queue question → `backend-jobs`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. A new mirror adds a queue,
a Prisma model, env keys, and endpoints. A column change that edits the `@hris/shared`
header contract is **Full** when the web app uses that contract (flow §2: a shared contract
used by both apps); the import headers change with it. It is Standard only when one track
changes and no shared contract changes.

## 2. Shared contract

The `contract` task commits the header constants, the response schemas, the state enum, the
Prisma model, and the permission keys before the `fe` task starts (flow §6.2, H07). The queue
name and the backend env belong to the `be` track after the lock; the frontend env belongs to the
`fe` track. Both tracks read every row of this table.

| Item | Source | Notes |
|---|---|---|
| Header constants | `packages/shared/src/<module>/import/import.schema.ts` (`FG_SHEET_HEADERS`, `SUPPLIER_IMPORT_HEADERS`) | One source for import, export, and sheet. Column A = `SLUG` |
| Response schemas | `packages/shared/src/<module>/sheet/sheet.schema.ts` | `Param…SheetSchema { slug }`, `ResponseResyncOne…`, `ResponseResyncFailed… { enqueued, total }`, `ResponseResyncAll… { jobId, state: "queued" }`, `ResponseResyncAllStatus… { jobId, state, synced, total, percent }` |
| State enum | `<X>_SHEET_RESYNC_STATES` in the same file | `queued`, `active`, `completed`, `failed`, `delayed`, `waiting-children`, `prioritized`, `unknown`. Use `z.enum`, not `z.string()` (G12) |
| Prisma model | `<X>SheetSyncFailure` in `apps/api/prisma/schema.prisma` | `<x>_id`, `action`, `error_message` (≤ 4,000), `attempt_count`, `last_attempted_at`, `resolved_at`, indexes on id, `resolved_at`, and both |
| Queue name | `QUEUES.<X>_SHEET_SYNC` in `apps/api/src/config/queue.ts` | `<module>-sheet-sync` (J07) |
| Env | `apps/api/src/config/env.ts` | `<X>_SHEET_SYNC_ENABLED` (default false), `GOOGLE_<X>_SHEET_ID`, `GOOGLE_<X>_TAB_NAME`; shared `GOOGLE_SERVICE_ACCOUNT_EMAIL`, `GOOGLE_PRIVATE_KEY` (S04) |
| Frontend env | `apps/web/.env.example` | `VITE_GOOGLE_<X>_SHEET_URL` (public URL only, FS05) |
| Permission keys | Existing module keys | Write key for the three POST routes; read key for the status GET |
| Status codes | Routes | 202 enqueued · 404 record or job not found · 409 resync already running · 503 sync disabled or header mismatch |

Contract-lock order:
1. Migration for `<X>SheetSyncFailure` (`backend-database`).
2. Shared sheet schema + test; header constants already exist in the import schema.
3. Run the contract gates (flow §6.2 step 4). Commit. Record the SHA.

The contract track never writes `apps/web/`. The `fe` track adds `VITE_GOOGLE_<X>_SHEET_URL` to
`apps/web/.env.example` and the FS05 allow list after the lock. That rule lists only FG and RM
URLs today; ask the user before you add a new one.

## 3. Backend

Details: `references/backend.md`. Files live in `apps/api/src/modules/application/<module>/sheet/`.

| Layer | File | Skill | Rules |
|---|---|---|---|
| Schema | `sheet.schema.ts`: re-export shared + BE-internal job payload union | `backend-jobs` | H01, J04 |
| Utils | `sheet.utils.ts`: `<x>ToDataRow(record): string[]`, pure, one comment per column | `backend-jobs` | S18 |
| Queue | `sheet.queue.ts`: lazy `getQueue()`, `enqueue<X>SheetSync`, `enqueue<X>SheetResyncAll` | `backend-jobs` | J03, J05, J07, G06 |
| Service | `sheet.service.ts`: `handle`, `processResyncAll`, `resyncOne`, `resyncFailed`, `resyncAll`, `getResyncAllStatus` | `backend-jobs`, `backend-database` | J10, D09, C05 |
| Worker | `sheet.worker.ts`: parse `job.data`, call the service, record final failure | `backend-jobs` | J01, J06 |
| Hook | `void enqueue<X>SheetSync(...)` after each CRUD write; import worker calls resync-all | `backend-jobs` | C03, J02 |
| Controller + route | `sheet.controller.ts`, `sheet.route.ts`, mounted at `/sheet` | `backend-endpoint`, `backend-auth` | S01, S02, H05 |
| Register | `attachWorkerLogging(QUEUES.X, create<X>SheetSyncWorker())` in `src/worker.ts` | `backend-jobs` | J01 |
| Tests | `apps/api/src/test/<module>/sheet/` | `backend-testing` | T01, T02, T04 |

**Formula cells.** `GoogleSheetsClient` (`src/lib/google-sheets.ts`) escapes every text cell that starts with `=`, `+`, `-`, `@`, tab, or CR. Do not bypass it. Guard each input path of an exported text column too (L251).

**Lock model.** The mirror has no Redis lock. Worker `concurrency: 1` serializes all writes. A
fixed `jobId` deduplicates resync-all. This is the standard; do not add `SET NX` here.

## 4. Frontend

Details: `references/frontend.md`. Files live in `apps/web/src/features/<module>/sheet/` and
`<module>/components/`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Service | `sheet.service.ts`: `resyncOne`, `resyncFailed`, `resyncAll`, `getResyncAllStatus` | `frontend-api-client` | FA02, FD02, FT09 |
| Query factory | `sheet.queries.ts`: status `queryOptions` with `refetchInterval` | `frontend-api-client` | FA06 |
| Hooks | `use.sheet.ts`: `useAction<X>SheetSync`, `useAction<X>ResyncAll` (start + poll) | `frontend-api-client` | FD10, FD03 |
| Link button | `<x>-sheet-link-button.tsx`: opens the sheet URL; disabled with a tooltip when not set | `frontend-ui` | FU01, FU05, FS03, FS05 |
| Drawer | `<x>-sheet-sync-drawer.tsx`: `Sheet` with resync-all + `Progress` and resync-failed | `frontend-ui` | FU01, FU04, FU07, FU08 |
| Gating | `<Can perm={write key}>` around "Sync Sheet"; link button under the read key | `frontend-auth` | FS01 |
| Tests | `apps/web/src/test/<module>/sheet/` | `frontend-testing` | FQ01, FQ03, FQ07 |

**States.** `idle` (no job, or status 404) → `starting` (`resyncAll.isPending`) → `running`
(`queued`, `active`, `delayed`, …: poll every 2 s) → `completed` or `failed` (poll stops; failed
shows "Coba lagi"). `disabled` (any 503) shows a destructive alert and disables both buttons.
A 409 on start means a job already runs: start polling, show no error.

## 5. Tests

Common rules: `../import-pipeline/references/cross-track-common.md` → Tests and QA.
- **Backend:** `spyOn(GoogleSheetsClient.prototype, …)`; never call Google. Cover append vs
  update in place, delete of a soft-deleted record, header mismatch throws, resync-all chunk
  ranges + progress + `clearRange` + failure resolve, the final-attempt failure row, the CRUD
  hook enqueue, and 202/404/409/503 + 401/403 on the routes. Tests run with the kill switch off
  unless a test turns it on.
- **Frontend logic:** service calls (exact paths and methods), hook state: 503 → disabled,
  409 → polling, 404 → no toast, other errors → toast, polling stops at a terminal state.
- **Component:** drawer button states and the link button without a URL (FQ02).

## 6. Plan task rows

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, shared contract | `apps/api/prisma/migrations/<ts>_<name>/migration.sql` (when a migration is needed), `apps/api/prisma/schema.prisma` (`<X>SheetSyncFailure`; only when it changes), `packages/shared/src/<module>/sheet/sheet.schema.ts`, `.schema.test.ts` | `sheet-sync`, `backend-database`, `backend-module` | D01, D02, H01, G12 | One contract-lock commit (L111). For the migration, follow `import-pipeline/references/cross-track-common.md` → Contract lock. From `packages/shared`: `bun test src/<module>/sheet` (fails first). From the repo root: `bun run --cwd packages/shared gate`; `bun run check:parity`; `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` (flow §6.2 step 4, L247) | – |
| T2 | be | BE | jobs | `<module>/sheet/{sheet.schema,sheet.utils,sheet.queue,sheet.service,sheet.worker}.ts`, `src/config/{queue,env}.ts`, `src/worker.ts`, `apps/api/src/test/<module>/sheet/` | `sheet-sync`, `backend-jobs`, `backend-testing` | J01–J07, J10, C03, C04, S18 | `bun run --cwd apps/api test src/test/<module>/sheet/` (fails first) | T1 |
| T3 | be | BE | endpoint | `<module>/sheet/{sheet.controller,sheet.route}.ts`, `<module>.route.ts`, `<module>.service.ts` (enqueue hooks) | `sheet-sync`, `backend-endpoint`, `backend-auth` | S01, S02, H05 | route test 202/404/409/503/401/403 (fails first) | T2 |
| T4 | fe | FE | api-client | `features/<module>/sheet/{sheet.service,sheet.queries,use.sheet}.ts`, `apps/web/src/test/<module>/sheet/` | `sheet-sync`, `frontend-api-client`, `frontend-testing` | FA02, FA06, FD10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>/sheet` (fails first) | T1 |
| T5 | fe | FE | ui | `features/<module>/components/<x>-sheet-{link-button,sync-drawer}.tsx`, toolbar, `apps/web/.env.example` (`VITE_GOOGLE_<X>_SHEET_URL`) | `sheet-sync`, `frontend-ui`, `frontend-auth` | FU01, FU04, FU07, FS01, FS05 | `visual: drawer idle/running/failed/disabled` | T4 |
| T6 | docs | ARC | docs | `docs/modules/<module>/{api,flow,ui}.md`, Postman | `module-documentation` | – | links resolve; `bun run --cwd apps/api postman:validate` | T3, T5 |
| T7 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: drawer idle, running, failed, disabled, no permission; WB row per BR; every row PASS | T6 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] Column A is the business slug. Headers come from the import header constants.
- [ ] `handle()` checks the header row before every write and every delete (fail fast, 503).
- [ ] Resync-all is one job with chunks of 5,000 rows; never a per-record loop.
- [ ] Per-record `jobId` is deterministic; resync-all uses one fixed `jobId` with `{ age: 3600 }` retention.
- [ ] The enqueue functions return early when the kill switch is off and catch their own errors (G06).
- [ ] CRUD calls `void enqueue…` after the write, outside any transaction (C03, J02).
- [ ] Every write goes through `GoogleSheetsClient`, which escapes formula-like cells (S18).
- [ ] Final failures go to `<X>SheetSyncFailure`; success resolves them (J10).
- [ ] Every sheet route has its own `requirePerm`; POST routes write `logActivity` (S01, S02).
- [ ] The drawer shows idle, running, failed, and disabled states; labels map the state enum (FU07).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Loop `enqueue<X>SheetSync` per record for a bulk change | One resync-all job with chunked `writeRange` |
| Use the internal id or an editable code in column A | The write-once slug |
| Skip the header check | Users edit sheets. Fail fast with 503 |
| Add a Redis lock for the mirror | Fixed `jobId` + worker `concurrency: 1` |
| `removeOnComplete: true` on resync-all | `{ age: 3600 }`, so status reads 100 % |
| Let a sheet error roll back the CRUD change | `void enqueue` after the write; the mirror is best effort |
| Write back from the sheet into the DB | Import a CSV through `import-pipeline` |
| Poll with `setInterval` in a component | `refetchInterval` on the status query |
