---
name: backend-module
description: Scaffold a new feature module in the backend (apps/api/src/modules/application/<module>/) with Prisma model and migration, the @hris/shared contract (Request/Response/Query/Param schemas + DTOs), the BE schema re-export, service, controller, route, permission keys, activity log, mount in app.routes.ts or the parent route, and service + route tests. Use whenever the user asks for a new feature, domain, or resource in the API — "create a warehouse module", "add a master data CRUD", "build supplier CRUD", "bikin modul promo", "kita butuh fitur gudang" — even without the word "module", as long as no module folder exists for that domain yet. If the module already exists, use backend-endpoint instead.
---

# New Feature Module

One module = one business concept with its own lifecycle and data (usually one main Prisma
model). Test: "Does this data have its own lifecycle?" Yes → new module (or a sub-feature folder
inside an existing top-level feature). No, it is an attribute of another entity → change the
existing module with `backend-endpoint`.

Before you start, read `../backend-dev-flow/SKILL.md` (preflight + rule summary) and
`../backend-dev-flow/references/rules.md`. The templates below follow the real `suppliers`
module (`apps/api/src/modules/application/suppliers/`): slug identity, soft delete with trash,
P2002 mapping, activity log, sheet mirror. Copy the pattern, rename, and cut what the feature
does not need.

`bun run --cwd apps/api gen:feature` is a stub today: it prints "not implemented yet". Scaffold
by copying the closest module.

## Steps

### 1. Name and boundary

- Folder: `src/modules/application/<module>/` for a new top-level feature, or
  `<feature>/<sub-feature>/` inside an existing one (`master/unit/`, `suppliers/fragrance/`).
- Files: `<feature>.{schema,service,controller,route}.ts` (singular or the folder name, as the
  neighbors do: `supplier.*.ts` in `suppliers/`).
- Prisma model: PascalCase singular (`Supplier`), table `@@map("suppliers")`.
- URL: `/api/app/<module>` (kebab-case, mounted in `app.routes.ts`) or under the parent route.
- Permission keys: `<module>:<action>` or `<module>:<feature>:<action>` in
  `packages/shared/src/rbac/permissions.ts` (`backend-auth`).
- Write one sentence: what the module owns, and which features it reads. A service may not import
  another top-level feature (A02); plan a `src/lib/` primitive or a job instead.
- Choose the delete strategy: never / hard / soft / status (D11).

### 2. Build in this order

Each step type-checks against the previous one. Read only the template for the step you are on.

| # | File(s) | Template | Also use |
|---|---|---|---|
| 1 | `prisma/schema.prisma` + `prisma/migrations/<ts>_<name>/` | `templates/01-migration-model.md` | `backend-database` |
| 2 | `packages/shared/src/<path>/<feature>.schema.ts`, enums | `templates/02-error-dto.md` | |
| 3 | Error factories and query helpers inside the service | `templates/02-error-dto.md`, `templates/03-repository.md` | `backend-database` |
| 4 | BE re-export `<feature>.schema.ts`, `<feature>.service.ts` | `templates/02-error-dto.md`, `templates/04-service.md` | |
| 5 | Permission keys | — | `backend-auth` |
| 6 | `<feature>.controller.ts`, `<feature>.route.ts`, mount | `templates/05-handlers-routes-mod.md` | |
| 7 | `src/test/<feature>/<feature>.service.test.ts`, `<feature>.routes.test.ts` | `templates/06-tests.md` | `backend-testing` |

Write the service tests (step 7, service part) together with step 4, not at the end
(RED → GREEN, `docs/conventions/testing-policy.md`). The shared schema tests live in
`packages/shared` next to the schema.

Contract lock (Full tier with a frontend track, `docs/ai-development-flow.md` §6.2): steps 1, 2,
and 5 come first and are committed together (H07); they write only `apps/api/prisma/` and
`packages/shared/`. The BE re-export (step 4) and everything under `apps/api/src/` belong to the
`be` track after the lock. Do not register a placeholder route: each route is registered with its
real handler in step 6.

### 3. Register the module (two places)

```ts
// src/modules/application/app.routes.ts — a new top-level feature
import warehouseRoute from "./warehouse/warehouse.route.js";
appRoutes.route("/warehouse", warehouseRoute);

// or the parent route — a sub-feature, BEFORE the parent's dynamic /:slug routes
supplierRoute.route("/fragrance", fragranceRoute);
```

And the permission keys in `packages/shared/src/rbac/permissions.ts` (`CATALOG`). A missing mount
is a 404; a missing key does not compile (`PermissionKey`).

### 4. Gates

1. `backend-security-review` — the gate rules of `backend-dev-flow` → Execution mode and gates apply (stop for the user; orchestrator exception).
2. `backend-code-review` on the new module.
3. `backend-verify` — especially: Prisma validate/generate and `migrate status`, conventions,
   arch, typecheck, shared gate, tests, parity, and the web typecheck.

## Module checklist

- [ ] Files use approved suffixes; no repository file; route file `export default` (A01, N1, N2b, R006).
- [ ] No import of another top-level feature from the service (A02, arch S1).
- [ ] Route: `requirePerm` then `validate` then handler on every registration; static paths before `/:slug` (S01, H02, H03).
- [ ] Controller: `getValidated`, one service call, `logActivity` on every mutation, `sendSuccess` (A04, S02, H05).
- [ ] Service: functional exports, no `hono` import, every multi-write in `$transaction`, single writes map P2002/P2025 (A05, D03, E03).
- [ ] Wire schemas only in `@hris/shared`; BE schema file re-exports; 4 base pairs, no derived exports, no `z.coerce` (H01, H02).
- [ ] Responses mapped to the Response DTO; no internal or credential field (H04).
- [ ] Indexes for every FK and list, filter, and sort column; soft delete has trash, restore, clean trash (D02, D11).
- [ ] New soft-delete table meets D11 rules 5–7.
- [ ] Prisma enums equal `@hris/shared/enums` (D06, parity).
- [ ] Tests: each service function success + each error; each route success, 401, 403 (non-system token; none for an authenticated-only route under `me/` or a global lookup read list, S01), 422 (T01, T02).
- [ ] Stock, money, and status paths: server-computed fields (S10), `idempotency_key` (S11), race and idempotency tests (T07, T08).
- [ ] Module docs: `docs/modules/<module>/` lists the API, the permission keys, the delete strategy, and the abuse cases (T11).
