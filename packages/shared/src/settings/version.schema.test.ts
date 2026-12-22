import { expect, test } from "bun:test";
import {
  RequestSettingsVersionBaseSchema,
  RequestSettingsVersionCancelSchema,
  RequestSettingsVersionSchema,
  toRequestSettingsVersion,
  toRequestSettingsVersionCancel,
} from "./version.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const divisionId = "aaaaaaaa-0000-0000-0000-000000000002";

const base = {
  scope_level: "division" as const,
  scope_id: divisionId,
  value: 5,
  effective_from: "2027-02-01",
  reason: "Penyesuaian kebijakan",
  idempotency_key: key,
};

test("version: a division version with a value passes", () => {
  expect(RequestSettingsVersionSchema.safeParse(base).success).toBe(true);
});

test("version: a global version needs scope_id null", () => {
  expect(RequestSettingsVersionSchema.safeParse({ ...base, scope_level: "global", scope_id: null }).success).toBe(true);
  const parsed = RequestSettingsVersionSchema.safeParse({ ...base, scope_level: "global" });
  expect(parsed.success).toBe(false);
  if (!parsed.success) expect(parsed.error.issues[0]?.path).toEqual(["scope_id"]);
});

test("version: a level other than global needs a scope_id", () => {
  const parsed = RequestSettingsVersionSchema.safeParse({ ...base, scope_id: null });
  expect(parsed.success).toBe(false);
  if (!parsed.success) expect(parsed.error.issues[0]?.path).toEqual(["scope_id"]);
});

test("version: the employee level is refused until the Employee record module exists", () => {
  const parsed = RequestSettingsVersionSchema.safeParse({ ...base, scope_level: "employee" });
  expect(parsed.success).toBe(false);
  if (!parsed.success) expect(parsed.error.issues[0]?.path).toEqual(["scope_level"]);
});

test("version: a missing value fails, and false, 0, and an empty text pass as values", () => {
  const { value: _value, ...withoutValue } = base;
  expect(RequestSettingsVersionSchema.safeParse(withoutValue).success).toBe(false);
  for (const value of [false, 0, "", { a: 1 }]) {
    expect(RequestSettingsVersionSchema.safeParse({ ...base, value }).success).toBe(true);
  }
});

test("version: an empty or a 501-character reason fails with an Indonesian message", () => {
  const empty = RequestSettingsVersionSchema.safeParse({ ...base, reason: "" });
  expect(empty.success).toBe(false);
  if (!empty.success) expect(empty.error.issues[0]?.message).toBe("Alasan wajib diisi");
  expect(RequestSettingsVersionSchema.safeParse({ ...base, reason: "a".repeat(500) }).success).toBe(true);
  expect(RequestSettingsVersionSchema.safeParse({ ...base, reason: "a".repeat(501) }).success).toBe(false);
});

test("version: a bad date, a bad scope id, a bad key, or an unknown key fails", () => {
  expect(RequestSettingsVersionSchema.safeParse({ ...base, effective_from: "2027-02-30" }).success).toBe(false);
  expect(RequestSettingsVersionSchema.safeParse({ ...base, effective_from: "01/02/2027" }).success).toBe(false);
  expect(RequestSettingsVersionSchema.safeParse({ ...base, scope_id: "x" }).success).toBe(false);
  expect(RequestSettingsVersionSchema.safeParse({ ...base, idempotency_key: "x" }).success).toBe(false);
  expect(RequestSettingsVersionSchema.safeParse({ ...base, extra: 1 }).success).toBe(false);
});

test("version: the base schema has no scope rule, so a form can extend it", () => {
  expect(RequestSettingsVersionBaseSchema.safeParse({ ...base, scope_id: null }).success).toBe(true);
  expect(RequestSettingsVersionBaseSchema.extend({ extra: RequestSettingsVersionBaseSchema.shape.reason }).shape.extra).toBeDefined();
});

test("version: the converter builds the request", () => {
  const parsed = RequestSettingsVersionSchema.parse(base);
  expect(toRequestSettingsVersion(parsed)).toEqual(base);
});

test("cancel: a reason and a key pass; no reason fails", () => {
  const cancel = { reason: "Salah input", idempotency_key: key };
  expect(RequestSettingsVersionCancelSchema.safeParse(cancel).success).toBe(true);
  expect(RequestSettingsVersionCancelSchema.safeParse({ ...cancel, reason: "" }).success).toBe(false);
  expect(toRequestSettingsVersionCancel(RequestSettingsVersionCancelSchema.parse(cancel))).toEqual(cancel);
});
