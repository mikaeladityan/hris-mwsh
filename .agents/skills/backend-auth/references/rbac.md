# RBAC — Registry, Roles, Enforcement, Known Gaps

One permission model, enforced twice: the **backend is the security boundary** (`requirePerm`),
the **frontend is UX** (hide what the user cannot do; `frontend-auth`). Both read the same registry.

```
packages/shared/src/rbac/permissions.ts      ← single source of truth (CATALOG)
        │
        ├── apps/api/src/lib/permissions.ts       (re-export)
        │     └─ requirePerm(key) on every route — THE security boundary (S01 exceptions: me/, global lookup read)
        └── apps/web (re-export + UI helpers)
              └─ route guard · <Can> · sidebar filter · 403 handling   (frontend-auth)
```

## The registry

```ts
const CATALOG = {
  supplier: {
    read:    { key: "supplier:read",    description: "Lihat data supplier" },
    create:  { key: "supplier:create",  description: "Tambah supplier baru" },
    update:  { key: "supplier:update",  description: "Edit data supplier" },
    delete:  { key: "supplier:delete",  description: "Hapus/soft-delete supplier" },
    restore: { key: "supplier:restore", description: "Restore supplier dari trash" },
  },
  qc: {
    incomingDecide: { key: "qc:incoming:decide", description: "Tetapkan jumlah GOOD dan REJECT lot", group: "QC — Incoming" },
  },
  // ...
} as const;

export const PERMISSIONS;                 // PERMISSIONS.supplier.read === "supplier:read"
export type PermissionKey;                // union of every key
export function getAllPermissions();      // [{ key, description, module, group? }]
export function getAllPermissionKeys();
export function isValidPermissionKey(key: string): key is PermissionKey;
```

- Keys are flat and colon-namespaced: `<module>:<action>` or `<module>:<feature>:<action>`.
- Never invent a key outside the registry. Role writes reject unknown keys (422), and the
  `PermissionKey` type blocks raw strings on both sides.
- Tests: `packages/shared/src/rbac/permissions.test.ts` (unique keys, flat leaves).

## Organization model

| Table | Holds |
|---|---|
| Division | A tree (`parent_id`); soft delete (`deleted_at`, "hidden") |
| Position | Rank order; `is_system` marks system positions (developer, superadmin) |
| Role | One Division + one Position + `permissions: string[]`; display name `"<Division> · <Position>"` |
| Account | Login identity with `status` (`PENDING`, `ACTIVE`, `SUSPENDED`) and one Role |

Login copies `role.permissions` and `role.position.is_system` into the access token
(`backend-auth` → `references/implementation.md`).

RBAC endpoints live under `/api/app/rbac/{divisions,positions,roles,permissions,accounts}` with the
`system:division:manage`, `system:position:manage`, `system:role:manage`, and
`system:account:assign` keys. `PUT /api/app/rbac/roles/:id/permissions` sets a role's keys.

## `is_system` semantics

| Context | Behavior |
|---|---|
| Backend `requirePerm` / `requireAnyPerm` / `hasPerm` | `is_system: true` → skip the key check |
| Frontend | `is_system` (or a wildcard or super-admin role) derives one "super admin" state that the route guard, `<Can>`, and the sidebar read (`frontend-auth`) |
| Seed (`prisma/seed-data/rbac.ts`, `SEED_TARGET_DB=<database name> bun run db:seed:rbac`) | System positions get `is_system: true`; enumerating keys is convenience, the bypass is the guarantee |
| RBAC CRUD | System positions and protected roles cannot be deleted or reassigned by non-system actors |

## Delegation and protection rules (`src/lib/rbac/role-assignment.ts`)

Every path that sets a role on an account (`PATCH /rbac/accounts/:id/role`, `PATCH /users/:id/role`,
`POST /users`) calls `assertRoleAssignable(tx, { actorId, targetAccountId, roleId, via })` inside
a `$transaction` after `takeLock(tx, RBAC_GRANT)`:

1. No change to the actor's own account.
2. Only a system actor assigns a protected role (developer or a system position).
3. A protected account stays under system-actor control.
4. The target account row is locked (`FOR UPDATE`) before its current role is read.
5. The user module never sets a protected role; that goes through RBAC.
6. A non-system actor may assign only a role whose keys they hold (`missingPermissions`).

`assertPermissionsDelegable(tx, actorId, addedKeys)` applies rule 6 to
`PUT /rbac/roles/:id/permissions`: adding keys you do not hold → 403; removing keys is free.
The actor's access is read from the database in the transaction, never from token claims.

Checklists A–C and the common mistakes: `../SKILL.md`.

## Known gaps (accepted; do not "fix" silently)

- `requireActive` runs one database query per request. Redis caching was evaluated and deferred:
  it needs invalidation in every status-change path. Raise it as its own feature if it becomes a bottleneck.
- Permission changes reach a user at the next refresh or login (permissions live in the token,
  15-minute access TTL). There is no real-time revocation of keys. `requireActive` stops suspended
  accounts at once, not permission edits.
