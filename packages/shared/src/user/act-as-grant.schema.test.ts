import { expect, test } from "bun:test";
import { RequestActAsGrantSchema, toRequestActAsGrant } from "./act-as-grant.schema.js";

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

test("toRequestActAsGrant builds the generated request from the parsed form", () => {
  const values = RequestActAsGrantSchema.parse({ division_ids: [idA, idB] });
  expect(toRequestActAsGrant(values)).toEqual({ division_ids: [idA, idB] });
});
