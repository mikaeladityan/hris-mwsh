---
name: backend-endpoint
description: Add or change an HTTP endpoint in an EXISTING backend module (apps/api/src/modules/application/) — new route, new query filter or sort, new request/response field in the @hris/shared schema, domain action such as POST /:slug/reverse or /:slug/approve, CSV export or report, status-code change, or any API contract change. Use whenever the user asks to "add an endpoint", "add a filter", "add a field to the response", "change API X", "endpoint untuk approve/cancel/export", "tambah kolom di response", or edits a shared schema, controller, or route, even without naming files. If the domain has no module yet, use backend-module.
---

# Add or Change an Endpoint

An endpoint is a contract with the frontend. The `@hris/shared` schemas and DTOs are that
contract: `apps/web` types against them and calls the API with `apiFetch`, before and after the
route exists (flow §6.2). The route types (`src/rpc.ts`) follow when the route merges. Treat a schema change as a public API change.

Rules: H01–H07 (`../backend-dev-flow/references/rules/api.md`), S01, S02. Full code of every
layer: `../backend-module/templates/`.

| Reference | Read when |
|---|---|
| `references/domain-action-example.md` | You add a domain action with a state transition (`POST /:slug/reverse`, approve, cancel) |

## Steps

### 1. Write the contract first

Before you touch code, write down:
- method and path relative to the module route (`POST /:slug/reverse`);
- param, query, and body schemas and their validation rules (which `@hris/shared` schema, new or changed);
- success status and response DTO;
- every error status, with the `AppError` class and `code` that causes it;
- the permission key it requires (`<module>:read|create|update|delete|restore` or a dedicated key);
- the activity-log line for a mutation.

Use the URL and status conventions in `../backend-dev-flow/references/rules/api.md` (H05 and "URL
conventions"). Prefer a domain action (`POST /:slug/approve`) over `PATCH { status }`.

### 2. Breaking change?

Breaking: remove or rename a response field, add a required request field, change a type, path,
or method, or change the meaning of a status code or error `code` (H06).
- Breaking → tell the user before you implement, and search `apps/web/src/features/<module>/`
  for uses.
- Safe → add an optional response field, add an optional request field, add an endpoint. When a new request field depends on an optimistic guard key, require the key together with the new field (L544).
- When two `@hris/shared` contracts write or read the same column, give them one shared bound constant. A change that relaxes a stored invariant also relaxes the old bound in every `@hris/shared` response schema (L041, L518).
- Before you widen an `@hris/shared` union, grep `apps/api` and `apps/web` for its narrowings and `Record` indexes (L351).
- Before a response field becomes required, list every stored snapshot and list row that its schema parses. Each one without the field fails to parse after the change (L414).

### 3. Change from the inside out

The type checker then guides each next step.

1. **Prisma model + migration** if a column or table is needed → `backend-database`.
2. **`@hris/shared` schema** → the new or changed field in the base Request/Response/Query/Param
   schema; a new enum value in `enums.ts` too. No derived exports, no `z.coerce` (H01, H02).
   Add the shared schema test.
3. **Service** → the function with the business rule; `$transaction` and the change row if it
   writes more than once; map P2002/P2025; update `mapResponse` for a new response field (H04).
   When a rule zeroes a stored value for a row type, zero every response field read from that row (L176).
4. **Permission** → a new key only if no existing one fits → `backend-auth`.
5. **Controller** → `getValidated`, one service call, `logActivity` for a mutation, `sendSuccess`.
6. **Route** → `requirePerm` → `validate(...)` → handler; static paths before `/:slug`.

### 4. Route mistakes to avoid

- A new static path (`/export`, `/trash/clean`, `/report/csv`, a sub-router) registered after
  `/:slug` never matches: Hono matches top-down.
- A sub-route without its own `requirePerm` (BSEC001), even when the parent has one.
- `validate("json", Schema)` missing on a mutating route, or the controller reads `c.req.json()` (BSEC002).
- `RequestXSchema.partial()` or `.omit(...)` exported from the schema file instead of inline in the route.
- A large body (report, import) without `bodyLimit` (S06).
- A query field read in the service but missing from the Query schema: `validate` strips it, so the
  service never sees it.
- Stock, money, or document POSTs need `idempotency_key: z.string().uuid()` in the body schema and
  the replay flow in the service (S11). The frontend sends one key per form submission. Use one
  canonical key form, such as lower case, for the lock, the lookup, the stored row, and the hash (L469).
- In an S11 endpoint, check the identical replay before each state guard, outside and inside the lock. A later state change must not hide the first result (L232).
- When a request gains an optional field, keep the idempotency hash of a request without it unchanged. A retry from before the deploy must replay (L464).

### 5. Example — domain action with a state transition

`POST /:slug/reverse` with a row lock, a version check, an idempotency key, a change row, and an
activity log: `references/domain-action-example.md`.

### 6. Example — filter and sort on a list

A new list Query schema is `withListWindow(z.object({...}))` (D10, ADR 0013); the gate test
fails without it. Derive `.pick`/`.omit`/`.partial` from `Query<Name>FieldsSchema`.
Export a DTO type with every new exported `@hris/shared` schema, a plain alias too; R005 refuses a schema alone (L285).
Add the filter to the Query schema in `@hris/shared` (`z.enum(...)` for closed sets,
`zQueryNumber`/`zQueryBool` for numbers and booleans), then a conditional spread in the service's
`where` builder. A new sort key goes into the shared `*_SORT_KEYS` array and the code-side map
(D05), with an index (D02). Patterns: `../backend-database/references/queries.md`.

### 7. Tests and gates

- Service test: success + each new error (T01).
- Route test: success, 401, 403 (non-system token), and the main 4xx (`../backend-dev-flow/references/rules/testing.md` → T02, with the S01 exceptions).
- Standard/Full path → `backend-security-review`, then `backend-code-review` (gate rules in
  `backend-dev-flow` → Execution mode and gates). Fast path (`backend-dev-flow` §1): no code review gate; production source still runs
  the Fast security check (`docs/ai-development-flow.md` §2.1).
- Run the integration-client web tests whenever docs/integration/openapi.v1.json changes (L193).
- Always → `backend-verify`, including the shared gate and the web typecheck
  (`bunx turbo run typecheck --filter=@hris/web`) so frontend breakage shows up now.
