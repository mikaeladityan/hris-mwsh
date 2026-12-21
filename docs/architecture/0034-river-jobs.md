# 0034 Background jobs on River

Status: Accepted (2026-12-21; proposed 2026-12-21, branch `refactor/be-golang-bff`). It supersedes ADR 0003 and the BullMQ part of ADR 0002 and
ADR 0012. Plan: `docs/plans/2026-12-21-be-golang-bff.md`.

## Context

The current worker runs two BullMQ repeatable jobs: `activity-log-cleanup` and `refresh-token-cleanup`
(`apps/api/src/config/queue.ts:13-16`). The Go API needs a job runner. The user chose River on Postgres
(Q8). River v0.51.3 (2026-12-18) supports enqueue in the same transaction as the data, unique jobs,
retries, and periodic jobs (<https://riverqueue.com/docs/transactional-enqueueing>).

## Decision

1. `cmd/worker` runs the River client; `cmd/api` only inserts jobs. Both use `platform/jobs`.
2. River's own tables come from a goose migration that calls River's migration API, so one
   `cmd/migrate` run sets up every table.
3. The two cleanup jobs become River periodic jobs with the same schedule, retention, and batch size as
   today (BR14, ADR 0012). Their workers are in their own modules (`activity-log`, `auth`).
4. A job that must commit with its data is inserted with the same transaction (`InsertTx`).
5. River unique jobs replace the Redis `SET NX` lock of long runs. Redis stays for the rate limit,
   act-as session keys, and the BFF session.
6. Each job kind has a name constant in `platform/jobs`, the Go form of the `QUEUES` registry.

## Consequences

- BullMQ and its Redis queues leave the repo; the `backend-jobs` skill gets a River rewrite.
- Durable periodic jobs, a dead-letter queue, and workflows are River Pro features; HRIS does not use
  them. A periodic job missed during a restart runs at its next tick.

## Revisit when

- A job needs a workflow or a durable schedule that River's free features do not give.
