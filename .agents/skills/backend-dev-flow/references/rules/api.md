# Rules H — HTTP and API Contract

The contract flows one way (ADR 0032):

`packages/contract/openapi/` (the spec) → generators → `apps/api/internal/contract/api.gen.go`
(Go types), `packages/contract/src/api.gen.ts` (TypeScript types), and the permission catalog
`packages/contract/permissions.yaml` → `apps/api/internal/platform/rbac/permissions_gen.go` and
`packages/contract/src/permissions.gen.ts`.

`apps/web` reaches the API only through the BFF (ADR 0033). It types against `@hris/contract` and
never calls the Go API from the browser. A field that is not in the spec does not exist for the frontend.
`packages/shared` keeps only form and URL-filter Zod schemas.

## H01 — The contract lives in `packages/contract` (`contract` gate)

```text
packages/contract/
├─ openapi/openapi.yaml            # root
├─ openapi/paths/<module>.yaml     # one file per module: operations with x-permission
├─ openapi/components/*.yaml       # shared schemas, parameters, responses (envelope, error body, paged list)
├─ permissions.yaml                # the permission catalog
├─ openapi.bundled.yaml            # generated, committed
└─ src/{api.gen.ts,permissions.gen.ts}   # generated, committed
```

- Run `bun run --cwd packages/contract generate` after a spec or catalog change. Commit the generated files.
- `bun run --cwd packages/contract gate` runs lint, bundle, generate, a `git diff --exit-code` drift check on the generated Go files, typecheck, and tests.
- A handler that does not match the generated types fails to compile (BR10).
- After a symbol moves to another package, plant one violation and prove that each gate that checked it still fails (L348).
- Define the envelope, the error body, and the paged list once in `components/` and refer to them (ADR 0032 item 6).
- Mark a request schema `additionalProperties: false` when the client must get a 422 for an extra field.
- Name request schemas by operation. Use a separate request schema for a shape difference only: a create-only field,
  a field that only update requires (`expected_version`), or a different default. Reason: an optional copy of a
  create schema makes a required `version` optional, so the lock check stops. Write one sentence in `description` that names the difference.
- A form schema in `packages/shared` declares the generated request type with `satisfies`, so a contract change breaks the form at type check.
- A SQL enum used on the wire has the same values as its spec enum (G12, D06).
- No hand-written copy of a wire type in Go, in `apps/web`, or in `packages/shared`.

## H02 — Validated request bodies (BSEC002)

The request validator (`middleware.NewRequestValidator`, built from the spec in `apps/api/internal/app/app.go`) checks
the body, query, and path against the spec. It answers 400 for malformed JSON and 422 `VALIDATION_ERROR` with
`details` in the shape `{ code, path, message }` for a schema violation. It puts the body back for the handler.

```go
route("POST /api/app/users", rbac.UserCreate, h.create)   // chain: Authenticate, RequireActive, RequirePerm, Validate

func (h *handler) create(w http.ResponseWriter, r *http.Request) error {
    body, err := decodeBody[contract.RequestUserCreate](r)   // decode only after d.Validate ran
    if err != nil { return err }
    // …
}
```

- Every route chain includes `d.Validate`. `check:security` (BSEC002) fails a module route file that never mentions `Validate`.
- A rule that the spec cannot state (trim, a list window, an at-least-one-field rule, a password character class) is a service or handler check that returns `httpx.Validation(...)`.
- The spec owns the bounds: `maxLength`, `maxItems`, `maximum`, `enum` (S22).
- A field that the server computes (price, total, status, actor) is not in the request schema (S10).
- Business rules that need the database (uniqueness, state transitions) belong in the service, not in the spec.
- `z.coerce.*` is retired for the API. The web keeps its own rule F007 for form schemas.

## H03 — Typed path and query

Declare each parameter in the spec with its type and bounds. After `d.Validate`, read them:

```go
id := r.PathValue("id")            // Go 1.22 pattern "GET /api/app/users/{id}"
q := r.URL.Query()
```

- Put range rules in the spec (`maximum: 100` on `take`) so the 422 names the field.
- Convert text to numbers with one helper per module (`intParam`) and map a failure to a 422 issue.
- Do not read a parameter before `d.Validate` ran.

## H04 — Contract types only

The service maps each store row to a generated contract type. A raw store row exposes internal
columns (`password_hash`) and ties the contract to the table.

- Field names are `snake_case`, as in the spec.
- Time values use the helpers in `apps/api/internal/platform/jsontime` (one wire format).
- No credential or token field in a module type: BSEC004 flags a `json:"password_hash"`, `refresh_token`, or `access_token` tag in `apps/api/internal/modules/`. The contract types own the token responses.
- An RBAC-gated field is removed in the handler with `rbac.HasPerm(user, key)` before `WriteSuccess`.

## H05 — Status codes and envelopes

Success envelope: `httpx.WriteSuccess(w, status, data)` → `{ "status": "success", "data": … }`.
Error envelope: `httpx.WriteError` → `{ success: false, error, message, code, details?, requestId }`.
A handler has the type `func(w, r) error` and goes through `httpx.Handler`; it returns an `*httpx.AppError` and never writes an error body by hand.

| Situation | Status |
|---|---|
| Read, update, domain action, soft delete, restore | 200 |
| Create | 201 + the created type |
| Job inserted (import execute, resync) | 202 + job id |
| Business rule violation, duplicate key, invalid state for a simple rule | 400 |
| No or invalid credential, missing account record | 401 |
| Missing permission, inactive account, protected role, self-action | 403 |
| Entity missing or out of scope | 404 |
| Lock conflict, FK RESTRICT with children, version or state conflict, idempotency conflict | 409 |
| Body over the limit | 413 |
| Unsupported content type | 415 |
| Spec validation failed | 422 `VALIDATION_ERROR` with `details` |
| Rate limit | 429 |
| Request deadline passed | 504 |
| Dependency down | 503 |
| Unexpected failure | 500 `INTERNAL_SERVER_ERROR`, generic message |

The frontend switches on `code`. A new business case gets its own code. An unknown path or a wrong
method answers 404 `NOT_FOUND` (the catch-all of `httpx.NewRouter`); the API has no 405.

## H06 — Breaking changes

Breaking: remove or rename a response field, add a required request field, change a type, change a
path or method, change the meaning of a status code or an error `code`.
- Tell the user before you make a breaking change.
- Run `bun run --cwd packages/contract gate` and `bun run --cwd apps/web gate`; fix `apps/web` in the same change.
- Safe: add an optional response field, add an optional request field, add an endpoint.

## H07 — Commit the contract together

The contract-lock commit (`docs/ai-development-flow.md` §6.2) holds the goose migration (only when the schema
changes; else the plan records the inspected tables), the spec, `permissions.yaml`, the generated TypeScript files,
and the generated Go files. `bun run --cwd packages/contract gate` and `bun run check:parity` are green at the lock.
The frontend track starts from that commit. A route lands with its real handler; never register a placeholder route.
Module parity needs the backend module, so `bun scripts/check-parity.ts --strict` fails in the `fe` worktree
until the `be` track merges; run `bun run check:parity` there.

## URL conventions

- Prefixes: `/api/app/<module>` (access token: `Authenticate` + `RequireActive` + `RequirePerm`), `/api/auth/*` (auth module),
  `GET /health` (no credential). HRIS has no server-to-server prefix yet.
- Patterns are `"METHOD /path/{param}"` on `http.ServeMux`. A pattern that is more specific wins, so a static path
  (`/users/role-options`) and `/users/{id}` coexist. Two patterns that conflict stop the process at start.
- Path segments are kebab-case (`/activity-logs`, `/act-as`). Follow the neighbor module.
- Items are addressed by `{id}` where the module already does (`/users/{id}`); follow the neighbor module for slugs.
- Collection: `GET /`, `POST /`. Item: `GET/PUT/PATCH/DELETE /{id}`.
- Domain action: `POST /{id}/<verb>`. Prefer an action endpoint over `PATCH { status }` so the service owns the transition (D12).
- Sub-resources: one level, for ownership only.
- Every operation in the spec has `x-permission` (a key, or `"-"` for self-service and public). Extra guards use `x-guards` (`system-only`, `forbid-act-as`, `act-as-capability`, `origin`).
