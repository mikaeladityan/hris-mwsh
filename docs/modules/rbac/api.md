# RBAC — API changes

| Method | Path | Permission | Change | Status |
|---|---|---|---|---|
| GET | `/divisions` | `requireAnyPerm(RBAC_READ_KEYS)`; `visibility=hidden\|all` needs `system:division:manage` | Query `visibility` (#114) | implemented |
| PUT | `/roles/:id/permissions` | `system:role:manage` | none (#111 is UX only) | implemented |
| GET | `/permissions` | `requireAnyPerm(RBAC_READ_KEYS)` | Additive: `level`, `depends_on` on every item; satellite items (access keys and catalog keys) with `app` and `retired`, from data (SSO BR29, `docs/modules/sso/api.md` → RBAC permission list) | implemented |
| PUT | `/roles/:id/permissions` | `system:role:manage` | Validation accepts client access keys, active catalog keys, and retired catalog keys the Jabatan already holds (SSO BR29); BR21 uses the client access key prefixes | implemented |
| PUT | `/roles/:id/permissions` | `system:role:manage` | Accepts scoped keys `warehouse:read:<slug>` of an active Warehouse; delegation as in [`warehouse/access-scope/flow.md`](../warehouse/access-scope/flow.md) | implemented |
| GET | `/permissions` | `requireAnyPerm(RBAC_READ_KEYS)` | Adds one `warehouse:read:<slug>` item per active Warehouse after the static keys, with `level` `view`, `depends_on` `[]`, and a hard `take` of 1000 ([`warehouse/access-scope/api.md`](../warehouse/access-scope/api.md)) | implemented |

Details of the Division list: `apps/api/docs/application/rbac/division/README.md` §3.4.
