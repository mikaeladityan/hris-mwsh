import { expect, test } from "bun:test";
import { RequestRbacAccountCompaniesSchema, toRequestRbacAccountCompanies } from "./company-access.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const idA = "3f2504e0-4f89-41d3-9a0c-0305e82c3302";
const idB = "aaaaaaaa-0000-0000-0000-000000000002";

function uuids(count: number): string[] {
  return Array.from({ length: count }, (_, i) => `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`);
}

test("company access: an empty list passes (the account then sees no company)", () => {
  const body = { company_ids: [], idempotency_key: key };
  expect(toRequestRbacAccountCompanies(RequestRbacAccountCompaniesSchema.parse(body))).toEqual(body);
});

test("company access: distinct ids and the 100 limit pass", () => {
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: [idA, idB], idempotency_key: key }).success).toBe(true);
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: uuids(100), idempotency_key: key }).success).toBe(true);
});

test("company access: 101 ids fail", () => {
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: uuids(101), idempotency_key: key }).success).toBe(false);
});

test("company access: a duplicate id fails with an Indonesian message on the field", () => {
  const parsed = RequestRbacAccountCompaniesSchema.safeParse({ company_ids: [idA, idB, idA], idempotency_key: key });
  expect(parsed.success).toBe(false);
  if (!parsed.success) {
    expect(parsed.error.issues[0]?.path).toEqual(["company_ids"]);
    expect(parsed.error.issues[0]?.message).toBe("Perusahaan tidak boleh duplikat");
  }
});

test("company access: a bad id, a missing list, a missing key, or an unknown key fails", () => {
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: ["x"], idempotency_key: key }).success).toBe(false);
  expect(RequestRbacAccountCompaniesSchema.safeParse({ idempotency_key: key }).success).toBe(false);
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: [] }).success).toBe(false);
  expect(RequestRbacAccountCompaniesSchema.safeParse({ company_ids: [], idempotency_key: key, extra: 1 }).success).toBe(false);
});
