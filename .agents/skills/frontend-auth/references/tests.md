# Auth Tests — Patterns

Real examples: `src/test/auth/*.test.ts`, `src/test/layout/sidebar.permissions.test.ts`,
`src/test/user/user.route-guard.test.ts`. Tests live in `src/test/<area>/` and run in
`bun run test:logic` (`*.test.ts`, `use.*.test.tsx`) or `bun run test:ui` (other `*.test.tsx`).

## Shared helpers (owned by `frontend-testing`)

There is no shared fake-actor module. Each test builds a fresh jotai store and a typed user:

```ts
import { createStore } from "jotai";
import type { AuthUser } from "@/features/auth/auth.schema";

function makeUser(overrides: Partial<AuthUser> = {}): AuthUser {
    return {
        id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions: [],
        profile: { first_name: "Mika", last_name: null, photo: null },
        ...overrides,
    };
}
```

- A new `createStore()` per test. Never the app `jotaiStore` (state leaks between tests).
- `requirePermission` reads `isServer`. Files that test the client path start with
  `// @vitest-environment jsdom` (`require-permission.test.ts`). In the Node environment
  `isServer` is true and the guard returns early.

## `requirePermission` — route guard (FQ04)

```ts
// @vitest-environment jsdom
it("does nothing when no user is loaded yet (bootstrap race)", () => {
    expect(() => requirePermission(createStore(), PERMISSIONS.user.read)).not.toThrow();
});
it("passes with at least one of an array of permissions", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [PERMISSIONS.system.roleManage] }));
    expect(() => requirePermission(store, [PERMISSIONS.system.divisionManage, PERMISSIONS.system.roleManage])).not.toThrow();
});
it("redirects when the user lacks the required permission", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).toThrow();
});
it("bypasses the check for a wildcard-permission super-admin", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: ["*"] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
});
```

Add the `role: "developer"` and `is_system: true` bypass cases when you change the guard.

## Per-module RBAC test (one per gated screen)

A test in `src/test/<module>/` checks the sidebar and the route guard for the module key
(HRIS: `src/test/user/user.route-guard.test.ts`):

```ts
/** @vitest-environment jsdom */
it("sidebar hides Manajemen User without user.read", () => {
    const can = (perm: PermissionKey | PermissionKey[]) => {
        if (Array.isArray(perm)) return perm.some((p) => p !== PERMISSIONS.user.read);
        return perm !== PERMISSIONS.user.read;
    };
    const filtered = filterSidebarGroups(SIDEBAR_GROUPS, can);
    const hasUser = filtered.some((g) =>
        g.items.some((i) => i.url === "/user" || (i.items && i.items.some((sub) => sub.url === "/user"))),
    );
    expect(hasUser).toBe(false);
});

it("route beforeLoad requires user.read", () => {
    const store = createStore();
    store.set(currentUserAtom, { /* AuthUser with permissions: [] */ });
    expect(() => requirePermission(store, PERMISSIONS.user.read)).toThrow();
});
```

## Sidebar filtering

`sidebar.permissions.test.ts` builds the same predicate that `sidebar-nav.tsx` passes:

```ts
function canFrom(perms: string[], isSuperAdmin = false): PermPredicate {
    const set = new Set(perms);
    return (perm) => {
        if (isSuperAdmin) return true;
        const keys = Array.isArray(perm) ? perm : [perm];
        return keys.some((k) => set.has(k));
    };
}
const visible = titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.activityLog.read])));
expect(visible.has("Log Aktivitas")).toBe(true);
expect(visible.has("Manajemen User")).toBe(false);
```

A new gated item adds its title to the gated list of that test, so an ungated regression fails.

## Auth plumbing

- `auth.guard.test.ts` — `vi.spyOn(authService, "refresh")`:
  - rejects with `ApiClientError(429)` → `resolveAuthToken` rethrows 429;
  - rejects with `ApiClientError(401, "Invalid credentials")` → resolves `null`.
- `auth.refresh-lock.test.ts` — the Node environment is the server, so `dedupRefresh` calls
  `run` once per call (no shared promise across requests).
- `auth.store.test.ts` — `setSessionAtom`, `setTokensAtom`, `isSuperAdminAtom` (`is_system`
  true, plain staff false), `clearSessionAtom`. The `*` and `developer` bypasses are covered in
  `require-permission.test.ts`.
- `src/test/lib/api.test.ts` — `apiFetch` refresh-once on 401, no logout on a refresh 429,
  `onAccountInactive` only for 403 `Account is not active` (`frontend-api-client`).

## Permission-hidden UI — component test (FQ02)

Mock `usePermissions` at the module boundary and render the real component:

```tsx
vi.mock("@/features/auth/use.permissions", () => ({
    usePermissions: () => ({
        has: (permission: string) => permissionState.permissions.has(permission),
        hasAny: (permissions: string[]) => permissions.some((p) => permissionState.permissions.has(p)),
        hasAll: (permissions: string[]) => permissions.every((p) => permissionState.permissions.has(p)),
    }),
}));
```

Then assert that the write button is absent without the key and present with it
(`screen.queryByRole("button", { name: /tambah/i })`). `<Can>` reads the same hook.

## What not to test here

- The backend 401 / 403 behavior. It belongs to `backend-testing`. Its 403 fixtures use a
  token without the key **and** `is_system: false`.
- Route files themselves: they hold no logic. Test the guard function and the sidebar config.
- Login and logout visual flows: browser evidence only after the user says yes (FQ06).
