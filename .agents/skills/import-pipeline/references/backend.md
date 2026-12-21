# Import Pipeline — Backend

Rules: J01–J10, S01, S02, S05, S06, S19, D03, D04, D09, H01, H02, H05, E01, E04, C01, C05.
Reference implementations: `apps/api/src/modules/application/forecast/recipe/import/` (contract,
execute, status, worker) and `apps/api/src/modules/application/suppliers/import/` (row preview,
bulk upsert). Playbook: `docs/testing/import-export-queue.md`.

## Folder structure

```
<module>/<scope>/import/
├─ import.schema.ts            # export * from @hris/shared + job payload schema (BE-internal)
├─ import.service.ts           # preview, getPreview, execute (lock + enqueue), getStatus
├─ import.controller.ts        # thin: 201 preview, 200 getPreview, 202 execute, 200 status
├─ import.route.ts             # /preview, /preview/:import_id, /execute, /status/:import_id
├─ queue/<x>-import.queue.ts   # Queue + enqueue<X>Import(payload)
├─ queue/<x>-import.worker.ts  # process<X>ImportJob(job) + create<X>ImportWorker()
└─ bulk/bulk.upsert.ts         # bulkUpsert<X>(tx, chunk, mode) + chunkArray(arr, size)
```

Optional split files when `import.service.ts` passes 300 lines: `import-parse.shared.ts`,
`import-cache.shared.ts`, `import-result.service.ts` (recipe import pattern).

Global wiring (single-writer files, flow §6.3; the `be` task owns them):
- Queue name in `QUEUES` (`src/config/queue.ts`), kebab-case `<module>-<scope>-import`.
  The test env prefixes `test-` automatically.
- `attachWorkerLogging(QUEUES.X_IMPORT, create<X>ImportWorker())` in `src/worker.ts`.
- Mount: `<scope>Route.route("/import", importRoute)` before any `/:slug` route.

## Endpoints

| Endpoint | Permission | Action | Status |
|---|---|---|---|
| `POST /import/preview` | import key (or module write) | Upload → parse → validate → cache → `import_id` | 201 / 400 / 413 |
| `GET /import/preview/:import_id` | same key | Cached preview, owner only | 200 / 404 |
| `POST /import/execute` | import key (or module write/create) | Lock → cache check → enqueue | 202 / 400 / 404 / 409 |
| `GET /import/status/:import_id` | same key | Job state, progress, result, owner only | 200 / 404 |

Use one permission key on all four routes. A user who can execute must also read the status.
Put `requirePerm` on each route (S01): preview and status are the most common misses.
Prefer `requirePerm(PERMISSIONS.<group>.<key>)` from `@hris/shared/rbac/permissions` over a string.

## Preview (API process)

1. `GetUploadedFile(c, 413)` (`src/lib/get.file.ts`): checks multipart, `Content-Length`,
   10 MB (`MAX_FILE_BYTES`), and the CSV MIME allowlist before it reads the body (S06, S19).
   Without the `413` argument, size errors return 400.
2. `ParseCSV(buffer)` (`src/lib/csv.ts`) or a scope parser on `csv-parse/sync` with `bom: true`
   and `max_record_size: 102_400`. Map parser errors to `BadRequestError("Format CSV tidak valid")`.
3. Check headers: duplicate header → 400; missing required header → 400 with its name.
4. Check the row cap (`IMPORT_MAX_ROWS`) before row validation → `PayloadTooLargeError` (413).
5. Per row: `<X>ImportRowSchema.safeParse(rowObj)`. Put issue messages into `row.errors`
   (or `row.warnings`). Never throw for a bad row. Take `row_number` from the parser source line
   (`TrackCsvSourceRows` in `src/lib/csv.ts`), never from the index of filtered records
   (header = row 1) (L405).
6. In-file duplicates: one `Set` pass. DB checks: one `findMany({ where: { x: { in } } })`
   per key type, run with `Promise.all` (D09). Never a query per row.
7. `import_id = crypto.randomUUID()`. Save with `ImportCacheService.save(PREFIX, id, data,
   actorEmail, 300)` (`src/lib/utils/import.cache.ts`). `get` returns `null` for another owner (S05).
8. Return the preview parsed through the shared response schema.

Large previews: gzip the snapshot before you cache it (`import-cache.shared.ts` in recipe).
A `payload_hash` (sha256 of rows) lets execute and the worker detect a changed snapshot.

## Execute (lock + enqueue)

Standard form (recipe import): a short, token-fenced lock plus a request marker.

```ts
const token = crypto.randomUUID();
const lock = `${PREFIX}:lock:${importId}`;
if (await redisClient.set(lock, token, "EX", 60, "NX") !== "OK") {
    throw new ConflictError("Import sedang diproses oleh permintaan lain");
}
try {
    const retained = await retainedJobResponse(importId, actorEmail, mode); // same owner + mode → return it
    if (retained) return retained;
    const snapshot = await getSnapshot(importId, actorEmail);
    if (!snapshot) throw new NotFoundError("Sesi import tidak ditemukan atau sudah kedaluwarsa");
    if (snapshot.valid === 0) throw new BadRequestError("Tidak ada baris valid untuk diimpor");
    // request marker: SET NX; a different mode or hash → 409
    await enqueue<X>Import(payload);
    return Response<X>EnqueueSchema.parse({ import_id: importId, state: "queued" });
} finally {
    await redisClient.eval(
        "if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) else return 0 end",
        1, lock, token,
    );
}
```

Simple form (supplier, FG, RM, stock, issuance): `SET lock "1" EX 1800 NX`, delete the lock in
`catch`, and let the worker delete it after success and in its `failed` handler. It works, but
a retry releases the lock early (see drift). Use the standard form for new imports.

Never call `queue.add` inside `prisma.$transaction` (J02).

## Queue and worker

```ts
await queue.add("<x>-import", payload, {
    jobId: payload.import_id,                         // double click → one job (J03)
    attempts: 3,
    backoff: { type: "exponential", delay: 5_000 },   // J05
    removeOnComplete: { age: 3_600, count: 100 },
    removeOnFail: false,
});
```

- Payload (J04): `import_id`, `mode`, actor email, and for the standard form `payload_hash` and
  counts. No rows, no file content, no secrets.
- Worker options: `concurrency: 1`, `lockDuration: 60_000` (C05).
- Processor (J06): `PayloadSchema.parse(job.data)` → read the cache with the owner →
  `extendTTL` → chunk → write → `job.updateProgress(n)` → return the result.
- Resume (recipe): save the partial result per chunk to Redis; a retry skips the done groups.
- Cleanup: remove the preview cache on `completed` and on the final `failed`
  (`job.attemptsMade >= job.opts.attempts`). Plain `Error` is allowed in the worker (E05).
- After the import: enqueue one sheet resync-all when the module mirrors to Google Sheets
  (best effort, `.catch` + `logger.warn`). Never one sync per row.

## Bulk upsert

- One `INSERT … ON CONFLICT (<unique>) DO UPDATE` per chunk of 500, built with `Prisma.sql`
  and `Prisma.join(values)` (D04). Never `prisma.x.upsert()` in a loop. Never `Prisma.raw`
  with input.
- One `prisma.$transaction(fn, { maxWait: 60_000, timeout: 120_000 })` per chunk (D03).
- Generate missing codes per prefix group: one query per prefix, not per row.
- `mode = "skip"` keeps existing rows; `mode = "update"` updates them and restores soft-deleted
  rows (supplier pattern).

## Status

- `queue.getJob(importId)`; no job, or the payload actor ≠ requester → `NotFoundError` (S05).
- Map BullMQ states to the shared enum: `waiting`, `delayed`, `waiting-children`,
  `prioritized` → `queued`; `active`, `completed`, `failed` stay; anything else → 404.
- `completed` → parse `job.returnvalue` with the shared result schema; progress 100.
- `failed` → a fixed Indonesian `failed_reason` (E04), never `job.failedReason` raw.
- Parse the response with the shared status schema.

## Controller and activity log

```ts
export const executeHandler = async (c: Context) => {
    const { import_id, mode } = getValidated<Request<X>ImportDTO>(c, "json");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await importService.execute(import_id, actorEmail, mode);
    await logActivity(c, "CREATE", `Enqueued <x> import ${import_id} mode=${mode}`);
    return sendSuccess(c, data, 202);
};
```

`previewHandler` writes only the Redis cache, so R002 does not require a log there. The recipe
import logs the preview too; both are accepted.

## Known gap (J10)

No import stores its result in Postgres. The result lives in BullMQ (`removeOnComplete` 1 hour)
and Redis (1 hour). After that, status returns 404. When users need the result later, add a
result table in the contract task and say so in the plan.
