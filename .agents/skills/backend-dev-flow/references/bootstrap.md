# Bootstrap — `cmd/`, `platform/config`, Scripts

Global middleware and mounts are in `app-and-state.md`.

`apps/api` is one Go module that builds four binaries from one code base: the HTTP server
(`cmd/api`), the River worker (`cmd/worker`), the migrator (`cmd/migrate`), and the seeder (`cmd/seed`).
Route tests import `internal/app` or one module and never start a server.

```text
apps/api/
├─ cmd/
│  ├─ api/main.go          # HTTP server: config, pool, Redis, insert-only River client, graceful shutdown
│  ├─ worker/{main,jobs}.go # River worker client; jobs.go registers the module workers and periodic jobs
│  ├─ migrate/main.go      # goose up|down|status on the embedded files, then River's own migrations
│  └─ seed/main.go         # base data; `--rbac-only` seeds only the RBAC base
├─ internal/
│  ├─ app/                 # NewHandler: wiring and the global middleware chain
│  ├─ platform/            # config, db, db/dbtest, httpx, httpx/middleware, auth, rbac, activity, jobs, redis, storage, logging, health, deps, jsontime
│  ├─ modules/<module>/    # auth, me, rbac, user, master, activitylog
│  ├─ contract/            # api.gen.go (generated), oapi-codegen.yaml
│  ├─ archtest/            # layer rules over `go list`
│  ├─ parity/              # route table test and the list of ported tests
│  └─ seed/                # seed queries and logic
├─ migrations/             # goose files, embedded by embed.go
├─ sqlc.yaml  .golangci.yml  go.mod  go.sum
└─ docs/                   # legacy API docs per module
```

## `cmd/api`

1. `config.LoadAPI()` reads the environment. A missing required value stops the process. The API also requires `BFF_SECRET`.
2. `db.NewPool` opens the pool and pings Postgres; `platformredis.New` opens the Redis client.
3. `jobs.NewInsertOnlyClient(pool)` builds the client that modules use to insert jobs.
4. `storage.New` builds the object storage client. It makes no network call at start.
5. `app.NewHandler(ProcessDeps{…})` builds the handler.
6. `http.Server` listens on `LISTEN_HOST:PORT` (default `127.0.0.1:3000`).
7. `SIGINT` or `SIGTERM` → `srv.Shutdown` with a timeout, then the pool and Redis close.

## `cmd/worker`

- Loads the config, opens the pool, calls `buildJobs` (`cmd/worker/jobs.go`), builds the worker client with
  `jobs.NewWorkerClient(pool, workers, periodic)`, starts it, and stops it on `SIGINT` or `SIGTERM` (`client.Stop` waits for the running jobs).
- A module with a job exposes `RegisterJobs`; `buildJobs` calls it. Details: `backend-jobs`.

## `cmd/migrate`

`go run ./cmd/migrate [up|down|status]` (default `up`). It runs the embedded goose files, then River's migrator, so one run sets
up every table. `down` reverts one goose migration only. Script: `bun run --cwd apps/api migrate`.

## `platform/config`

`apps/api/internal/platform/config/config.go` parses the environment with `caarlos0/env`.
`Config` prints a safe form (`String`, `LogValue`); never log its fields one by one.

| Group | Variables |
|---|---|
| Process | `NODE_ENV`, `APP_NAME`, `LISTEN_HOST` (default `127.0.0.1`), `PORT` (3000), `LOG_LEVEL` |
| Database | `DATABASE_URL` (required), `DATABASE_MAX_CONNS` |
| Redis | `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `REDIS_DB` |
| BFF | `BFF_SECRET` (shared secret, at least 32 characters) |
| Auth | `PASETO_LOCAL_KEY` (required, 64 hex characters), `ACCESS_TOKEN_TTL_SEC`, `REFRESH_TOKEN_TTL_SEC`, `REFRESH_COOKIE_NAME`, `REFRESH_TOKEN_RETENTION_DAYS`, `COOKIE_DOMAIN`, `CORS_ORIGINS` (origin guard of refresh and logout) |
| Storage | `S3_BUCKET`, `S3_REGION`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_ENDPOINT`, `S3_PRESIGNED_TTL_SEC` |

A new environment variable: add a field with an `env` tag and a safe default (or `notEmpty`) in `config.go`, validate it in
`validate()` when a wrong value can start a broken process, add it to `apps/api/.env.example` with a placeholder, and add it to the CI
`env:` block of `.github/workflows/sop-gate.yml` when tests need it (S04).

## Environment files

| File | Loaded by | Purpose |
|---|---|---|
| `apps/api/.env` | You (`set -a; . ./.env`) or your process manager; Go reads only the process environment | Development database and Redis index |
| `apps/api/.env.test` | `test:setup` (`set -a && . ./.env.test`) and the `dbtest` package, which reads it | `DATABASE_URL` to a `_test` template database, a base `REDIS_DB` apart from development |
| `apps/api/.env.example` | People | The variable list with placeholders; the only committed one |

`.env.test` is gitignored. The Go binaries never read `.env` by themselves.

## `apps/api/package.json` scripts

| Script | Command | Use |
|---|---|---|
| `dev` | `go run ./cmd/api & go run ./cmd/worker & wait` | API + worker |
| `start` / `worker` | `go run ./cmd/api` / `go run ./cmd/worker` | One process each |
| `migrate` | `go run ./cmd/migrate` | goose + River migrations |
| `seed`, `seed:rbac` | `go run ./cmd/seed` (`--rbac-only`) | Seed data; refuses to run unless `SEED_TARGET_DB` equals the `DATABASE_URL` database name |
| `typecheck` | `go build ./...` | G13 |
| `build` | `go build -o dist/ ./cmd/...` | The binaries |
| `fmt:check` | `test -z "$(gofmt -l .)"` | G08 |
| `lint` | `go tool golangci-lint run ./...` | `.golangci.yml` |
| `sqlc:diff` | `go tool sqlc diff` | D06 |
| `check:arch` | `go test -count=1 ./internal/archtest/...` | A02, A04, A06, A08 |
| `vulncheck` | `go tool govulncheck ./...` | S08 |
| `test` | `go test -race -count=1 -timeout 30m ./...` | Whole suite; needs `.env.test` and the test Redis |
| `test:setup` | `set -a && . ./.env.test && set +a && go run ./cmd/migrate` | Migrate the template test database |
| `check` / `gate` | `check:arch` / vet + `fmt:check` + `lint` + `sqlc:diff` + `check:arch` | Package gate used by `turbo run gate` |

To regenerate code: `go tool sqlc generate` (store), `bun run --cwd packages/contract generate` (spec, Go and TypeScript types, permissions).
