---
name: backend-endpoint
description: 'Add or change an endpoint in an existing Go backend module: OpenAPI path, filter, sort, request or response field, domain action, export, or status code. Use for "tambah endpoint", "tambah field di response", "ubah API". For a new module, use backend-module.'
---

# Add or Change an Endpoint

An endpoint is a contract with the frontend. The OpenAPI spec in `packages/contract/openapi/` is that
contract (ADR 0032). `apps/web` types against `@hris/contract` and calls the API only from server functions of
the BFF (ADR 0033), before and after the route exists (flow §6.2). Treat a spec change as a public API change.

Rules: H01–H07 (`../backend-dev-flow/references/rules/api.md`), S01, S02. Full code of every
layer: `../backend-module/templates/`.

| Reference | Read when |
|---|---|
| `references/domain-action-example.md` | You add a domain action with a state transition (`POST /{slug}/reverse`, approve, cancel) |

## Steps

### 1. Write the contract first

Before you touch code, write down:
- method and path (`POST /api/app/<module>/{slug}/reverse`);
- path, query, and body schemas and their validation rules (new or changed in `packages/contract/openapi/components/`);
- success status and response schema;
- every error status, with the `httpx` constructor and `code` that causes it;
- the permission key it requires (`<module>:read|create|update|delete|restore` or a dedicated key) in `x-permission`;
- the activity-log line for a mutation.

Use the URL and status conventions in `../backend-dev-flow/references/rules/api.md` (H05 and "URL
conventions"). Prefer a domain action (`POST /{slug}/approve`) over `PATCH { status }`.

### 2. Breaking change?

Breaking: remove or rename a response field, add a required request field, change a type, path,
or method, or change the meaning of a status code or error `code` (H06).
- Breaking → tell the user before you implement, and search `apps/web/src/features/<module>/` for uses.
- Safe → add an optional response field, add an optional request field, add an endpoint. When a new request field depends on an optimistic guard key, require the key together with the new field (L544).
- When two operations write or read the same column, give them one shared bound (one `components/` schema). A change that relaxes a stored invariant also relaxes the old bound in every response schema (L041, L518).
- Before you widen an enum, grep `apps/api` and `apps/web` for its switches and maps (L351).
- Before a response field becomes required, list every stored snapshot and list row that its schema parses. Each one without the field fails to parse after the change (L414).

### 3. Change from the inside out

The compiler then guides each next step.

1. **Migration** if a column or table is needed → `backend-database`.
2. **Spec** → the new or changed field in `packages/contract/openapi/paths/<module>.yaml` and `components/<module>.yaml`.
   A new enum value goes into the spec enum and the database enum. Run `bun run --cwd packages/contract generate`
   and commit the generated files (H01). The form schema in `packages/shared` follows (`frontend-forms`).
3. **Queries** → add or change the statement in `queries.sql`; run `go tool sqlc generate` in `apps/api`.
4. **Service** → the function with the business rule; `db.InTx` and the change row if it writes more than once;
   map `23505` and `pgx.ErrNoRows`; update the mapper for a new response field (H04).
   When a rule zeroes a stored value for a row type, zero every response field read from that row (L176).
5. **Permission** → a new key only if no existing one fits → `backend-auth`.
6. **Handler** → decode once, one service call, the activity log for a mutation, `httpx.WriteSuccess`.
7. **Route** → `Authenticate`, `RequireActive`, `RequirePerm`, `d.Validate`, handler.

### 4. Route mistakes to avoid

- A pattern without a method answers 405 for a wrong method. Write `"POST "+basePath+...`.
- A sub-route without its own `RequirePerm` (BSEC001), even when a sibling has one.
- A spec operation with no registered route, or a route with no spec operation: the route table test in `apps/api/internal/parity/` fails.
- A request body read with no size limit. Add `middleware.BodyLimit` on a large body (S06).
- A query field read in the service but missing from the spec: the request validator rejects or strips it, so the service never sees it.
- Balance, money, or document POSTs need `idempotency_key` (UUID) in the request schema and
  the replay flow in the service (S11). The frontend sends one key per form submission. Use one
  canonical key form, such as lower case, for the lock, the lookup, the stored row, and the hash (L469).
- In an S11 endpoint, check the identical replay before each state guard, outside and inside the lock. A later state change must not hide the first result (L232).
- When a request gains an optional field, keep the idempotency hash of a request without it unchanged. A retry from before the deploy must replay (L464).

### 5. Example — domain action with a state transition

`POST /{slug}/cancel` with a row lock, a version check, an idempotency key, a change row, and an
activity log: `references/domain-action-example.md`.

### 6. Example — filter and sort on a list

Add the filter to the list operation in the spec (an `enum` for closed sets, `integer` or `boolean` for the rest) and
a `sqlc.narg` branch in the list query (`../backend-module/templates/03-repository.md`). A new sort key goes into the spec
enum and into the fixed `CASE` of the query (D05), with an index (D02). The list keeps the page-size maximum and
`httpx.CheckListWindow` (D10, ADR 0013). Patterns: `../backend-database/references/queries.md`.

### 7. Tests and gates

- Service test: success + each new error (T01).
- Route test: success, 401, 403 (non-system token), and the main 4xx (`../backend-dev-flow/references/rules/testing.md` → T02, with the S01 exception).
- Standard/Full path → `backend-security-review`, then `backend-code-review` (gate rules in
  `backend-dev-flow` → Execution mode and gates). Fast path (`backend-dev-flow` §1): no code review gate; production source still runs
  the Fast security check (`docs/ai-development-flow.md` §2.1).
- A change to a published API document also runs the web tests of its clients (L193).
- Always → `backend-verify`, including the contract gate and the web typecheck
  (`bunx turbo run typecheck --filter=@hris/web`) so frontend breakage shows up now.
