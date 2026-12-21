# 0012 Data retention

Status: Accepted (2026-11-24; the BullMQ part superseded by [ADR 0034](0034-river-jobs.md) on 2026-12-21; branch `bugfix/data-retention`; built per plan `docs/plans/2026-11-24-data-retention.md`).
Module docs: `docs/modules/activity-log/`, `docs/modules/sso/`.

## Context

ERP deletes old rows of some tables with BullMQ repeatable jobs (J09). The rules grew one module at a time:

- `logging_activities` lost every row twice a year: job `wipe`, `TRUNCATE ... RESTART IDENTITY`
  (`queues/activity-log.processor.ts:25-33,57-66`).
- `sso_sessions` of an ERP session that ended by expiry stayed open and were never deleted
  (`modules/oidc/queue/sso-session.service.ts:254-271,414-425`).
- `fg_sheet_sync_failures`, `raw_material_sheet_sync_failures`, and `supplier_sheet_sync_failures` had writers
  and no delete.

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
| `sso_sessions` | 30 days after `ended_at`; an ERP session that ended by expiry now gets `ended_at` from the reconciler | `QUEUES.SSO_SESSION_CLEANUP`, `QUEUES.SSO_SESSION_RECONCILE` | `oidc` | implemented |
| `fg_sheet_sync_failures` | 30 days after `resolved_at`; open rows stay | `fg`, 03:30 (`QUEUES.SHEET_FAILURE_CLEANUP`, new) | `inventory/fg/sheet` service | implemented |
| `raw_material_sheet_sync_failures` | 30 days after `resolved_at`; open rows stay | `rm`, 03:30 (same queue) | `inventory/rm/sheet` service | implemented |
| `supplier_sheet_sync_failures` (supplier and fragrance rows) | 30 days after `resolved_at`; open rows stay | `supplier`, 03:30 (same queue) | `suppliers/sheet` service (one table for both `is_fragrance` values) | implemented |

Rules:

1. A retention job never deletes the whole table and never resets an id sequence.
2. A bootstrap that changes or drops a repeatable entry removes the old entry by name with
   `getRepeatableJobs` and `removeRepeatableByKey`. A Redis test proves that the old entry and its delayed job are gone.
3. A processor refuses an unknown job name, so a stale delayed job of a removed entry deletes nothing.
4. The sheet failure cleanup queue has one processor in `src/queues/sheet-failure-cleanup.processor.ts`. Each
   job name maps to one service function of the module that owns the table (J06: one service call per job). The
   sync queues and their job schemas do not change. A lock per job name keeps one run per table.
5. Only the owner module's service imports `config/prisma` for its table (A-rules). `src/queues/` may import a
   module service, as `activity-log.processor.ts` does today.

## Consequences

- The audit trail always holds the last 365 days. The manual clean cannot go below that window (activity-log BR5).
- Satellites receive a back-channel logout for sessions whose ERP session expired. The first run after deploy
  may end many old sessions. The reconciler caps one run at 10 batches of 1000, so the backlog drains over several
  minutes.
- One new queue name (`QUEUES.SHEET_FAILURE_CLEANUP`) and its worker in `src/worker.ts`.
- `suspicious_activities` has no writer and no window. A later change decides to drop or use it.

## Alternatives

- A repeatable `cleanup` job on each sheet sync queue: no new queue, but three sync job schemas and workers
  change, and the cleanup waits behind sync jobs. Rejected (user, D1).
- Only a new cron pattern for the activity log: leaves the semiannual entry live in Redis. Rejected.
