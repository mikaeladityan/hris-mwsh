// @vitest-environment jsdom
// T33: the route shells of hr-core (ADR 0037: backoffice shell only). Guards are UX only (FS01).
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { SIDEBAR_GROUPS, filterSidebarGroups, type PermPredicate, type SidebarItemConfig } from "@/components/layout/sidebar.config";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { classifyPermission } from "@/features/rbac/permission/permission-scopes";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { Route as EmployeeListRoute } from "@/app/(application)/employee/index";
import { Route as EmployeeNewRoute } from "@/app/(application)/employee/new";
import { Route as EmployeeDetailRoute } from "@/app/(application)/employee/$id/index";
import { Route as AssignmentNewRoute } from "@/app/(application)/employee/$id/assignments/new";
import { Route as ExpiringRoute } from "@/app/(application)/organization/contracts/expiring";
import { Route as ChangePasswordRoute } from "@/app/(employee)/me/change-password";
import { Route as ContractTypesRoute } from "@/app/(application)/master-data/contract-types";

type Guarded = { options: { beforeLoad?: (context: never) => unknown } };

function makeUser(permissions: string[]): AuthUser {
    return {
        id: "u1",
        email: "hr@example.com",
        status: "ACTIVE",
        role: "staff",
        is_system: false,
        permissions,
        profile: { first_name: "Mika", last_name: null, photo: null },
    };
}

/** Runs the real `beforeLoad` of a route with a store that holds `permissions` (is_system false). */
function runGuard(route: Guarded, permissions: string[] | null): unknown {
    const store = createStore();
    if (permissions) store.set(currentUserAtom, makeUser(permissions));
    const beforeLoad = route.options.beforeLoad as unknown as (context: { context: { store: typeof store }; params: Record<string, string> }) => unknown;
    return beforeLoad({ context: { store }, params: { id: "e1" } });
}

function redirects(route: Guarded, permissions: string[] | null): boolean {
    try {
        runGuard(route, permissions);
        return false;
    } catch (error) {
        return isRedirect(error);
    }
}

const GUARDED: ReadonlyArray<readonly [string, Guarded, PermissionKey]> = [
    ["/employee", EmployeeListRoute, PERMISSIONS.employee.read],
    ["/employee/new", EmployeeNewRoute, PERMISSIONS.employee.manage],
    ["/employee/$id", EmployeeDetailRoute, PERMISSIONS.employee.read],
    ["/employee/$id/assignments/new", AssignmentNewRoute, PERMISSIONS.employee.manage],
    ["/organization/contracts/expiring", ExpiringRoute, PERMISSIONS.employee.read],
    ["/master-data/contract-types", ContractTypesRoute, PERMISSIONS.masterData.manage],
];

describe("hr-core route guards (E-AC24, E-AC35, O-AC22; UX only, the API RequirePerm decides)", () => {
    it.each(GUARDED)("%s redirects an account without its key and passes one with it", (_path, route, key) => {
        expect(redirects(route, [])).toBe(true);
        expect(redirects(route, ["settings:read"])).toBe(true);
        expect(redirects(route, [key])).toBe(false);
    });

    it.each(GUARDED)("%s skips the guard before /me has loaded (bootstrap race)", (_path, route) => {
        expect(redirects(route, null)).toBe(false);
    });

    it("employee:read alone does not open the create or assignment pages (E-AC35)", () => {
        expect(redirects(EmployeeNewRoute, [PERMISSIONS.employee.read])).toBe(true);
        expect(redirects(AssignmentNewRoute, [PERMISSIONS.employee.read])).toBe(true);
    });

    it("employee:manage alone opens the create page (the key depends on employee:read in the catalog)", () => {
        expect(redirects(EmployeeNewRoute, [PERMISSIONS.employee.manage])).toBe(false);
    });

    it("/me/change-password is authenticated-only: an account with no key and an employee_id passes (BR23, BR30)", () => {
        const store = createStore();
        store.set(currentUserAtom, { ...makeUser([]), employee_id: "0198f0c2-7a1e-7c3b-9d1e-2f6a8b4c5d70" });
        const beforeLoad = ChangePasswordRoute.options.beforeLoad as unknown as (args: { context: { store: typeof store } }) => unknown;
        expect(() => beforeLoad({ context: { store } })).not.toThrow();
    });
});

/** Runs the real `validateSearch` of a route. */
const search = (route: { options: object }, input: Record<string, unknown>): Record<string, unknown> => {
    const validate = (route.options as { validateSearch?: unknown }).validateSearch;
    if (typeof validate !== "function") throw new Error("route has no validateSearch");
    return validate(input) as Record<string, unknown>;
};

describe("validateSearch uses the shared URL schema and never throws (FD04)", () => {
    it("/employee keeps valid filters from the URL (E-AC34)", () => {
        const parsed = search(EmployeeListRoute, { status: "ACTIVE", page: "2", search: "budi" });
        expect(parsed).toMatchObject({ status: "ACTIVE", page: 2, search: "budi" });
    });

    it("/employee falls back to the default for a bad value", () => {
        const parsed = search(EmployeeListRoute, { status: "FIRED", take: "9999" });
        expect(parsed.status).toBeUndefined();
        expect(parsed.take).toBe(25);
    });

    it("/employee/$id keeps a known tab and a real as_of date, and drops the rest (O-AC44)", () => {
        expect(search(EmployeeDetailRoute, { tab: "riwayat", as_of: "2026-12-22" })).toMatchObject({ tab: "riwayat", as_of: "2026-12-22" });
        const parsed = search(EmployeeDetailRoute, { tab: "gaji", as_of: "besok" });
        expect(parsed.tab).toBeUndefined();
        expect(parsed.as_of).toBeUndefined();
    });

    it("/organization/contracts/expiring keeps within_days and drops a value outside 1 to 365 (O-AC32)", () => {
        expect(search(ExpiringRoute, { within_days: "45", page: "2" })).toMatchObject({ within_days: 45, page: 2 });
        expect(search(ExpiringRoute, { within_days: "999" }).within_days).toBeUndefined();
    });
});

function labelsOf(items: SidebarItemConfig[]): string[] {
    return items.flatMap((item) => [...(item.title ? [item.title] : []), ...labelsOf(item.items ?? [])]);
}

const canFrom = (keys: string[]): PermPredicate => (perm) => (Array.isArray(perm) ? perm : [perm]).some((key) => keys.includes(key));

describe("sidebar group Karyawan (employee/ui.md Screen flow)", () => {
    it("shows Daftar Karyawan and Kontrak Segera Habis with employee:read", () => {
        const group = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.read])).find((g) => g.label === "Karyawan");
        expect(group?.items.map((item) => [item.title, item.url])).toEqual([
            ["Daftar Karyawan", "/employee"],
            ["Kontrak Segera Habis", "/organization/contracts/expiring"],
        ]);
    });

    it("keeps the employee items exact when the account also holds announcement:read; Pengumuman follows them (T27)", () => {
        const group = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.read, PERMISSIONS.announcement.read])).find(
            (g) => g.label === "Karyawan",
        );
        expect(group?.items.map((item) => item.title)).toEqual(["Daftar Karyawan", "Kontrak Segera Habis", "Pengumuman"]);
    });

    it("hides the whole group without employee:read", () => {
        const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.manage, PERMISSIONS.masterData.manage]));
        expect(groups.some((g) => g.label === "Karyawan")).toBe(false);
        expect(labelsOf(groups.flatMap((g) => g.items))).not.toContain("Daftar Karyawan");
    });
});

describe("each new key has a permission scope (N4)", () => {
    const item = (key: string): ResponsePermissionItemDTO => ({ key, description: key, module: key.split(":")[0] ?? "unknown" });

    it.each([PERMISSIONS.employee.read, PERMISSIONS.employee.manage, PERMISSIONS.employee.statusChange])("%s is not unknown", (key) => {
        expect(classifyPermission(item(key))).toMatchObject({ id: "employee", module: "employee" });
    });
});

const sources = import.meta.glob<string>("/src/app/**/*.tsx", { query: "?raw", import: "default", eager: true });

describe("shells link to each other and stay thin (FA01)", () => {
    // `employee/index.tsx` (T38), `employee/new.tsx` (T39), `employee/$id/index.tsx` (T40), and
    // `me/change-password/index.tsx` (T37) hold their real components now: their links are tested in the component tests.
    // `employee/$id/assignments/new.tsx` (T42) too: the link to the Penempatan tab is tested in `assignment.test.tsx`.
    // `organization/contracts/expiring.tsx` (T44) and `contract-types.tsx` (T45) too: the links are tested in `expiring.test.tsx` and
    // `contract-type.test.tsx`. The thin check below still covers them.
    it("no route file calls a service or a server function (FD07)", () => {
        for (const file of Object.keys(sources).filter((f) => /\/employee\/|contracts|change-password|contract-types/.test(f))) {
            expect(sources[file]).not.toMatch(/\.service"|\.functions"|process\.env/);
        }
    });
});
