# Activity log — flows

## Jobs

Queue: `QUEUES.ACTIVITY_LOG` (`activity-log-cleanup`), worker in `src/worker.ts`, processor
`src/queues/activity-log.processor.ts`.

| Job name | Trigger | Payload | Lock | Effect | Status |
|---|---|---|---|---|---|
| `clean` | `POST /clean` (manual) | `mode: "olderThan"`, `days` in the range of [README BR5](README.md#business-rules), `actorEmail`, optional `actAsActorEmail` (J04) | the controller takes `activity-log:clean:lock` (job id as token). The processor confirms ownership before it deletes (see Lock ownership), renews, and releases it | deletes rows older than `days`. Two `CLEAN` rows by the actor: the controller writes "Memulai pembersihan ..." at enqueue, the processor writes "Bersihkan N log ..." at the end | implemented |
| `retention` | repeatable, `0 3 * * *`, `tz: "Asia/Jakarta"`, `jobId: "activity-log-retention-cron"` (J09) | empty | the processor takes `activity-log:clean:lock` with `SET NX`; a held lock → skipped | deletes rows older than 365 days in batches; one `CLEAN` row by `system@system.local` only when deleted > 0 | implemented |
| `wipe` | repeatable `0 3 1 1,7 *` | empty | none | truncated the table | removed |

`attempts: 3` with exponential backoff and `removeOnComplete` / `removeOnFail` limits follow
`bootstrapRefreshTokenCleanup` (`auth/cleanup/cleanup.queue.ts:20-29`).

## Daily retention run

```mermaid
sequenceDiagram
    participant S as BullMQ scheduler
    participant W as worker (activity-log processor)
    participant R as Redis
    participant D as Postgres
    S->>W: job retention, 03:00 WIB
    W->>R: SET activity-log:clean:lock token NX EX 600
    alt lock held (manual clean runs)
        W-->>S: skipped
    else lock taken
        loop until a batch is smaller than 1000
            W->>R: check and renew the lock (stop when this token lost it)
            W->>D: select up to 1000 id where created_at < cutoff
            W->>D: delete where id in batch and created_at < cutoff
        end
        opt deleted > 0
            W->>D: one CLEAN row by system@system.local
        end
        W->>R: release the lock when it holds this token (finally)
    end
```

## Lock ownership (design review r1 F2)

The controller lock has a TTL of 600 s. A queued `clean` job can start after the lock expired (worker down for
more than 10 minutes). Before the first delete, the processor checks the lock:

1. The lock holds the job id → keep it and renew it.
2. The lock is empty → take it with `SET NX` and the job id.
3. Another token holds it → delete nothing and return `skipped` (the status endpoint shows `completed` with
   `deleted: 0`).

The `retention` job uses steps 2 and 3 with its own token.

During the run (design review r2 F2), the delete runs in batches of 1000 for both jobs. Before each batch, the
processor checks that the lock still holds its token and renews it (the `refreshCleanLock` result, not a
fire-and-forget timer). When the check fails or Redis errors, the processor stops before the next batch and
returns `{ deleted, interrupted: true }`; it writes the `CLEAN` row only for the rows it deleted. The gate follows
`reconcileSsoSessions` (`modules/oidc/queue/sso-session.service.ts:309-316`). At most one batch can run after a
lock loss, and every delete repeats the cutoff guard, so a lost lock never deletes a row inside the window.

## Worker bootstrap

1. Read the repeatable entries of the queue (`getRepeatableJobs`).
2. Remove every entry with the name `wipe` by its key (`removeRepeatableByKey`). This also removes
   its next delayed job (proved by AC6; see ADR 0012).
3. Add the `retention` repeatable job.

The processor refuses an unknown job name, `wipe` included (AC7). A stale delayed `wipe` job
therefore fails and deletes nothing.
