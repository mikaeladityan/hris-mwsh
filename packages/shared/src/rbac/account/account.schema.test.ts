import { describe, expect, test } from "bun:test";
import { QueryRbacAccountSchema, RequestRbacAccountRoleSchema } from "./account.schema.ts";

describe("RequestRbacAccountRoleSchema", () => {
  test("requires a GUID role_id", () => {
    expect(RequestRbacAccountRoleSchema.safeParse({ role_id: "11111111-1111-4111-8111-111111111111" }).success).toBe(true);
    expect(RequestRbacAccountRoleSchema.safeParse({ position_id: "11111111-1111-4111-8111-111111111111" }).success).toBe(false);
  });
});

describe("QueryRbacAccountSchema", () => {
  test("defaults page and take and caps take at 100", () => {
    expect(QueryRbacAccountSchema.parse({})).toEqual({ page: 1, take: 20 });
    expect(QueryRbacAccountSchema.safeParse({ take: "101" }).success).toBe(false);
  });
});
