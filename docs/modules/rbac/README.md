# RBAC — permission editor UX and hidden Divisions

Status: implemented (docs/plans/2026-10-26-open-issues-batch-2.md, Part A for hidden Divisions, §B for the editor)
Owner modules: backend `apps/api/src/modules/application/rbac/`, contract `packages/shared/src/rbac/`, frontend `apps/web/src/features/rbac/`
Base path: `/api/app/rbac`
Plans: [2026-10-26-open-issues-batch-2](../../plans/2026-10-26-open-issues-batch-2.md)
Issues: #111 (editor), #114 (hidden Divisions). Legacy docs: `apps/api/docs/application/rbac/`.

## Purpose

An admin assigns permission keys to a Jabatan (Role). The editor has one checkbox per key
(148 keys), hidden prerequisites, and no shortcut per feature. This change adds an access level
per feature and automatic prerequisite keys, so an admin builds a correct Jabatan without
knowing the key list.

## Codebase findings

- Exists: the registry `CATALOG` (`packages/shared/src/rbac/permissions.ts`), 148 keys, 54 with
  `group`; no dependency map.
- Exists: the only prerequisite map, `purchase-capabilities.ts`
  (`packages/shared/src/rbac/purchase-capabilities.ts`): the draft bundle per PO category.
- Exists: the editor groups keys into ordered scopes (`apps/web/src/features/rbac/permission/permission-scopes.ts:16`),
  selection helpers (`apps/web/src/features/rbac/role/permission-selection.ts`), "Salin dari
  Jabatan" (`use.permission-editor.ts:77-92`, `copy-role-picker.tsx`), and a purchase warning
  (`permission-change-summary.tsx:14-19`).
- Exists: `PUT /rbac/roles/:id/permissions` replaces the full list; `assertPermissionsDelegable`
  refuses keys the actor does not hold (`role.service.ts:126-153`).
- Not found: an access level concept; a generic dependency map.
- Recommendation: a pure dependency map in `@hris/shared` (data, tested against the registry), and
  access levels computed in the frontend from the scope keys. No endpoint or schema change.

## Actors and permissions

| Actor | Can | Permission key | Scope (S05) | Status |
|---|---|---|---|---|
| RBAC admin | Edit the keys of a Jabatan with levels and automatic prerequisites | `system:role:manage` | Delegation rule: only keys the actor holds (`is_system` bypass) | implemented |

## Scope

In scope:
- Access level per scope: "Tidak ada", "Lihat", "Kelola", "Penuh", plus "Kustom" when the selection matches no level.
- Automatic prerequisite keys when a key is selected, with a notice of what was added.
- "Salin dari Jabatan" stays as it is (implemented).

Out of scope:
- Access matrix Jabatan × feature and "who can do X" (user decision 2026-10-26).
- A backend change to the save contract or the delegation rule.

## Business rules

| ID | Rule | Enforced in | Status |
|---|---|---|---|
| BR1 | Every registry key has exactly one level, written as data in `packages/shared/src/rbac/permission-levels.ts` (no name heuristic at runtime). Default by the last key segment: `read` and `*-read` → "Lihat"; `create`, `update`, `write`, `*-write`, `order`, `adjust`, `import`, `upload`, `refresh`, `submit`, `receive` → "Kelola"; every other key → "Penuh". The data file lists each key with its level; a shared test checks that every registry key appears once and that each override from the default has a one-line reason. | shared map + FE | implemented |
| BR2 | Choosing a level selects every key of that level and of the lower levels in the scope, and clears the higher ones. "Tidak ada" clears the scope. | FE | implemented |
| BR3 | Selecting a key also selects its prerequisites, from one dependency map in `packages/shared/src/rbac/permission-dependencies.ts`. The map lists, per key, the keys it needs: the scope "Lihat" key when the scope has one (for example `system` has none, so `system:role:manage` needs nothing from it), and the PO draft bundle of `purchase-capabilities.ts` for each PO write key (without `warehouse:read` since 2026-11-22, receipt-flow BR17). The editor lists the added keys. | shared map + FE | implemented |
| BR4 | Clearing a key that another selected key needs also clears the dependents, after a confirm that lists them (user decision 2026-10-26). | FE | implemented |
| BR5 | A prerequisite the actor cannot delegate is shown as blocked; the backend still refuses the save (delegation). | FE (UX) + backend (authority) | implemented |
| BR6 | The level and dependency logic is UX only. The backend validates every key on save. | backend | implemented |
| BR7 | A scoped Warehouse key meets the `warehouse:read` prerequisite (BR3) and has its own delegation case (BR5). The rules and examples are `docs/modules/warehouse/access-scope/README.md` BR14, BR15, AC23–AC28. | shared resolver + FE + backend | implemented |

## Acceptance criteria

| ID | Given / when / then | Covered by |
|---|---|---|
| AC1 | Given a scope with read, write, and delete keys, when the admin picks "Kelola", then read and write are selected and delete is cleared. | logic test |
| AC2 | When the admin picks "Penuh", every key of the scope is selected; "Tidak ada" clears all. | logic test |
| AC3 | Given a custom selection, the scope shows "Kustom". | logic test |
| AC4 | When the admin selects `purchase:po:local:write`, the read key and the draft bundle keys are added and listed. | logic test |
| AC5 | Removed 2026-11-22: the PO draft bundle no longer holds `warehouse:read` (`docs/modules/purchase/receipt-flow/README.md` BR17), so clearing it clears no PO key. | – |
| AC6 | Every key in the dependency map exists in the registry, and the map has no cycle. | shared test |
| AC7 | Every registry key appears exactly once in the level map; every non-default level has a reason; a scope without a "Lihat" key adds no read prerequisite. | shared test |

## Abuse cases

| ID | Case | Attack | Expected result | Rule | Test | Status |
|---|---|---|---|---|---|---|
| AB1 | Privilege escalation through auto-add | An admin without a prerequisite key selects a key; the editor auto-adds the prerequisite (since 2026-11-22 the PO draft bundle no longer holds `warehouse:read`) | The save is refused by delegation (403); nothing changes | BR5, S14 | existing delegation route test | implemented |

## SOP decisions

| Rule | Decision | Reason |
|---|---|---|
| H01 | Level map and dependency map in `packages/shared/src/rbac/` as explicit data per key, tested against the registry | One source; deterministic for all 148 keys; a new key fails the test until it gets a level |
| H06 | No wire contract change | The save stays `PUT /roles/:id/permissions` with the full list |
| S14 | Delegation stays the backend authority | Auto-add is UX only |

## Open questions

- None open. BR4 decided by the user on 2026-10-26: clear the dependents after a confirm.
