# Auth Files — Source

Excerpts of the real files. Read the full file before you change it. Every file here is a
"Frontend wiring" or auth file with one writer per plan (flow §6.3).

## `src/features/auth/auth.store.ts` — atoms

```ts
export const accessTokenAtom = atom<string | null>(null);
export const accessTokenExpiresAtAtom = atom<number | null>(null); // epoch ms
export const currentUserAtom = atom<AuthUser | null>(null);
export const isAuthenticatedAtom = atom((get) => !!get(accessTokenAtom));
export const permissionsAtom = atom((get) => get(currentUserAtom)?.permissions ?? []);

export const isSuperAdminAtom = atom((get) => {
    const user = get(currentUserAtom);
    if (!user) return false;
    return (
        user.is_system === true ||
        (user.permissions ?? []).includes(WILDCARD_PERMISSION) ||
        SUPER_ADMIN_ROLES.includes(user.role)
    );
});
// setSessionAtom (after login), setTokensAtom (after refresh), clearSessionAtom (logout, failed 401)
```

- `AuthUser` (`auth.schema.ts`) is a FE-only response type: `id`, `email`, `status`, `role`,
  optional `position` / `division`, `permissions: string[]`, optional `is_system`, `profile`.
  The request schemas (`RequestLoginSchema`, `RequestRefreshSchema`) come from
  `@hris/shared/auth/auth.schema`.
- `SUPER_ADMIN_ROLES` (`["developer"]`) is a fallback for sessions cached before the API sent
  `is_system`.

## `src/features/auth/auth.service.ts` — `/api/auth/*`

`authFetch` is a small fetch for the auth endpoints. It does not use `apiFetch`, because a
refresh must not trigger another refresh.

```ts
const authBase = () => `${backendOrigin()}/api/auth`;

export const login = (input: RequestLoginDTO): Promise<ResponseLoginDTO> =>
    authFetch<ResponseLoginDTO>("/login", { method: "POST", json: input });
/** Web: no args → the server reads the REFRESH-TOKEN cookie. Mobile: pass refreshToken. */
export const refresh = (input?: RequestRefreshDTO): Promise<ResponseRefreshDTO> =>
    authFetch<ResponseRefreshDTO>("/refresh", { method: "POST", json: input ?? {} });
export const logout = (input?: RequestRefreshDTO): Promise<ResponseLogoutDTO> =>
    authFetch<ResponseLogoutDTO>("/logout", { method: "POST", json: input ?? {} });
export const me = (accessToken: string): Promise<ResponseMeDTO> =>
    authFetch<ResponseMeDTO>("/me", { method: "GET", accessToken });
```

The API sets the cookie with `httpOnly: true`, `sameSite: "Strict"`, `path: "/api/auth"`, and
`secure` in production (`apps/api/src/modules/auth/auth.controller.ts`). The cookie name is
`REFRESH_COOKIE_NAME` (default `REFRESH-TOKEN`).

## `src/features/auth/auth.bridge.ts` — wire auth into `apiFetch`

`@/lib/api` never imports `features/`. The bridge injects the store instead. `getRouter()`
calls `registerAuthBridge()` once (idempotent).

Read the source, not an older excerpt. The bridge passes these callbacks:
- `getToken` reads `effectiveTokenAtom` (the act-as token during act-as).
- `refresh` calls `dedupRefresh(run, currentRefreshSession(store))`, bound to the session that asked.
  `assertRefreshForOwnAccount` refuses tokens of another account. A stale caller applies nothing.
- `onActAsEnded` and `onActAsBlocked` handle the act-as 401 and the blocked message.
- `onAuthFail` clears the session. `onAccountInactive` clears the session, then sends the tab to
  `/login?notice=inactive`.

## `src/features/auth/auth.guard.ts` — `resolveAuthToken`

Rule: use `resolveAuthToken` for the route session bootstrap. Details are in its source.
- Browser, on refresh: it checks the account (`assertRefreshForOwnAccount`), then stores the tokens.
- Server: it returns the refreshed access token and stores nothing.
- A 429 throws: a rate limit is not "no session". Other failures can return null.

Both the shell guard and the login route use it, so both behave the same.

## `src/features/auth/auth.refresh-lock.ts` — `dedupRefresh`

A per-tab in-flight promise. N concurrent 401s send one `/api/auth/refresh`. On the server it
runs each call on its own, because a shared promise would leak one user's tokens to another.

## `src/app/(application)/route.tsx` — shell guard

```tsx
export const Route = createFileRoute("/(application)")({
    ssr: false, // the REFRESH-TOKEN cookie (path /api/auth) does not reach page requests
    beforeLoad: async ({ context, location }) => {
        const decision = await decideShell(context.store, context.queryClient); // token + /me bootstrap
        const outcome = decision.settle(); // last check, in the same step as the redirect
        if (outcome === "rate_limited") throw redirect({ to: "/login", search: { notice: "rate_limited" } });
        if (outcome === "account_changed") throw redirect({ to: "/login", search: { notice: "account_changed" } });
        if (outcome === "inactive") throw redirect({ to: "/login", search: { notice: "inactive" } });
        if (outcome === "login") throw redirect({ to: "/login", search: { next: location.href } });
    },
    component: AppLayout,
});
```

`src/features/auth/auth.shell.ts` owns the bootstrap: `bootstrapShell` and `decideShell` resolve the
token, read `/me`, and set `currentUserAtom`. A `/me` answer applies only to the session that asked;
a newer login, sign-out, or act-as change wins. `isInactiveSessionError`: `/me` 401
`Invalid credentials` or API 403 `Account is not active`. `ShellOutcome` is `ready`, `login`,
`inactive`, `rate_limited`, or `account_changed`.

## `src/features/auth/require-permission.ts` — route guard

```ts
export function requirePermission(store: Store, keys: PermissionKey | PermissionKey[], options: RequirePermissionOptions = {}): void {
    if (isServer) return;                       // shell is ssr: false; the client re-runs the guard
    const user = store.get(currentUserAtom);
    if (!user) return;                          // bootstrap race: /me not loaded yet
    if (store.get(isSuperAdminAtom)) return;    // one bypass source
    const required = Array.isArray(keys) ? keys : [keys];
    if (required.some((k) => (user.permissions ?? []).includes(k))) return;
    throw redirect({ to: options.redirectTo ?? "/" });
}
```

Use it in each gated route, after the shell guard:

```tsx
export const Route = createFileRoute("/(application)/master/charge-category/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.master.chargeCategoryRead),
    // validateSearch, loaderDeps, loader, component — frontend-route
});
```

An array means any-of. A user without the key lands on `/`. That is a missing permission, not
a broken route.

## `src/features/auth/use.permissions.ts` and `src/components/auth/can.tsx`

`usePermissions()` reads `permissionsAtom` and `isSuperAdminAtom` and returns a memoized
`{ perms, isSuperAdmin, has, hasAny, hasAll }`. A super-admin passes every check.

```tsx
<Can perm={PERMISSIONS.master.chargeCategoryCreate}>
    <Button size="sm" onClick={openCreate}>Tambah Jenis Biaya</Button>
</Can>
<Can anyOf={[PERMISSIONS.master.chargeCategoryCreate, PERMISSIONS.master.chargeCategoryUpdate]}>…</Can>
```

`<Can>` props: `perm` (one key), `anyOf`, `allOf`, `fallback` (default nothing). All given
constraints must pass. Use `usePermissions()` directly when a value, not a subtree, depends on
the permission (for example `canEdit` passed to a columns factory). Hide controls the user can
never use; do not render a disabled button for a missing permission.

## `src/components/layout/sidebar.config.ts` — navigation gating

```ts
{ title: "Gudang", url: "/warehouse", icon: Warehouse, perm: PERMISSIONS.warehouse.read },
```

- `perm`: one key, or an array (any-of). `allOf`: every listed key, on top of `perm`.
- An item without `perm` always shows.
- `filterSidebarGroups(groups, can)` drops denied items, prunes empty branches and orphan
  labels, and drops empty groups. `sidebar-nav.tsx` passes `hasAny` from `usePermissions()`.
- `SYSTEM_ADMIN_PERMS` (the RBAC read keys) gates the settings entry.

## `src/app/(auth)/login.tsx` and `login-form.tsx`

```ts
const LoginSearchSchema = z.object({
    next: z.string().optional(),
    notice: z.enum(["inactive", "rate_limited", "account_changed"]).optional(),
});
```

- `ssr: false`. `beforeLoad` returns early for `notice=inactive`: no refresh and no redirect.
- It also returns early for `notice=account_changed` or `hasAccountChanged(context.store)`: no refresh
  and no redirect, so this tab does not become another tab's account.
- Otherwise a 429 keeps the user on the page, and a token redirects to `/`.
- `LoginForm` submit: `login.mutateAsync(data)` → safe `next` check → `await router.invalidate()`
  → `navigate({ to: safeNext })`. Errors: `handleApiFormError(error, form.setError)`; a non-400
  error shows as a form-level `Alert`.

```ts
const isSafeNext = !!next && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login");
const safeNext = isSafeNext ? next : "/";
```

## `src/features/auth/use.auth.ts` — hooks

- `useAuth()` — READ `/me` (`authQueries.me(token)`: key `["auth.me", token suffix]`,
  `enabled: !!token`, `staleTime` 60 s, `retry: false`).
- `useFormAuth()` — WRITE `login`: `setSessionAtom`, invalidate `["auth.me"]`, remove `["me"]`
  and `["me.address"]`.
- `useActionAuth()` — ACTION `refresh` (error → clear session + `/login`) and `logout`
  (`onSettled`: clear session, remove `auth.me` and personal caches, navigate `/login`).
- `useAuthQuery()` — wrapper: `user`, `isAuthenticated`, `isLoading`, `isError`, `error`.
