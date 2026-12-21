# Import Pipeline — Reference Implementations and Drift

Checked 2026-12-21. No HRIS module has a CSV import yet. The shared primitives exist; the first
module that adds an import becomes the reference. Record it here.

## Canonical primitives

| Part | Copy from | Why |
|---|---|---|
| Upload | `apps/api/src/lib/get.file.ts` (`GetUploadedFile`) | Multipart, size, and MIME checks (S06, S19) |
| CSV decode | `apps/api/src/lib/csv.ts` (`DecodeCsv`, `DetectCsvDelimiter`, `TrackCsvSourceRows`) | Encoding, delimiter, and source row numbers (ADR 0024) |
| Preview cache | `apps/api/src/lib/utils/import.cache.ts` | Owner-scoped Redis cache (S05) |
| FE wizard parts | `apps/web/src/components/import/` (`import-steps.tsx`, `import-run-alerts.tsx`, `csv-rules-alert.tsx`) | Shared steps, alerts, and messages |
| FE status polling | `apps/web/src/lib/import-status-poll.ts` | Stop on a terminal state and on 401/403/429 |

A new import has: a Zod schema for every response (preview, enqueue, status, result), `z.uuid()`
ids, a state enum with 4 values, a required-header list, and `row_number` on issues. Its worker
uses a token-fenced lock released in `finally`, a request marker (same request → same job; other
mode → 409), a payload hash, a state mapping, a fixed `failed_reason`, resumable chunks, and
cache cleanup only on final failure. Its row preview maps one row to one entity, reports
`errors` + `warnings` per row, runs batched database checks, and writes with an `ON CONFLICT`
bulk upsert. Its frontend parses the shared schema in the service, uses `skipToken`, keeps a
generation guard, and has full logic tests. One dedicated `<module>:<scope>:import` key gates all
four routes and the route guard; invalidation runs once per `import_id`.

## Rules for new work

1. **Responses.** Zod schemas for preview, status, and result, parsed in the FE service (FD02).
   No TypeScript-only response type without a runtime parse.
2. **Lock.** A 60 s lock fenced by a token and a request marker (`backend.md`). Do not use a
   long simple lock that a retry deletes on every failed attempt.
3. **State values.** Map BullMQ states to the 4 shared values. Never pass raw states through.
4. **`failed_reason`.** A fixed message. Never return `job.failedReason` raw (E04).
5. **Size status.** `GetUploadedFile(c, 413)` → 413. The playbook expects 413.
6. **Row cap.** Every import has `IMPORT_MAX_ROWS`, not only the 10 MB file limit.
7. **Result retention (J10).** No import writes its result to Postgres yet.
8. **FE queries.** `skipToken`, not `enabled` (FD10). Stop polling on a terminal state and on
   401/403/429. No local schema mirror (FD01).
9. **FE controls.** No native `<progress>`, raw `<button>` option cards, or `useEffect` for the
   step. The standard is in `references/frontend.md` → Hooks (step state derived during render)
   and → Components (file input, buttons, progress).
10. **Permission keys.** One key on all four routes, not a mix of `read` and `create` keys
    (`references/backend.md` → Endpoints). The route guard uses the same key:
    `references/frontend.md` → Route and entry.

Common drift rule: `cross-track-common.md` → Drift.
