import { describe, expect, test } from "vitest";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";
import { getAllPermissions } from "@hris/shared/rbac/permissions";
import { classifyPermission, getPermissionScopes, searchPermissionScopes } from "@/features/rbac/permission/permission-scopes";

const permission = (key: string): ResponsePermissionItemDTO => ({ key, description: key, module: key.split(":")[0] ?? "unknown" });

describe("permission scope hierarchy", () => {
    test("classifies each HRIS key family in its own scope", () => {
        expect(classifyPermission(permission("master:user:read")).id).toBe("master-user");
        expect(classifyPermission(permission("activity_log:read")).id).toBe("activity-log");
        expect(classifyPermission(permission("activity_log:clean")).id).toBe("activity-log");
        expect(classifyPermission(permission("user:create")).id).toBe("user");
        expect(classifyPermission(permission("system:role:manage")).id).toBe("system-management");
        expect(classifyPermission(permission("system:account:assign")).id).toBe("system-management");
    });

    test("system settings has its own scope, apart from organization management (BR16)", () => {
        expect(classifyPermission(permission("system:settings:manage"))).toMatchObject({ id: "system-settings", label: "System — Pengaturan" });
        expect(classifyPermission(permission("system:division:manage")).id).toBe("system-management");
    });

    test("an unknown key falls back to the Lainnya scope", () => {
        expect(classifyPermission(permission("payroll:read"))).toMatchObject({ id: "unknown", label: "Lainnya", module: "payroll" });
    });

    test("covers the static registry without falling back to unknown", () => {
        const registry = getAllPermissions();
        const scopes = getPermissionScopes(registry);
        expect(scopes.flatMap((scope) => scope.items)).toHaveLength(registry.length);
        expect(scopes.some((scope) => scope.id === "unknown")).toBe(false);
    });

    test("groups items of one scope together in catalog order", () => {
        const scopes = getPermissionScopes([permission("user:read"), permission("activity_log:read"), permission("user:update")]);
        expect(scopes.map((scope) => scope.id)).toEqual(["user", "activity-log"]);
        expect(scopes[0]?.items.map((item) => item.key)).toEqual(["user:read", "user:update"]);
    });

    test("search retains exact breadcrumbs for matching results", () => {
        const results = searchPermissionScopes(getPermissionScopes([permission("activity_log:clean"), permission("user:read")]), "clean");
        expect(results[0]?.breadcrumb).toEqual(["Activity Log", "Management"]);
        expect(results[0]?.items.map((item) => item.key)).toEqual(["activity_log:clean"]);
    });

    test("search by scope label keeps every item of that scope", () => {
        const results = searchPermissionScopes(getPermissionScopes([permission("system:settings:manage"), permission("user:read")]), "pengaturan");
        expect(results.map((scope) => scope.id)).toEqual(["system-settings"]);
        expect(results[0]?.items).toHaveLength(1);
    });

    test("an empty search returns every scope", () => {
        const scopes = getPermissionScopes([permission("user:read"), permission("activity_log:read")]);
        expect(searchPermissionScopes(scopes, "  ")).toBe(scopes);
    });
});
