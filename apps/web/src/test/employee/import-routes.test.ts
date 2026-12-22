// @vitest-environment jsdom
// T24: the three route shells of the employee import. Guards are UX only (FS01); the API RequirePerm decides.
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { classifyPermission } from "@/features/rbac/permission/permission-scopes";
import { PERMISSIONS } from "@/shared/permissions";
import { Route as ImportWizardRoute } from "@/app/(application)/employee/import/index";
import { Route as ImportBatchListRoute } from "@/app/(application)/employee/import/batches/index";
import { Route as ImportBatchDetailRoute } from "@/app/(application)/employee/import/batches/$id";

type Guarded = { options: { beforeLoad?: (context: never) => unknown } };

const BATCH_ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";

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

/** Runs the real `beforeLoad` with a store that holds `permissions` (is_system false). */
function redirects(route: Guarded, permissions: string[] | null): boolean {
    const store = createStore();
    if (permissions) store.set(currentUserAtom, makeUser(permissions));
    const beforeLoad = route.options.beforeLoad as unknown as (context: { context: { store: typeof store }; params: Record<string, string> }) => unknown;
    try {
        beforeLoad({ context: { store }, params: { id: BATCH_ID } });
        return false;
    } catch (error) {
        return isRedirect(error);
    }
}

describe("AC52 the import wizard needs employee:import", () => {
    it("redirects an account without the key, also one that holds only the approver key", () => {
        expect(redirects(ImportWizardRoute, [])).toBe(true);
        expect(redirects(ImportWizardRoute, [PERMISSIONS.employee.read])).toBe(true);
        expect(redirects(ImportWizardRoute, [PERMISSIONS.employee.importApprove])).toBe(true);
    });

    it("passes an account with employee:import", () => {
        expect(redirects(ImportWizardRoute, [PERMISSIONS.employee.import])).toBe(false);
    });

    it("skips the guard before /me has loaded (bootstrap race)", () => {
        expect(redirects(ImportWizardRoute, null)).toBe(false);
    });
});

describe("AC61 the batch routes open for either import key", () => {
    it.each([
        ["/employee/import/batches", ImportBatchListRoute],
        ["/employee/import/batches/$id", ImportBatchDetailRoute],
    ] as const)("%s passes the uploader key and the approver key, and redirects the rest", (_path, route) => {
        expect(redirects(route, [PERMISSIONS.employee.import])).toBe(false);
        expect(redirects(route, [PERMISSIONS.employee.importApprove])).toBe(false);
        expect(redirects(route, [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove])).toBe(false);
        expect(redirects(route, [])).toBe(true);
        expect(redirects(route, [PERMISSIONS.employee.read, PERMISSIONS.employee.manage])).toBe(true);
    });
});

/** Runs the real `validateSearch` of a route. */
const search = (route: { options: object }, input: Record<string, unknown>): Record<string, unknown> => {
    const validate = (route.options as { validateSearch?: unknown }).validateSearch;
    if (typeof validate !== "function") throw new Error("route has no validateSearch");
    return validate(input) as Record<string, unknown>;
};

describe("validateSearch uses the shared URL schemas and never throws (FD04)", () => {
    it("the wizard keeps a batch id and drops a value that is not an id", () => {
        expect(search(ImportWizardRoute, { batch: BATCH_ID })).toMatchObject({ batch: BATCH_ID });
        expect(search(ImportWizardRoute, { batch: "bukan-id" }).batch).toBeUndefined();
    });

    it("AC81 the batch list keeps status, uploader, page, take, and sort from the URL", () => {
        const parsed = search(ImportBatchListRoute, { status: "PUBLISHING", uploader: "me", page: "2", take: "50", sortBy: "total_rows", sortOrder: "asc" });
        expect(parsed).toMatchObject({ status: "PUBLISHING", uploader: "me", page: 2, take: 50, sortBy: "total_rows", sortOrder: "asc" });
    });

    it("the batch list falls back to the defaults for a bad value", () => {
        const parsed = search(ImportBatchListRoute, { status: "DELETED", uploader: "semua", take: "9999", sortBy: "reference" });
        expect(parsed.status).toBeUndefined();
        expect(parsed.uploader).toBeUndefined();
        expect(parsed.sortBy).toBeUndefined();
        expect(parsed.take).toBe(25);
    });

    it("AC71 the batch page keeps the status tab, page, and take", () => {
        expect(search(ImportBatchDetailRoute, { state: "warning", page: "3", take: "25" })).toMatchObject({ state: "warning", page: 3, take: 25 });
    });

    it("the batch page drops an unknown tab", () => {
        expect(search(ImportBatchDetailRoute, { state: "fixed", take: "0" })).toMatchObject({ take: 25 });
        expect(search(ImportBatchDetailRoute, { state: "fixed" }).state).toBeUndefined();
    });
});

describe("each new key has a permission scope (N4)", () => {
    const item = (key: string): ResponsePermissionItemDTO => ({ key, description: key, module: key.split(":")[0] ?? "unknown" });

    it.each([
        [PERMISSIONS.employee.import, "impor"],
        [PERMISSIONS.employee.importApprove, "menyetujui impor"],
        [PERMISSIONS.employee.sensitiveRead, "NIK dan alamat"],
    ])("%s is in the Karyawan scope and its text names %s", (key, words) => {
        const scope = classifyPermission(item(key));
        expect(scope).toMatchObject({ id: "employee", module: "employee" });
        expect(scope.description).toContain(words);
    });
});

const sources = import.meta.glob<string>("/src/app/**/employee/import/**/*.tsx", { query: "?raw", import: "default", eager: true });

describe("the import route files stay thin (FA01, FD07)", () => {
    it("finds the three route files", () => {
        expect(Object.keys(sources)).toHaveLength(3);
    });

    it("no route file calls a service, a server function, or process.env", () => {
        for (const file of Object.keys(sources)) {
            expect(sources[file]).not.toMatch(/\.service"|\.functions"|process\.env/);
        }
    });
});
