# Import Pipeline — Tests

**Pattern (no HRIS implementation yet).** Test-first scope: `docs/conventions/testing-policy.md`.
Go tests run against the real test Postgres and Redis (T04). Frontend logic runs in
`bun run --cwd apps/web test:logic`.

## Contract

- The OpenAPI schemas carry the row limits, enums, and `import_id` format. Run
  `bun run --cwd packages/contract gate`: it bundles the spec and checks the generated files.
- Header list: the import list and the export list are the same list (round trip, `export-csv`).
  Test it in Go.
- The status schema accepts each state. `progress` is between 0 and 100.

## Go (`apps/api/internal/modules/<module>/`)

| Test | Covers |
|---|---|
| Preview | Happy path counts; invalid rows keep `errors`; missing header 400; duplicate header 400; over the row cap 413; in-file duplicates; DB conflicts with batched queries |
| Execute | An import already runs 409; no cache 404 or 400; `valid = 0` 400; foreign owner 404; same owner + mode returns the retained job; other mode 409; two parallel executes → one job (T07) |
| Routes | Each endpoint: 401, 403, status codes 201/200/202/200, `.xlsx` → 400, oversize → 413 (T02) |
| Worker | Call `Work` with a `river.Job[ImportArgs]`: progress increases, result counters, cache missing → cancel, retry resumes |
| Bulk | Bulk upsert on the test database: insert, update, `skip` mode, restore, chunk boundary (500 and 501 rows) |

Fake only external IO. Use the unique fixture prefix of the package. Run:
`bun run --cwd apps/api test`. The `dbtest` package gives each test package its own database
clone and Redis slot (`apps/api/internal/platform/db/dbtest`).

## BFF and wizard (`apps/web/src/test/<module>/import/`)

| Test | Covers |
|---|---|
| File route | Same cases as `apps/web/src/test/me/file-route.server.test.ts`: 403, 401, 411, 413, 400, 422, forward only `file` |
| Service | Exact server function calls (FQ07); a failure keeps its status; the response shape is the generated type |
| Queries | Query keys; `skipToken` for an empty id; polling 1000 ms for `queued` and `active`, `false` for `completed` and `failed`; `false` after 401, 403, 429 |
| Hook | Mock the service (FQ03). Wizard transitions idle → uploading → previewing → executing → done; restart drops a late response; double click sends one execute; invalidation runs once per `import_id` |
| Component (optional, `test:ui`) | Only a real risk: permission gating, execute disabled at `valid = 0`, file type rejection (FQ02) |

Permission gating test for the route guard (FQ04): the guard throws without the key and passes with it.

## QA black box cases

The QA report (`docs/qa/`, plan row T10 of `plan-rows.md`) holds these cases for a new wizard. Write
no new UIT document (`feature-plan` rule 5). Minimum cases:

1. User without the key opens the import URL → redirect; the API returns 403.
2. Upload a valid file → preview counts match the file.
3. Upload a file with bad rows → errors per row; execute disabled when `valid = 0`.
4. Execute each mode → progress reaches 100; list refreshes.
5. Foreign `import_id` in preview or status → 404, no data leak.
6. Wait for the cache TTL (5 minutes) → execute shows the expired message.
7. Worker stopped → status stays `queued`; start it → job completes.
8. Job fails (for example a row that breaks a constraint) → status `failed`; the wizard shows the
   failure and stops polling.

Ask the user before any browser run (FQ06).
