# Errors and Request Validation — `httpx`, the Request Validator, Database Errors

Rules: E01–E05, H02, H03, H05 in `rules.md`.

## `apps/api/internal/platform/httpx/errors.go` — the error type

The constructors, their statuses, and the code rules: E01 (`rules/architecture.md`).

### No placeholder routes

The contract lock (`docs/ai-development-flow.md` §6.2) registers no placeholder route. A route
exists only with its real handler, `d.Validate`, and `RequirePerm`. Never return a hand-made 501 to reserve a path.

## `httpx.WriteError` — the only renderer

`httpx.Handler(fn)` calls `WriteError` for the error that a handler returns. Every middleware that
refuses a request calls it too.

| Error | Response |
|---|---|
| `*httpx.AppError` | `{ success: false, error: <class>, message, code, details?, requestId }` with its status; `Retry-After` for a 503 with seconds |
| `httpx.Validation` | The same body with `error: "ValidationError"`, `code: "VALIDATION_ERROR"`, and `details` (list of `{ code, path, message }`) |
| `context.DeadlineExceeded` | Logged as a warning; `504 HTTP_EXCEPTION` "Gateway Timeout" |
| `httpx.HTTPException(status, message)` | `error: "HttpException"`, `code: "HTTP_EXCEPTION"` (malformed JSON is a 400) |
| Anything else | Logged once with `slog` (`unhandled error`); `500 { error: "InternalServerError", message: "Internal Server Error", code: "INTERNAL_SERVER_ERROR" }` |

Unknown paths and wrong methods return `404 NOT_FOUND` from `httpx.WriteNotFound`. Never write an error body in a handler (E04).
Never build a 500 by hand.

## The request validator — the only input boundary

`middleware.NewRequestValidator(doc)` (`apps/api/internal/platform/httpx/middleware/validator.go`) loads the spec
(`contract.GetSpec()`) and checks each request against its operation:

- A body that is not valid JSON → 400 `HTTP_EXCEPTION` "Malformed JSON in request body". The validator puts the body back, so the handler can decode it.
- A parameter or body that breaks the schema → 422 `VALIDATION_ERROR`. The `details` carry the path and a zod-shaped `code` (`invalid_type`, `too_small`, …), so the frontend maps them to form fields.
- The module reads input only after `d.Validate` ran (H02, H03).
- A rule the spec cannot state (a trim, a list window, a password character class) returns `httpx.Validation("Validasi gagal", []issue{…})` from the handler or the service
  (`errValidation` in `apps/api/internal/modules/user/errors.go` is the module-private helper).
- Take status codes from the status table in `rules/api.md`. It overrides `apps/api/docs/ERROR_HANDLING.md` when the two disagree (L084).

## Database errors — constraint mapping (E03)

There is no shared mapping helper in `platform`. Modules read the SQLSTATE with `errors.As` on `*pgconn.PgError`
(`pgCode` in `apps/api/internal/modules/user/errors.go`). When a second module needs the same helper, move it to `platform` (A08).

| Signal | Check | Typical mapping |
|---|---|---|
| Unique violation | `pgErr.Code == "23505"`; `pgErr.ConstraintName` picks the message | 409 or 400 "… sudah digunakan" |
| Foreign key | `"23503"` | 409 "masih dipakai" |
| No row | `errors.Is(err, pgx.ErrNoRows)` | 404 |
| Serialization failure, deadlock | `"40001"`, `"40P01"` | Retry once, or 409 "coba lagi" |

Example of map-and-wrap: E02 (`rules/architecture.md`).

Inside `db.InTx`, an error returned from the function rolls back the whole transaction. Map after the
transaction when the caller must see the business error, or return the `*httpx.AppError` from inside.
Wrap an unexpected error with `%w` and a short context: `fmt.Errorf("create division: %w", err)`.
Check `AppError` with `errors.As`; never compare error values with `==`.
