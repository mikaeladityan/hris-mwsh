# Setup — Redis, `QUEUES`, Worker Process, Registration

## Dependencies

`bullmq` and `ioredis` in `apps/api/package.json`. ioredis is required: BullMQ needs an
ioredis-compatible connection, and `Bun.redis` does not provide it (`src/config/redis.ts`).

## Redis (J08)

Production Redis settings: `../../backend-dev-flow/references/rules/jobs.md` → J08. Local development uses
the host Redis (no Docker) with `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `REDIS_DB` from `apps/api/.env`.

## `src/config/queue.ts`

```ts
export const bullConnection: RedisOptions = {
  host: env.REDIS_HOST, port: env.REDIS_PORT, password: env.REDIS_PASSWORD || undefined, db: env.REDIS_DB,
};

const prefix = env.NODE_ENV === "test" ? "test-" : "";

export const QUEUES = {
  FG_IMPORT:           `${prefix}fg-import`,
  SUPPLIER_IMPORT:     `${prefix}supplier-import`,
  SUPPLIER_SHEET_SYNC: `${prefix}supplier-sheet-sync`,
  FORECAST_RUN:        `${prefix}forecast-run`,
  ACTIVITY_LOG:        `${prefix}activity-log-cleanup`,
  // ... one entry per queue
} as const;
```

- `bullConnection` is a plain options object. Each `Queue` and `Worker` opens its own connection from it.
- Every queue name goes through `QUEUES`, so tests never touch development queues.

## Architecture tests (J07)

`src/test/arch/queue.arch.test.ts` runs Q1–Q4 (`../../backend-dev-flow/references/rules/jobs.md` → J07).

A processor that needs Redis (a lock release) uses `redisClient` from `src/config/redis.ts`.

## `src/worker.ts` — the worker process

```ts
const workers: Worker[] = [];

function attachWorkerLogging(name: string, worker: Worker) {
  worker.on("error", (err) => logger.error(`Worker error on queue '${name}'`, { error: err.message, stack: err.stack }));
  worker.on("failed", (job, err) => logger.error(`Job failed on queue '${name}'`, { jobId: job?.id, jobName: job?.name, attemptsMade: job?.attemptsMade, error: err.message }));
  workers.push(worker);
}

function registerQueue(name: string, processor: Processor) {
  attachWorkerLogging(name, new Worker(name, processor, { connection: bullConnection }));
}

registerQueue(QUEUES.FX_RATE, exchangeRateProcessor);                       // simple processor
attachWorkerLogging(QUEUES.SUPPLIER_IMPORT, createSupplierImportWorker());  // feature worker factory
// ... one line per queue

bootstrapActivityLogCleanup().catch((error: unknown) => logger.error("Activity log cleanup bootstrap failed", { error: … }));

const shutdown = async () => {
  await Promise.all(workers.map((w) => w.close()));   // waits for the active job
  process.exit(0);
};
process.on("SIGTERM", shutdown);
process.on("SIGINT", shutdown);
```

- A worker that is not registered here never runs. Registration is the last step of every new job.
- Shared processors that belong to no feature live in `src/queues/` (`activity-log.processor.ts`,
  `exchange-rate.processor.ts`).

## Running

| Command | Runs |
|---|---|
| `bun run --cwd apps/api dev` | API and worker with `--hot` (also through root `bun run dev`) |
| `bun run --cwd apps/api worker` | Worker only (production command) |
| `bun run --cwd apps/api worker:dev` | Worker only with `--hot` |

Deploy the API (`bun run start`) and the worker (`bun run worker`) as two processes from the same
build. Never run processors inside the API process (J01).

## Tests and the worker

Route and service tests import `app` and services, never `src/worker.ts`. A new queue is created
lazily (J01). Some older queue files still create their queue at module load, so importing `app`
can open a BullMQ connection. Processors are tested by
calling the exported process function with a minimal job object (`backend-testing` →
`references/integrity.md` → Jobs).
