---
name: sheet-sync
description: 'One-way Google Sheets mirror from the database: sheet client, kill switch, River sheet jobs, resync endpoints, header contract, failure rows, and the Sheet button. Use to add a sheet mirror or debug a resync; "sync ke Google Sheet", "sheet tidak update".'
---

# Google Sheets Mirror

**Pattern (no HRIS implementation yet).** HRIS has no mirror, no Google client, and no sheet job.
This skill describes the target design for the Go API, the River worker, and the BFF. The first
mirror becomes the reference (`references/implementations.md`).

The sheet is a read copy of the database for users who work in Google Sheets. Data flows one way:
database → sheet. The sheet never writes back. A sheet failure never fails the business change.

| Reference | Read when |
|---|---|
| `references/backend.md` | You add or change the job, worker, service, routes, failure table, or env |
| `references/frontend.md` | You add or change the Sheet link button, the sync drawer, or the hooks |
| `references/implementations.md` | You need the existing primitives, the rules for new work, and the open choices |

## 1. When to use

Use this skill for:
- a new mirror for a module (the first one also adds the sheet client);
- a new, removed, or renamed sheet column;
- a stuck resync, a header mismatch, or open sync failures.

Do not use it for:
- a CSV import from a sheet export → `import-pipeline`;
- a CSV download → `export-csv`;
- a generic job question → `backend-jobs`.

**Tier:** `../import-pipeline/references/cross-track-common.md` → Tier. A new mirror adds a River job,
a table, env keys, and endpoints. A column change that edits the header list in the contract is
**Full** when the web app uses it (flow §2: a contract used by both apps); the import headers change
with it. It is Standard only when one track changes and no contract changes.

## 2. Shared contract

The `contract` task commits the response schemas, the state enum, the failure table migration, and
the permission keys before the `fe` task starts (flow §6.2, H07). The job kind and the backend env
belong to the `be` track after the lock. The frontend env belongs to the `fe` track.

| Item | Source | Notes |
|---|---|---|
| Header list | The import header list of the module (`import-pipeline`) | One source for import, export, and sheet. Column A = `SLUG` |
| Response schemas | `packages/contract/openapi/` (sheet paths) | `ResponseResyncOne…`, `ResponseResyncFailed… { enqueued, total }`, `ResponseResyncAll… { job_id, state: "queued" }`, `ResponseResyncAllStatus… { job_id, state, synced, total, percent }` |
| State enum | `<X>SheetResyncState` in the spec | `queued`, `active`, `completed`, `failed`. An enum, not a free string. Map River states to these four (`references/backend.md` → Status) |
| Failure table | A goose migration in `apps/api/migrations/`: `<x>_sheet_sync_failures` | `<x>_id`, `action` (a database enum or a `CHECK`), `error_message` (≤ 4,000), `attempt_count`, `last_attempted_at`, `resolved_at`; indexes on id, `resolved_at`, and both |
| Job kinds | `apps/api/internal/platform/jobs/jobs.go` | `Kind<X>SheetSync`, `Kind<X>SheetResyncAll`. Never rename a kind |
| Env | `apps/api/internal/platform/config/config.go` | `<X>_SHEET_SYNC_ENABLED` (default false), `GOOGLE_<X>_SHEET_ID`, `GOOGLE_<X>_TAB_NAME`; shared `GOOGLE_SERVICE_ACCOUNT_EMAIL`, `GOOGLE_PRIVATE_KEY` (S04) |
| Frontend env | `apps/web/.env.example` | `VITE_GOOGLE_<X>_SHEET_URL` (public URL only, FS05) |
| Permission keys | `packages/contract/permissions.yaml` | Existing module keys: the write key for the three POST routes; the read key for the status GET |
| Status codes | Routes | 202 enqueued · 404 record or job not found · 409 resync already running · 503 sync disabled or header mismatch |

Contract-lock order:
1. Goose migration for the failure table (`backend-database`).
2. The OpenAPI sheet paths and schemas; the permission keys when new.
3. `bun run --cwd packages/contract gate`. Commit. Record the SHA.

The contract track never writes `apps/web/`. The `fe` track adds `VITE_GOOGLE_<X>_SHEET_URL` to
`apps/web/.env.example` and the FS05 allow list after the lock. Ask the user before you add a
new URL to that list.

## 3. Backend

Details: `references/backend.md`. Files live in `apps/api/internal/modules/<module>/` (a module never
imports another module; a shared Google client lives in `apps/api/internal/platform/`).

| Layer | File | Skill | Rules |
|---|---|---|---|
| Client | `apps/api/internal/platform/<sheets>/` (new): a client with an interface, so tests use a fake | `backend-jobs` | C04, A07, S18 |
| Row mapping | `sheet_row.go`: `toDataRow(record) []string`, pure, one comment per column | `backend-jobs` | S18 |
| Jobs | `sheet_job.go`: `SheetSyncArgs`, `ResyncAllArgs`, `InsertOpts`, workers, `RegisterJobs` | `backend-jobs` | J01, J03, J05, J06 |
| Service | `sheet_service.go`: `handle`, `processResyncAll`, `resyncOne`, `resyncFailed`, `resyncAll`, `resyncAllStatus` | `backend-jobs`, `backend-database` | J10, D09, C05 |
| Hook | Insert the job in the transaction of each CRUD write; the import worker inserts a resync-all | `backend-jobs` | J02, D03 |
| Handler + routes | `sheet_handler.go`, `routes.go` under `/sheet` | `backend-endpoint`, `backend-auth` | S01, S02, H05 |
| Wiring | The kind in `apps/api/internal/platform/jobs/jobs.go`; `RegisterJobs` in `apps/api/cmd/worker/jobs.go` | `backend-jobs` | J01 |
| Tests | `apps/api/internal/modules/<module>/*_test.go` | `backend-testing` | T01, T02, T04 |

**Formula cells.** The sheet client escapes every text cell that starts with `=`, `+`, `-`, `@`, tab, or CR.
Do not bypass it. Guard each input path of an exported text column too (L251).

**Lock model.** The mirror has no Redis lock. A dedicated River queue with one worker serializes all
writes. A unique job deduplicates resync-all. Do not add a `SET NX` lock here (ADR 0034 item 5).

## 4. Frontend

Details: `references/frontend.md`. Files live in `apps/web/src/features/<module>/sheet/` and
`apps/web/src/features/<module>/components/`.

| Layer | What | Skill | Rules |
|---|---|---|---|
| Server functions | `sheet.functions.ts`: `createServerFn` with `requireSessionMiddleware` and `bffCall` | `frontend-api-client` | FA02 |
| Service | `sheet.service.ts`: `resyncOne`, `resyncFailed`, `resyncAll`, `getResyncAllStatus` unwrap the server functions | `frontend-api-client` | FA02, FD02, FT09 |
| Query factory | `sheet.queries.ts`: status `queryOptions` with `refetchInterval` | `frontend-api-client` | FA06 |
| Hooks | `use.sheet.ts`: `useAction<X>SheetSync`, `useAction<X>ResyncAll` (start + poll) | `frontend-api-client` | FD10, FD03 |
| Link button | `<x>-sheet-link-button.tsx`: opens the sheet URL; disabled with a tooltip when not set | `frontend-ui` | FU01, FU05, FS03, FS05 |
| Drawer | `<x>-sheet-sync-drawer.tsx`: `Sheet` with resync-all + `Progress` and resync-failed | `frontend-ui` | FU01, FU04, FU07, FU08 |
| Gating | `<Can perm={write key}>` around "Sync Sheet"; link button under the read key | `frontend-auth` | FS01 |
| Tests | `apps/web/src/test/<module>/sheet/` | `frontend-testing` | FQ01, FQ03, FQ07 |

**States.** `idle` (no job, or status 404) → `starting` (`resyncAll.isPending`) → `running`
(`queued`, `active`: poll every 2 s) → `completed` or `failed` (poll stops; failed
shows "Coba lagi"). `disabled` (any 503) shows a destructive alert and disables both buttons.
A 409 on start means a job already runs: start polling, show no error.

## 5. Tests

Common rules: `../import-pipeline/references/cross-track-common.md` → Tests and QA.
- **Go:** a fake sheet client; never call Google. Cover append vs update in place, delete of a
  soft-deleted record, header mismatch fails, resync-all chunk ranges + progress + clear of the
  stale rows + failure resolve, the final-attempt failure row, the CRUD hook insert, and
  202/404/409/503 + 401/403 on the routes. Tests run with the kill switch off unless a test turns it on.
- **Frontend logic:** service calls (exact paths and methods), hook state: 503 → disabled,
  409 → polling, 404 → no toast, other errors → toast, polling stops at a terminal state.
- **Component:** drawer button states and the link button without a URL (FQ02).

## 6. Plan task rows

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |
|---|---|---|---|---|---|---|---|---|
| T1 | contract | ARC | migration, contract | `apps/api/migrations/<ts>_<x>_sheet_sync_failures.sql`, `packages/contract/openapi/` (sheet paths and schemas) | `sheet-sync`, `backend-database`, `backend-module` | D01, D02, H01 | One contract-lock commit (L111). For the migration, follow `import-pipeline/references/cross-track-common.md` → Contract lock. `bun run --cwd packages/contract gate`; `bun run --cwd apps/api migrate`; `bun run --cwd apps/api sqlc:diff` | – |
| T2 | be | BE | jobs | `apps/api/internal/platform/<sheets>/`, `apps/api/internal/modules/<module>/sheet_{row,job,service}.go`, `queries.sql`, `apps/api/internal/platform/jobs/jobs.go`, `apps/api/internal/platform/config/config.go`, `apps/api/cmd/worker/jobs.go`, tests | `sheet-sync`, `backend-jobs`, `backend-testing` | J01–J06, J10, C04, S18 | `bun run --cwd apps/api test` (fails first); `bun run --cwd apps/api gate` | T1 |
| T3 | be | BE | endpoint | `sheet_handler.go`, `routes.go`, the CRUD service files (job insert hooks), route tests | `sheet-sync`, `backend-endpoint`, `backend-auth` | S01, S02, H05 | route test 202/404/409/503/401/403 (fails first) | T2 |
| T4 | fe | FE | BFF, api-client | `apps/web/src/features/<module>/sheet/{sheet.functions,sheet.service,sheet.queries,use.sheet}.ts`, `apps/web/src/lib/api-paths.ts`, `apps/web/src/test/<module>/sheet/` | `sheet-sync`, `frontend-api-client`, `frontend-testing` | FA02, FA06, FD10, FQ07 | `bun run --cwd apps/web test:logic src/test/<module>/sheet` (fails first) | T1 |
| T5 | fe | FE | ui | `apps/web/src/features/<module>/components/<x>-sheet-{link-button,sync-drawer}.tsx`, toolbar, `apps/web/.env.example` (`VITE_GOOGLE_<X>_SHEET_URL`) | `sheet-sync`, `frontend-ui`, `frontend-auth` | FU01, FU04, FU07, FS01, FS05 | `visual: drawer idle/running/failed/disabled` | T4 |
| T6 | docs | ARC | docs | `docs/modules/<module>/{api,flow,ui}.md` | `module-documentation` | – | links resolve | T3, T5 |
| T7 | qa | QA | qa | `docs/qa/<YYYY-MM-DD>-<topic>.md` → Black box, White box | `frontend-testing`, `backend-testing`, `backend-security-review`, `frontend-security-review` | – | Per `docs/qa/README.md`: BB cases: drawer idle, running, failed, disabled, no permission; WB row per BR; every row PASS | T6 |

Self-review, hand-off, and `qa` rows: `../import-pipeline/references/cross-track-common.md` → Plan rows.

## 7. Checklist

- [ ] Column A is the business slug. Headers come from the import header list.
- [ ] `handle` checks the header row before every write and every delete (fail fast, 503).
- [ ] Resync-all is one job with chunks of 5,000 rows; never a per-record loop.
- [ ] A per-record job is unique by action and record id; resync-all is a singleton unique job.
- [ ] The insert functions return early when the kill switch is off (C03).
- [ ] CRUD inserts the job in the same transaction as the write (J02, D03), so no job is lost.
- [ ] Every write goes through the sheet client, which escapes formula-like cells (S18).
- [ ] Every Google call has a context timeout (C04).
- [ ] Final failures go to the failure table; success resolves them (J10).
- [ ] Every sheet route has its own `RequirePerm`; POST routes write the activity log (S01, S02).
- [ ] The drawer shows idle, running, failed, and disabled states; labels map the state enum (FU07).

## 8. Anti-patterns

| Do not | Do instead |
|---|---|
| Insert one job per record for a bulk change | One resync-all job with chunked writes |
| Use the internal id or an editable code in column A | The write-once slug |
| Skip the header check | Users edit sheets. Fail fast with 503 |
| Add a Redis lock for the mirror | A unique job + a one-worker queue |
| Read the final progress from a job that River already cleaned | Keep synced, total, and percent where the status route reads them, so status shows 100 % |
| Let a sheet error roll back the CRUD change | The job runs after the commit; a failure writes a failure row |
| Write back from the sheet into the database | Import a CSV through `import-pipeline` |
| Poll with `setInterval` in a component | `refetchInterval` on the status query |
| Call the Go API from the browser | A BFF server function (ADR 0033) |
