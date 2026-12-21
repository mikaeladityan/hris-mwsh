import { describe, expect, test } from "bun:test";
import { getAllPermissionKeys } from "./permissions.ts";
import { PERMISSION_LEVELS, PERMISSION_LEVEL_OVERRIDES, defaultPermissionLevel, permissionLevel } from "./permission-levels.ts";

// #111 BR1: every registry key has exactly one access level, as data.
describe("permission levels", () => {
    test("every registry key appears exactly once, and no unknown key appears", () => {
        const registry = getAllPermissionKeys();
        expect(Object.keys(PERMISSION_LEVELS).sort()).toEqual([...registry].sort());
    });

    test("each level equals the default by the last segment unless an override with a reason says otherwise", () => {
        for (const [key, level] of Object.entries(PERMISSION_LEVELS)) {
            const override = PERMISSION_LEVEL_OVERRIDES[key as keyof typeof PERMISSION_LEVEL_OVERRIDES];
            expect(level).toBe(override?.level ?? defaultPermissionLevel(key));
        }
        for (const [key, override] of Object.entries(PERMISSION_LEVEL_OVERRIDES)) {
            expect(override.reason.trim().length).toBeGreaterThan(10);
            expect(override.level).not.toBe(defaultPermissionLevel(key));
        }
    });

    test("the default maps read keys to view, daily writes to manage, and the rest to full", () => {
        expect(defaultPermissionLevel("user:read")).toBe("view");
        expect(defaultPermissionLevel("employee:document-read")).toBe("view");
        expect(defaultPermissionLevel("user:create")).toBe("manage");
        expect(defaultPermissionLevel("user:update")).toBe("manage");
        expect(defaultPermissionLevel("leave:request-write")).toBe("manage");
        expect(defaultPermissionLevel("user:delete")).toBe("full");
        expect(defaultPermissionLevel("system:role:manage")).toBe("full");
    });

    test("the HRIS keys have the expected levels", () => {
        expect(permissionLevel("master:user:read")).toBe("view");
        expect(permissionLevel("activity_log:read")).toBe("view");
        expect(permissionLevel("activity_log:clean")).toBe("full");
        expect(permissionLevel("system:account:assign")).toBe("full");
    });

    test("an unknown key falls to the default rule", () => {
        expect(permissionLevel("x:y:read")).toBe("view");
        expect(permissionLevel("x:y:approve")).toBe("full");
    });
});
