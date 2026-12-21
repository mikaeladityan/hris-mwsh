import { describe, expect, test } from "bun:test";
import { getAllPermissionKeys, isValidPermissionKey, PERMISSIONS } from "./permissions.ts";
import { PERMISSION_PREREQUISITES, isPrerequisiteMet, missingPrerequisites, permissionDependents, permissionPrerequisites } from "./permission-dependencies.ts";

// #111 BR3: one explicit map of the keys each key needs.
describe("permission dependencies", () => {
    test("covers every registry key and names only registry keys", () => {
        expect(Object.keys(PERMISSION_PREREQUISITES).sort()).toEqual([...getAllPermissionKeys()].sort());
        for (const needs of Object.values(PERMISSION_PREREQUISITES)) {
            for (const key of needs) expect(isValidPermissionKey(key)).toBe(true);
        }
    });

    test("has no cycle and no self dependency", () => {
        const state = new Map<string, "visiting" | "done">();
        const visit = (key: string): void => {
            if (state.get(key) === "done") return;
            expect(state.get(key)).not.toBe("visiting");
            state.set(key, "visiting");
            for (const next of permissionPrerequisites(key)) {
                expect(next).not.toBe(key);
                visit(next);
            }
            state.set(key, "done");
        };
        for (const key of getAllPermissionKeys()) visit(key);
    });

    test("a non-read key needs the read key of its own scope", () => {
        expect(permissionPrerequisites(PERMISSIONS.user.create)).toEqual([PERMISSIONS.user.read]);
        expect(permissionPrerequisites(PERMISSIONS.user.update)).toEqual([PERMISSIONS.user.read]);
        expect(permissionPrerequisites(PERMISSIONS.user.delete)).toEqual([PERMISSIONS.user.read]);
        expect(permissionPrerequisites(PERMISSIONS.activityLog.clean)).toEqual([PERMISSIONS.activityLog.read]);
        expect(permissionPrerequisites(PERMISSIONS.user.read)).toEqual([]);
    });

    test("a scope without a view key adds no read prerequisite", () => {
        expect(permissionPrerequisites(PERMISSIONS.system.roleManage)).toEqual([]);
        expect(permissionPrerequisites(PERMISSIONS.system.divisionManage)).toEqual([]);
        expect(permissionPrerequisites(PERMISSIONS.system.accountAssign)).toEqual([]);
    });

    test("dependents are the reverse of prerequisites", () => {
        expect(permissionDependents(PERMISSIONS.user.read).sort()).toEqual(
            [PERMISSIONS.user.create, PERMISSIONS.user.delete, PERMISSIONS.user.update].sort(),
        );
        expect(permissionDependents(PERMISSIONS.user.delete)).toEqual([]);
    });

    test("an unknown key has no prerequisites", () => {
        expect(permissionPrerequisites("not:a:key")).toEqual([]);
    });
});

describe("prerequisite resolver", () => {
    test("a held key meets its own prerequisite only", () => {
        expect(isPrerequisiteMet(PERMISSIONS.user.read, [PERMISSIONS.user.read])).toBe(true);
        expect(isPrerequisiteMet(PERMISSIONS.user.read, [PERMISSIONS.user.update])).toBe(false);
        expect(isPrerequisiteMet(PERMISSIONS.user.read, [])).toBe(false);
    });

    test("missingPrerequisites lists the unmet direct prerequisites of a key", () => {
        expect(missingPrerequisites(PERMISSIONS.user.update, [])).toEqual([PERMISSIONS.user.read]);
        expect(missingPrerequisites(PERMISSIONS.user.update, [PERMISSIONS.user.read])).toEqual([]);
        expect(missingPrerequisites(PERMISSIONS.system.roleManage, [])).toEqual([]);
    });

    test("missingPrerequisites uses the prerequisites of the caller when given", () => {
        expect(missingPrerequisites("x:write", [], () => ["x:read"])).toEqual(["x:read"]);
        expect(missingPrerequisites("x:write", ["x:read"], () => ["x:read"])).toEqual([]);
    });
});
