# Schedules — Repeatable Jobs in the Worker (J09)

All timetable work runs as BullMQ repeatable jobs. The worker process adds them at start with a
bootstrap function; BullMQ stores the repeat definition in Redis and creates one job per tick.

| Schedule | Queue | Cron (min hour day month weekday), `tz` | Work |
|---|---|---|---|
| `activity-log-retention-cron` | `QUEUES.ACTIVITY_LOG` | `0 3 * * *`, Asia/Jakarta | Delete activity-log rows older than the retention days (job name `retention`) |
| `refresh-token-cleanup-cron` | `QUEUES.REFRESH_TOKEN_CLEANUP` | `0 4 * * *`, Asia/Jakarta | Delete expired refresh tokens |

## Pattern

```ts
// src/modules/auth/cleanup/cleanup.queue.ts
export async function bootstrapRefreshTokenCleanup(): Promise<void> {
    await getRefreshTokenCleanupQueue().add("cleanup", {}, {
        repeat: { pattern: "0 4 * * *", tz: "Asia/Jakarta" },   // 04:00 WIB every day
        jobId: REFRESH_TOKEN_CLEANUP_JOB_ID,
    });
}

// src/worker.ts
attachWorkerLogging(QUEUES.REFRESH_TOKEN_CLEANUP, createRefreshTokenCleanupWorker());
bootstrapRefreshTokenCleanup().catch((error: unknown) => logger.error("Refresh token cleanup bootstrap failed", { error: … }));
```

Rules for scheduled work:
- A fixed `jobId` and the same `repeat` options make the schedule exist once, even when several
  worker processes run the bootstrap. Changing the pattern creates a new repeat key: remove the old
  one in the same change (`queue.removeRepeatableByKey` as in `bootstrapActivityLogCleanup`, or the
  job scheduler API of the BullMQ version in `package.json`).
- Always set `tz`. Business times are `Asia/Jakarta`; write the local time in a comment.
- Idempotent (J03): a restart near a tick can repeat it.
- Batched: each run processes bounded batches, so one run never overlaps the next for long.
- One summary log line per run: counts and duration.
- Bootstrap errors are logged, not fatal: the worker still serves the other queues.

## Retention job (soft-delete tables, D11)

Rule, limits, and backlog tables: D11 (`backend-dev-flow/references/rules/data.md`). The service
functions are `archiveTrashed<X>(now)` and `purge<X>Archive(now)`.

The SQL lives in the owning feature's service (`soft-delete.md` §6). The processor only loops
over batches and logs. A retention job belongs to one feature, so its queue and worker files live
in that feature folder (`queue/`), not in `src/queues/`, which holds shared processors only
(`setup.md`). Register the worker in `src/worker.ts`.

Pattern for the target `Employee` table (not existing code):

```ts
// src/modules/application/<module>/queue/<table>-retention.worker.ts (processor function)
export const employeeRetentionProcessor = async (job: Pick<Job, "name">): Promise<{ archived: number; purged: number }> => {
    if (job.name !== "retention") throw new Error(`Unknown retention job: ${job.name}`);
    const now = new Date();
    let archived = 0;
    let purged = 0;
    for (let i = 0; i < MAX_BATCHES_PER_RUN; i++) {      // bounded run; batches, not rows (D09)
        const moved = await archiveTrashedEmployees(now);
        archived += moved;
        if (moved < RETENTION_BATCH) break;
    }
    for (let i = 0; i < MAX_BATCHES_PER_RUN; i++) {
        const deleted = await purgeEmployeeArchive(now);
        purged += deleted;
        if (deleted < RETENTION_BATCH) break;
    }
    logger.info("Employee retention run", { archived, purged });
    if (archived + purged > 0) {
        await logActivityFor("system@system.local", "CLEAN", `Retensi karyawan: ${archived} diarsipkan, ${purged} dihapus permanen`);
    }
    return { archived, purged };
};

export async function bootstrapEmployeeRetention(): Promise<void> {
    await getEmployeeRetentionQueue().add("retention", {}, {     // lazy getter (J01)
        repeat: { pattern: "30 2 * * *", tz: "Asia/Jakarta" }, // 02:30 WIB every day
        jobId: "employee-retention-cron",
    });
}
```

Rules:
- One queue per module in `QUEUES` (`<module>-retention`, J07). Register its worker and call its
  bootstrap in `src/worker.ts`, as `QUEUES.REFRESH_TOKEN_CLEANUP` does.
- Run at night, outside working hours. Each batch is its own transaction, so a run never holds a
  long lock.
- Idempotent: a repeated tick finds no old rows and moves nothing (J03).
- A batch that fails on a `Restrict` FK rolls back alone. Let the job fail and retry on the next tick.
- Write the activity log entry as `system@system.local` with action `CLEAN`
  (`runRetention` in `src/queues/activity-log.processor.ts`).
- Test the service functions against the test database (`soft-delete.md` §5). The processor test
  passes a fake job `{ name: "retention" }`.

## Manual triggers

A user-triggered variant of a scheduled job (activity-log clean with a filter) is a normal job
with its own name on the same queue, a Redis lock with a token (`acquireCleanLock(token)` /
`releaseCleanLock(token)` with a compare-and-delete Lua script), and a lock refresh while it runs.
Release the lock in the worker's `completed` and `failed` handlers.

## Tests

- The processor function gets a test with a fake job (`{ id, name, data }`) against the test
  database (`src/test/activity-log/`).
- The bootstrap is not tested by adding real repeat keys in the shared Redis index; `flushRedis()`
  would remove them anyway.
