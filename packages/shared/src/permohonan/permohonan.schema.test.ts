import { expect, test } from "bun:test";
import { RequestPermohonanCancelSchema, RequestPermohonanCancellationSchema, RequestPermohonanDecisionSchema, toRequestPermohonanCancellation, toRequestPermohonanDecision } from "./decision.schema.js";
import {
  RequestPermohonanCreateFieldsSchema,
  RequestPermohonanCreateOnBehalfSchema,
  RequestPermohonanCreateSchema,
  RequestPermohonanPreviewSchema,
  toRequestPermohonanCreate,
  toRequestPermohonanCreateOnBehalf,
  toRequestPermohonanPreview,
} from "./request.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "6f2504e0-4f89-41d3-9a0c-0305e82c3302";

test("create TIME_OFF: needs the type and the start date, and drops empty optional keys", () => {
  const ok = RequestPermohonanCreateSchema.parse({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key });
  // `toStrictEqual` tells an absent key from a key with the value `undefined` in the mapper result (`toEqual` does not).
  // `JSON.stringify` drops `undefined`, so the serialized body is checked too: it is what the wire carries.
  expect(toRequestPermohonanCreate(ok)).toStrictEqual({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key });
  expect(Object.hasOwn(toRequestPermohonanCreate(ok), "end_date")).toBe(false);
  expect(JSON.parse(JSON.stringify(toRequestPermohonanCreate(ok)))).toStrictEqual({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key });
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "TIME_OFF", start_date: "2027-01-05", idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "TIME_OFF", leave_type_id: id, idempotency_key: key }).success).toBe(false);
});

test("create TIME_OFF: the end date is not before the start date", () => {
  const values = { kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", end_date: "2027-01-04", idempotency_key: key };
  const result = RequestPermohonanCreateSchema.safeParse(values);
  expect(result.success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ ...values, end_date: "2027-01-05" }).success).toBe(true);
});

test("create: a field of another kind is refused", () => {
  const result = RequestPermohonanCreateSchema.safeParse({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", work_date: "2027-01-05", idempotency_key: key });
  expect(result.success).toBe(false);
});

test("create DAY_CHANGE: CUSTOM_HOURS needs both times, DAY_OFF takes none", () => {
  const base = { kind: "DAY_CHANGE", work_date: "2027-01-05", idempotency_key: key };
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, change_kind: "DAY_OFF" }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, change_kind: "DAY_OFF", custom_start: "09:00" }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, change_kind: "CUSTOM_HOURS", custom_start: "09:00" }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, change_kind: "CUSTOM_HOURS", custom_start: "09:00", custom_end: "17:00" }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, change_kind: "CUSTOM_HOURS", custom_start: "9:00", custom_end: "17:00" }).success).toBe(false);
});

test("create ATTENDANCE: needs the date and the kind; the instants carry a zone", () => {
  const base = { kind: "ATTENDANCE", work_date: "2027-01-05", attendance_kind: "FORGOT_CLOCK_OUT", idempotency_key: key };
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, proposed_out: "2027-01-05T10:00:00.000Z" }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, proposed_out: "2027-01-05T10:00:00" }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "ATTENDANCE", work_date: "2027-01-05", idempotency_key: key }).success).toBe(false);
});

// tolock-r1-r1-s18-F1: a `date-time` has seconds.
test("an instant needs seconds: 10:00Z is refused, 10:00:00+07:00 and a fraction are accepted", () => {
  const base = { kind: "ATTENDANCE", work_date: "2027-01-05", attendance_kind: "FORGOT_CLOCK_OUT", idempotency_key: key };
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, proposed_out: "2027-01-05T10:00Z" }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, proposed_out: "2027-01-05T10:00:00+07:00" }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, proposed_out: "2027-01-05T10:00:00.250Z" }).success).toBe(true);
});

// tolock-r1-r1-s18-F2: the length counts code points like the contract.
test("text lengths count code points: five emoji do not reach 10, 1000 emoji fit the limit of 1000", () => {
  const onBehalf = { kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", employee_id: id, idempotency_key: key } as const;
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...onBehalf, on_behalf_reason: "😀".repeat(5) }).success).toBe(false);
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...onBehalf, on_behalf_reason: "😀".repeat(10) }).success).toBe(true);
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...onBehalf, on_behalf_reason: "😀".repeat(1000) }).success).toBe(true);
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...onBehalf, on_behalf_reason: "😀".repeat(1001) }).success).toBe(false);
  const create = { kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key };
  expect(RequestPermohonanCreateSchema.safeParse({ ...create, reason: "😀".repeat(1000) }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...create, reason: "😀".repeat(1001) }).success).toBe(false);
  const decision = { decision: "APPROVE", step_order: 1, idempotency_key: key };
  expect(RequestPermohonanDecisionSchema.safeParse({ ...decision, note: "😀".repeat(500) }).success).toBe(true);
  expect(RequestPermohonanDecisionSchema.safeParse({ ...decision, note: "😀".repeat(501) }).success).toBe(false);
});

test("create: the kind CANCELLATION is not a form kind, an unknown field and a bad key are refused", () => {
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "CANCELLATION", idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key, status: "APPROVED" }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: "x" }).success).toBe(false);
});

test("create: the reason is 1 to 1000 characters and an empty text is refused", () => {
  const base = { kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", idempotency_key: key };
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, reason: "a".repeat(1000) }).success).toBe(true);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, reason: "a".repeat(1001) }).success).toBe(false);
  expect(RequestPermohonanCreateSchema.safeParse({ ...base, reason: "" }).success).toBe(false);
});

test("the unrefined base keeps .pick, .omit, and .extend (FF02)", () => {
  expect(() => RequestPermohonanCreateFieldsSchema.pick({ kind: true })).not.toThrow();
  expect(() => RequestPermohonanCreateFieldsSchema.omit({ reason: true })).not.toThrow();
});

test("preview: no key, per-kind checks apply", () => {
  const ok = RequestPermohonanPreviewSchema.parse({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05" });
  expect(toRequestPermohonanPreview(ok)).toStrictEqual({ kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05" });
  expect(RequestPermohonanPreviewSchema.safeParse({ kind: "TIME_OFF", start_date: "2027-01-05" }).success).toBe(false);
});

test("on behalf: the reason is 10 to 1000 characters (BR11, AC11)", () => {
  const base = { kind: "TIME_OFF", leave_type_id: id, start_date: "2027-01-05", employee_id: id, idempotency_key: key } as const;
  const ok = RequestPermohonanCreateOnBehalfSchema.parse({ ...base, on_behalf_reason: "a".repeat(12) });
  expect(toRequestPermohonanCreateOnBehalf(ok)).toStrictEqual({ ...base, on_behalf_reason: "a".repeat(12) });
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...base, on_behalf_reason: "a".repeat(5) }).success).toBe(false);
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse({ ...base, on_behalf_reason: "a".repeat(1001) }).success).toBe(false);
  expect(RequestPermohonanCreateOnBehalfSchema.safeParse(base).success).toBe(false);
});

test("cancel: only the key; an unknown field is refused", () => {
  expect(RequestPermohonanCancelSchema.safeParse({ idempotency_key: key }).success).toBe(true);
  expect(RequestPermohonanCancelSchema.safeParse({ idempotency_key: key, status: "CANCELLED" }).success).toBe(false);
  expect(RequestPermohonanCancelSchema.safeParse({}).success).toBe(false);
});

test("cancellation: 1 to 732 days, each with a slot", () => {
  const day = { work_date: "2027-01-05", day_part: "FULL" } as const;
  const ok = RequestPermohonanCancellationSchema.parse({ idempotency_key: key, days: [day] });
  expect(toRequestPermohonanCancellation(ok)).toEqual({ idempotency_key: key, days: [day] });
  expect(RequestPermohonanCancellationSchema.safeParse({ idempotency_key: key, days: [] }).success).toBe(false);
  expect(RequestPermohonanCancellationSchema.safeParse({ idempotency_key: key, days: Array.from({ length: 733 }, () => day) }).success).toBe(false);
  expect(RequestPermohonanCancellationSchema.safeParse({ idempotency_key: key, days: [{ work_date: "2027-01-05" }] }).success).toBe(false);
});

test("decision: step_order 1 to 11 is a precondition, the note is optional and not empty (AC29)", () => {
  const ok = RequestPermohonanDecisionSchema.parse({ decision: "APPROVE", step_order: 2, idempotency_key: key });
  expect(toRequestPermohonanDecision(ok)).toEqual({ decision: "APPROVE", step_order: 2, idempotency_key: key });
  expect(RequestPermohonanDecisionSchema.safeParse({ decision: "APPROVE", step_order: 0, idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanDecisionSchema.safeParse({ decision: "APPROVE", step_order: 12, idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanDecisionSchema.safeParse({ decision: "APPROVE", step_order: 1, note: "", idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanDecisionSchema.safeParse({ decision: "APPROVE", step_order: 1, note: "a".repeat(501), idempotency_key: key }).success).toBe(false);
  expect(RequestPermohonanDecisionSchema.safeParse({ decision: "MAYBE", step_order: 1, idempotency_key: key }).success).toBe(false);
});
