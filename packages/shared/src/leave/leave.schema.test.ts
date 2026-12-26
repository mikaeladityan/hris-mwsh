import { expect, test } from "bun:test";
import {
  LeaveAdjustmentImportPreviewFieldsSchema,
  RequestLeaveAdjustmentSchema,
  RequestLeaveTypeCreateSchema,
  RequestLeaveTypeToggleSchema,
  RequestLeaveTypeUpdateFieldsSchema,
  RequestLeaveTypeUpdateSchema,
  toLeaveAdjustmentImportPreviewFields,
  toRequestLeaveAdjustment,
  toRequestLeaveTypeCreate,
  toRequestLeaveTypeUpdate,
} from "./leave.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const reason10 = "a".repeat(10);

test("adjustment: days are steps of 0.5, not 0, within 1000 (BR)", () => {
  const base = { bucket: "ANNUAL", reason: reason10, idempotency_key: key } as const;
  const ok = RequestLeaveAdjustmentSchema.parse({ ...base, days: -1.5 });
  expect(toRequestLeaveAdjustment(ok)).toEqual({ ...base, days: -1.5 });
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: 0 }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: 0.3 }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: 1000.5 }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: 1000 }).success).toBe(true);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: -1000 }).success).toBe(true);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, days: -1001 }).success).toBe(false);
});

test("adjustment: the reason is 10 to 1000 characters, the bucket is a known one", () => {
  const base = { bucket: "COMPENSATORY", days: 1, idempotency_key: key };
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "a".repeat(9) }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "a".repeat(1001) }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: reason10, bucket: "SICK" }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: reason10, extra: 1 }).success).toBe(false);
});

// tolock-r1-r1-s16-F2: the length counts code points like the contract.
test("adjustment: the reason counts code points: five emoji are refused, 1000 emoji pass, 1001 are refused", () => {
  const base = { bucket: "COMPENSATORY", days: 1, idempotency_key: key };
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "😀".repeat(5) }).success).toBe(false);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "😀".repeat(10) }).success).toBe(true);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "😀".repeat(501) }).success).toBe(true);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "😀".repeat(1000) }).success).toBe(true);
  expect(RequestLeaveAdjustmentSchema.safeParse({ ...base, reason: "😀".repeat(1001) }).success).toBe(false);
});

test("import preview: the reason is 10 to 1000 characters; the file is not part of the schema", () => {
  expect(toLeaveAdjustmentImportPreviewFields(LeaveAdjustmentImportPreviewFieldsSchema.parse({ reason: reason10 }))).toEqual({ reason: reason10 });
  expect(LeaveAdjustmentImportPreviewFieldsSchema.safeParse({ reason: "short" }).success).toBe(false);
});

const typeBase = {
  code: "CT", name: "Cuti Tahunan", deducts: "ANNUAL", paid: true, document_rule: "NEVER", count_basis: "WORK_DAYS",
  allows_half_day: true, excuses_attendance: true, idempotency_key: key,
} as const;

test("type create: all attributes are required, sort_order and eligible_gender are optional", () => {
  expect(toRequestLeaveTypeCreate(RequestLeaveTypeCreateSchema.parse(typeBase))).toEqual(typeBase);
  expect(RequestLeaveTypeCreateSchema.safeParse({ ...typeBase, eligible_gender: "FEMALE", sort_order: 3 }).success).toBe(true);
  const { paid: _paid, ...withoutPaid } = typeBase;
  expect(RequestLeaveTypeCreateSchema.safeParse(withoutPaid).success).toBe(false);
  expect(RequestLeaveTypeCreateSchema.safeParse({ ...typeBase, code: "a".repeat(21) }).success).toBe(false);
  expect(RequestLeaveTypeCreateSchema.safeParse({ ...typeBase, name: "a".repeat(201) }).success).toBe(false);
  expect(RequestLeaveTypeCreateSchema.safeParse({ ...typeBase, sort_order: 10000 }).success).toBe(false);
  expect(RequestLeaveTypeCreateSchema.safeParse({ ...typeBase, eligible_gender: "MALE" }).success).toBe(false);
});

test("type update: code is refused (not changeable), one changed field is needed, null clears the gender", () => {
  expect(RequestLeaveTypeUpdateSchema.safeParse({ idempotency_key: key }).success).toBe(false);
  expect(RequestLeaveTypeUpdateSchema.safeParse({ idempotency_key: key, code: "X", name: "Baru" }).success).toBe(false);
  const ok = RequestLeaveTypeUpdateSchema.parse({ idempotency_key: key, eligible_gender: null });
  expect(toRequestLeaveTypeUpdate(ok)).toEqual({ idempotency_key: key, eligible_gender: null });
  expect(toRequestLeaveTypeUpdate(RequestLeaveTypeUpdateSchema.parse({ idempotency_key: key, paid: false }))).toEqual({ idempotency_key: key, paid: false });
});

test("the unrefined update base keeps .pick (FF02)", () => {
  expect(() => RequestLeaveTypeUpdateFieldsSchema.pick({ name: true })).not.toThrow();
});

test("toggle: only the key", () => {
  expect(RequestLeaveTypeToggleSchema.safeParse({ idempotency_key: key }).success).toBe(true);
  expect(RequestLeaveTypeToggleSchema.safeParse({ idempotency_key: key, active: true }).success).toBe(false);
});
