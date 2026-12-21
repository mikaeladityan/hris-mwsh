# Import Pipeline — Tests

Test-first scope: `docs/conventions/testing-policy.md`. Backend runs against the real test
Postgres and Redis (T04). Frontend logic runs in `bun run --cwd apps/web test:logic`.

## Shared contract (`packages/shared`, `import.schema.test.ts`)

- Row schema: valid row, every reject path (empty required cell, bad enum, bad number,
  too long), boundary values, and normalization (trim, uppercase, `TRUE`/`FALSE`).
- Header constants equal the export headers (round trip, `export-csv`).
- Request and param schemas reject a non-uuid `import_id` and an unknown `mode`.
- Status schema accepts each state and rejects `progress` outside 0–100.

Run: `bun run --cwd packages/shared gate`.

## Backend (`apps/api/src/test/<module>/<scope>/import/`)

| File | Covers |
|---|---|
| `import.preview.test.ts` or `import.service.test.ts` | Happy path counts; invalid rows keep `errors`; missing header 400; duplicate header 400; over `IMPORT_MAX_ROWS` 413; in-file duplicates; DB conflicts with batched queries |
| `import.lifecycle.test.ts` | Execute: lock held 409; no cache 404 or 400; `valid = 0` 400; foreign owner 404; same owner + mode returns the retained job; other mode 409; lock released after an enqueue failure; two parallel executes → one job (T07) |
| `import.routes.test.ts` | Each endpoint: 401, 403, status codes 201/200/202/200, `.xlsx` → 400, oversize → 413 (T02) |
| `import.worker.test.ts` | Call `process<X>ImportJob` with a fake job (`{ data, updateProgress }`): progress increases, result counters, cache missing → error, retry resumes (when the worker resumes) |
| `import.bulk.test.ts` | Bulk upsert on the test database: insert, update, `skip` mode, restore, chunk boundary (500, 501 rows) |

`spyOn` is allowed only for external IO and the queue: `queue.add`, `queue.getJob`,
`redisClient`, `ParseCSV`, `ImportCacheService`. Restore spies in `afterEach`. Never mock
Prisma (T04). Use a unique fixture prefix per file (T06).

Run: `bun run --cwd apps/api test src/test/<module>/<scope>/import/` (a scoped serial run with the package timeout).

## Frontend (`apps/web/src/test/<module>/<scope>/import/`)

| File | Covers |
|---|---|
| `import.service.test.ts` | `vi.mock("@/lib/api")`; exact calls with path, method, `formData` or `json` (FQ07); response parse rejects a bad shape; `ApiClientError` passes through |
| `import.queries.test.ts` | Query keys; `skipToken` for an empty id; polling 1000 ms for `queued`/`active`, `false` for `completed`/`failed`; `false` after 401, 403, 429 |
| `use.import.test.tsx` | Mock the service (FQ03). Wizard transitions idle → uploading → previewing → executing → done; restart drops a late response; double click sends one execute; invalidation runs once per `import_id` |
| `components/index.test.tsx` (optional, `test:ui`) | Only a real risk: permission gating, execute disabled at `valid = 0`, file type rejection (FQ02) |

Permission gating test for the route guard (FQ04): `requirePermission(store, key)` throws
without the key and passes with it.

## QA black box cases

The QA report (`docs/qa/`, plan row T10 of `plan-rows.md`) holds these cases for a new wizard. Write
no new UIT document (`feature-plan` rule 5). Older examples: `docs/testing/forecast-recipe-fe-uit.md` (U02, U03, U17). Minimum cases:

1. User without the key opens the import URL → redirect; API returns 403.
2. Upload a valid file → preview counts match the file.
3. Upload a file with bad rows → errors per row; execute disabled when `valid = 0`.
4. Execute each mode → progress reaches 100; list refreshes.
5. Foreign `import_id` in preview or status → 404, no data leak.
6. Wait for the cache TTL (5 minutes) → execute shows the expired message.
7. Worker stopped → status stays `queued`; start it → job completes.
8. Job fails (for example a row that breaks a constraint) → status `failed`; the wizard shows the
   failure and stops polling.

Ask the user before any browser run (FQ06).
