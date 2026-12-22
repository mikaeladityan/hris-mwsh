# Import Pipeline — Primitives and Target Design

**Pattern (no HRIS implementation yet).** Checked 2026-12-21. No HRIS module has a CSV import.
The first module that adds an import becomes the reference. Record it here.

## Primitives that exist

| Part | Copy from | Why |
|---|---|---|
| River job with a unique insert | `apps/api/internal/modules/activitylog/jobs.go` (`CleanArgs`, `InsertOpts`, `cleanupWorker`, `RegisterJobs`) | Unique by state, `river.JobCancel` for a payload that cannot succeed, worker registration |
| Enqueue with the audit row | `apps/api/internal/modules/activitylog/controller.go` (`clean`) | `db.InTx` + `InsertTx` + `LogTx`; `UniqueSkippedAsDuplicate` → 409 |
| Status from a job | `apps/api/internal/modules/activitylog/controller.go` (`cleanStatus`, `statusName`) | `JobGet`, kind check, `row.Output()`, state map |
| Job kinds, clients, migrate | `apps/api/internal/platform/jobs/jobs.go` | Kind constants, insert-only client, worker client |
| Worker wiring | `apps/api/cmd/worker/jobs.go` | `buildJobs` calls each module `RegisterJobs` |
| Multipart and body limit | `apps/api/internal/modules/me/upload.go`, `apps/api/internal/platform/httpx/middleware/limits.go` (`BodyLimit`), `apps/api/internal/app/app.go` (`uploadPaths`) | Upload checks (S06, S19) |
| BFF file route | `apps/web/src/features/me/file-route.server.ts`, `apps/web/src/app/api/files/` | CSRF, session, limits, forward the file |
| BFF server function | `apps/web/src/features/me/signature/signature.functions.ts` | `createServerFn` + `requireSessionMiddleware` + `bffCall` |
| Wizard parts | `apps/web/src/components/import/` (`import-steps.tsx`, `import-run-alerts.tsx`, `csv-rules-alert.tsx`) | Shared steps, alerts, and messages |
| Status polling | `apps/web/src/lib/import-status-poll.ts` | Stop on a terminal state and on 401/403/429 |

## Shared platform (planned)

The CSV reader, the template writer, the run record, and four web parts are designed in
`docs/modules/import-platform/README.md` (`api.md` lists the symbols). A new import calls them and
writes no second parser or upload component. The platform has no route and no permission key.
After its branch merges, add its real file paths to the table above and remove "planned".
Choices below that the platform proposes: the preview cache and the progress store are the
Postgres table `import_runs` (open question Q1 of that README).

## Target design of a new import

A new import has:
- A response schema in the spec for preview, enqueue, status, and result; a `uuid` `import_id`; a
  state enum with 4 values; a required-header list; `row_number` on issues.
- A River job with a unique insert by `import_id`, a payload hash, a fixed `failed_reason`,
  resumable chunks, and cache cleanup after a final result.
- A row preview that maps one row to one entity, reports `errors` and `warnings` per row, runs
  batched database checks, and writes with an `ON CONFLICT` bulk upsert.
- A frontend that uses the generated types, `skipToken`, a generation guard, and full logic tests.
- One dedicated `<module>:import` key on all four routes and the route guard. Invalidation runs once per `import_id`.

## Rules for new work

1. **Responses.** Spec schemas for preview, status, and result. The BFF uses the generated types (FD02).
2. **Single run.** A unique River job by `import_id`. Do not add a Redis lock for it (ADR 0034 item 5).
3. **State values.** Map River states to the 4 contract values. Never pass raw states through.
4. **`failed_reason`.** A fixed message. Never return the raw River error (E04).
5. **Size status.** An over-limit file → 413.
6. **Row cap.** Every import has a row cap, not only the 10 MiB file limit.
7. **Result retention (J10).** No import writes its result to Postgres yet. Decide it in the plan.
8. **FE queries.** `skipToken`, not `enabled` (FD10). Stop polling on a terminal state and on
   401/403/429. No local type mirror (FD01).
9. **FE controls.** No native `<progress>`, raw `<button>` option cards, or `useEffect` for the
   step. The standard is in `references/frontend.md` → Hooks and → Components.
10. **Permission keys.** One key on all four routes, not a mix of `read` and `create` keys.
    The route guard uses the same key.

## Choices that ADR 0031–0034 do not make

| Choice | Options | Where to decide |
|---|---|---|
| Preview cache store | Redis with TTL, or a Postgres staging table | The plan, note N2 |
| Progress and result store | Redis key with TTL, or a result table (J10) | The plan, note N2 |
| Header list in the contract | An enum in the spec, or a template endpoint | The `contract` task |
| CSV preview upload from a server function | A BFF file route (used here), or `FormData` in a server function | `frontend-api-client` |

Common drift rule: `cross-track-common.md` → Drift.
