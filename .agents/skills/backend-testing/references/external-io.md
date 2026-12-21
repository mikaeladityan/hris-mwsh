# External IO — the Only Place for Fakes

Object storage, Google Sheets, outbound HTTP, and the job insert are not the code under test, so
tests replace them. Postgres and Redis are part of the system and are never faked (T04, A07).

## A small interface where the code uses it

The platform defines the interface that a module needs. A test passes a fake that implements it.
`deps.Storage` (`apps/api/internal/platform/deps/deps.go`) has `Put`, `Delete`, and `PresignGet`. The S3 client of
`apps/api/internal/platform/storage/` satisfies it. The fake of `apps/api/internal/modules/me/main_test.go` keeps the
objects in memory and records the calls:

```go
type fakeStorage struct {
	objects map[string][]byte
	types   map[string]string
	puts    []string
	failPut error // set to force the error path
}

func (f *fakeStorage) Put(ctx context.Context, key string, body []byte, contentType string) error {
	if f.failPut != nil { return f.failPut }
	f.objects[key], f.types[key] = body, contentType
	f.puts = append(f.puts, key)
	return nil
}
```

Pass it in `deps.Deps{Storage: fake}`. Each test builds its own fake, so tests stay independent.

## Rules for the interface

- One small interface per external system, defined where it is used (ADR 0031 §4). A `GoogleSheetsClient`
  interface for a future mirror goes in `apps/api/internal/platform/` (`sheet-sync`).
- Services call the interface; tests pass a fake. No fake of the database and no interface with one implementation and no external IO (A07).
- A kill switch in the config turns a mirror off (`<X>_SHEET_SYNC_ENABLED=false` in `.env.test`).

## Jobs

A job insert (`river.Client`) runs against the real test Postgres. Assert the row of `river_job`, or call the worker
`Work` function with a fake `river.Job` (`apps/api/internal/modules/activitylog/jobs_test.go`). Do not start the
River client in a unit test. Never fake the insert for a path that must commit with its data (J02).

## Rules for real clients

- A context with a deadline on every call (C04): `http.NewRequestWithContext(ctx, ...)` with a client `Timeout`.
  The `noctx` linter finds a call without a context.
- Never call them inside a `db.InTx` callback (D03). Do the IO before the transaction or after
  the commit; for object storage, upload first, write the row in the transaction, and delete the object when
  the transaction fails.
- Map provider failures to `httpx.Storage` (502) or `httpx.ServiceUnavailable` (503); never leak the
  provider's message (E04).
- Credentials come from the config only (S04); tests never hold real credentials.

## What a fake must prove

| External | Assert |
|---|---|
| Storage `Put` | Called once with a random key that does not contain the user's file name (S19) |
| Storage `PresignGet` | Called with a short ttl for downloads |
| Google Sheets | Header check first; exact ranges; chunk boundaries of 5,000 rows; clear of stale rows |
| Job insert | The args shape and the unique options; not inserted on a validation error |
| Outbound HTTP | A timeout path maps to a clean error; no retry storm |
