import { test, expect } from "bun:test";
import { isValidPermissionKey, getAllPermissions } from "../../lib/permissions.js";

test("activity_log permission keys are registered", () => {
  expect(isValidPermissionKey("activity_log:read")).toBe(true);
  expect(isValidPermissionKey("activity_log:clean")).toBe(true);
  const modules = getAllPermissions().map((p) => p.module);
  expect(modules).toContain("activityLog");
});
