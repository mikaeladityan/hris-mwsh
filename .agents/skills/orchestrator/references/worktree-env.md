# Worktree environment

The one owner of the setup for a new worktree: one from `git worktree add` or one from Orca.
`start-feature`, `feature-execute` §2, `orchestrator` O3 and O5, and `transports.md` §1 point
here. A `docs` job that runs no build and no tests skips it.

A new worktree has no `apps/api/.env`, no `apps/api/.env.test`, and no `apps/web/.env` (all
gitignored). An `fe` track that runs only Vitest needs no database and no Redis index.

The Go API and the worker read the process environment only (`apps/api/internal/platform/config/config.go`).
They load no `.env` file. A shell sources the file before the command. `test:setup` does this for
`.env.test`. The test harness reads `.env.test` itself (`apps/api/internal/platform/db/dbtest/dbtest.go`).

## Steps

1. Run `bun run check:bun` first; an older Bun cannot read `bun.lock` (L344).
   Then run `bun install` when `node_modules/` is missing. Orca worktrees already have it.
2. Before the first backend test or migration, create `apps/api/.env` and `apps/api/.env.test`.
   Start from `apps/api/.env.example`. A transport row can forbid the `.env` file: read it first
   (`transports.md` §2). Put one value per line and no trailing comment: `ParseEnvFile` of `dbtest`
   keeps a comment behind a value as part of the value (L531).
3. In `.env`, set `DATABASE_URL` to a development database of this worktree:
   `hris_<short-name>`, or `hris_<name>_<track>` for a pipeline track (`createdb` asks).
   Skip this step when the transport row forbids `.env`. Then no `apps/api/.env` exists at the worker launch.
   - Never leave it on your own development database. `bun run --cwd apps/api migrate` applies
     the migrations to the database in `DATABASE_URL`.
   - Read an env file with a parser that prints only host and database; a `sed` mask misses
     quoted values. Before you reuse a copied `DATABASE_URL`, read its host. Build the new URL
     from a local URL only (L218, L488).
   - Set `BFF_SECRET` (at least 32 characters) and `PASETO_LOCAL_KEY`. The API refuses to start without them.
4. In `.env.test`, set `DATABASE_URL` to the template database of this worktree, for example
   `hris_<name>_<track>_test`. Set `REDIS_DB` to the base index of this worktree (flow §6.4).
   - The name contains `_test`. `dbtest` refuses other names (`apps/api/internal/platform/db/dbtest/dbtest.go`).
     Put the database on localhost:5432.
   - The two `DATABASE_URL` values differ. A test run must never touch the development database.
   - The test Redis index of a package is `REDIS_DB` plus the slot of that package. The package
     comment of `dbtest` lists the slots (0 to 30). `REDIS_DB` is 1 or more, and `REDIS_DB` plus the
     highest slot stays below 64. The test Redis runs with `--databases 64` (the default is 16).
     The documented bases are 1, 2, and 32. Use the base 1 for one worktree and the base 32 for a
     second worktree on the same server. Base 2 overlaps base 1; never run both at once.
   - Before you assign a base index, run `redis-cli -n <n> dbsize` for each index of the range.
     Use the range only when every index is at 0 (L105). Tests flush their index.
   - Give the development `REDIS_DB` of a worktree an index outside every test range. A test flushes its index (L555).
     The BFF session index (`apps/web/.env` `REDIS_URL`) counts too. With `.env.test` `REDIS_DB=1` the range is 1 to 31: use 0 and 63.
   - The API reads `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, and `REDIS_DB`. It has no `REDIS_URL`.
   - When the track runs the API, set `PORT` to the track API port.
5. Migrate the template database: `bun run --cwd apps/api test:setup`. It sources `.env.test` and
   runs `go run ./cmd/migrate`, which applies the goose files and the River tables. Then migrate the
   development database with `set -a && . apps/api/.env && set +a && bun run --cwd apps/api migrate`.
   A `DATABASE_URL=` prefix alone fails `config.Load`. Source the whole file (L583).
   Each package of `go test` clones the template into its own database and drops the clone at exit.
6. Create `apps/web/.env` from `apps/web/.env.example` when the track runs the web app. Set:
   - `API_URL`: the origin of the track API, for example `http://localhost:<track API port>`.
   - `BFF_SECRET`: the same value as in `apps/api/.env`.
   - `REDIS_URL`: a Redis index for BFF sessions, for example `redis://127.0.0.1:6379/<n>`.
     Choose an index outside the test range of step 4.
   - `APP_ORIGIN`: the origin of the Vite port of the track (`http://localhost:<vite port>`).
7. Run `bun run --cwd packages/contract gate` once when the track edits the contract. It needs no
   database. It regenerates the Go and TypeScript files and fails on a diff.

## Exported variables

An exported `DATABASE_URL` or `REDIS_DB` in the shell wins over the file that a command sources,
and `NODE_ENV=test` alone does not select the test database.

- Pass `env DATABASE_URL=<dev or test db>` on every `migrate` command in a worktree.
- For a `cli` worker, put `env DATABASE_URL=<track dev db> REDIS_DB=<n>` directly before the
  agent binary, after `cd "$WT" &&`. Before `env`, the `&&` would leave the agent without the values.
  Example:

  ```bash
  cd "$WT" && env DATABASE_URL=… REDIS_DB=… claude -p …
  ```

- A transport row can need the opposite. The Codex sandbox-bypass worker runs with
  `env -u DATABASE_URL -u REDIS_HOST -u REDIS_PORT -u REDIS_DB` in a worktree without `apps/api/.env`
  (`transports.md` §2, Codex row).
- Under Orca the worker reads the worktree files. Check that `env | grep -E '^(DATABASE_URL|REDIS_DB)='`
  prints nothing in the Orca terminal [Likely].

## Dev server ports

The Go API listens on `PORT` (default 3000). The Vite dev server port is fixed to 3001 in
`apps/web/package.json`. The browser never calls the API: the web server calls `API_URL` (ADR 0033).
Give each worktree its own API port and Vite port (L205), and set `API_URL` and `APP_ORIGIN` to match.

## Clean up

Remove the track worktrees after O7: `git worktree remove <path>`. Drop the track databases
(`dropdb`) when no one needs them.
