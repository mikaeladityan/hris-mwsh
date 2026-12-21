import { test, expect, describe } from "bun:test";
import { ParamUserSchema, RequestUserSchema } from "./user.schema.ts";

// Regression: Postgres uuid columns accept any hex 8-4-4-4-12 (no RFC 9562
// version check), so param validation must use guid semantics, not strict
// uuid. A strict .uuid() here 422s rows the database legally holds.
describe("ParamUserSchema id format (guid, not strict uuid)", () => {
  test("accepts a non-RFC-version guid (version nibble 0)", () => {
    const r = ParamUserSchema.safeParse({
      id: "aaaaaaaa-0000-0000-0000-000000000002",
    });
    expect(r.success).toBe(true);
  });

  test("accepts a standard v4 uuid", () => {
    const r = ParamUserSchema.safeParse({
      id: "3f2504e0-4f89-41d3-9a0c-0305e82c3301",
    });
    expect(r.success).toBe(true);
  });

  test("rejects a non-hex string", () => {
    const r = ParamUserSchema.safeParse({ id: "not-a-uuid" });
    expect(r.success).toBe(false);
  });

  test("rejects a malformed guid (wrong group lengths)", () => {
    const r = ParamUserSchema.safeParse({
      id: "aaaaaaaa-0000-0000-0000-00002",
    });
    expect(r.success).toBe(false);
  });
});

test("RequestUserSchema rejects the old position_id field as the only Role reference", () => {
  const base = { email: "a@b.co", password: "Abcdef1!", first_name: "A", status: "ACTIVE" as const };
  expect(RequestUserSchema.safeParse({ ...base, position_id: "11111111-1111-4111-8111-111111111111" }).success).toBe(false);
  expect(RequestUserSchema.safeParse({ ...base, role_id: "11111111-1111-4111-8111-111111111111" }).success).toBe(true);
});
