# Errors and Request Validation — `errors.ts`, `errorHandler`, `validator.ts`, `prisma-errors.ts`

Rules: E01–E05, H02, H03, H05 in `rules.md`.

## `src/lib/errors.ts` — the error types

The classes, their statuses, and the code rules: E01 (`rules/architecture.md`).

### No placeholder routes

The contract lock (`docs/ai-development-flow.md` §6.2) registers no placeholder route. A route
exists only with its real handler, `validate(...)`, and `requirePerm(...)`. Never throw a
hand-made 501 to reserve a path.

## `src/middleware/error.handler.ts` — the only renderer

`app.onError(errorHandler)` turns every thrown value into the error envelope:

| Thrown | Response |
|---|---|
| `ValidationError` | `{ success: false, error: "ValidationError", message, code, details?, requestId }` with its status |
| Other `AppError` | `{ success: false, error: <class name>, message, code, requestId }`; `Retry-After` for `ServiceUnavailableError` with seconds |
| Hono `HTTPException` (for example the 503 of `/health`, `timeout`) | `{ success: false, error: "HttpException", message, code: "HTTP_EXCEPTION", requestId }` |
| Anything else | Logged once (`Unhandled Exception`, stack outside production); `500 { error: "InternalServerError", message: "Internal Server Error", code: "INTERNAL_SERVER_ERROR" }` |

Unknown paths return `404 NOT_FOUND` from `app.notFound`. Never catch an error in a controller
only to format it (E04). Never throw a 500 by hand.

## `src/lib/validator.ts` — the only input boundary

```ts
export function validate<T>(target: "json" | "query" | "param", schema: ZodSchema<T>, statusCode = 422);
export function getValidated<T>(c: Context, target: "json" | "query" | "param"): T;
export const hasPerm = (c: Context, perm: string): boolean;   // is_system → true; else perms.includes(perm)
```

- `validate` runs `schema.safeParse(value)` in Hono's validator and throws
  `new ValidationError("Validasi gagal", result.error.issues, statusCode)`. The `details` are the
  zod issues (path, code, message). The frontend maps them to form fields.
- Pass a status other than 422 only when the module contract says so.
- Take status codes from the status table in `rules/api.md`. It overrides
  `apps/api/docs/ERROR_HANDLING.md` when the two disagree (L084).
- Malformed JSON never reaches the handler: Hono's validator throws an `HTTPException` (400)
  before `safeParse`, and `errorHandler` renders it with code `HTTP_EXCEPTION`.
- `getValidated<T>` returns the parsed value. The generic must be the DTO of the same schema.

## `src/lib/prisma-errors.ts` — constraint mapping helpers (E03)

| Helper | Prisma code | Typical mapping |
|---|---|---|
| `isPrismaUniqueError(err)` | P2002 | 400 "… sudah digunakan" (project standard) |
| `isPrismaUniqueErrorOn(err, field)` | P2002 on one field (reads `meta.target`, `fields`, driver adapter cause) | Pick the message per field |
| `isPrismaNotFoundError(err)` | P2025 | 404 |
| `isPrismaForeignKeyError(err)` | P2003, or the driver's "violates foreign key constraint" | 409 "masih dipakai" |
| `isPrismaTransactionStartTimeout(err)` | P2028 "Unable to start a transaction" | 409 or 503 "coba lagi" |
| `isPrismaSerializationError(err)` | P2034 / P2028 | Retry once or 409 |

Example of map-and-rethrow: E02 (`rules/architecture.md`).

Inside an interactive transaction, a mapped error thrown from the callback rolls back the whole
transaction. Map after the transaction when the caller must see the business error, or throw the
`AppError` inside the callback.

## Narrowing `unknown` in `catch`

`useUnknownInCatchVariables` types every `catch` variable as `unknown`. Narrow before use:

```ts
} catch (err) {
    if (err instanceof AppError) throw err;
    logger.error("Sheet write failed", { error: err instanceof Error ? err.message : String(err) });
    throw new ServiceUnavailableError("Google Sheets tidak dapat dihubungi");
}
```
