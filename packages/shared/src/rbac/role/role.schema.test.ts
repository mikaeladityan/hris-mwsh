import { describe, expect, test } from "bun:test";
import { PERMISSION_KEY_MAX_LENGTH } from "../permissions.js";
import { RequestRolePermissionSchema, RequestRoleSchema, ResponseRoleSchema } from "./role.schema.ts";

const ID = "11111111-1111-4111-8111-111111111111";

describe("RequestRoleSchema", () => {
  test("requires division_id and position_id as GUIDs", () => {
    expect(RequestRoleSchema.safeParse({ division_id: ID, position_id: ID }).success).toBe(true);
    expect(RequestRoleSchema.safeParse({ division_id: "x", position_id: ID }).success).toBe(false);
    expect(RequestRoleSchema.safeParse({ division_id: ID }).success).toBe(false);
  });
});

describe("RequestRolePermissionSchema", () => {
  test("accepts an empty list and rejects non-strings", () => {
    expect(RequestRolePermissionSchema.parse({ permissions: [] })).toEqual({ permissions: [] });
    expect(RequestRolePermissionSchema.safeParse({ permissions: [1] }).success).toBe(false);
  });

  test("accepts a key at the new length limit and refuses one character over", () => {
    const atLimit = "k".repeat(PERMISSION_KEY_MAX_LENGTH);
    expect(RequestRolePermissionSchema.safeParse({ permissions: [atLimit] }).success).toBe(true);
    expect(RequestRolePermissionSchema.safeParse({ permissions: [`${atLimit}k`] }).success).toBe(false);
  });
});

describe("ResponseRoleSchema", () => {
  test("parses ISO dates and a null rank", () => {
    const parsed = ResponseRoleSchema.parse({
      id: ID, slug: "ic-staff", name: "IC · Staff",
      division: { id: ID, name: "IC", slug: "ic" },
      position: { id: ID, name: "Staff", slug: "staff", rank: null, is_system: false, is_cross_division: false },
      permissions: ["item:fg:read"], account_count: 2,
      created_at: "2026-10-16T00:00:00.000Z", updated_at: "2026-10-16T00:00:00.000Z",
    });
    expect(parsed.created_at).toBeInstanceOf(Date);
    expect(parsed.position.rank).toBeNull();
  });
});
