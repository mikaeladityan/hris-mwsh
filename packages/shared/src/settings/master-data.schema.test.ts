import { expect, test } from "bun:test";
import {
  RequestSettingsCompanyCreateSchema,
  RequestSettingsCompanyUpdateSchema,
  RequestSettingsLocationCreateSchema,
  RequestSettingsLocationUpdateSchema,
  RequestSettingsReferenceItemCreateSchema,
  RequestSettingsReferenceItemUpdateSchema,
  toRequestSettingsCompanyCreate,
  toRequestSettingsLocationCreate,
  toRequestSettingsReferenceItemCreate,
} from "./master-data.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";

test("company create: code and legal name pass", () => {
  const body = { code: "HQ-01", legal_name: "Perusahaan Contoh", idempotency_key: key };
  expect(toRequestSettingsCompanyCreate(RequestSettingsCompanyCreateSchema.parse(body))).toEqual(body);
});

test("company create: a lower case code, a long code, or an empty name fails", () => {
  const body = { code: "HQ", legal_name: "Perusahaan Contoh", idempotency_key: key };
  const lower = RequestSettingsCompanyCreateSchema.safeParse({ ...body, code: "hq" });
  expect(lower.success).toBe(false);
  if (!lower.success) expect(lower.error.issues[0]?.path).toEqual(["code"]);
  expect(RequestSettingsCompanyCreateSchema.safeParse({ ...body, code: "A".repeat(21) }).success).toBe(false);
  expect(RequestSettingsCompanyCreateSchema.safeParse({ ...body, code: "A".repeat(20) }).success).toBe(true);
  expect(RequestSettingsCompanyCreateSchema.safeParse({ ...body, legal_name: "" }).success).toBe(false);
  expect(RequestSettingsCompanyCreateSchema.safeParse({ ...body, legal_name: "a".repeat(201) }).success).toBe(false);
});

test("company update: at least one field, and the code cannot change", () => {
  expect(RequestSettingsCompanyUpdateSchema.safeParse({ active: false }).success).toBe(true);
  expect(RequestSettingsCompanyUpdateSchema.safeParse({ legal_name: "Nama Baru" }).success).toBe(true);
  expect(RequestSettingsCompanyUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestSettingsCompanyUpdateSchema.safeParse({ code: "NEW" }).success).toBe(false);
});

const location = {
  company_id: id,
  code: "KANTOR-1",
  name: "Kantor Pusat",
  location_type_id: id,
  time_zone: "Asia/Jakarta",
  idempotency_key: key,
};

test("location create: a valid body passes", () => {
  expect(toRequestSettingsLocationCreate(RequestSettingsLocationCreateSchema.parse(location))).toEqual(location);
});

test("location create: a missing or malformed time zone fails on its field", () => {
  const missing = RequestSettingsLocationCreateSchema.safeParse({ ...location, time_zone: "" });
  expect(missing.success).toBe(false);
  if (!missing.success) expect(missing.error.issues[0]?.path).toEqual(["time_zone"]);
  expect(RequestSettingsLocationCreateSchema.safeParse({ ...location, time_zone: "Jakarta" }).success).toBe(false);
  expect(RequestSettingsLocationCreateSchema.safeParse({ ...location, time_zone: "America/Argentina/Buenos_Aires" }).success).toBe(true);
});

test("location create: a bad company id or type id fails", () => {
  expect(RequestSettingsLocationCreateSchema.safeParse({ ...location, company_id: "x" }).success).toBe(false);
  expect(RequestSettingsLocationCreateSchema.safeParse({ ...location, location_type_id: "x" }).success).toBe(false);
});

test("location update: at least one field; the code and the company cannot change", () => {
  expect(RequestSettingsLocationUpdateSchema.safeParse({ time_zone: "Asia/Makassar" }).success).toBe(true);
  expect(RequestSettingsLocationUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestSettingsLocationUpdateSchema.safeParse({ code: "NEW" }).success).toBe(false);
  expect(RequestSettingsLocationUpdateSchema.safeParse({ company_id: id }).success).toBe(false);
});

test("reference item create: code, name, and order 0 to 9999", () => {
  const body = { code: "PKWT", name: "Kontrak", sort_order: 10, idempotency_key: key };
  expect(toRequestSettingsReferenceItemCreate(RequestSettingsReferenceItemCreateSchema.parse(body))).toEqual(body);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, sort_order: 0 }).success).toBe(true);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, sort_order: 9999 }).success).toBe(true);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, sort_order: -1 }).success).toBe(false);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, sort_order: 10000 }).success).toBe(false);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, sort_order: 1.5 }).success).toBe(false);
  expect(RequestSettingsReferenceItemCreateSchema.safeParse({ ...body, code: "pkwt" }).success).toBe(false);
});

test("reference item update: at least one field; the code cannot change", () => {
  expect(RequestSettingsReferenceItemUpdateSchema.safeParse({ active: false }).success).toBe(true);
  expect(RequestSettingsReferenceItemUpdateSchema.safeParse({ sort_order: 5, name: "Baru" }).success).toBe(true);
  expect(RequestSettingsReferenceItemUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestSettingsReferenceItemUpdateSchema.safeParse({ code: "X" }).success).toBe(false);
});
