import { expect, test } from "bun:test";
import {
  RequestOvertimeAcceptSchema,
  RequestOvertimeDeclineSchema,
  RequestOvertimeHolidayDecisionFieldsSchema,
  RequestOvertimeHolidayDecisionSchema,
  RequestOvertimeOrderCancelSchema,
  RequestOvertimeOrderCreateFieldsSchema,
  RequestOvertimeOrderCreateSchema,
  RequestOvertimePreviewSchema,
  RequestOvertimeVerificationSchema,
  toRequestOvertimeAccept,
  toRequestOvertimeDecline,
  toRequestOvertimeHolidayDecision,
  toRequestOvertimeOrderCreate,
  toRequestOvertimePreview,
  toRequestOvertimeVerification,
} from "./overtime.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "6f2504e0-4f89-41d3-9a0c-0305e82c3302";
const window = { window_start: "2027-01-05T11:00:00.000Z", window_end: "2027-01-05T13:00:00.000Z" };
const create = { employee_id: id, ...window, reason: "a".repeat(10), compensation: "PAY", idempotency_key: key } as const;

test("order create: a UTC window, a reason of 10 to 1000 characters, and a compensation (AC5)", () => {
  expect(toRequestOvertimeOrderCreate(RequestOvertimeOrderCreateSchema.parse(create))).toEqual(create);
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, reason: "a".repeat(9) }).success).toBe(false);
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, reason: "a".repeat(1001) }).success).toBe(false);
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, compensation: "BOTH" }).success).toBe(false);
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, window_start: "2027-01-05T11:00:00" }).success).toBe(false);
});

test("order create: the window ends after it starts; the form sends no server derived field (AB8)", () => {
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, window_end: create.window_start }).success).toBe(false);
  expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, window_end: "2027-01-05T10:00:00.000Z" }).success).toBe(false);
  for (const field of ["work_date", "day_type", "minutes", "credit_units", "status", "approver"]) {
    expect(RequestOvertimeOrderCreateSchema.safeParse({ ...create, [field]: "x" }).success, field).toBe(false);
  }
  expect(() => RequestOvertimeOrderCreateFieldsSchema.pick({ reason: true })).not.toThrow();
});

test("preview: the same window rule, no key", () => {
  const values = { employee_id: id, ...window };
  expect(toRequestOvertimePreview(RequestOvertimePreviewSchema.parse(values))).toEqual(values);
  expect(RequestOvertimePreviewSchema.safeParse({ ...values, window_end: values.window_start }).success).toBe(false);
});

test("accept and decline: the version guard is at least 1; the decline note is optional and not empty", () => {
  expect(toRequestOvertimeAccept(RequestOvertimeAcceptSchema.parse({ expected_version: 1, idempotency_key: key }))).toEqual({ expected_version: 1, idempotency_key: key });
  expect(RequestOvertimeAcceptSchema.safeParse({ expected_version: 0, idempotency_key: key }).success).toBe(false);
  expect(RequestOvertimeAcceptSchema.safeParse({ idempotency_key: key }).success).toBe(false);
  expect(toRequestOvertimeDecline(RequestOvertimeDeclineSchema.parse({ expected_version: 2, idempotency_key: key }))).toEqual({ expected_version: 2, idempotency_key: key });
  expect(RequestOvertimeDeclineSchema.safeParse({ expected_version: 2, note: "", idempotency_key: key }).success).toBe(false);
  expect(RequestOvertimeDeclineSchema.safeParse({ expected_version: 2, note: "a".repeat(501), idempotency_key: key }).success).toBe(false);
});

test("cancel: version and key only", () => {
  expect(RequestOvertimeOrderCancelSchema.safeParse({ expected_version: 3, idempotency_key: key }).success).toBe(true);
  expect(RequestOvertimeOrderCancelSchema.safeParse({ expected_version: 3, idempotency_key: key, reason: "x" }).success).toBe(false);
});

test("verification: minutes 0 to 1440, revision from 0, the reason is optional here and checked by the API (AC26)", () => {
  const base = { verified_minutes: 90, expected_revision: 0, idempotency_key: key };
  expect(toRequestOvertimeVerification(RequestOvertimeVerificationSchema.parse(base))).toEqual(base);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, verified_minutes: 0 }).success).toBe(true);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, verified_minutes: 1440 }).success).toBe(true);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, verified_minutes: 1441 }).success).toBe(false);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, verified_minutes: -1 }).success).toBe(false);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, verified_minutes: 1.5 }).success).toBe(false);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, expected_revision: -1 }).success).toBe(false);
  expect(RequestOvertimeVerificationSchema.safeParse({ ...base, reason: "a".repeat(9) }).success).toBe(false);
});

test("holiday work decision: REFUSE needs a note of 10 to 500 characters; the revision is at least 1 (AC30)", () => {
  const base = { expected_proposal_revision: 1, idempotency_key: key };
  expect(toRequestOvertimeHolidayDecision(RequestOvertimeHolidayDecisionSchema.parse({ ...base, decision: "APPROVE" }))).toEqual({ ...base, decision: "APPROVE" });
  expect(RequestOvertimeHolidayDecisionSchema.safeParse({ ...base, decision: "REFUSE" }).success).toBe(false);
  expect(RequestOvertimeHolidayDecisionSchema.safeParse({ ...base, decision: "REFUSE", note: "a".repeat(10) }).success).toBe(true);
  expect(RequestOvertimeHolidayDecisionSchema.safeParse({ ...base, decision: "REFUSE", note: "a".repeat(501) }).success).toBe(false);
  expect(RequestOvertimeHolidayDecisionSchema.safeParse({ ...base, decision: "APPROVE", expected_proposal_revision: 0 }).success).toBe(false);
  expect(RequestOvertimeHolidayDecisionSchema.safeParse({ ...base, decision: "HOLD" }).success).toBe(false);
  expect(() => RequestOvertimeHolidayDecisionFieldsSchema.pick({ decision: true })).not.toThrow();
});
