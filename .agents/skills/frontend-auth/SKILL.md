---
name: frontend-auth
description: 'Authentication and permission gating in apps/web (TanStack Start): PASETO access token in memory (jotai accessTokenAtom), httpOnly REFRESH-TOKEN cookie with silent bootstrap (resolveAuthToken), the auth bridge into apiFetch, the (application) shell guard (ssr false, /me bootstrap), requirePermission in route beforeLoad, <Can> and usePermissions for buttons, sidebar perm gating, the is_system / wildcard / super-admin bypass, safe login redirects, logout, and RBAC tests. Use when a route, button, or menu depends on a permission, a new permission key appears, or the user says "halaman ini hanya untuk admin", "sembunyikan tombol kalau tidak punya akses", "kenapa 403", "redirect ke login", "logout", "menu tidak muncul", "superadmin bisa tapi staff tidak".'
---

# Frontend — Authentication and Authorization

One permission model, enforced twice. The backend `requirePerm` on every route is the security
boundary (`backend-auth`; S01 exceptions: `me/`, global lookup read). The frontend hides what the user cannot do (UX). Both read the same
registry in `packages/shared/src/rbac/permissions.ts` (FS01).

Code for every file: `references/files.md`. Test patterns: `references/tests.md`.

ERP has no BFF and no server session. The browser holds the access token in memory and calls
the API with `Authorization: Bearer` (`frontend-api-client`). ERP has no tenant model; the
organization boundary is an open decision in `AGENTS.md`.

## Fixed design

```
Login form ──POST /api/auth/login──► API: PASETO access token (body) + REFRESH-TOKEN cookie (httpOnly)
  setSessionAtom → currentUserAtom, accessTokenAtom (memory only)
Reload / direct URL:
  (application)/route.tsx beforeLoad (ssr: false)
    resolveAuthToken → POST /api/auth/refresh with the cookie → token (client store only)
    no token → redirect /login?next=<href>
    /me → currentUserAtom (permissions, is_system, role)
Each request: apiFetch → Bearer token from the auth bridge; 401 → refresh once → retry
UI gating (UX only): route requirePermission · <Can> · sidebar perm
Backend: authenticate → requireActive → requirePerm("module:feature:action")  ← the real boundary
```

- **Tokens (FS02).** The access token lives only in `accessTokenAtom`. A reload clears it. The
  refresh token lives only in the httpOnly `REFRESH-TOKEN` cookie (`SameSite=Strict`, path
  `/api/auth`). Never `localStorage`, `sessionStorage`, a URL, or a log. Do not build a new
  persistence layer to "survive F5"; `resolveAuthToken` already does it.
- **SSR (FA07).** `jotaiStore` is one instance per process. On the server, `resolveAuthToken`
  returns the token for the current request and never writes it into the store. The protected
  shell and `/login` run with `ssr: false`, because the refresh cookie path does not reach page
  requests.
- **One refresh at a time.** `dedupRefresh` (`auth.refresh-lock.ts`) makes N concurrent 401s in
  one tab send one refresh. On the server it runs each refresh on its own.
- **429 is not a logout (FS08).** A rate-limited refresh rethrows `ApiClientError` 429. The shell
  redirects to `/login?notice=rate_limited`; the login route stays put.
- **Inactive account.** `/me` 401 `Invalid credentials` or API 403 `Account is not active`
  → clear the session, revoke the cookie with `logout()`, redirect `/login?notice=inactive`.
  The login route does not bounce an inactive user back to `/`.
- **Permission keys** come from `PERMISSIONS` (`@/shared/permissions`, re-exported from
  `@hris/shared/rbac/permissions`). Format `module:feature:action`. `PermissionKey` rejects a raw
  string, so a typo is a type error.
- **One bypass source.** `isSuperAdminAtom` is true for `is_system === true`, the wildcard `*`
  permission, or a role in `SUPER_ADMIN_ROLES` (`["developer"]`). The route guard, `<Can>`, and
  the sidebar all read it. Never re-derive the bypass inline.

## is_system semantics

| Context | Behavior |
|---|---|
| Backend `requirePerm` | An `is_system: true` claim skips the key check |
| Frontend `isSuperAdminAtom` | `is_system === true`, or the `*` permission, or a role in `SUPER_ADMIN_ROLES` |
| Seed | Superadmin and developer positions: `is_system: true` plus every key (the bypass is the guarantee) |
| Position CRUD | An `is_system` position cannot be deleted |

## Files

| File | Owns |
|---|---|
| `src/features/auth/auth.store.ts` | `accessTokenAtom`, `currentUserAtom`, `permissionsAtom`, `isSuperAdminAtom`, `setSessionAtom`, `setTokensAtom`, `clearSessionAtom` |
| `src/features/auth/auth.service.ts` | `authFetch` for `/api/auth/*`: `login`, `refresh`, `logout`, `me` |
| `src/features/auth/auth.bridge.ts` | `registerAuthBridge()`: wires the store into `apiFetch` (called in `getRouter`) |
| `src/features/auth/auth.guard.ts` | `resolveAuthToken(store)` |
| `src/features/auth/auth.shell.ts` | `bootstrapShell`, `decideShell`, `ShellOutcome`, `isInactiveSessionError`: the shell guard bootstrap |
| `src/features/auth/auth.refresh-lock.ts` | `dedupRefresh` |
| `src/features/auth/auth.queries.ts` | `authQueries.me(token)` |
| `src/features/auth/use.auth.ts` | `useAuth`, `useFormAuth` (login), `useActionAuth` (refresh, logout), `useAuthQuery` |
| `src/features/auth/use.permissions.ts` | `usePermissions()` → `has`, `hasAny`, `hasAll`, `isSuperAdmin` |
| `src/features/auth/require-permission.ts` | `requirePermission(store, keys, { redirectTo })` for `beforeLoad` |
| `src/components/auth/can.tsx` | `<Can perm anyOf allOf fallback>` |
| `src/components/layout/sidebar.config.ts` | `SIDEBAR_GROUPS` with `perm` / `allOf`, `filterSidebarGroups` |
| `src/shared/permissions.ts` | `PERMISSIONS`, `PermissionKey`, `WILDCARD_PERMISSION`, `SUPER_ADMIN_ROLES` |
| `src/features/rbac/permission/permission-scopes.ts` | `SCOPE_DEFINITIONS`: the permission editor group of every registry key (`classifyPermission`) |
| `src/app/(application)/route.tsx` | Shell guard and `/me` bootstrap |
| `src/app/(auth)/login.tsx` | `validateSearch` (`next`, `notice`), redirect away when signed in |

`apiFetch` and `ApiClientError` belong to `frontend-api-client`. Test helpers belong to
`frontend-testing`.

## Checklist A — use a new permission key

1. The backend owner adds the key to `CATALOG` in `packages/shared/src/rbac/permissions.ts`
   (`backend-auth`). Never invent a key outside the registry: the API rejects unregistered keys
   (422) and `PermissionKey` does not compile them.
2. Seed or rely on the bypass: system positions need no new seed. Non-system roles that need
   the key get it through `PUT /rbac/positions/:id/permissions`.
3. Use the key as `PERMISSIONS.<module>.<camelKey>` in the route guard, `<Can>`, and the
   sidebar item.
4. Classify the key in `SCOPE_DEFINITIONS` of
   `src/features/rbac/permission/permission-scopes.ts` (the permission editor groups keys by
   these scopes). Add a scope entry with `prefixes` (or `exact`) when no existing prefix covers
   the key. Some modules have a catch-all prefix (`supplier:`, `forecast:`, `outlet:`,
   `warehouse:`, `user:`, `system:`); `master:` has none, so every new `master:<feature>:` key
   needs its own entry. Without it the key falls to `unknown`.
   Then the test "covers the static registry without falling back to unknown" fails.
   It lives in `src/test/rbac/permission-scopes.test.ts` and runs in `bun run --cwd apps/web test:logic`. `permission-scopes.ts` belongs
   to the `fe` track (`feature-plan` → Ownership).

## Checklist B — gate a screen (all three, or the feature works only for superadmin)

- [ ] Route entry: `beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.<module>.<read>)`.
      Without it the page shell renders before the API answers 403.
      Exception, authenticated-only (the frontend side of backend S01): a self-service screen
      under `(application)/me/` has only the shell guard and no `requirePermission`. It calls only
      `/api/app/me/*`, which scopes each call to the token's account.
      Exception: a control that reads a global lookup list has no permission gate of its own.
      The list of lookups: `backend-dev-flow/references/rules/security.md` → S01.
      The screen's own key gates it. The management screen of that lookup keeps all three layers.
- [ ] Write controls (create, edit, delete, row actions, bulk bar) inside
      `<Can perm={PERMISSIONS.<module>.<write>}>`. A read-only user must not see a button that
      always fails with 403.
- [ ] Sidebar entry in `sidebar.config.ts` with `perm:` (one key, or an array = any-of; `allOf`
      for every-of). A branch with no visible leaf is pruned automatically.
- [ ] The matching backend route has `requirePerm` with the same key (S01 exceptions aside), on every route including
      preview, status, and export sub-routes (`backend-auth`). Before the `be` track merges,
      compare with the key in `docs/modules/<module>/api.md` or the plan; verify the route after
      the merge.
- [ ] The route uses keys from `PERMISSIONS` only; a key outside the registry hides the screen
      from every real user.
- [ ] Each new key has a scope in `src/features/rbac/permission/permission-scopes.ts`
      (Checklist A step 4); `src/test/rbac/permission-scopes.test.ts` passes.
- [ ] Reference: `app/(application)/master/charge-category/index.tsx` (guard) and
      `features/master/charge-category/components/index.tsx` + `table/columns.tsx` (`<Can>`).

## Checklist C — tests (FQ04)

- [ ] `requirePermission`: no user loaded → no throw (bootstrap race); user with the key →
      pass; user with one of an array → pass; user without the key → throws a redirect.
- [ ] `requirePermission`: `is_system`, wildcard `*`, and a `SUPER_ADMIN_ROLES` role pass.
- [ ] Sidebar: `filterSidebarGroups` with a predicate that denies the key hides the entry.
- [ ] `<Can>` / `usePermissions`: renders children with the key, `fallback` without it.
- [ ] A screen under `(application)/me/` (authenticated-only) has no `requirePermission` test.
- [ ] A control that reads a global lookup list (S01 exception) has no permission-gate test.
      The shell guard test covers it.
- [ ] Permission-hidden UI with risk: a component test renders the screen with a user without
      the write key and checks that the button is absent (FQ02).
- [ ] Auth plumbing changes: `resolveAuthToken` rethrows 429 and returns `null` for 401;
      `dedupRefresh` runs every call on its own in the Node test environment (server bypass).
- [ ] Backend 403 tests use a token with the key removed **and** `is_system: false`. A system
      claim bypasses `requirePerm` and proves nothing (`backend-testing`).

Patterns: `references/tests.md`. Browser runs need the user's yes first (FQ06).

## Login and logout

- **Login** uses `useFormAuth().login` (`RequestLoginSchema` from `@hris/shared/auth/auth.schema`,
  react-hook-form). On success: `setSessionAtom`, invalidate `["auth.me"]`, remove the personal
  caches (`["me"]`, `["me.address"]`), `await router.invalidate()`, then navigate to a safe `next`.
- **Safe redirect (FS04).** Accept `next` only when it starts with `/`, does not start with
  `//`, and does not start with `/login`. Else go to `/`.
- **Logout** uses `useActionAuth().logout`. `onSettled` clears the session, removes the
  `auth.me` and personal caches, and navigates to `/login`. Never a GET link.
- **Identity switch** (act-as start or end, mid-session; not login). Before you switch the token, remove the queries the new identity cannot call. A render-time gate is too late (L186).
- **Rate limit.** A 429 on login shows the backend message as a form-level alert; it is not a
  wrong-password message.
- **Permission changes** reach the user only after refresh or a new login (permissions live in
  the token). No real-time revocation. `requireActive` catches suspended accounts.

## Common mistakes

| Mistake | Consequence | Fix |
|---|---|---|
| Plan wires backend `requirePerm` but no UI layer | Read-only users see pages and buttons that fail with 403 | Checklist B, all three items |
| Nav gated on a key not in the registry | Users with real keys lose the whole nav group | `PERMISSIONS.*` only |
| 403 fixture with `is_system: true` | The test passes after the bypass and proves nothing | `is_system: false` in 403 fixtures |
| Route guard treated as security | The guard is best effort (`ssr: false`, bootstrap race) | Backend 403 is the boundary |
| Bypass logic written inline | Guard, `<Can>`, and sidebar disagree | Read `isSuperAdminAtom` / `usePermissions` |
| Token in Web Storage for reload | Any XSS reads it | In-memory token + cookie bootstrap |

## Known gaps (accepted; do not fix silently)

- `requireActive` reads the database on every request. Redis caching was deferred; it needs
  invalidation in every status-change path. Raise it as its own feature.
- Permission edits propagate only on refresh or re-login.

## References

| File | Read when |
|---|---|
| `references/files.md` | Changing the auth store, guard, bridge, `requirePermission`, `<Can>`, sidebar gating, or the login flow |
| `references/tests.md` | Writing permission or auth tests |
