# API Integration Verification

Use a full-flow Go test to prove that the middleware, the request validator, the handler, the
service, the database, and the response envelope work together. A route test mounts the module
routes on a test mux with the real `Guard` and the spec validator, and sends requests with
`httptest`. Use a real Postgres and Redis through `dbtest`, as `backend-testing` describes.

## Environment and reset

Run from the repo root:

```bash
bun run --cwd apps/api test:setup   # migrate the template database of apps/api/.env.test
bun run --cwd apps/api test         # go test -race -count=1 -timeout 30m ./...
```

`dbtest.Run` (called from `TestMain`) clones the template database into `<template>_<package>`
and drops the clone at exit. `dbtest.Redis` gives a package its own Redis index, `REDIS_DB` +
slot, and flushes it at the start and the end. Read the package comment of
`apps/api/internal/platform/db/dbtest` for the slot list. A new package that needs Redis takes the
next free slot and adds it to that list. Slots run from 0 to 30. The test Redis must run with
`--databases 64`; a default Redis has 16 indexes and rejects a higher one.

The tests of one package share one database clone. Call `dbtest.ResetAccessData` and the seed
helpers (`SeedBase`, `SeedAccount`, `SeedRole`, `SeedRefreshToken`) at the start of a test. Never
replace Postgres or Redis with a mock in a service or integration test. If the sandbox refuses
a localhost connection, repeat the same command in an environment that reaches both services,
and record both results.

## Request matrix

| Case | Assertion minimum |
|---|---|
| Happy path | Explicit HTTP status, the `{"status":"success","data":…}` envelope, the data shape of the spec schema |
| Missing or invalid input | 400 or 422 as the spec says, with field path and details from the request validator |
| Unauthenticated | 401, no side effect |
| Authenticated without permission | 403, no data leak. Not for a self-service route in `internal/modules/me/` that touches only the rows of the token account (S01 exception): test own-row scope (404) |
| Missing resource | 404 |
| State or version conflict | 409, and the version and transaction stay consistent |
| Race or unique constraint | Two parallel requests: one succeeds, one returns the expected error |
| Idempotency | An exact retry does not repeat the side effect; a different payload is refused |

Make a protected-route token with `auth.Tokens.EncryptAccess` and an account that the seed
helpers inserted. Do not use an arbitrary `sub`. Assert the HTTP status, not only the body.

## Contract and evidence

Check a response against the spec schema (the generated types in `apps/api/internal/contract`).
Do not copy a schema into a test. For each test report, record the command, the test files, the
dependency state, a fresh run or a cache hit (`-count=1` makes every run fresh), and the failure
diagnosis. Use unique fixture ids and scoped cleanup; avoid a blanket `DELETE` in a test.

## Focused commands

```bash
cd apps/api
go test -race -count=1 ./internal/modules/<module>/...
go test -race -count=1 -run '<TestName>' ./internal/modules/<module>/
```

After a layer change, also run `bun run --cwd apps/api gate`. Run `bun run --cwd apps/api build`
when the build or the configuration is affected.
