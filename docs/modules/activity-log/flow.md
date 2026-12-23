# Activity log — flows

Note: component names such as Prisma, BullMQ, and the SPA client come from the TypeScript stack before ADRs 0031, 0033, and 0034. The current code is in the README `Owner modules` line.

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

## Delta: company access scope (implemented, design 2026-12-22)

Rules: [README → Delta](README.md#delta-company-access-scope-discovery-2026-12-22-branch-featurecompany-access-scope-tier-full).
No River job is added or changed. The cleanup jobs above stay global (BR-L6). The advisory lock `activity-log:clean:lock`
and its ownership rules above are unchanged. No new advisory lock namespace is added.

### Writer API (BR-L1, BR-L8)

`platform/activity` keeps every existing method; each writes an untagged row. New methods write one row per company:

| Method (new) | Same as | Use |
|---|---|---|
| `LogCompanies(ctx, activity, description, companyIDs)` | `Log` (fail-safe, the request user) | a write that is not in a transaction |
| `LogTxCompanies(ctx, tx, activity, description, companyIDs)` | `LogTx` | a mutation: the row commits or rolls back with the write |
| `LogAsTxCompanies(ctx, tx, actorEmail, actAsTarget, activity, description, companyIDs)` | `LogAsTx` | a job that carries the identity it was queued with |

The new methods dedupe the ids, skip an empty id, and write one untagged row when the list is empty. The description of the
extra rows is the same text, so a group reader sees twin rows that differ only by `company_code`.

### The company of each existing writer (BR-L8)

The plan turns this table into one task per module and one test per row (AC-L12). Source of the list:
`rg "\.(Log|LogTx|LogFor|LogAs|LogAsTx)\(" apps/api/internal` on 2026-12-22.

| Module and file | Action | Company passed |
|---|---|---|
| `employee` (`create.go`, `edit.go`, `start.go`, `status.go`) | employee create, edit, start, state change | the company of the employee |
| `organization` (`assignment.go`, `contract.go`, `jabatan_job.go`) | assignment, contract, Jabatan job | the company of the employee |
| `organization` (`contract_type.go`) | contract type (global master data) | none (untagged) |
| `settings` (`service.go`, `jobs.go`) | a version at scope company or location, a company or location row, a company access change | the company of the scope target; for a location, the company of the location |
| `settings` (`service.go`) | a global, division, position, or employee type value; a template; a workflow of all companies | none (untagged) |
| `rbac` (`service.go`, `service_account_companies.go`) | account Jabatan change; company list replace | the companies of the account; for the list replace, the companies before and after the change (union) |
| `rbac` (`service.go`) | division, position, Jabatan, permission change | none (untagged, global) |
| `user` (`handler.go`, 8 sites) | account create, profile, role, status, password, delete, act-as grant | the companies of the account at write time |
| `me` (`actas.go`) | act-as start and end | the companies of the target |
| `me` (`push.go`, `service.go`) | own profile, password, push device | none (untagged, self-service) |
| `auth` (`service.go`) | login, logout, refresh | none (untagged) |
| `activitylog` (`controller.go`, `jobs.go`) | clean, retention | none (untagged) |
| `platform/httpx/middleware` (`guard.go`) | end of an act-as session on the expiry path | none (untagged; `LogFor` holds an email only) |

A hard delete of an account writes its row before the delete, in the same transaction, with the companies the account held.
A row of a company-bound action that a handler forgot to tag stays untagged and is visible to the all-companies reader only
(fail closed, AB-L5). The review check of BR-L8 finds such a caller.

### Read by scope

```mermaid
sequenceDiagram
    participant W as apps/web (BFF)
    participant A as apps/api
    participant D as Postgres
    W->>A: GET /api/app/activity-logs
    A->>D: rbac.CompanyScope(reader)
    alt scope all
        A->>D: ListActivityLogs and the bounded count (unchanged plans)
    else scope list
        A->>D: ListActivityLogsScoped and CountActivityLogsCappedScoped with company_ids
    end
    A-->>W: 200 rows, total, total_capped, company_code
```
