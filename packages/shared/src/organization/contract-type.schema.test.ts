import { expect, test } from "bun:test";
import { ContractCategories } from "../enums.js";
import {
  RequestContractTypeCreateSchema,
  RequestContractTypeUpdateSchema,
  toRequestContractTypeCreate,
  toRequestContractTypeUpdate,
} from "./contract-type.schema.js";

test("enums: the contract category list has three values", () => {
  expect(ContractCategories).toEqual(["PERMANENT", "FIXED_TERM", "OTHER"]);
});

test("contract type create: a name and a category pass; the default months become null", () => {
  const values = RequestContractTypeCreateSchema.parse({ name: "PKWT", category: "FIXED_TERM" });
  expect(toRequestContractTypeCreate(values)).toEqual({ name: "PKWT", category: "FIXED_TERM", default_months: null });
});

test("contract type create: default months stay inside 1 to 1200", () => {
  const base = { name: "PKWT", category: "FIXED_TERM" };
  expect(RequestContractTypeCreateSchema.safeParse({ ...base, default_months: 12 }).success).toBe(true);
  expect(RequestContractTypeCreateSchema.safeParse({ ...base, default_months: 0 }).success).toBe(false);
  expect(RequestContractTypeCreateSchema.safeParse({ ...base, default_months: 1201 }).success).toBe(false);
  expect(RequestContractTypeCreateSchema.safeParse({ ...base, default_months: 1.5 }).success).toBe(false);
});

test("contract type create: an empty name, a long name, or an unknown category fails", () => {
  expect(RequestContractTypeCreateSchema.safeParse({ name: "", category: "OTHER" }).success).toBe(false);
  expect(RequestContractTypeCreateSchema.safeParse({ name: "a".repeat(101), category: "OTHER" }).success).toBe(false);
  expect(RequestContractTypeCreateSchema.safeParse({ name: "PKWT", category: "TEMP" }).success).toBe(false);
});

test("contract type update: one changed field passes; an empty body fails", () => {
  const body = toRequestContractTypeUpdate(RequestContractTypeUpdateSchema.parse({ active: false }));
  expect(JSON.stringify(body)).toBe('{"active":false}');
  expect(RequestContractTypeUpdateSchema.safeParse({}).success).toBe(false);
});
