# Worktree environment

The one owner of the setup for a new worktree: one from `git worktree add` or one from Orca.
`start-feature`, `feature-execute` §2, `orchestrator` O3 and O5, and `transports.md` §1 point
here. A `docs` job that runs no build and no tests skips it.

A new worktree has no `apps/api/.env`, no `apps/api/.env.test`, and no `apps/api/dist/` (all
gitignored). An `fe` track that runs only Vitest needs no database and no Redis index.

## Steps

1. Run `bun run check:bun` first; an older Bun cannot read `bun.lock` (L344).
   Then run `bun install` when `node_modules/` is missing. Orca worktrees already have it.
2. Before the first backend test or migration, copy `apps/api/.env` and `apps/api/.env.test`
   from the main checkout. A transport row can forbid the `.env` copy: read it first (`transports.md` §2).
   Clear each comment-only value, such as `S3_ENDPOINT=   # ...`: the parallel test runner reads
   the comment as the value (L531).
3. In `.env`, set `DATABASE_URL` to a development database of this worktree:
   `flamboyan_<short-name>`, or `flamboyan_<name>_<track>` for a pipeline track (`createdb` asks).
   Skip this step when the transport row forbids `.env`. Then no `apps/api/.env` exists at the worker launch.
   - Never leave it on your own development database. The Prisma CLI reads only `.env`
     (`apps/api/prisma.config.ts` loads `dotenv/config`), so a Prisma command changes that database.
   - Read an env file with a parser that prints only host and database; a `sed` mask misses
     quoted values. Before you reuse a copied `DATABASE_URL`, read its host. Build the new URL
     from a local URL only (L218, L488).
4. In `.env.test`, set `DATABASE_URL` to a test database of this worktree, for example
   `flamboyan_<name>_<track>_test`. Set `REDIS_DB` to its own index (flow §6.4).
   - The name ends with `_test` or contains `_test_`. `assertTestEnvironment`
     (`apps/api/src/test/test-environment.ts`) refuses other names.
     Put the database on localhost:5432; `test:migration` and the parallel runner refuse every
     other local target (L489).
   - The two `DATABASE_URL` values differ. The guard refuses a test target with the same host,
     port, and database as `.env`: "Destructive tests cannot target the development database".
   - The two `REDIS_DB` values differ. A serial run (`test:serial`, a scoped `test <path>`) refuses
     equal ones (L123), and so does the parallel suite check (`planParallelRun`).
     Each parallel worker uses the test Redis on 6380, with its worker id as the index. Set the development `REDIS_DB` above every worker index, even on another Redis port: the guard compares only numbers (L555).
   - Before you assign a `REDIS_DB` index, run `redis-cli -n <n> dbsize`. Use the index only at 0 (L105).
   - The API reads `REDIS_HOST`, `REDIS_PORT`, and `REDIS_DB` (`apps/api/src/config/env.ts`). It has no `REDIS_URL`.
   - When the track runs the API, set `PORT` to the track API port.
5. From `apps/api`, migrate the development database: `env DATABASE_URL=<dev url> bunx prisma migrate deploy`.
   Then run the same command with the test URL. Never use `bun run test:setup` here: it always targets
   `flamboyan_test` of the main checkout (L091).
6. Run `bunx prisma generate` in `apps/api` before the first type check. It needs no `.env`.
   Without it, `tsc` reports `TS2305` on `@prisma/client`.
7. Run `bun run --cwd apps/api build` before the first web type check of the worktree.
   Under O4 and O5, run the API build before the first type check in each `be` or `contract` worktree.
   Run it again after an API route change.
   It writes `apps/api/dist/rpc.d.ts`. `bun run --cwd apps/web gate` skips the Turbo `^build` step.
   Without `dist/rpc.d.ts`, `tsc` reads the API source (`@hris/api/client` falls back to `src/rpc.ts`).
   The web options `noUnusedLocals` and `verbatimModuleSyntax` then report false errors in `apps/api/src/` (L024).

## Exported variables

`bun test` loads `.env.test` over `.env`. An exported `DATABASE_URL` or `REDIS_DB` in the shell
wins over both files, and `NODE_ENV=test` alone does not select the test database.

- Pass `env DATABASE_URL=<dev or test db>` on every Prisma command in a worktree.
- For a `cli` worker, put `env DATABASE_URL=<track test db> REDIS_DB=<n>` directly before the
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

The Vite dev server port is fixed to 3001 in `apps/web/package.json`. The `/api` proxy in
`apps/web/vite.config.ts` targets `localhost:3000`. Give each worktree its own API port and Vite
port (L205). For browser QA, set `VITE_API_URL` to the worktree API origin: the proxy does not
serve browser calls (L053; `frontend-testing` → Browser and E2E gate (FQ06), step 4).

## Clean up

Remove the track worktrees after O7: `git worktree remove <path>`.
