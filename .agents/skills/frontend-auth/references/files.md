# Auth Files — Source

Excerpts of the real files. Read the full file before you change it. Every file here is a
"Frontend wiring" or auth file with one writer per plan (flow §6.3).

## `apps/web/src/features/auth/auth.store.ts` — atoms

```ts
export const currentUserAtom = atom<AuthUser | null>(null);
// The browser holds no token (ADR 0033 §11): a signed-in tab is a tab with a user.
export const isAuthenticatedAtom = atom((get) => !!get(currentUserAtom));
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
// act-as atoms: actAsSessionAtom, actAsOwnUserAtom, actAsEndedAtom, actAsCanStartAtom, actAsGenerationAtom
// clearSessionAtom (logout, a dead session)
```

- `AuthUser` (`auth.schema.ts`) is the user of the generated `ResponseAuthMe` type. The login form schema
  (`RequestLoginSchema`) comes from `@hris/shared/auth/auth.schema`.
- `SUPER_ADMIN_ROLES` (`["developer"]`) is a fallback for sessions that lack `is_system`.
- While an act-as session is open, `currentUserAtom` holds the target and `actAsOwnUserAtom` holds the
  own user. `<Can>`, the sidebar, and the route guards then use the target permissions.

## `apps/web/src/lib/session.server.ts` — the session

- Cookie `__Host-hris_session` holds only a random 256-bit ID. Redis key
  `hris:bff:session:<sha256 of ID>` holds the access token, the refresh token, their expiry, and the act-as state.
  The key TTL equals the refresh expiry.
- `createSessionStore(redis)` gives `create`, `read`, `rotate`, `destroy`. `rotate` writes the new key and lets
  the old key live for a short grace time, so a request that was sent before the new cookie arrived still finds a session.
- `requireSession(store, id, refresh)` returns the session, or throws `SessionError` (401: no session or the
  refresh was rejected; 503: the refresh lock stayed busy). It refreshes when the access token has less than
  30 s left, under a `SET NX` lock.
- This file imports no framework. The cookie I/O is in `session-context.server.ts`.

## `apps/web/src/lib/session.middleware.ts` — `requireSessionMiddleware`

Runs first in every server function that needs a user. `guardSession` sets `Cache-Control: private, no-store`,
resolves the session, clears the cookie on 401, and keeps it on 503. The context holds `{ sessionId, session, clientIp }`.
The file is not named `*.server.*` on purpose: the client bundle reads the module that lists the middleware, and the
compiler removes the `.server()` body.

## `apps/web/src/features/auth/auth-session.server.ts` and `auth.functions.ts`

```ts
export const loginFn = createServerFn({ method: "POST" })
  .middleware([noStore]).validator(RequestLoginSchema)
  .handler(({ data }) => signIn(authSessionDeps(), data));
export const shellSessionFn = createServerFn({ method: "GET" })
  .middleware([noStore]).handler(() => loadShellSession(authSessionDeps()));
```

- `signIn` calls `/api/auth/login`, stores the tokens in Redis under a new ID, destroys the previous key, sets the
  cookie, and returns the user only.
- `signOut` ends the act-as session (best effort), calls `/api/auth/logout` with the refresh token, then always
  deletes the key and clears the cookie. A failed API logout logs a warning with the account ID and no token.
- `loadShellSession` answers `{ status: "user" | "anonymous" | "inactive" }`. No cookie means no API call.
- `shellSessionFn` and `loginFn` do not list `requireSessionMiddleware`: they read or create the session themselves.
  Every other server function lists it.

## `apps/web/src/features/auth/auth.handlers.ts` — session events in the tab

`registerAuthHandlers()` (called once in `getRouter`) tells `unwrapBff` what the tab does:
- `onSessionEnded`: clear the session atoms.
- `onAccountInactive`: clear the session, then `window.location.assign("/login?notice=inactive")`.
- `onActAsBlocked`: show `ACT_AS_BLOCKED_MESSAGE` through `errorAtom`.
- `onActAsEnded`: end the act-as state in the tab.

## `apps/web/src/app/(application)/route.tsx` — shell guard

```tsx
export const Route = createFileRoute("/(application)")({
    beforeLoad: async ({ context, location }): Promise<undefined> => {
        const outcome = await resolveShell(context.store, context.queryClient);
        if (outcome !== "ready") throw redirect(shellRedirect(outcome, location.href));
        return undefined;
    },
    headers: userDataHeaders, // private, no-store
    component: AppLayout,
});
```

`resolveShell` (`auth.shell.ts`) runs on the server for a page load and in the browser for a navigation. It reads
`authQueries.me(actAsTargetId)` with `staleTime: "static"`. A 401 is "no session" (`login`) or "inactive account"
(`inactive`). Another error is not a session answer: it is rethrown, so the route error page shows. Each request
gets a number when it starts, so a late answer cannot clear a newer sign-in. `ShellOutcome` is `ready`, `login`, or `inactive`.
A guard is UX only: each server function checks the session by itself.

## `apps/web/src/features/auth/require-permission.ts` — route guard

```ts
export function requirePermission(store: Store, keys: PermissionKey | PermissionKey[], options: RequirePermissionOptions = {}): void {
    const user = store.get(currentUserAtom);
    if (!user) return;                          // bootstrap race: the user is not loaded yet
    if (store.get(isSuperAdminAtom)) return;    // one bypass source
    const required = Array.isArray(keys) ? keys : [keys];
    if (required.some((k) => (user.permissions ?? []).includes(k))) return;
    throw redirect({ to: options.redirectTo ?? "/" });
}
```

The guard runs the same way on the server and in the browser. The shell renders on the server and the per-request
store holds the user, so a user without the key gets the redirect before the page HTML.
Use it in each gated route, after the shell guard:

```tsx
export const Route = createFileRoute("/(application)/activity-log/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.activityLog.read),
    // validateSearch, loaderDeps, loader, component — frontend-route
});
```

An array means any-of. A user without the key lands on `/`. That is a missing permission, not
a broken route.

## `apps/web/src/features/auth/use.permissions.ts` and `apps/web/src/components/auth/can.tsx`

`usePermissions()` reads `permissionsAtom` and `isSuperAdminAtom` and returns a memoized
`{ perms, isSuperAdmin, has, hasAny, hasAll }`. A super-admin passes every check.

```tsx
<Can perm={PERMISSIONS.user.create}>
    <Button size="sm" onClick={openCreate}>Tambah User</Button>
</Can>
<Can anyOf={[PERMISSIONS.user.create, PERMISSIONS.user.update]}>…</Can>
```

`<Can>` props: `perm` (one key), `anyOf`, `allOf`, `fallback` (default nothing). All given
constraints must pass. Use `usePermissions()` directly when a value, not a subtree, depends on
the permission (for example `canEdit` passed to a columns factory). Hide controls the user can
never use; do not render a disabled button for a missing permission.

## `apps/web/src/components/layout/sidebar.config.ts` — navigation gating

```ts
{ title: "Log Aktivitas", url: "/activity-log", icon: History, perm: PERMISSIONS.activityLog.read },
```

- `perm`: one key, or an array (any-of). `allOf`: every listed key, on top of `perm`.
- An item without `perm` always shows.
- `filterSidebarGroups(groups, can)` drops denied items, prunes empty branches and orphan
  labels, and drops empty groups. `sidebar-nav.tsx` passes `hasAny` from `usePermissions()`.
- `SYSTEM_ADMIN_PERMS` (the RBAC read keys) gates the settings entry.

## `apps/web/src/app/api/files/` — file routes (ADR 0033 §10)

A file never goes through a server function. One server route per file action (`avatar.ts`, `signature.ts`) calls
`handleFileUpload` (`apps/web/src/features/me/file-route.server.ts`):
1. Check CSRF with `isCsrfAllowed`.
2. Resolve the session (`SessionError` → 401).
3. Check the body limit, the file size limit, and the image type (JPEG, PNG, WebP).
4. Call the API with only the file, through `callAsSession`.

The browser side is `postFile` in `apps/web/src/features/me/file-upload.ts`. It sends the `FormData` to the route
of this app and unwraps the `BffResult`. A new file action adds a route, an entry in `FILE_RULES`, and a test.

## `apps/web/src/app/(auth)/login.tsx` and `login-form.tsx`

```ts
const LoginSearchSchema = z.object({
    next: z.string().optional(),
    notice: z.enum(["inactive", "rate_limited", "account_changed"]).optional(),
});
```

- The route renders on the server and sends `userDataHeaders`. `beforeLoad` returns early for `notice=inactive`:
  no session read and no redirect.
- It also returns early for `notice=account_changed` or `hasAccountChanged(context.store)`: no redirect,
  so this tab does not become another tab's account.
- Otherwise `resolveShell` runs: `ready` redirects to `/`, an `ApiClientError` keeps the form.
- `LoginForm` submit: `login.mutateAsync(data)` → safe `next` check → `await router.invalidate()`
  → `navigate({ to: safeNext })`. Errors: `handleApiFormError(error, form.setError)`; a non-400
  error shows as a form-level `Alert`.

```ts
const isSafeNext = !!next && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login");
const safeNext = isSafeNext ? next : "/";
```

## `apps/web/src/features/auth/use.auth.ts` — hooks

- `useAuth()` — READ `/me` (`authQueries.me(actAsTargetId)`: key `["auth.me", actAsTargetId]`,
  `staleTime` 60 s, `retry: false`). No token is involved.
- `useFormAuth()` — WRITE `login`: set `currentUserAtom`, invalidate `["auth.me"]`, remove `["me"]`
  and `["me.address"]`.
- `useActionAuth()` — ACTION `logout` (`onSettled`: clear the session, remove `auth.me` and personal caches, navigate `/login`).
- `useAuthQuery()` — wrapper: `user`, `isAuthenticated`, `isLoading`, `isError`, `error`.
