---
name: backend-module
description: 'Scaffold a new backend module in the Go API: goose migration, queries.sql and sqlc, OpenAPI paths, service, handler, routes, permission keys, activity log, mount, and tests. Use for a new domain or resource in the API; "bikin modul", "CRUD master baru". For an existing module, use backend-endpoint.'
---

# New Feature Module

One module = one business concept with its own lifecycle and data (usually one main table).
Test: "Does this data have its own lifecycle?" Yes → new module. No, it is an attribute of another
entity → change the existing module with `backend-endpoint`.

Before you start, read `../backend-dev-flow/SKILL.md` (preflight + rule summary) and
`../backend-dev-flow/references/rules.md`. The templates below use an example `Employee` master:
slug identity, soft delete with trash, unique-violation mapping, activity log. The closest real neighbors are
`apps/api/internal/modules/rbac/` (division, position, role) and `apps/api/internal/modules/user/`.
Copy the pattern, rename, and cut what the feature does not need.

`apps/api/package.json` has no generator script. Scaffold by copying the closest module.

## Steps

### 1. Name and boundary

- Package: `apps/api/internal/modules/<module>/`, lowercase, one word (`activitylog`, `rbac`).
- Files: `routes.go`, `handler*.go`, `service*.go`, `errors.go`, `queries.sql`, `store/` (generated), `*_test.go`.
  `apps/api/internal/modules/activitylog/` still names its files `route.go`, `controller.go`, and `schema.go`; new modules use the first set.
- Start flat. Add a sub-package `modules/<module>/<sub>/` only above the threshold of rule A01
  (ADR 0038). It imports only the module `core/` and `store/`, never the module root or a sibling.
  Archtest rules `subpackage-imports-core-and-store-only` and `subpackage-is-private-to-module` check it.
- Table: snake_case plural (`employees`). URL: `/api/app/<module>` (kebab-case).
- Permission keys: `<module>:<action>` or `<module>:<feature>:<action>` in `packages/contract/permissions.yaml` (`backend-auth`).
- Write one sentence: what the module owns, and which features it reads. A module never imports
  another module (A02, archtest `module-never-imports-module`); move shared code to `apps/api/internal/platform/`.
- Choose the delete strategy: never / hard / soft / status (D11).

### 2. Build in this order

Each step builds against the previous one. Read only the template for the step you are on.

| # | File(s) | Template | Also use |
|---|---|---|---|
| 1 | `apps/api/migrations/<NNNNN>_<name>.sql` | `templates/01-migration-model.md` | `backend-database` |
| 2 | `packages/contract/openapi/paths/<module>.yaml`, `openapi.yaml`, `components/` | `templates/02-error-dto.md` | `backend-endpoint` |
| 3 | `queries.sql`, `sqlc.yaml` entry, `store/` | `templates/03-repository.md` | `backend-database` |
| 4 | `errors.go`, `service.go` | `templates/02-error-dto.md`, `templates/04-service.md` | |
| 5 | Permission keys | — | `backend-auth` |
| 6 | `handler.go`, `routes.go`, mount in `apps/api/internal/app/app.go` | `templates/05-handlers-routes-mod.md` | |
| 7 | `main_test.go`, `helpers_test.go`, `<feature>_test.go` | `templates/06-tests.md` | `backend-testing` |

Write the service tests (step 7, service part) together with step 4, not at the end
(RED → GREEN, `docs/conventions/testing-policy.md`).

Contract lock (Full tier with a frontend track, `docs/ai-development-flow.md` §6.2): steps 1, 2,
and 5 come first and are committed together (H07); run `bun run --cwd packages/contract generate`
and commit the generated files. The Go handler, service, and tests (steps 3, 4, 6, 7) belong to the `be` track
after the lock. Do not register a placeholder route: each route is registered with its real handler in step 6.

### 3. Register the module (three places)

```go
// apps/api/internal/app/app.go — in NewHandler
employee.Register(router, d)
```

- `sqlc.yaml`: add an entry with `queries: internal/modules/<module>/queries.sql` and `out: internal/modules/<module>/store`
  (the `rbac` entry is the pattern). The task that owns `apps/api/sqlc.yaml` makes this edit.
- `apps/api/internal/platform/db/dbtest/dbtest.go`: add the Redis slot of the package to the list in the package comment
  (`TestRedisSlotsAreNotShared` fails otherwise).
- The permission keys in `packages/contract/permissions.yaml`.

A missing mount is a 404; a missing key does not compile (the generated `rbac.<Key>` constant).

### 4. Gates

1. `backend-security-review` — the gate rules of `backend-dev-flow` → Execution mode and gates apply (stop for the user; orchestrator exception).
2. `backend-code-review` on the new module.
3. `backend-verify` — especially: `migrate`, `sqlc:diff`, the gate, the contract gate, tests, parity.

## Module checklist

- [ ] The files of §1; no repository layer; no HTTP framework (A01, A05, A06, archtest `no-http-framework`).
- [ ] No import of another module (A02, archtest `module-never-imports-module`).
- [ ] Routes: `Authenticate`, `RequireActive`, `RequirePerm`, then `d.Validate`, then the handler; a method in every pattern (S01, H02, H03).
- [ ] Handler: decode once, one service call, the activity log on every mutation, `httpx.WriteSuccess` (A04, S02, H05).
- [ ] Service: every multi-write in `db.InTx`; single writes map `23505` and `pgx.ErrNoRows` (A05, D03, E03).
- [ ] Wire shapes only in the OpenAPI spec; generated types, no hand-written wire struct (H01).
- [ ] Responses mapped to the generated response type; no internal or credential field (H04).
- [ ] Indexes for every FK and list, filter, and sort column; soft delete has trash, restore, clean trash (D02, D11).
- [ ] New soft-delete table meets D11 rules 5–7.
- [ ] Database enums equal the spec enums (D06, parity).
- [ ] Tests: each service function success + each error; each route success, 401, 403 (non-system token; none for an authenticated-only route under `me/`, S01), 422 (T01, T02).
- [ ] Money, balance, and status paths: server-computed fields (S10), `idempotency_key` (S11), race and idempotency tests (T07, T08).
- [ ] Module docs: `docs/modules/<module>/` lists the API, the permission keys, the delete strategy, and the abuse cases (T11).
