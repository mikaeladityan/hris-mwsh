# A Job Inside a Feature — `queue/<feature>-<job>.{queue,worker}.ts`

Example: the supplier import (`src/modules/application/suppliers/import/`). The same shape serves
any feature job. The queue file below is the template for a new queue: it is lazy (J01). The real
`supplier-import.queue.ts` still creates its queue at module load; the repo's lazy example is
`getRefreshTokenCleanupQueue()` in `modules/auth/cleanup/cleanup.queue.ts`.

```
suppliers/import/
├─ import.schema.ts                       # re-export of @hris/shared + BE-internal sanitizers
├─ import.service.ts                      # preview, getPreview, execute (lock + enqueue), getStatus
├─ import.controller.ts, import.route.ts
├─ queue/supplier-import.queue.ts         # Queue + enqueueSupplierImport()
├─ queue/supplier-import.worker.ts        # processSupplierImportJob() + createSupplierImportWorker()
└─ bulk/bulk.upsert.ts                    # bulkUpsertSuppliers(tx, chunk, mode), chunkArray()
```

## 1. Payload schema

```ts
// @hris/shared/suppliers/import/import.schema.ts (or BE-internal in the BE schema file)
export const SupplierImportJobPayloadSchema = z.object({
  import_id: z.string().uuid(),
  mode: z.enum(["skip", "update"]),
  actorEmail: z.string().email(),
});
export type SupplierImportJobPayloadDTO = z.infer<typeof SupplierImportJobPayloadSchema>;
```

Ids, mode, and the actor email only (J04). The rows stay in the Redis import cache.

## 2. Queue file

```ts
import { Queue } from "bullmq";
import { bullConnection, QUEUES } from "../../../../../config/queue.js";

let queue: Queue<SupplierImportJobPayload> | undefined;

// Lazy: importing app.ts must not open a BullMQ socket (J01).
export function getSupplierImportQueue(): Queue<SupplierImportJobPayload> {
    if (!queue) queue = new Queue<SupplierImportJobPayload>(QUEUES.SUPPLIER_IMPORT, { connection: bullConnection });
    return queue;
}

export const enqueueSupplierImport = async (importId: string, mode: ImportMode, actorEmail: string): Promise<void> => {
    await getSupplierImportQueue().add("supplier-import", { import_id: importId, mode, actorEmail }, {
        jobId: importId,                                    // a double click creates one job (J03)
        attempts: 3, backoff: { type: "exponential", delay: 5000 },   // options and reasons: ../../backend-dev-flow/references/rules/jobs.md → J05
        removeOnComplete: { age: 3600, count: 100 }, removeOnFail: false,
    });
};
```

## 3. Worker file

```ts
export async function processSupplierImportJob(job: Job<SupplierImportJobPayload>): Promise<SupplierImportJobResult> {
    const { import_id, mode, actorEmail } = SupplierImportJobPayloadSchema.parse(job.data);   // J06, BSEC005
    await job.updateProgress(5);
    const cache = await ImportCacheService.get<CachedPreview>(PREFIX, import_id, actorEmail);
    if (!cache) throw new Error("Cache tidak ditemukan — sesi import mungkin sudah kadaluarsa");
    // ... dedupe, resolve slugs and codes in batches (no per-row query, D09)
    for (const [i, chunk] of chunkArray(bulkRows, 500).entries()) {
        await prisma.$transaction((tx) => bulkUpsertSuppliers(tx, chunk, mode, false), { maxWait: 60_000, timeout: 120_000 });
        await job.updateProgress(35 + Math.floor(((i + 1) / chunks.length) * 55));
    }
    await ImportCacheService.remove(PREFIX, import_id);
    await redisClient.del(`${PREFIX}:lock:${import_id}`);    // release the execute lock on success
    return { import_id, total: cache.total, ...counters };
}

export const createSupplierImportWorker = () => {
    const worker = new Worker<SupplierImportJobPayload, SupplierImportJobResult>(
        QUEUES.SUPPLIER_IMPORT,
        async (job) => processSupplierImportJob(job),
        { connection: bullConnection, concurrency: 1, lockDuration: 60_000 },
    );
    worker.on("failed", async (job) => {
        if (!job) return;
        await redisClient.del(`${PREFIX}:lock:${job.data.import_id}`).catch((e: unknown) => logger.error("…", { error: … }));
    });
    return worker;
};
```

- Export the process function separately, so tests call it with a minimal job object.
- `concurrency: 1` for imports: one import at a time protects the pool and keeps row order.
- `lockDuration` above the longest step, or BullMQ treats the job as stalled and runs it again.

## 4. Register

```ts
// src/worker.ts
attachWorkerLogging(QUEUES.SUPPLIER_IMPORT, createSupplierImportWorker());
```

## 5. Enqueue

From a service function, never from a controller (A04):
- no DB change must match the job → enqueue directly (import execute, forecast run);
- after a DB change, best effort → `void enqueue…()` after the write, with a recovery path
  (`sheet-sync` skill);
- after a DB change, must not be lost → open decision (J02, `backend-dev-flow/references/rules/jobs.md`).

Another feature that needs this job calls a function of the owning feature through a shared
`src/lib/` primitive or its own route; it never builds the payload itself (A02, J07).

## 6. Status endpoint

```ts
export const getStatus = async (importId: string, requesterEmail: string): Promise<ResponseSupplierImportStatusDTO> => {
    const job = await getSupplierImportQueue().getJob(importId);
    if (!job || job.data.actorEmail !== requesterEmail) throw new NotFoundError("Job import tidak ditemukan");   // owner check (S05)
    const state = (await job.getState()) as ImportJobState;
    return { import_id: importId, state, progress: Number(job.progress ?? 0), ...(job.returnvalue && { result: job.returnvalue }), ...(job.failedReason && { failedReason: job.failedReason }) };
};
```

Narrow `job.returnvalue` and `job.progress` with the result schema before you return them (G02).

## 7. Tests

- The service and bulk functions get normal tests against the test database (T01, J03: running
  the same chunk twice gives the same rows).
- The process function gets a test with a fake job object (`{ data, updateProgress }`) and a
  seeded cache; assert the rows, the progress calls, and the lock release.
- Execute: lock conflict → 409, missing cache → 400, two parallel executes → one job.
- Status: unknown id → 404, another user's job → 404.
- Run the worker locally once (`backend-jobs` step 9).
