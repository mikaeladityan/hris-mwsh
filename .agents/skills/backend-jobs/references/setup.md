# Setup — River, Job Kinds, Worker Process, Registration

## Dependencies

River v0.51 on `pgx` v5: `github.com/riverqueue/river`, the `riverpgxv5` driver, and `rivermigrate`
(`apps/api/go.mod`). River needs no Redis. Redis stays for the rate limit, the act-as session keys,
and the BFF session (ADR 0034 §5).

## River tables

`apps/api/cmd/migrate` runs the goose files and then `jobs.Migrate`
(`apps/api/internal/platform/jobs/jobs.go`), which calls River's migration API. One run sets up every table:

```bash
bun run --cwd apps/api migrate
```

## `apps/api/internal/platform/jobs/jobs.go`

| Symbol | Use |
|---|---|
| `Kind...` constants | One name per job kind. A kind is stored in `river_job`: never rename it (J07) |
| `Migrate(ctx, pool)` | Creates River's tables; safe to run again |
| `NewInsertOnlyClient(pool)` | The client of `cmd/api`. It has no workers and never runs a job |
| `NewWorkerClient(pool, workers, periodic)` | The client of `cmd/worker`. The default queue runs 10 jobs at once |

The workers of a kind live in their own module (`apps/api/internal/modules/activitylog/jobs.go`,
`apps/api/internal/modules/auth/jobs.go`), never in `platform/jobs`.

## `apps/api/cmd/worker` — the worker process

- `main.go` loads the config, opens the pool, builds the workers, starts the River client, and stops it on
  `SIGINT` or `SIGTERM` with a 30-second limit.
- `jobs.go` has `buildJobs`: one `RegisterJobs` call per module that owns a job (J01).

```go
func buildJobs(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (*river.Workers, []*river.PeriodicJob, error) {
    workers := river.NewWorkers()
    authPeriodic, err := auth.RegisterJobs(workers, deps.Deps{Pool: pool, Config: cfg, Logger: logger, Now: time.Now})
    // ...
    periodic = append(periodic, activitylog.RegisterJobs(workers, pool, logger)...)
    return workers, periodic, nil
}
```

A new module with a job adds its `RegisterJobs` call here. A worker that is not registered never runs.

## Local run

```bash
bun run --cwd apps/api worker      # long-running: start it in the background, stop it after the check
bun run --cwd apps/api dev         # API and worker together
```

The worker needs `DATABASE_URL` and the same environment as the API (`apps/api/internal/platform/config/config.go`).

## Tests

A job test calls `Work` with a fake `river.Job` against the real test database
(`apps/api/internal/modules/activitylog/jobs_test.go`). It does not start River. Test the schedule
with `Next(time)`. The test packages use `dbtest` (`../../backend-testing/SKILL.md`).

## Production database (J08)

J08 says a job never goes to Redis (ADR 0034): the queue lives in Postgres, so the database backup and the connection limit
cover it. Check that the worker pool and the API pool together stay below `max_connections`.
