import { test, expect, describe } from "bun:test";
import {
  RequestUserUsernameSchema,
  toRequestUserUsername,
  RequestUserSchema,
  toRequestUserCreate,
  toRequestUserProfile,
  toRequestUserRole,
  toRequestUserStatus,
  toUserQuery,
  QueryUserSchema,
} from "./user.schema.ts";

const ROLE = "11111111-1111-4111-8111-111111111111";

test("RequestUserSchema rejects the old position_id field as the only Role reference", () => {
  const base = { email: "a@b.co", password: "Abcdef1!", first_name: "A", status: "ACTIVE" as const };
  expect(RequestUserSchema.safeParse({ ...base, position_id: ROLE }).success).toBe(false);
  expect(RequestUserSchema.safeParse({ ...base, role_id: ROLE }).success).toBe(true);
});

describe("converters build the generated request of each operation", () => {
  const values = RequestUserSchema.parse({
    email: "A@B.co",
    password: "Abcdef1!",
    first_name: " Ana ",
    last_name: "",
    role_id: ROLE,
    status: "ACTIVE",
  });

  test("create leaves out status and keeps the normalised fields", () => {
    expect(toRequestUserCreate(values)).toEqual({
      email: "a@b.co",
      password: "Abcdef1!",
      role_id: ROLE,
      first_name: "Ana",
      last_name: null,
    });
  });

  test("profile, role, and status pick only their own fields", () => {
    expect(toRequestUserProfile(values)).toEqual({ first_name: "Ana", last_name: null });
    expect(toRequestUserRole(values)).toEqual({ role_id: ROLE });
    expect(toRequestUserStatus(values)).toEqual({ status: "ACTIVE" });
  });
});

test("the HR username form follows the same format as the own form (BR58)", () => {
  expect(toRequestUserUsername(RequestUserUsernameSchema.parse({ username: "budi01" }))).toEqual({ username: "budi01" });
  expect(RequestUserUsernameSchema.safeParse({ username: "Budi" }).success).toBe(false);
  expect(RequestUserUsernameSchema.safeParse({ username: "ab" }).success).toBe(false);
});

test("toUserQuery maps the filter state to the generated query", () => {
  const filters = QueryUserSchema.parse({ search: "ana", status: "ACTIVE", page: "2" });
  expect(toUserQuery(filters)).toEqual({ search: "ana", role_id: undefined, status: "ACTIVE", page: 2, take: 25 });
});
