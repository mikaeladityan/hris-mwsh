import { describe, expect, test } from "bun:test";
import { PERMISSION_KEY_MAX_LENGTH } from "../permissions.js";
import { ResponsePermissionItemSchema } from "./permission.schema.js";

// RBAC permission list: additive level and depends_on, optional group and retired.
const staticItem = { key: "user:read", description: "Lihat daftar & detail user", module: "user", level: "view", depends_on: [] };

describe("ResponsePermissionItemSchema", () => {
  test("a static key carries level and depends_on", () => {
    const parsed = ResponsePermissionItemSchema.parse({ ...staticItem, group: "User" });
    expect(parsed).toMatchObject({ level: "view", depends_on: [], group: "User" });
    expect(parsed.retired).toBeUndefined();
  });

  test("level is view, manage, or full when present", () => {
    for (const level of ["view", "manage", "full"]) expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, level }).success, level).toBe(true);
    for (const level of ["admin", "", null]) expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, level }).success, String(level)).toBe(false);
  });

  test("depends_on is a list of strings when present", () => {
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, depends_on: ["user:create"] }).success).toBe(true);
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, depends_on: [1] }).success).toBe(false);
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, depends_on: null }).success).toBe(false);
  });

  test("H06: an item of the old shape, without level and depends_on, still parses", () => {
    const { level: _level, depends_on: _deps, ...oldShape } = staticItem;
    expect(ResponsePermissionItemSchema.safeParse(oldShape).success).toBe(true);
  });

  test("an item may carry a retired flag", () => {
    expect(ResponsePermissionItemSchema.parse({ ...staticItem, retired: true })).toMatchObject({ retired: true });
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, retired: "yes" }).success).toBe(false);
  });

  test("H06: the key keeps the permission key limit and the other fields keep their limits", () => {
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, key: "k".repeat(PERMISSION_KEY_MAX_LENGTH + 1) }).success).toBe(false);
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, description: "d".repeat(256) }).success).toBe(false);
  });
});

describe("ResponsePermissionItemSchema key length", () => {
  test("accepts a key at the permission key limit", () => {
    expect(ResponsePermissionItemSchema.safeParse({ ...staticItem, key: "k".repeat(PERMISSION_KEY_MAX_LENGTH) }).success).toBe(true);
  });
});
