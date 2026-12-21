---
name: backend-jobs
description: 'Background jobs on River (Postgres): the worker process, job kinds, job args, retries, unique jobs, InsertTx, status endpoints, and periodic jobs. Use when work runs outside the request, or for "queue", "worker", "cron", "job macet", or a change to apps/api/cmd/worker or a module jobs.go file.'
---

# Background Jobs (River on Postgres)

River (ADR 0034) stores jobs in Postgres. It gives typed job args, retries with backoff, unique
jobs, periodic jobs, and graceful shutdown. Workers run only in the worker process
(`apps/api/cmd/worker`). The API process only inserts jobs. Rules: J01–J10
(`../backend-dev-flow/references/rules/jobs.md`).

| Reference | Read when |
|---|---|
| `references/setup.md` | Worker process, `apps/api/internal/platform/jobs/`, River tables, local run, registration |
| `references/module-jobs.md` | Adding a job kind and a worker to a feature (args, worker, insert, tests) |
| `../backend-dev-flow/references/rules/jobs.md` → J02 | A DB change must trigger a job: `InsertTx` makes it atomic |
| `references/schedules.md` | Cron work as River periodic jobs |
| `references/long-running.md` | Runs (for example a payroll run), large exports, anything with progress, uniqueness, or chunks |

A file import or a Google Sheets mirror has its own cross-track skill: `import-pipeline` or
`sheet-sync`. Load it with this skill; it names the job steps it needs from here.

## Decide: request, job, or schedule?

```
Must the work finish before the response, and is it small?   → do it in the request (service call)
Large file, many rows, slow external API, or CPU-heavy?      → River job + status endpoint (202)
Must never be lost and must match a DB change?               → InsertTx in the same transaction (J02)
Mirror of a DB change that may fail without harm?            → insert after the write + recovery path
Runs on a timetable?                                         → periodic job in the worker (J09)
```

## Add a job — steps

1. **Service function first.** Put the work in a function of the owning module, written to be idempotent (J03).
   Test it against the real test database (T01).
2. **Kind constant** in `apps/api/internal/platform/jobs/jobs.go`, snake_case. Never rename a kind: it is stored in `river_job` (J07).
3. **Args struct** in `apps/api/internal/modules/<module>/jobs.go`: ids, mode, actor email only (J04). Add `Kind()` and `InsertOpts()`
   (`MaxAttempts`, `UniqueOpts`; J05).
4. **Worker** in the same file: embed `river.WorkerDefaults[Args]` and write `Work(ctx, job)`. Validate the args before the
   first write; return `river.JobCancel(err)` for a payload that a retry cannot fix (J06). Check `ctx` between batches.
   Recheck enqueue-time business rules before the first write (L142).
5. **Register** the worker in a `RegisterJobs` function of the module and call it from `apps/api/cmd/worker/jobs.go` (J01).
6. **Insert** from a service or handler: `Jobs.InsertTx(ctx, tx, args, nil)` inside `db.InTx` when the job must commit with
   its data (J02). Add a status endpoint when the job takes longer than a request.
7. **Security:** the worker re-validates the args; the status endpoint checks the owner (S05).
8. **Verify:** `backend-verify`, then run the worker locally and watch one job finish
   (`bun run --cwd apps/api worker`, started in the background and stopped after the check: the
   worker is a long-running process and blocks a foreground call until the timeout).

## Checklist

- [ ] Kind constant in `apps/api/internal/platform/jobs/jobs.go`; no inline kind string (J07).
- [ ] Args carry ids, mode, and actor email; no rows, secrets, or file contents (J04).
- [ ] The worker validates the args before use (J06). A permanent failure returns `river.JobCancel`.
- [ ] The worker is idempotent. A repeated run changes nothing (J03).
- [ ] `MaxAttempts` set; final failures users need are stored in Postgres (J05, J10).
- [ ] A job that must not overlap has `UniqueOpts` with `ByState` that leaves out `completed`, so the next run can insert.
- [ ] Inside a long transaction that holds a shared lock, write progress at most once per ten batches (L383).
- [ ] `InsertTx` uses the transaction of the data change (J02, D03).
- [ ] The worker is registered in `apps/api/cmd/worker/jobs.go`; `MaxWorkers` fits the DB pool and external quotas.
- [ ] Periodic jobs have a fixed `ID` and a time zone in the schedule (J09).
- [ ] J08 (queue Redis settings): Retired (ADR 0034): River uses Postgres. Redis keeps the rate limit, act-as keys, and the BFF session.
