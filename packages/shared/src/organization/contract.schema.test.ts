import { expect, test } from "bun:test";
import {
  RequestContractCancelSchema,
  RequestContractCreateSchema,
  toRequestContractCancel,
  toRequestContractCreate,
} from "./contract.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";

const body = { contract_type_id: id, contract_number: "PKWT/2026/001", start_date: "2026-01-01", idempotency_key: key };

test("contract create: the required fields pass; a missing last day becomes null", () => {
  expect(toRequestContractCreate(RequestContractCreateSchema.parse(body))).toEqual({ ...body, last_day: null });
});

test("contract create: the last day may equal the start date but not come before it", () => {
  expect(RequestContractCreateSchema.safeParse({ ...body, last_day: "2026-01-01" }).success).toBe(true);
  const before = RequestContractCreateSchema.safeParse({ ...body, last_day: "2025-12-31" });
  expect(before.success).toBe(false);
  if (!before.success) expect(before.error.issues[0]?.path).toEqual(["last_day"]);
});

test("contract create: an empty number, a long number, or a bad date fails", () => {
  expect(RequestContractCreateSchema.safeParse({ ...body, contract_number: "" }).success).toBe(false);
  expect(RequestContractCreateSchema.safeParse({ ...body, contract_number: "a".repeat(101) }).success).toBe(false);
  expect(RequestContractCreateSchema.safeParse({ ...body, start_date: "01-01-2026" }).success).toBe(false);
  expect(RequestContractCreateSchema.safeParse({ ...body, category: "PERMANENT" }).success).toBe(false);
});

test("contract cancel: the reason is required", () => {
  expect(toRequestContractCancel(RequestContractCancelSchema.parse({ reason: "Salah input" }))).toEqual({ reason: "Salah input" });
  expect(RequestContractCancelSchema.safeParse({ reason: "" }).success).toBe(false);
});
