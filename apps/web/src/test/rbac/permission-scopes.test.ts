import { describe, expect, test } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { getAllPermissions } from "@/shared/permissions";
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

    test("Settings keys have their own scopes, apart from organization management (BR16, ADR 0035)", () => {
        for (const key of ["settings:read", "settings:manage", "settings:approve"]) {
            expect(classifyPermission(permission(key))).toMatchObject({ id: "settings", label: "Pengaturan" });
        }
        expect(classifyPermission(permission("master-data:manage"))).toMatchObject({ id: "master-data", module: "masterData", label: "Data Master", breadcrumb: ["Data Master"] });
        expect(classifyPermission(permission("company:access:all"))).toMatchObject({ id: "company-access", module: "company" });
        expect(classifyPermission(permission("master:user:read")).id).toBe("master-user");
        expect(classifyPermission(permission("system:division:manage")).id).toBe("system-management");
    });

    test("the announcement keys share one scope (N4)", () => {
        for (const key of ["announcement:read", "announcement:manage", "announcement:publish"]) {
            expect(classifyPermission(permission(key))).toMatchObject({ id: "announcement", module: "announcement", label: "Pengumuman" });
        }
    });

    test("each of the eight calendar and privacy-notice keys has its own scope (T31)", () => {
        for (const key of ["calendar:read", "calendar:manage", "calendar:approve"]) {
            expect(classifyPermission(permission(key))).toMatchObject({ id: "calendar", module: "calendar", label: "Kalender" });
        }
        for (const key of [
            "privacy-notice:read", "privacy-notice:manage", "privacy-notice:review:security",
            "privacy-notice:review:legal", "privacy-notice:approve",
        ]) {
            expect(classifyPermission(permission(key))).toMatchObject({ id: "privacy-notice", module: "privacyNotice", label: "Pemberitahuan Privasi" });
        }
    });

    test("the five schedule keys share the Jadwal Kerja scope (BR26, AC49)", () => {
        for (const key of ["schedule:read", "schedule:manage", "schedule:roster:manage", "schedule:roster:approve", "schedule:roster:lock"]) {
            expect(classifyPermission(permission(key))).toMatchObject({ id: "schedule", module: "schedule", label: "Jadwal Kerja" });
        }
    });

    test("the time off keys each have the scope of their own module and no wider one (T14)", () => {
        const families: Record<string, { id: string; label: string; keys: string[] }> = {
            permohonan: { id: "permohonan", label: "Permohonan", keys: ["permohonan:read", "permohonan:approve", "permohonan:hr-step:approve", "permohonan:create:onbehalf"] },
            leave: { id: "leave", label: "Cuti", keys: ["leave:balance:read", "leave:balance:adjust"] },
            overtime: {
                id: "overtime", label: "Lembur",
                keys: ["overtime:read", "overtime:order:create", "overtime:order:approve", "overtime:hr-step:approve", "overtime:verify", "overtime:holiday-work:validate"],
            },
        };
        for (const family of Object.values(families)) {
            for (const key of family.keys) {
                expect(classifyPermission(permission(key)), key).toMatchObject({ id: family.id, label: family.label });
            }
        }
        // The Cuti scope must not take the leave type routes: they use `master-data:manage` (Data Master).
        expect(classifyPermission(permission("master-data:manage")).id).toBe("master-data");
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
        const results = searchPermissionScopes(getPermissionScopes([permission("settings:read"), permission("user:read")]), "pengaturan");
        expect(results.map((scope) => scope.id)).toEqual(["settings"]);
        expect(results[0]?.items).toHaveLength(1);
    });

    test("an empty search returns every scope", () => {
        const scopes = getPermissionScopes([permission("user:read"), permission("activity_log:read")]);
        expect(searchPermissionScopes(scopes, "  ")).toBe(scopes);
    });
});
