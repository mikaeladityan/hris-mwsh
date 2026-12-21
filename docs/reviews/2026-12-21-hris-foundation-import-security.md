# Security review: HRIS foundation import

Branch: `mikaeladityan/copy-erp-flamboyan-auth` → `staging` (PR #1).
Reviews: backend-security-review (apps/api, packages/shared) and frontend-security-review (apps/web).

Scope: apps/api, apps/web, packages/shared

## Method

The change copies ERP-FLAMBOYAN `staging` (`2997cb497`) and removes the transaction modules. Most of
the diff deletes files. The review compared each kept file with its ERP original
(`git diff --no-index` against a `git archive` of `staging`) and read every added or changed line in:

- `apps/api/src/middleware/*`, `apps/api/src/lib/rbac/*`, `apps/api/src/lib/notification.ts`
- `apps/api/src/modules/auth/*`, `modules/application/{rbac,user,me,master/user,activity-log}/*`
- `apps/api/src/app.ts` (request log body omission, route mounts)
- `packages/shared/src/rbac/*`, `auth/auth.schema.ts`, `me/notification/*`
- `apps/web/src/features/{auth,me,rbac}/*`, `components/layout/navigation-target.ts`

## Backend checks (backend-security-review)

- Route guards: `requirePerm` now matches a key exactly. The removed branch only served scoped
  warehouse keys, which no longer exist. Every kept route keeps its `requirePerm` or its
  self-service `me` exception.
- Role permission update: `assertPermissionsDelegable` still runs in the transaction. Key
  validation is stricter: any key outside the static registry is refused (the SSO catalog path is gone).
- Session revocation: `stampAccountRevocation` still runs on password change, suspend, delete,
  role assign, and reset. Only the SSO end-session queue calls were removed with the OIDC provider.
- Auth bootstrap: the `/me` answer no longer reads `ForecastSetting`; no new data is exposed.
- Request log: credential bodies stay omitted (`/api/auth/*`, `/me/password`, `/users/:id/reset-password`).
  The OIDC query masking was removed with the OIDC routes.
- Notification: rows are written only by server code (`createNotification`, `notifyAccounts`);
  no endpoint accepts a client `link`. List and read endpoints stay scoped to the token account.
- Removed attack surface: integration API keys, OIDC token/JWKS/logout, integration clients, uploads
  and imports of the transaction modules.
- Tests: 1169 API tests pass (401/403 and own-row scope tests of the kept modules included).

## Frontend checks (frontend-security-review)

- Token storage is unchanged: access token in memory, refresh token in the httpOnly cookie.
  No new Web Storage use (only the column pinning preference).
- Permission gating: sidebar, routes, and buttons use the trimmed registry; the backend stays authoritative.
- Notification bell: it follows `link` only through `isInternalNavigationUrl`.

Findings:

1. Low — `isInternalNavigationUrl` accepted `/\host`. A browser reads the backslash as `/`, so the
   value can resolve like `//host`. Server-written links make abuse unlikely, but the guard must hold.

Remediation:

1. `isInternalNavigationUrl` refuses any link that contains a backslash. New tests in
   `apps/web/src/test/layout/navigation-target.test.ts` cover external, protocol-relative,
   and backslash links.

Re-review: the fix and its tests pass (`vitest` navigation-target: 8 tests). No open finding.

Status: PASS
