# Rules J — Background Jobs

Stack: Redis (ioredis) + BullMQ 5. Queue names in `src/config/queue.ts`, processors registered
in `src/worker.ts`. How-to: `../../../backend-jobs/SKILL.md`.

## J01 — Jobs run in the worker process

`src/worker.ts` (`bun run worker`; `bun run dev` starts it beside the API) creates every BullMQ
`Worker`. The API process only adds jobs. A slow import or a crash in a processor then never
affects request latency. Both processes use the same services and `src/config/` singletons.

A new `*.queue.ts` creates its `Queue` lazily: `let queue` plus a `get<X>Queue()` function, as in
`modules/auth/cleanup/cleanup.queue.ts`. Some older queue files create the `Queue` at module load
(for example `supplier-import.queue.ts`). While they exist, `import app from "./app.js"` can open a
BullMQ connection. Convert an older queue file when you touch it.

## J02 — Enqueue after the commit; no outbox

Redis and Postgres do not share a transaction:
- enqueue **inside** the transaction → the job can run before the commit, or for data that rolls back;
- enqueue **after** the commit → the process can die between commit and enqueue, and the job is
  lost with no record that it was needed.

ERP enqueues after the commit and has no transactional outbox. Use these patterns:

| Case | Pattern | Example |
|---|---|---|
| The enqueue is the only business effect of the request | Enqueue from the service. Let an enqueue error fail the request, so the user can retry | Import execute (`enqueueSupplierImport`), forecast run |
| Best-effort mirror of a DB change | `void enqueue…()` after the write; the enqueue function catches and logs; a recovery path exists | Sheet sync: failure table + `resync-failed` + `resync-all` |
| A DB change whose job must never be lost | **Open decision.** Ask the user; options below | — |

Never call `queue.add` inside a `prisma.$transaction` callback (D03).

Best-effort example. `enqueueSupplierSheetSync` catches and logs with its own `try/catch`;
`src/queues/fg-sheet.queue.ts` uses `runBestEffort` (`src/lib/best-effort.ts`) for the FG sheet sync.
The supplier import worker ends with `enqueueSupplierSheetResyncAll().catch(...)` when sheet sync is on.

```ts
const row = await prisma.supplier.create({ data: { ... } });
void enqueueSupplierSheetSync({ action: "upsert", supplierId: row.id, slug: row.slug });   // after the write
return mapResponse(row);
```

The enqueue function returns early when its kill switch is off, and catches and logs its own errors.

If a database change must trigger a job that must never be lost, ask the user.
An email that must go out is an example. Do not choose silently. The options are:
1. **Postgres outbox table + relay.** Insert an outbox row in the same `$transaction`. A repeatable
   job reads pending rows with `FOR UPDATE SKIP LOCKED`. It enqueues each with `jobId = outbox id`.
   Then it marks the row sent. Delivery is at-least-once; processors stay idempotent (J03).
2. **Status row + sweeper.** The change sets a status (`PENDING_SYNC`) in the same transaction. A
   repeatable job sweeps rows in that status and processes them.

Best effort with a recovery screen is not an option for such a job. Get the user's approval before you use
manual recovery instead of the no-loss guarantee. The pattern is the sheet sync: a failure
table and a resync action.

Record the choice in `docs/architecture/` and the module docs before implementation.

## J03 — Idempotent processors, deterministic job ids

BullMQ delivers at least once: a worker can crash after the work and before the ack, and a retry
runs the processor again. A processor must give the same result when it runs twice:
- upsert by a natural key (`INSERT … ON CONFLICT DO UPDATE` in `bulk.upsert.ts`);
- check the state first (record already gone → return);
- a unique constraint decides, and the violation counts as success.

Give every job a deterministic `jobId`. BullMQ ignores an `add` with an id that already exists:
- import: `jobId = import_id` (a double click on execute creates one job);
- per-record sheet sync: `` `${action}-${slug}` ``;
- singleton job: a fixed id (`"supplier-sheet-resync-all"`); before `add`, read the job's state:
  `waiting|active|delayed` → return `already_running` (409); `completed|failed` → `remove()`, then add.

## J04 — Small payloads

```ts
// ❌ a snapshot that is stale by the time the job runs, and a large Redis value
await queue.add("supplier-import", { rows });
// ✅ ids and parameters; the processor reloads the data
await queue.add("supplier-import", { import_id, mode, actorEmail }, { jobId: import_id });
```

Bulk rows of an import stay in the Redis import cache (`ImportCacheService`, owner-checked, with
a TTL). Never put secrets, tokens, or file contents in a payload.

## J05 — BullMQ owns the retry

Job options: `attempts: 3`, `backoff: { type: "exponential", delay: 5000 }`,
`removeOnComplete: { age: 3600, count: 100 }` (the status endpoint can still read it),
`removeOnFail: false` for imports (keep the failure for diagnosis), `true` for per-record sync.

- `worker.ts` → `attachWorkerLogging` logs every `failed` event with the job id and attempt.
- A final failure that users must see goes to Postgres: the sheet worker's `failed` handler
  records a `<X>SheetSyncFailure` row (`SupplierSheetSyncFailure`, `FGSheetSyncFailure`) only when `attemptsMade >= attempts`.
- An error that can never succeed on retry (record not found, payload invalid) may throw BullMQ's
  `UnrecoverableError` to skip the remaining attempts. The repo does not use it yet.
- Long processors set `lockDuration` above the expected step time (imports `60_000`).

## J06 — Thin processors (BSEC005)

```ts
export async function processSupplierImportJob(job: Job<SupplierImportJobPayload>): Promise<SupplierImportJobResult> {
    const { import_id, mode, actorEmail } = SupplierImportJobPayloadSchema.parse(job.data);   // re-validate
    await job.updateProgress(5);
    // load cache → chunked bulk upsert in $transaction per chunk → progress → result
}
```

The logic lives in service or `bulk.upsert.ts` functions, so it is tested like any service
function (T01). `check:security` fails a `*.worker.ts` that reads `job.data` without
`parse`/`safeParse` of a schema.

## J07 — Queue naming and connections (Q1–Q4)

- Add the name to `QUEUES` in `src/config/queue.ts`: kebab-case `<module>-<job>`
  (`supplier-import`, `fg-sheet-sync`). The `test-` prefix in `NODE_ENV=test` keeps test jobs
  away from staging and development queues.
- One payload type per queue. The owning feature defines the queue file
  (`<feature>/import/queue/<feature>-import.queue.ts`) and the worker file.
- `*.queue.ts` uses `bullConnection` (Q2) and never imports ioredis (Q1). `src/worker.ts` (Q3) and
  `*.processor.ts` (Q4) never import ioredis.
- Register the worker in `src/worker.ts` with `attachWorkerLogging(QUEUES.X, createXWorker())`.
  A worker that is not registered never runs.

## J08 — Redis for queues

- ERP uses one Redis server: BullMQ, the import cache, Redis locks, rate-limit windows, and login
  counters share it, separated by key prefix and `REDIS_DB`.
- Production needs `maxmemory-policy noeviction`: any other policy can delete queue keys under
  memory pressure, and jobs disappear silently. Use AOF persistence (`appendonly yes`,
  `appendfsync everysec`) so a restart keeps the queue.
  The server config is not in the repo; check it on the server before you rely on a queue.
- Tests use a separate `REDIS_DB` (`.env.test`); `flushRedis()` flushes that index before and
  after the run.

## J09 — Schedules

Cron work is a BullMQ repeatable job added at worker start:

```ts
await queue.add("wipe", {}, {
    repeat: { pattern: "0 3 1 1,7 *", tz: "Asia/Jakarta" },   // 03:00 WIB, 1 Jan and 1 Jul
    jobId: "activity-log-cleanup-cron",
});
```

- The fixed `jobId` and the repeat key make the schedule exist once, even when several worker
  processes call the bootstrap.
- Always set `tz`. Business times are `Asia/Jakarta`.
- Scheduled processors are idempotent (J03): a restart near a tick can repeat it.

## J10 — User-visible state

BullMQ job state and progress (`job.updateProgress({ synced, total, percent })`) serve the status
endpoints while the job is retained (`removeOnComplete: { age: 3600 }`). State that users need
after that window, or that an audit needs, goes to Postgres: sheet sync failures
(`<X>SheetSyncFailure` models), import results that change master data (the rows themselves), forecast
results. A status endpoint returns 404 when the job is gone; the UI treats that as "expired".
