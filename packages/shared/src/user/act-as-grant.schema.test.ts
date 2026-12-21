import { expect, test } from "bun:test";
import {
  RequestActAsGrantSchema,
  ResponseActAsGrantSchema,
  ResponseUserListItemSchema,
} from "./act-as-grant.schema.js";

const idA = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const idB = "aaaaaaaa-0000-0000-0000-000000000002";

function uuids(count: number): string[] {
  return Array.from({ length: count }, (_, i) => `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`);
}

test("grant request: one UUID passes", () => {
  expect(RequestActAsGrantSchema.safeParse({ division_ids: [idA] }).success).toBe(true);
});

test("grant request: several distinct ids and the 100 limit pass", () => {
  expect(RequestActAsGrantSchema.safeParse({ division_ids: [idA, idB] }).success).toBe(true);
  expect(RequestActAsGrantSchema.safeParse({ division_ids: uuids(100) }).success).toBe(true);
});

test("grant request: an empty list fails", () => {
  expect(RequestActAsGrantSchema.safeParse({ division_ids: [] }).success).toBe(false);
});

test("grant request: 101 ids fail", () => {
  expect(RequestActAsGrantSchema.safeParse({ division_ids: uuids(101) }).success).toBe(false);
});

test("grant request: a bad UUID fails", () => {
  expect(RequestActAsGrantSchema.safeParse({ division_ids: [idA, "not-a-uuid"] }).success).toBe(false);
});

test("grant request: a duplicate id fails with an Indonesian message", () => {
  const parsed = RequestActAsGrantSchema.safeParse({ division_ids: [idA, idB, idA] });
  expect(parsed.success).toBe(false);
  if (!parsed.success) expect(parsed.error.issues[0]?.message).toBe("Divisi tidak boleh duplikat");
});

test("grant request: a missing list, a wrong type, or an unknown key fails", () => {
  expect(RequestActAsGrantSchema.safeParse({}).success).toBe(false);
  expect(RequestActAsGrantSchema.safeParse({ division_ids: idA }).success).toBe(false);
  expect(RequestActAsGrantSchema.safeParse({ division_ids: [idA], extra: 1 }).success).toBe(false);
});

const grant = {
  account_id: idA,
  division_ids: [idB],
  divisions: [{ id: idB, name: "Purchasing" }],
  granted_by: "admin@example.com",
  created_at: "2026-11-17T08:00:00.000Z",
};

test("grant response: a full grant passes and created_at becomes a Date", () => {
  const parsed = ResponseActAsGrantSchema.safeParse(grant);
  expect(parsed.success).toBe(true);
  if (parsed.success) expect(parsed.data.created_at).toBeInstanceOf(Date);
});

test("grant response: every field is required", () => {
  for (const key of Object.keys(grant)) {
    const { [key as keyof typeof grant]: _omitted, ...rest } = grant;
    expect(ResponseActAsGrantSchema.safeParse(rest).success, key).toBe(false);
  }
});

const userRow = {
  id: idA,
  email: "staff@example.com",
  status: "ACTIVE",
  is_restricted: false,
  role: { id: idB, slug: "staff", name: "Staf", is_system: false },
  profile: { first_name: "Budi", last_name: null, photo: null, phone: null, whatsapp: null },
  created_at: "2026-11-17T08:00:00.000Z",
  updated_at: "2026-11-17T08:00:00.000Z",
};

test("user list item: has_act_as_grant true and false pass", () => {
  for (const has_act_as_grant of [true, false]) {
    expect(ResponseUserListItemSchema.safeParse({ ...userRow, can_act_as: true, has_act_as_grant }).success).toBe(true);
  }
});

test("user list item: has_act_as_grant null passes (caller is not a system account)", () => {
  expect(ResponseUserListItemSchema.safeParse({ ...userRow, can_act_as: false, has_act_as_grant: null }).success).toBe(true);
});

test("user list item: both new fields are required", () => {
  expect(ResponseUserListItemSchema.safeParse({ ...userRow, has_act_as_grant: null }).success).toBe(false);
  expect(ResponseUserListItemSchema.safeParse({ ...userRow, can_act_as: true }).success).toBe(false);
  expect(ResponseUserListItemSchema.safeParse({ ...userRow, can_act_as: "yes", has_act_as_grant: null }).success).toBe(false);
});
