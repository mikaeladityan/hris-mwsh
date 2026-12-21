# Rules H — HTTP and API Contract

The API contract flows one way: Prisma model → `@hris/shared` zod schemas and DTOs
(`packages/shared/src/<path>/<feature>.schema.ts`) → BE re-export + `validate(...)` → Hono route
types (`apps/api/src/rpc.ts`, exported as `@hris/api/client`). `apps/web` types against the
`@hris/shared` DTOs and calls the API with `apiFetch`; it does not wait for the route types (flow
§6.2). The frontend imports
the same schema. A field that is not in the shared schema does not exist for the frontend.

## H01 — The contract lives in `@hris/shared` (R005)

Pattern with the target module `employee` (not existing code). Real HRIS example:
`packages/shared/src/rbac/division/division.schema.ts` and its BE re-export.

```ts
// packages/shared/src/employee/employee.schema.ts — the only definition
export const RequestEmployeeSchema = z.object({ name: z.string().trim().min(1).max(100), employment_type: z.enum(EmploymentType).default("PERMANENT"), /* ... */ });
export type RequestEmployeeDTO = z.input<typeof RequestEmployeeSchema>;

export const ResponseEmployeeSchema = z.object({ code: z.string(), slug: z.string(), deleted_at: zDate.nullable(), created_at: zDate, /* ... */ });
export type ResponseEmployeeDTO = z.infer<typeof ResponseEmployeeSchema>;

export const QueryEmployeeSchema = z.object({ page: zQueryNumber.pipe(z.number().int().positive()).default(1).optional(), /* ... */ });
export type QueryEmployeeDTO = z.infer<typeof QueryEmployeeSchema>;

export const ParamEmployeeSchema = z.object({ slug: z.string().trim().min(1) });
export type ParamEmployeeDTO = z.infer<typeof ParamEmployeeSchema>;
```

```ts
// apps/api/src/modules/application/employee/employee.schema.ts — re-export only
export * from "@hris/shared/employee/employee.schema";
// + BE-internal schemas only: job payloads, CSV sanitizers, export column constants
```

- `<path>` mirrors the BE module tree without `application/` (`rbac/division/division.schema.ts`).
- A BE schema file that declares a wire `z.object` for Request/Response/Query/Param is a violation.
  R005 fails it, and it fails a wire-named re-export from a module outside `@hris/shared`.
- Export base pairs: `Request<F>Schema` + `Request<F>DTO`, `Response<F>…`, `Query<F>…`,
  `Param<F>…`. R005 fails when an `XSchema` has no `XDTO`.
- **Iron Law:** no mechanical derivative. A mechanical derivative is an exported schema whose
  whole initializer is `.partial()`, `.pick()`, `.omit()`, or `.required()` of another exported
  schema, or a named `type XDTO = Partial<…>`. The consumer derives it inline:
  `validate("json", RequestEmployeeSchema.partial())` in the route,
  `data: Partial<RequestEmployeeDTO>` in the service signature.
- **What the gates see (L348).** After a symbol moves to another package, plant one violation
  and prove that each gate that checked it still fails. R005 in `packages/shared` fails a mechanical derivative: a
  `.partial()`/`.pick()`/`.omit()`/`.required()` chain on a schema name, or a `Partial<…>` type.
  A chain with `.extend()`, `.strict()`, or `.refine()` passes: review checks that shape difference.
  `packages/shared/scripts/conventions/r005-baseline.ts` is empty since #550. Do not add an entry:
  fix the hit. A stale entry fails.
  `bun scripts/check-parity.ts` (`enum-inline`) fails a `z.enum([...])` literal that copies a
  Prisma enum: use the array of `enums.ts`. `scripts/parity/allowlist.ts` lists only frozen compat
  copies (`*.frozen.ts`), which must keep their own values.
- **Per-operation request schema.** Export `Request<F><Action>Schema` + DTO only when its shape
  differs from the base schema (Google AIP-133, AIP-134, AIP-203; L155). A shape difference is one
  of these:
  - a create-only field: the create body accepts it, and the update contract leaves it out.
    Examples: a code or an owner division that cannot change (AIP-203 `IMMUTABLE`, when the
    update schema leaves it out), and a request input such as `idempotency_key`;
  - a field that only update requires (`version` or `expected_version` for the optimistic lock);
  - a different default or refine (a create default must not fill an omitted update field).
  Reason: `.partial()` makes a required `version` optional, so the lock check stops. Zod 4 also
  applies a field default inside `.partial()`, so a create default overwrites the stored value.
  Write one sentence above the schema that names the difference.
- New schemas use `Request<F><Action>Schema`, never `RequestCreate<F>Schema` or `RequestUpdate<F>Schema`.
- DTO helpers: `z.input<>` for JSON Request DTOs; `z.infer<>` for Query, Param, and Response DTOs.
- Read-only modules export only Query + Response. Do not export dead Request or Param schemas.
- A paged list response has one runtime schema, built by `zPaginated` from
  `packages/shared/src/lib/paginated.ts` (ADR 0022, Google AIP-132):
  `export const Response<F>ListSchema = zPaginated(Response<F>Schema, Query<F>Schema);` and
  `export type Response<F>ListDTO = z.infer<typeof Response<F>ListSchema>;`.
  - `zPaginated(item)` without a query gives `{ items, total, page, take }`; with a query it adds `query`.
  - Extra fields use `.extend({ ... })`; a strict list adds `.strict()`; a take cap overrides `take`.
  - Never write `{ items, total, page }` by hand, and never add a local paging helper. R014 fails
    both. Its baseline (`packages/shared/scripts/conventions/r014-baseline.ts`) is empty; do not add an entry.
  - The name is `Response<F>ListSchema`, never `ResponseList<F>Schema`.
  - A list without a runtime schema is typed `PaginatedResponse<Response<F>DTO, Query<F>DTO>`.
- A non-paginated option or lookup returns an array of one shared item DTO. A projection gets its
  own `Response<F>OptionSchema` + DTO. No `{ items }` wrapper, no `…OptionListSchema`.
- Param DTOs are used by the route only. Services take plain `string`/`number` ids.
- Enums come from `@hris/shared/enums` (`z.enum(STATUS)`), never inline arrays and never
  `@prisma/client`.
  - A subset of an enum uses `.extract()` or `.exclude()`:
    `z.enum(STATUS).extract(["ACTIVE", "SUSPENDED"])`.
  - A Prisma enum that a wire schema uses must have its array in `enums.ts`. Enum parity
    compares only the arrays that `enums.ts` holds, so a missing array passes the gate.
  - Inline arrays for values that no Prisma enum holds (`sortBy` keys, an import `mode`) are allowed.

## H02 — Validated, strict request bodies (R009, BSEC002)

```ts
employeeRoute.post("/", requirePerm("employee:create"), validate("json", RequestEmployeeSchema), createHandler);

export const createHandler = async (c: Context) => {
    const body = getValidated<RequestEmployeeDTO>(c, "json");   // never c.req.json() or c.get(...) as any
    // ...
};
```

- `validate(target, schema, statusCode = 422)` (`src/lib/validator.ts`) runs `safeParse` before the
  handler and throws `ValidationError` with the zod `issues` as `details`.
- **No `z.coerce.*`** anywhere in production TS (R009 in `apps/api` and `packages/shared`, F007 in
  `apps/web`). JSON bodies use strict `z.number()`/`z.boolean()`; the frontend form converts strings
  before the request.
- `z.object` strips unknown keys. A field that the server computes (price, total, status, actor)
  is simply not in the Request schema, so a client value never reaches the service (S10). Use
  `.strict()` when the client must get a 422 for an extra field (the report request schema does).
- Business rules that need the database (uniqueness, state transitions) belong in the service,
  not in a zod `refine`.

## H03 — Typed path and query

```ts
employeeRoute.get("/:slug", requirePerm("employee:read"), validate("param", ParamEmployeeSchema), detailHandler);
employeeRoute.get("/", requirePerm("employee:read"), validate("query", QueryEmployeeSchema), listHandler);
```

- URL values arrive as strings. Use the shared boundary helpers from
  `packages/shared/src/lib/boundary.ts`: `zQueryNumber.pipe(z.number().int().positive())`,
  `zQueryBool`, and `zDate` for wire dates. Never write `transform(Number)` by hand.
- Put range rules in the schema (`max(100)` on `take`) so the 422 names the field.
- Never read `c.req.param()` or `c.req.query()` in a controller.

## H04 — DTOs only

The service maps each row to the Response DTO (`mapResponse(row)`). A raw Prisma row exposes
internal columns (`id`, `request_hash`, `password_hash`) and ties the contract to the table.

Response conventions:
- Field names are `snake_case`, the same as the Prisma fields.
- Dates are `zDate` in the schema: native `Date` in the service, ISO string on the wire. `zDate`
  also accepts a timestamp, and a `@db.Date` column keeps only the UTC day. Read a `zDate` request
  value as its UTC day; check that day with `zDate` before any write (L416).
- No credential or token field in any schema (`password_hash`, `refresh_token`, `access_token`): BSEC004.
- An RBAC-gated field is removed in the controller with `hasPerm(c, key)` before `sendSuccess`.
- Check a new DTO in a test: `expect(ResponseDivisionSchema.safeParse(res).success).toBe(true)`.

## H05 — Status codes and envelopes (R004)

Success envelope: `sendSuccess(c, data, status)` → `{ "status": "success", "data": … }`.
File download: `csvResponse(buffer, filename)` → `text/csv; charset=utf-8` + attachment.
Error envelope (`errorHandler`): `{ success: false, error, message, code, details?, requestId }`.
Never return raw `c.json(...)` from a controller.

| Situation | Status |
|---|---|
| Read, update, domain action, soft delete, restore | 200 |
| Create | 201 + the created DTO |
| Import preview stored in the cache | 201 |
| Job enqueued (import execute, resync, payroll run) | 202 + job id |
| Business rule violation, duplicate key (P2002, project standard), invalid state for a simple rule | 400 |
| No or invalid token, inactive account record missing | 401 |
| Missing permission, inactive account, protected role, self-action | 403 |
| Entity missing or out of scope | 404 |
| Lock conflict (Redis `SET NX`), FK RESTRICT with children, version or state conflict, idempotency conflict | 409 |
| File or row count over the limit, body over `bodyLimit` | 413 |
| zod validation failed (`validate`) | 422 `VALIDATION_ERROR` with `details` |
| Rate limit | 429 |
| Feature switched off (sheet sync disabled), dependency down | 503 |
| Unexpected failure | 500 `INTERNAL_SERVER_ERROR`, generic message |

The frontend switches on `code`. A new business case gets its own code.

## H06 — Breaking changes

Breaking: remove or rename a response field, add a required request field, change a type,
change a path or method, change the meaning of a status code or an error `code`.
- Tell the user before you make a breaking change.
- Run `bunx turbo run typecheck --filter=@hris/web` (it builds `@hris/api` first, so the web
  typecheck sees the new route types and shared schemas) and fix `apps/web` in the same change.
- Safe: add an optional response field, add an optional request field, add an endpoint.

## H07 — Commit the contract together

The contract-lock commit (`docs/ai-development-flow.md` §6.2) holds the Prisma migration (only when the
schema changes; else the plan records the inspected model), the `@hris/shared` schemas, enums, and permission keys, with `bun run --cwd packages/shared gate`,
`bun run check:parity`, and `bunx turbo run typecheck --filter=@hris/api --filter=@hris/web` green.
The frontend track starts from that commit. The BE re-export and each route land with their real
handler; never register a placeholder route. `bun run check:parity` (enum parity) is green at the
lock. Module parity needs the backend `*.route.ts`, so `bun scripts/check-parity.ts --strict` fails
(exit 1) in the `fe` worktree until the `be` track merges; run `bun run check:parity` there. It must be green after the merge
(`orchestrator` O7, `branch-finish` §2): shared enums equal Prisma enums, and each frontend feature
has a backend module.

## URL conventions

- Prefixes: `/api/app/<module>` (user token: `authenticate` + `requireActive` in
  `app.routes.ts`), `/api/auth/*` (public auth). HRIS has no server-to-server prefix yet.
- Path segments are kebab-case (`/activity-logs`, `/act-as`). Follow the neighbor
  module when the parent already uses another form.
- Items are addressed by `slug` (`/:slug`); internal numeric or uuid ids stay internal unless
  the module already uses them (`/:id` in RBAC data).
- Collection: `GET /`, `POST /`. Item: `GET/PUT/PATCH/DELETE /:slug`.
- Domain action: `POST /:slug/<verb>` (`/:slug/restore`, `/:slug/reverse`). Prefer an action
  endpoint over `PATCH { status }` so the service owns the transition (D12).
- Register static paths (`/export`, `/trash/clean`, `/report/csv`, sub-routers) **before**
  `/:slug`. Hono matches top-down.
- Sub-resources: one level, for ownership only (`/employee/:slug/contracts`).
