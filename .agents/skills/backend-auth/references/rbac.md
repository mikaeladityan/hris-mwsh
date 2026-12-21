# RBAC — Catalog, Roles, Enforcement, Known Gaps

One permission model, enforced twice: the **Go API is the security boundary** (`RequirePerm`), the
**frontend is UX** (hide what the user cannot do; `frontend-auth`). Both read one catalog.

```
packages/contract/permissions.yaml           ← single source of truth
        │  bun run --cwd packages/contract generate
        ├── apps/api/internal/platform/rbac/permissions_gen.go    (Go constants, Keys)
        │     └─ middleware.RequirePerm(key) on every route — THE security boundary
        └── packages/contract/src/permissions.gen.ts              (@hris/contract)
              └─ route guard · <Can> · sidebar filter · 403 handling   (frontend-auth)
```

## The catalog

Each entry of `packages/contract/permissions.yaml` has `key`, `group`, `description` (Indonesian),
`level` (`view` or `full`), and `depends_on`.

```yaml
- key: "user:read"
  group: user
  description: "Lihat daftar & detail user"
  level: view
  depends_on: []
```

- Keys are flat and colon-namespaced: `<module>:<action>` or `<module>:<feature>:<action>`.
- Never invent a key outside the catalog. Role writes reject unknown keys (422).
- `rbac.Keys` lists every key. Tests: `apps/api/internal/platform/rbac/rbac_test.go` and
  `packages/contract/src/permissions.test.ts` (the catalog and the generated files agree).

## Organization model

| Table | Holds |
|---|---|
| Division | A tree (`parent_id`); soft delete (`deleted_at`, "hidden") |
| Position | Rank order; `is_system` marks system positions (developer, superadmin) |
| Role | One Division + one Position + a list of permission keys; display name `"<Division> · <Position>"` |
| Account | Login identity with `status` (`PENDING`, `ACTIVE`, `SUSPENDED`) and one Role |

Login copies the role keys and `is_system` into the access token (`references/implementation.md`).

RBAC endpoints live under `/api/app/rbac/{divisions,positions,roles,permissions,accounts}`. They use the
keys `system:division:manage`, `system:position:manage`, `system:role:manage`, and `system:account:assign`.
`PUT /api/app/rbac/roles/{id}/permissions` sets the keys of a role. Routes:
`apps/api/internal/modules/rbac/routes.go`.

## `IsSystem` semantics

| Context | Behavior |
|---|---|
| `rbac.HasPerm`, `rbac.HasAnyPerm`, `RequirePerm`, `RequireAnyPerm` | `IsSystem` true → skip the key check |
| Frontend | `is_system` derives one "super admin" state that the route guard, `<Can>`, and the sidebar read (`frontend-auth`) |
| Seed (`bun run --cwd apps/api seed:rbac`) | System positions get `is_system` true. Listing keys is a convenience; the bypass is the guarantee |
| RBAC CRUD | A non-system actor cannot delete or reassign a protected role (`rbac.IsProtectedRole`) |

## Delegation and protection rules

Every path that sets a role on an account takes the locks and runs the checks in one transaction
(`db.InTx`). Code: `apps/api/internal/modules/rbac/service_account.go` and
`apps/api/internal/modules/user/service.go`. Lock keys are in `apps/api/internal/modules/rbac/helpers.go`.
Lock order: the account session lock first, then division tree, position order, and RBAC grant.

1. No change to the actor's own account.
2. Only a system actor assigns a protected role (developer, or a role on a system Position).
3. A protected account stays under system-actor control.
4. The target account row is locked before its current role is read.
5. The user module never sets a protected role; that goes through RBAC.
6. **S2-F2.** A non-system actor manages only an account whose keys the actor holds, and assigns only a
   role whose keys the actor holds (`rbac.MissingPermissions`).

Adding keys to a role you do not hold → 403. Removing keys is free. The actor's access is read
from the database in the transaction, never from token claims.

Checklists A–C and the common mistakes: `../SKILL.md`.

## Known gaps (accepted; do not "fix" silently)

- `RequireActive` and `Authenticate` run database queries on every request. Redis caching was
  deferred: it needs invalidation in every status-change path. Raise it as its own feature if it becomes a bottleneck.
- Permission changes reach a user at the next refresh or login (keys live in the access token). There
  is no real-time revocation of keys. `Authenticate` and `RequireActive` stop revoked and suspended
  accounts at once, not permission edits.
