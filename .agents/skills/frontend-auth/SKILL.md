---
name: frontend-auth
description: 'Auth and permission gating in apps/web (BFF): the session cookie and Redis session, shell guard through a server function, requirePermission in routes, the Can component, sidebar gating, safe redirects, logout, and RBAC tests. Use for "sembunyikan tombol", "kenapa 403", "redirect ke login".'
---

# Frontend — Authentication and Authorization

One permission model, enforced twice. The Go API checks the permission on every route
(`backend-auth`; the S01 exception is the self-service group `me/`). That check is the security
boundary. The frontend hides what the user cannot do (UX). Both read the same catalog:
`packages/contract/permissions.yaml`, generated to `@hris/contract/permissions.gen` (FS01).

Code for every file: `references/files.md`. Test patterns: `references/tests.md`.

The web app is a BFF (`docs/architecture/0033-bff-session.md`). The browser holds no access token
and no refresh token. It holds one cookie with a random session ID. The tokens live in Redis,
and server functions use them (`frontend-api-client`). HRIS has no tenant model; the
organization boundary is an open decision in `AGENTS.md`.

## Fixed design

```
Login form ──loginFn (POST)──► BFF: POST /api/auth/login on the Go API
  tokens → Redis session `hris:bff:session:<sha256 of ID>`; cookie `__Host-hris_session` = ID
  the browser gets the user only → currentUserAtom
Page load / direct URL (SSR):
  (application)/route.tsx beforeLoad → resolveShell → shellSessionFn (server function)
    no session → redirect /login?next=<href>   inactive → /login?notice=inactive
    /me → currentUserAtom (permissions, is_system, role)
Each data call: service → server function → requireSessionMiddleware → bffCall → Go API
  the BFF refreshes the access token under a Redis lock; 401 → the BFF ends the session
UI gating (UX only): route requirePermission · <Can> · sidebar perm
Go API: Authenticate → RequireActive → RequirePerm("module:feature:action")  ← the real boundary
```

- **No token in the browser (FS02).** The tab holds a user and permission facts in
  `currentUserAtom`. It never holds an access, refresh, or act-as token. Never put a token in
  `localStorage`, `sessionStorage`, a URL, or a log. Do not add a token atom.
- **Cookie.** `__Host-hris_session`: `Secure`, `HttpOnly`, `Path=/`, no `Domain`, `SameSite=Lax`.
  `SESSION_COOKIE_OPTIONS` in `apps/web/src/lib/session.server.ts` is the one definition.
- **Session check per call (BR4).** Every server function lists `requireSessionMiddleware`. The
  shell guard and `requirePermission` are UX only.
- **SSR (FA07).** The shell and `/login` render on the server (ADR 0033 §9). `jotaiStore`
  (`apps/web/src/lib/store.ts`) is one instance in the browser and one instance per request on the server.
  On the server without a request context it throws. Never keep a store or user data in module-level state
  (`apps/web/src/test/auth/store.request-scope.test.ts`).
  A response with user data sends `Cache-Control: private, no-store` (`userDataHeaders`).
- **Refresh.** The BFF refreshes the access token when it is near expiry, under a Redis `SET NX`
  lock. A busy lock answers 503 `SESSION_BUSY` and keeps the cookie. The browser has no refresh logic.
- **Sign-in, act-as start, and act-as end** create a new session ID and delete the old key.
- **Logout** runs on the server: the API revokes the refresh family, then the BFF deletes the key
  and clears the cookie, also when the API call fails.
- **Inactive account.** `/me` 401 `Invalid credentials` or API 403 `Account is not active` ends
  the session on the server and sends the tab to `/login?notice=inactive`.
  The login route does not bounce an inactive user back to `/`.
- **Permission keys** come from `PERMISSIONS` (`@/shared/permissions`, a thin layer over
  `@hris/contract/permissions.gen`). Format `module:feature:action`. `PermissionKey` rejects a raw
  string, so a typo is a type error.
- **One bypass source.** `isSuperAdminAtom` is true for `is_system === true`, the wildcard `*`
  permission, or a role in `SUPER_ADMIN_ROLES` (`["developer"]`). The route guard, `<Can>`, and
  the sidebar all read it. Never re-derive the bypass inline.

## is_system semantics

| Context | Behavior |
|---|---|
| Go API `RequirePerm` | An `is_system: true` claim skips the key check |
| Frontend `isSuperAdminAtom` | `is_system === true`, or the `*` permission, or a role in `SUPER_ADMIN_ROLES` |
| Seed | Superadmin and developer positions: `is_system: true` plus every key (the bypass is the guarantee) |
| Position CRUD | An `is_system` position cannot be deleted |

## Files

| File | Owns |
|---|---|
| `apps/web/src/lib/session.server.ts` | Session store, cookie name and options, `requireSession`, `SessionError` |
| `apps/web/src/lib/session.middleware.ts` | `requireSessionMiddleware` for every server function |
| `apps/web/src/lib/session-guard.server.ts` | `guardSession`: the 401 and 503 rules, `no-store` |
| `apps/web/src/lib/session-context.server.ts` | Redis client, cookie I/O, `bffCall`, `resolveSessionContext` |
| `apps/web/src/lib/session-call.server.ts` | `callAsSession`, `openActAs`, `closeActAs` |
| `apps/web/src/features/auth/auth-session.server.ts` | `signIn`, `signOut`, `loadShellSession` |
| `apps/web/src/features/auth/auth.functions.ts` | `loginFn`, `logoutFn`, `shellSessionFn`, `actAsMeFn` |
| `apps/web/src/features/auth/auth.handlers.ts` | `registerAuthHandlers()`: what the tab does when the session ends (called in `getRouter`) |
| `apps/web/src/features/auth/auth.store.ts` | `currentUserAtom`, `isAuthenticatedAtom`, `permissionsAtom`, `isSuperAdminAtom`, act-as atoms, `clearSessionAtom` |
| `apps/web/src/features/auth/auth.service.ts` | `login`, `logout`, `me`, `meOfActAs` through the server functions |
| `apps/web/src/features/auth/auth.shell.ts` | `resolveShell`, `shellRedirect`, `isInactiveSessionError`, `refreshMeFeatures` |
| `apps/web/src/features/auth/auth.cross-tab.ts` | A logout or login in one tab ends the session in the other tabs |
| `apps/web/src/features/auth/auth.queries.ts` | `authQueries.me(actAsTargetId)` |
| `apps/web/src/features/auth/use.auth.ts` | `useAuth`, `useFormAuth` (login), `useActionAuth` (logout), `useAuthQuery` |
| `apps/web/src/features/auth/use.permissions.ts` | `usePermissions()` → `has`, `hasAny`, `hasAll`, `isSuperAdmin` |
| `apps/web/src/features/auth/require-permission.ts` | `requirePermission(store, keys, { redirectTo })` for `beforeLoad` |
| `apps/web/src/components/auth/can.tsx` | `<Can perm anyOf allOf fallback>` |
| `apps/web/src/components/layout/sidebar.config.ts` | `SIDEBAR_GROUPS` with `perm` / `allOf`, `filterSidebarGroups` |
| `apps/web/src/shared/permissions.ts` | `PERMISSIONS`, `PermissionKey`, `WILDCARD_PERMISSION`, `SUPER_ADMIN_ROLES` |
| `apps/web/src/features/rbac/permission/permission-scopes.ts` | `SCOPE_DEFINITIONS`: the permission editor group of every catalog key |
| `apps/web/src/app/(application)/route.tsx` | Shell guard (`resolveShell`) |
| `apps/web/src/app/(auth)/login.tsx` | `validateSearch` (`next`, `notice`), redirect away when signed in |
| `apps/web/src/app/api/files/` | One server route per file action (avatar, signature) |

`ApiClientError` and the service rules belong to `frontend-api-client`. Test helpers belong to
`frontend-testing`.

## Checklist A — use a new permission key

1. The contract owner adds the key to `packages/contract/permissions.yaml` and runs
   `bun run --cwd packages/contract generate` (`backend-auth`). Never invent a key outside the
   catalog: the Go API rejects unregistered keys and `PermissionKey` does not compile them.
2. Seed or rely on the bypass: system positions need no new seed. Non-system roles that need
   the key get it through the position permission endpoint of the contract.
3. Use the key as `PERMISSIONS.<module>.<camelKey>` in the route guard, `<Can>`, and the
   sidebar item.
4. Classify the key in `SCOPE_DEFINITIONS` of
   `apps/web/src/features/rbac/permission/permission-scopes.ts` (the permission editor groups keys by
   these scopes). Add a scope entry with `prefixes` (or `exact`) when no existing prefix covers
   the key. Some modules have a catch-all prefix (`user:`, `activity_log:`, `system:`);
   `master:` has none, so every new `master:<feature>:` key needs its own entry (as `master:user:`). Without it the key falls to `unknown`.
   Then the test "covers the static registry without falling back to unknown" fails.
   It lives in `apps/web/src/test/rbac/permission-scopes.test.ts` and runs in `bun run --cwd apps/web test:logic`. `permission-scopes.ts` belongs
   to the `fe` track (`feature-plan` → Ownership).

## Checklist B — gate a screen (all three, or the feature works only for superadmin)

- [ ] Route entry: `beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.<module>.<read>)`.
      Without it the page shell renders before the API answers 403.
      Exception, authenticated-only (the frontend side of backend S01): a self-service screen
      under `(application)/me/` has only the shell guard and no `requirePermission`. It calls only
      `/api/app/me/*`, which scopes each call to the token's account.
- [ ] Write controls (create, edit, delete, row actions, bulk bar) inside
      `<Can perm={PERMISSIONS.<module>.<write>}>`. A read-only user must not see a button that
      always fails with 403.
- [ ] Sidebar entry in `sidebar.config.ts` with `perm:` (one key, or an array = any-of; `allOf`
      for every-of). A branch with no visible leaf is pruned automatically.
- [ ] The matching Go route has `RequirePerm` with the same key (S01 exceptions aside), on every route including
      preview, status, and export sub-routes (`backend-auth`). Before the `be` track merges,
      compare with the key in the contract, `docs/modules/<module>/api.md`, or the plan; verify the route after
      the merge.
- [ ] The route uses keys from `PERMISSIONS` only; a key outside the catalog hides the screen
      from every real user.
- [ ] Each new key has a scope in `apps/web/src/features/rbac/permission/permission-scopes.ts`
      (Checklist A step 4); `apps/web/src/test/rbac/permission-scopes.test.ts` passes.
- [ ] Reference: `apps/web/src/features/user/user-access.ts` (guard of `apps/web/src/app/(application)/user/index.tsx`)
      and `apps/web/src/features/user/components/index.tsx` (`<Can>`).

## Checklist C — tests (FQ04)

- [ ] `requirePermission`: no user loaded → no throw (bootstrap race); user with the key →
      pass; user with one of an array → pass; user without the key → throws a redirect.
- [ ] `requirePermission`: `is_system`, wildcard `*`, and a `SUPER_ADMIN_ROLES` role pass.
- [ ] Sidebar: `filterSidebarGroups` with a predicate that denies the key hides the entry.
- [ ] `<Can>` / `usePermissions`: renders children with the key, `fallback` without it.
- [ ] A screen under `(application)/me/` (authenticated-only) has no `requirePermission` test.
- [ ] Permission-hidden UI with risk: a component test renders the screen with a user without
      the write key and checks that the button is absent (FQ02).
- [ ] Session plumbing changes: a test for each rule in `session.server.ts`, `session-call.server.ts`,
      and `session-guard.server.ts` (no cookie → 401 before any API call; busy lock → 503 and the cookie stays;
      a dead token ends the session; `private, no-store` on every answer).
- [ ] The Go 403 tests use a token with the key removed **and** `is_system: false`. A system
      claim bypasses `RequirePerm` and proves nothing (`backend-testing`).

Patterns: `references/tests.md`. Browser runs need the user's yes first (FQ06).

## Login and logout

- **Login** uses `useFormAuth().login` (`RequestLoginSchema` from `@hris/shared/auth/auth.schema`,
  react-hook-form). The server function returns the user and sets the cookie. On success: set
  `currentUserAtom`, remove `["auth.me"]` (never invalidate it, L600), remove the personal
  caches (`["me"]`, `["me.address"]`), `await router.invalidate()`, then navigate to a safe `next`.
- **Safe redirect (FS04).** Accept `next` only when it starts with `/`, does not start with
  `//`, and does not start with `/login`. Else go to `/`.
- **Logout** uses `useActionAuth().logout`, which calls `logoutFn` (POST). `onSettled` clears the user, removes the
  `auth.me` and personal caches, and navigates to `/login`. Never a GET link.
- **Other tabs.** The cookie is shared. A login or logout in one tab posts a message
  (`auth.cross-tab.ts`) and the other tabs end their session. A message holds no token and no personal data.
- **Identity switch** (act-as start or end, mid-session; not login). The BFF rotates the session ID. Before the tab
  uses the new identity, remove the queries the new identity cannot call. A render-time gate is too late (L186).
- **Rate limit.** A 429 on login shows the API message as a form-level alert; it is not a
  wrong-password message.
- **Permission changes** reach the user only after the next `/me` read or a new login. There is no real-time
  revocation. `RequireActive` catches suspended accounts.

## Common mistakes

| Mistake | Consequence | Fix |
|---|---|---|
| Plan wires the Go `RequirePerm` but no UI layer | Read-only users see pages and buttons that fail with 403 | Checklist B, all three items |
| Nav gated on a key not in the catalog | Users with real keys lose the whole nav group | `PERMISSIONS.*` only |
| 403 fixture with `is_system: true` | The test passes after the bypass and proves nothing | `is_system: false` in 403 fixtures |
| Route guard treated as security | The guard is best effort (bootstrap race, a cached shell answer) | The Go 403 and `requireSessionMiddleware` are the boundary |
| Bypass logic written inline | Guard, `<Can>`, and sidebar disagree | Read `isSuperAdminAtom` / `usePermissions` |
| A token or session ID in browser storage or a `VITE_` variable | Any XSS reads it | The cookie is `HttpOnly`; the tab holds no token |
| A server function without `requireSessionMiddleware` | The call runs with no session check | List the middleware (BR4) |

## Known gaps (accepted; do not fix silently)

- `RequireActive` reads the database on every request. Caching was deferred; it needs
  invalidation in every status-change path. Raise it as its own feature.
- Permission edits propagate only on the next `/me` read or a new login.

## References

| File | Read when |
|---|---|
| `references/files.md` | Changing the session, the shell guard, `requirePermission`, `<Can>`, sidebar gating, file routes, or the login flow |
| `references/tests.md` | Writing permission or auth tests |
