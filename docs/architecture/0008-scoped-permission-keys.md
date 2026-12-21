# 0008 Scoped permission keys

Status: Accepted (2026-11-20, branch `feature/warehouse-access-scope`; built per plan `docs/plans/2026-11-20-warehouse-access-scope.md`). Module docs: `docs/modules/warehouse/access-scope/`.

## Context

A Role must read every Warehouse, or only named Warehouses
(`docs/modules/warehouse/access-scope/README.md`, BR1–BR3). The permission registry is a static
typed catalog (`packages/shared/src/rbac/permissions.ts`). `requirePerm` accepts only a
`PermissionKey`, and a Role save accepts only registry keys
(`apps/api/src/modules/application/rbac/role/role.service.ts:158-160`). `Role.permissions` is a
string array, and the access token carries it in `perms`.

The user decided that a Role gets one key per Warehouse, built from the Warehouse data, in the
Role permission editor. A Warehouse whose key is in use cannot be deleted (user, Q10 and Q15).

## Options

| Option | Cost | Risk | Reversible |
|---|---|---|---|
| A. Scoped key string `warehouse:read:<slug>` in `Role.permissions` | New key class beside `PermissionKey`; a route guard for a key prefix; Role save, catalog, delegation, editor, and the BSEC001 check learn it. No migration | No foreign key: the delete guard and the Role save check keep keys and Warehouses in step | Yes: remove the keys with one data migration |
| B. Table `role_warehouses` (Role, Warehouse) with a foreign key | One migration; the scope is not in the token, so each request reads it; the `/me` contract and the editor get a Warehouse list | The scope is outside the permission editor model (levels, delegation); a static key is still needed for the route guard | Yes |
| C. Table Division to Warehouse and one static key | One migration; a Division screen change | Access follows the Division, not the Role; the user rejected it (Q15) | Yes |

## Decision

Option A. A scoped key is `<static read key>:<record slug>`. Today only `warehouse:read` has
scoped keys.

1. `PermissionKey` stays the union of static registry keys. A scoped key is a `string` that
   shared helpers build and parse; no code writes the pattern by hand.
2. A scoped key is valid only for an existing record that is not in the trash. The Role save
   checks it in its transaction.
3. The static key grants every record. A scoped key grants one record. No wildcard exists.
4. The record cannot be soft-deleted while a Role holds its scoped key. The slug never changes
   after create (`warehouse.service.ts:186-229`), so a key never points at another record.
5. `requirePerm` gets an option that also accepts one scoped key of the static key's prefix.
   The service applies the row scope (S05). A record outside the scope answers 404.
6. The scoped keys travel in the token `perms`, as every key does.

## Consequences

- The guard keeps the name `requirePerm`, so `scripts/check-security-quality.ts` (BSEC001) does
  not change.
- The delegation helper lets the holder of the static key give any of its scoped keys.
- The dependency resolver treats a scoped key as meeting the prerequisite of its static key.
- The key length limit of the Role request and of the permission item must fit the prefix plus
  a 255-character slug.
- The Role permission editor shows scoped keys in their own panel. A selected scoped key counts
  as the read prerequisite of the keys that need the static read key.
- A Role key change reaches an account at its next token refresh, at most 900 s later. This is
  the existing behavior of every key.
- The token grows by one string per Warehouse of a Role. The development data has 6 Warehouses.
- A second module that needs a record scope (for example Outlet) reuses the same helpers and
  guard with its own prefix. It needs its own approved design first.
