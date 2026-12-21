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
- Files that test a guard or a component start with `// @vitest-environment jsdom`
  (`require-permission.test.ts`). Server-only files (`session.server.ts` and its siblings) run in Node.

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

## Session plumbing (BFF)

Fakes: `apps/web/src/test/lib/session.fixtures.ts` (`createFakeRedis`) stands in for the ioredis calls.
Pass a fake API client (`{ call: vi.fn() }`) and fake cookie functions. Never start Redis for these tests.

- `src/test/lib/session.server.test.ts` — store `create`, `read`, `rotate` (grace time), `destroy`;
  `requireSession`: no cookie → 401; unknown ID → 401; refresh under the lock; a busy lock → 503.
- `src/test/lib/session-guard.server.test.ts` — `guardSession`: `private, no-store` is set before the
  resolve; 401 clears the cookie; 503 keeps it.
- `src/test/lib/session-call.server.test.ts` — `callAsSession`: a 401 ends the session; a 401 for an act-as
  token ends only the act-as state; a 403 `Account is not active` ends the session; `keepSessionOn401`.
- `src/test/auth/auth-session.server.test.ts` — `signIn` (rotation, no token in the result), `signOut`
  (the order of the steps, also when the API call fails), `loadShellSession` (no cookie → no API call).
- `src/test/auth/route-guard.server.test.ts` — the shell guard decisions.
- `src/test/auth/auth.store.test.ts` — `isSuperAdminAtom` (`is_system` true, plain staff false),
  `clearSessionAtom`. The `*` and `developer` bypasses are covered in `require-permission.test.ts`.
- `src/test/auth/use.auth.no-token.test.tsx` — the tab never holds a token.
- `src/test/lib/bff-result.test.ts` — `unwrapBff` calls the right global handler per status and code.
- `src/test/lib/csrf.test.ts`, `src/test/lib/csp.test.ts`, `src/test/lib/start.wiring.test.ts` — the
  request middleware (`frontend-security-review`).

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
