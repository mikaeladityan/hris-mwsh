import { describe, test, expect } from "bun:test";
import { PERMISSIONS, getAllPermissions, isValidPermissionKey, getAllPermissionKeys } from "./permissions.ts";
import { permissionPrerequisites } from "./permission-dependencies.ts";
import { permissionLevel } from "./permission-levels.ts";

// The HRIS registry: the RBAC, user management, and activity log keys only.
const EXPECTED_KEYS: string[] = [
  "system:settings:manage",
  "system:division:manage",
  "system:position:manage",
  "system:role:manage",
  "system:account:assign",
  "master:user:read",
  "activity_log:read",
  "activity_log:clean",
  "user:read",
  "user:create",
  "user:update",
  "user:delete",
];

test("registers system settings management as an assignable permission", () => {
  expect(PERMISSIONS.system.settingsManage).toBe("system:settings:manage");
  expect(isValidPermissionKey("system:settings:manage")).toBe(true);
  expect(getAllPermissionKeys()).toContain("system:settings:manage");
  expect(getAllPermissions()).toContainEqual(expect.objectContaining({
    key: "system:settings:manage", module: "system",
  }));
  expect(permissionPrerequisites(PERMISSIONS.system.settingsManage)).toEqual([]);
  expect(permissionLevel(PERMISSIONS.system.settingsManage)).toBe("full");
});

test("the registry holds exactly the HRIS keys", () => {
  expect([...getAllPermissionKeys()].map(String).sort()).toEqual([...EXPECTED_KEYS].sort());
});

test("getAllPermissions returns every catalog entry with key/description/module", () => {
  const all = getAllPermissions();
  expect(all.length).toBeGreaterThan(0);
  expect(new Set(all.map((permission) => permission.key)).size).toBe(all.length);
  expect(all).toContainEqual({ key: "user:read", description: "Lihat daftar & detail user", module: "user" });
  for (const permission of all) expect(permission.description.trim().length).toBeGreaterThan(0);
});

test("PERMISSIONS exposes flat string leaves matching the catalog keys", () => {
  expect(PERMISSIONS.system.divisionManage).toBe("system:division:manage");
  expect(PERMISSIONS.system.positionManage).toBe("system:position:manage");
  expect(PERMISSIONS.system.accountAssign).toBe("system:account:assign");
  expect(PERMISSIONS.master.userRead).toBe("master:user:read");
  expect(PERMISSIONS.activityLog.read).toBe("activity_log:read");
  expect(PERMISSIONS.activityLog.clean).toBe("activity_log:clean");
  expect(PERMISSIONS.user.read).toBe("user:read");
  expect(PERMISSIONS.user.create).toBe("user:create");
  expect(PERMISSIONS.user.update).toBe("user:update");
  expect(PERMISSIONS.user.delete).toBe("user:delete");
});

test("isValidPermissionKey accepts real keys and rejects unknown ones", () => {
  expect(isValidPermissionKey("user:read")).toBe(true);
  expect(isValidPermissionKey("activity_log:clean")).toBe(true);
  expect(isValidPermissionKey("not:a:real:key")).toBe(false);
});

test("getAllPermissionKeys returns every catalog key with no duplicates", () => {
  const keys = getAllPermissionKeys();
  const catalogKeys = getAllPermissions().map((permission) => permission.key);
  expect(keys.length).toBeGreaterThan(0);
  expect(new Set(keys).size).toBe(keys.length);
  expect(keys.length).toBe(catalogKeys.length);
  expect(keys.every((key) => catalogKeys.includes(key))).toBe(true);
});

test("system role management key is registered", () => {
  expect(PERMISSIONS.system.roleManage).toBe("system:role:manage");
  expect(isValidPermissionKey("system:role:manage")).toBe(true);
});

describe("removed ERP keys", () => {
  test("no transaction, integration, or SSO key is valid", () => {
    for (const key of [
      "warehouse:read",
      "purchase:po:local:read",
      "forecast:read",
      "qc:incoming:read",
      "item:fg:read",
      "system:integration:read",
      "master:unit:read",
      "sso:drp:access",
    ]) {
      expect(isValidPermissionKey(key)).toBe(false);
    }
  });
});
