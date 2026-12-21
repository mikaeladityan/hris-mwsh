---
name: backend-jobs
description: Background jobs in the backend with Redis (ioredis) + BullMQ — the worker process (src/worker.ts), queue names in src/config/queue.ts, queue and worker files inside a feature, deterministic job ids, retries with attempts and backoff, Redis locks (SET NX), progress and status endpoints, repeatable (cron) jobs, long-running runs such as forecasts, and the missing outbox. Use whenever work must happen outside the request — "export besar", "jalankan tiap malam", "queue", "BullMQ", "worker", "cron", "retry job", "job stuck", "progress import" — or when you touch src/worker.ts, src/config/queue.ts, a *.queue.ts, *.worker.ts, or *.processor.ts file.
---

# Background Jobs (Redis + BullMQ)

BullMQ 5 on ioredis gives typed queues, retries with backoff, delays, deterministic job ids,
progress, repeatable jobs, and graceful shutdown. Processors run only in the worker process
(`src/worker.ts`). Rules: J01–J10 (`../backend-dev-flow/references/rules/jobs.md`).

| Reference | Read when |
|---|---|
| `references/setup.md` | Worker process, `QUEUES`, `bullConnection`, Redis, local run, registration |
| `references/module-jobs.md` | Adding a queue and a worker to a feature (payload, processor, enqueue, tests) |
| `../backend-dev-flow/references/rules/jobs.md` → J02 | A DB change must trigger a job: what ERP does today and the open decision |
| `references/schedules.md` | Cron work as BullMQ repeatable jobs |
| `references/long-running.md` | Forecast runs, large exports, anything with progress, locks, or chunks |

A file import or a Google Sheets mirror has its own cross-track skill: `import-pipeline` or
`sheet-sync`. Load it with this skill; it names the queue steps it needs from here.

## Decide: request, job, or schedule?

```
Must the work finish before the response, and is it small?   → do it in the request (service call)
Large file, many rows, slow external API, or CPU-heavy?      → BullMQ job + status endpoint (202)
Mirror of a DB change that may fail without harm?            → void enqueue after the write + recovery path
Must never be lost and must match a DB change?               → open decision: ERP has no outbox (J02)
Runs on a timetable?                                         → repeatable job in the worker (J09)
```

## Add a job — steps

1. **Service function first.** Put the work in an exported function of the owning feature
   (service, or `bulk/bulk.upsert.ts`), written to be idempotent (J03). Test it against the real
   test database (T01).
2. **Queue name** in `QUEUES` (`src/config/queue.ts`), kebab-case `<module>-<job>` (J07).
3. **Payload schema** with zod (ids, mode, actor email only; J04) and its DTO type.
4. **Queue file** `<feature>/…/queue/<feature>-<job>.queue.ts`: a `Queue` on `bullConnection`
   (lazy getter when the API imports it), and an `enqueue<X>()` function with a deterministic
   `jobId`, `attempts`, `backoff`, and retention options (J03, J05).
5. **Worker file** `<feature>-<job>.worker.ts`: `create<X>Worker()` with a processor that parses
   `job.data` first (J06), calls the service, and reports progress; explicit `concurrency` and
   `lockDuration`.
   Recheck enqueue-time business rules in the worker before its first write (L142).
6. **Register** `attachWorkerLogging(QUEUES.X, create<X>Worker())` in `src/worker.ts`.
7. **Enqueue** from a service function, never from a controller (A04). Status endpoint for the
   user when the job takes longer than a request.
8. **Security:** the worker re-validates the payload; status endpoints check the owner (S05).
9. **Verify:** `backend-verify`, then run the worker locally against Redis and watch one job finish
   (`bun run --cwd apps/api worker`, started in the background and stopped after the check: the
   worker is a long-running process and blocks a foreground call until the timeout).

## Checklist

- [ ] Queue name in `QUEUES`; `*.queue.ts` uses `bullConnection` and never imports ioredis (J07, Q1–Q4).
- [ ] Payload carries ids, mode, and actor email; no rows, secrets, or file contents (J04).
- [ ] Processor parses `job.data` with the payload schema before use (J06, BSEC005).
- [ ] Processor is idempotent; `jobId` is deterministic (J03).
- [ ] `attempts` + exponential `backoff`; final failures users need are stored in Postgres (J05, J10).
- [ ] Redis locks use `SET … EX … NX` and are released in `finally` or the worker `failed` handler.
- [ ] When the step after a `SET NX` request marker fails, free the marker by compare-and-delete (L364).
- [ ] Inside a long transaction that holds a shared lock, write Redis progress at most once per ten batches (L383).
- [ ] No `queue.add` inside a `prisma.$transaction` callback (J02, D03).
- [ ] Worker registered in `src/worker.ts`; `concurrency` set on purpose (DB pool, external quotas).
- [ ] Production Redis: `noeviction` and persistence (J08).
- [ ] Repeatable jobs have a fixed `jobId` and `tz: "Asia/Jakarta"` (J09).
