# 0012 Data retention

Status: Accepted (2026-11-24; the BullMQ part superseded by [ADR 0034](0034-river-jobs.md) on 2026-12-21; branch `bugfix/data-retention`; built per plan `docs/plans/2026-11-24-data-retention.md`).
Module docs: `docs/modules/activity-log/`.

## Context

The API deleted old rows of some tables with BullMQ repeatable jobs (J09). The rules grew one module at a time:

- `logging_activities` lost every row twice a year: job `wipe`, `TRUNCATE ... RESTART IDENTITY`
  (`queues/activity-log.processor.ts:25-33,57-66`).
- `refresh_tokens` had no fixed window.

Sources: UU 27/2022 (PDP) Pasal 43(1)(a) asks the controller to delete personal data that the purpose no longer
needs. PCI DSS v4.0 10.5.1 keeps audit history for at least 12 months. BullMQ 5.x treats a repeatable entry with
another pattern as another entry; the old one stays until `removeRepeatable` or `removeRepeatableByKey` removes it
([BullMQ migration guide](https://docs.bullmq.io/guide/migrations/migrate-from-v5-to-v6),
[issue #453](https://github.com/taskforcesh/bullmq/issues/453)).

## Decision

One table of retention windows. Each delete runs in a daily repeatable job with a fixed `jobId`, `tz:
"Asia/Jakarta"`, a Redis `SET NX` lock, and batches of 1000 that repeat the cutoff guard in the delete.

| Table | Window | Job (queue) | Owner of the delete | Status |
|---|---|---|---|---|
| `logging_activities` | 365 days after `created_at` | `retention`, 03:00 (`QUEUES.ACTIVITY_LOG`) | `activity-log` service | implemented |
| `refresh_tokens` | 30 days after `expires_at` (`REFRESH_TOKEN_RETENTION_DAYS`) | `cleanup`, 04:00 (`QUEUES.REFRESH_TOKEN_CLEANUP`) | `auth/cleanup` | implemented |

Rules:

1. A retention job never deletes the whole table and never resets an id sequence.
2. A bootstrap that changes or drops a repeatable entry removes the old entry by name with
   `getRepeatableJobs` and `removeRepeatableByKey`. A Redis test proves that the old entry and its delayed job are gone.
3. A processor refuses an unknown job name, so a stale delayed job of a removed entry deletes nothing.
4. Each job name maps to one service function of the module that owns the table (J06: one service call per job).
5. Only the owner module's service imports `config/prisma` for its table (A-rules). `src/queues/` may import a
   module service, as `activity-log.processor.ts` does today.

## Consequences

- The audit trail always holds the last 365 days. The manual clean cannot go below that window (activity-log BR5).
- `suspicious_activities` has no writer and no window. A later change decides to drop or use it.

## Alternatives

- Only a new cron pattern for the activity log: leaves the semiannual entry live in Redis. Rejected.
