# RBAC — API changes

| Method | Path | Permission | Change | Status |
|---|---|---|---|---|
| GET | `/divisions` | `requireAnyPerm(RBAC_READ_KEYS)`; `visibility=hidden\|all` needs `system:division:manage` | Query `visibility` (#114) | implemented |
| PUT | `/roles/:id/permissions` | `system:role:manage` | none (#111 is UX only) | implemented |
| GET | `/permissions` | `requireAnyPerm(RBAC_READ_KEYS)` | Additive: `level`, `depends_on` on every item | implemented |

Details of the Division list: `apps/api/docs/application/rbac/division/README.md` §3.4.

## Delta: company access scope (implemented, discovery and design 2026-12-22, branch `feature/company-access-scope`)

Rules: [README → Delta](README.md#delta-company-access-scope-discovery-2026-12-22-branch-featurecompany-access-scope-tier-full).
Shared design: [`user` api](../user/api.md). The permission keys do not change; the all-companies key becomes a second
guard on the write routes of Jabatan. Every item is `implemented`. The OpenAPI operations of the 11 write routes name the
second key in `x-permission-also: company:access:all` (the `x-permission` list of a route means any one key).

| Method | Path | Change | Permission | Success | Errors | Status |
|---|---|---|---|---|---|---|
| GET | `/api/app/rbac/accounts` | Rows follow user BR1 ([BR-R2](README.md)). `company_count` counts only companies inside the scope of the actor; for an actor with the all-companies scope it counts every company of the account (AC-R10). A developer account leaves the list for a non-system actor | `system:account:assign` | 200 | 401, 403, 422 | implemented |
| GET, PUT | `/api/app/rbac/accounts/{id}/companies` | Unchanged rules. An account that user BR1 hides answers 404 (before the S2-F2 403) | `system:account:assign` | 200 | 401, 403, 404, 409, 422 | implemented |
| PATCH | `/api/app/rbac/accounts/{id}/role` | An account hidden by user BR1 answers 404 | `system:account:assign` | 200 | 401, 403, 404, 409, 422 | implemented |
| GET | `/api/app/rbac/roles`, `/roles/{id}` | `account_count` counts accounts inside the scope ([BR-R3](README.md)) | any RBAC read key | 200 | 401, 403, 404, 422 | implemented |
| GET | `/api/app/rbac/divisions`, `/divisions/tree` | The account counts of a division and the tree count accounts inside the scope | any RBAC read key | 200 | 401, 403, 422 | implemented |
| POST, PATCH, DELETE | `/api/app/rbac/divisions`, `/divisions/{id}`, `/divisions/{id}/visibility`, `/divisions/{id}/hard` | New second guard: `company:access:all` ([BR-R4](README.md)). Chain: key, then all-key | `system:division:manage` and `company:access:all` | as today | 401, 403, 404, 409, 422 | implemented |
| POST, PUT, PATCH, DELETE | `/api/app/rbac/positions`, `/positions/order`, `/positions/{id}` | Same second guard. `POST` accepts `system:position:manage` or `system:role:manage`, and always needs the all-key | key and `company:access:all` | as today | 401, 403, 404, 409, 422 | implemented |
| POST, PUT, DELETE | `/api/app/rbac/roles`, `/roles/{id}/permissions`, `/roles/{id}` | Same second guard | `system:role:manage` and `company:access:all` | as today | 401, 403, 404, 409, 422 | implemented |

Route chain of a guarded write route: Authenticate → RequireActive → `RequirePerm(<manage key>)` →
`RequirePerm(company:access:all)` → body limit (where it exists) → Validate → handler. `RequirePerm` already lets a system
position pass. The second guard reuses `middleware.RequirePerm`; no new middleware.

The check "a Jabatan is in use" counts every account (BR-R5). Its message keeps its text; only a holder of the all-key reaches it.

## Contract changes

| Date | Change | Breaking (H06) | Plan |
|---|---|---|---|
| 2026-12-22 | No schema change. Behavior change: a holder of a `system:*:manage` key without `company:access:all` gets 403 on the write routes above (was 200); `account_count` and `company_count` narrow to the scope. The web app is the only client and hides the controls ([`ui.md`](ui.md)) | no (no field is removed or renamed) | planned (plan path TBD <!-- verify: feature-plan -->) |
