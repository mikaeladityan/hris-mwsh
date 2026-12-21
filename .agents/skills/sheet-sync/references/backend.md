# Google Sheets Mirror — Backend

Details of the `sheet-sync` skill, checked against the code on 2026-10-19.
Canonical: `apps/api/src/modules/application/inventory/fg/sheet/` (service, queue, worker,
schema, utils, route) for the structure, and `suppliers/sheet/sheet.queue.ts` for enqueue error
handling. The drift between them is in `implementations.md`.

Client: `GoogleSheetsClient` (`src/lib/google-sheets.ts`, `googleapis` JWT service account):
`readRange`, `writeRange`, `appendRange`, `clearRange`, `deleteRow`. Writes use
`valueInputOption: "USER_ENTERED"`.

## Architecture

```
CRUD service ── void enqueue<X>SheetSync({ action, <x>Id[, slug] }) ──► BullMQ queue (worker concurrency: 1)
Import worker done ──── enqueue<X>SheetResyncAll() ─────────────────►        │
                                                                             ▼
                                        worker: handle(payload) | processResyncAll(job)
                                        final failure → <X>SheetSyncFailure row
POST /sheet/resync/:slug   POST /sheet/resync-failed   POST /sheet/resync-all   GET /sheet/resync-all/status
```

## Iron rules

1. **Column A = the business slug.** Write-once, set at create. Never the internal id, never an
   editable code. It matches the identity column of the CSV export and import.
2. **Header contract, fail fast.** `EXPECTED_HEADERS` comes from the import header constants
   (`FG_SHEET_HEADERS`, `SUPPLIER_IMPORT_HEADERS`). `handle()` reads the header range before
   every action, also before a delete (a drifted sheet can delete the wrong row). A mismatch
   throws `ServiceUnavailableError` with expected versus actual. The job fails and the final
   attempt writes a failure row.
3. **Rate limit: 60 requests per minute per user.** The number comes from the Google documentation;
   no test in this repo checks it. A bulk resync is ONE job that writes chunks
   of 5,000 rows per `writeRange` call. Never loop a per-record enqueue or a per-row write.
4. **Kill switch** `<X>_SHEET_SYNC_ENABLED`: the enqueue functions return early when off; the
   endpoints throw 503 "Sheet sync nonaktif". Tests run with it off.
5. **Best effort from CRUD:** `void enqueue<X>SheetSync(...)` after the write, outside the
   transaction (C03, J02). The enqueue function catches and logs its own errors (G06).
6. **Formula safety:** `USER_ENTERED` turns a cell that starts with `=`, `+`, `-`, or `@` into a
   formula. `writeRange` and `appendRange` of `GoogleSheetsClient` pass each value through
   `escapeSpreadsheetFormula` (S18). It prefixes `'` only to formula-like text; `-5` stays a number.
   Do not add your own `'` prefix in `<x>ToDataRow`. Write every cell through the client.
7. **Timeouts:** `GoogleSheetsClient` sets no request timeout today (C04). Pass a `timeout`
   option when you change the client.

## Job payload (BE-internal schema)

```ts
// <module>/sheet/sheet.schema.ts
export * from "@hris/shared/<module>/sheet/sheet.schema";
export const XSheetSyncJobSchema = z.discriminatedUnion("action", [
    z.object({ action: z.literal("upsert"), xId: z.string().guid() }),
    z.object({ action: z.literal("delete"), xId: z.string().guid() }),
    z.object({ action: z.literal("resync_all") }),
]);
```

Ids and the action only (J04). Suppliers also carry `slug` (their id is an `Int`).

## Queue config

```ts
export async function enqueueXSheetSync(payload: XSheetRecordSyncJobDTO): Promise<void> {
    if (!env.X_SHEET_SYNC_ENABLED) return;
    try {
        await getQueue().add("sync", payload, {
            jobId: `${payload.action}-${payload.xId}`,
            attempts: 3, backoff: { type: "exponential", delay: 5000 },
            removeOnComplete: true, removeOnFail: true,
        });
    } catch (err) {
        logger.error("X sheet: enqueue failed", { error: err instanceof Error ? err.message : String(err) });
    }
}
```

- Resync-all: fixed `jobId` (`"<module>-sheet-resync-all"`). Before `add`: `getJob` → state
  `waiting | active | delayed` → return `"already_running"` (endpoint 409); otherwise `remove()`
  and add. Retention `removeOnComplete/removeOnFail: { age: 3600 }`, so the status endpoint still
  reads 100 %.
- Worker: `new Worker(QUEUES.X_SHEET_SYNC, processor, { connection: bullConnection, concurrency: 1 })`.

## Per-record `handle()`

- Upsert: header check → load the record and its relations → gone → return (an obsolete job is
  not an error) → `readRange("A2:A")` → row with the slug found → `writeRange("B{n}:…{n}", [dataRow])`;
  not found → `appendRange("A:…", [[slug, ...dataRow]])`.
- Delete: header check → load the record by id **without** the soft-delete filter (a trashed row
  still has its slug) → hard-gone → return (the next resync-all cleans the sheet) → found in the
  sheet → `deleteRow(n)`.
- After success: resolve open failure rows for that id.
- `<x>ToDataRow(record): string[]` lives in `sheet.utils.ts`: pure, tested, one comment per
  column letter.

## `processResyncAll(job)`

1. One `findMany({ where: { deleted_at: null }, include, orderBy: { code: "asc" } })` (D09).
2. `writeRange("A1:…1", [HEADERS])`: the header heals itself.
3. Build `[[slug, ...dataRow]]`, cut into chunks of 5,000, one `writeRange` per chunk (C05).
4. After each chunk: `job.updateProgress({ synced, total, percent })`. Use an object; the UI
   polls it.
5. `clearRange("A{total+2}:…")`: wipe stale rows below the data.
6. Resolve every open failure row. Return `{ synced, total, percent: 100 }`.

## Failure recovery

- A dedicated model `<X>SheetSyncFailure` holds final failures (J10). Not a flag on the business
  row, and not the BullMQ failed list (it expires).
- Worker `failed` handler: record only after the final attempt (`attemptsMade >= attempts`); skip
  resync-all jobs (no record id). Put the write in a service function (`recordFailure`), so the
  worker does not import Prisma (A04). Catch and log errors in the handler.
- Worker `completed` handler and a successful `handle()` resolve open failures for that id.
- `resyncFailed()`: read open failures (`take: 1000`), resolve orphans (record hard-gone),
  re-enqueue the rest.

## Endpoints

| Endpoint | Permission | Status | Notes |
|---|---|---|---|
| `POST /sheet/resync/:slug` | write key | 202 / 404 / 503 | One record; action follows `deleted_at`; `logActivity` |
| `POST /sheet/resync-failed` | write key | 202 / 503 | `{ enqueued, total }`; `logActivity` |
| `POST /sheet/resync-all` | write key | 202 / 409 running / 503 off | `{ jobId, state: "queued" }`; `logActivity` |
| `GET /sheet/resync-all/status` | read key | 200 / 404 | `{ jobId, state, synced, total, percent }`; `waiting` maps to `queued` |

Mount `sheetRoute` at `/sheet` in the module route before `/:slug` routes. Every route has its own
`requirePerm` (S01). Write key examples: `inventory:fg:write`, `inventory:rm:write`,
`supplier:update`.

## Tests

`spyOn(GoogleSheetsClient.prototype, "readRange" | "writeRange" | "appendRange" | "deleteRow" | "clearRange")`.
Never call the real API (T04).

| File | Covers |
|---|---|
| `sheet.utils.test.ts` | Column order and empty values of `<x>ToDataRow` |
| `sheet.service.handle.test.ts` | Append vs update in place, delete of a trashed record, header mismatch throws, obsolete upsert returns |
| `sheet.service.resync.test.ts` | Chunk ranges, progress payloads, `clearRange` argument, failure resolve, `resyncFailed` orphans |
| `sheet.worker.test.ts` | Failure row only on the final attempt; resync-all skipped; completed resolves |
| `sheet.route.test.ts` | 202, 404, 409, 503, 401, 403 |
| `<module>.service.sheet-hook.test.ts` | CRUD writes enqueue the right action |

Reference folders: `apps/api/src/test/inventory/fg/sheet/`, `apps/api/src/test/suppliers/sheet/`.
