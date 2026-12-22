import { expect, test } from "bun:test";
import {
  RequestScheduleBulkFillBaseSchema,
  RequestScheduleBulkFillSchema,
  RequestScheduleEntriesSaveSchema,
  RequestScheduleRosterCorrectionSchema,
  RequestScheduleRosterCreateSchema,
  RequestScheduleRosterSubmitSchema,
  ScheduleCellValueSchema,
  toRequestScheduleBulkFill,
  toRequestScheduleEntriesSave,
  toRequestScheduleRosterCorrection,
  toRequestScheduleRosterCreate,
  toRequestScheduleRosterSubmit,
} from "./roster.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";
const other = "aaaaaaaa-0000-0000-0000-000000000003";

test("roster create defaults copy_previous to false", () => {
  const body = toRequestScheduleRosterCreate(RequestScheduleRosterCreateSchema.parse({ location_id: id, period_start: "2027-03-08", idempotency_key: key }));
  expect(body.copy_previous).toBe(false);
});

test("AC62: an entry save with two entries of one employee and date fails and saves nothing", () => {
  const entries = [
    { employee_id: id, work_date: "2027-03-09", shift_code: "I" },
    { employee_id: id, work_date: "2027-03-09", shift_code: null },
  ];
  const result = RequestScheduleEntriesSaveSchema.safeParse({ idempotency_key: key, row_version: 1, entries });
  expect(result.success).toBe(false);
  if (!result.success) expect(result.error.issues[0]?.path).toEqual(["entries", 1]);
});

test("an entry save keeps a null shift code as an explicit day off", () => {
  const parsed = RequestScheduleEntriesSaveSchema.parse({
    idempotency_key: key,
    row_version: 3,
    entries: [
      { employee_id: id, work_date: "2027-03-09", shift_code: "III" },
      { employee_id: other, work_date: "2027-03-09", shift_code: null },
    ],
  });
  expect(toRequestScheduleEntriesSave(parsed).entries.map((entry) => entry.shift_code)).toEqual(["III", null]);
});

test("a cell value SHIFT needs a code; DAY_OFF and FOLLOW_PATTERN take none", () => {
  expect(ScheduleCellValueSchema.safeParse({ kind: "SHIFT" }).success).toBe(false);
  expect(ScheduleCellValueSchema.safeParse({ kind: "DAY_OFF", shift_code: "I" }).success).toBe(false);
  expect(ScheduleCellValueSchema.safeParse({ kind: "FOLLOW_PATTERN" }).success).toBe(true);
  expect(ScheduleCellValueSchema.parse({ kind: "SHIFT", shift_code: "I" })).toEqual({ kind: "SHIFT", shift_code: "I" });
});

test("AC75: a bulk fill sends the value with a null code for a day off", () => {
  const parsed = RequestScheduleBulkFillSchema.parse({
    idempotency_key: key,
    location_id: id,
    from_period_start: "2027-03-08",
    until_date: "2027-04-04",
    employee_ids: [id, other],
    weekdays: [1, 2, 3, 4, 5],
    value: { kind: "DAY_OFF" },
    dry_run: true,
  });
  const body = toRequestScheduleBulkFill(parsed);
  expect(body.value).toEqual({ kind: "DAY_OFF", shift_code: null });
  expect(body.dry_run).toBe(true);
});

test("a bulk fill needs an employee, a weekday, and an end date that is not before the start", () => {
  const valid = { idempotency_key: key, location_id: id, from_period_start: "2027-03-08", until_date: "2027-04-04", employee_ids: [id], weekdays: [1], value: { kind: "FOLLOW_PATTERN" }, dry_run: false };
  expect(RequestScheduleBulkFillSchema.safeParse({ ...valid, employee_ids: [] }).success).toBe(false);
  expect(RequestScheduleBulkFillSchema.safeParse({ ...valid, weekdays: [] }).success).toBe(false);
  expect(RequestScheduleBulkFillSchema.safeParse({ ...valid, until_date: "2027-03-01" }).success).toBe(false);
  expect(Object.keys(RequestScheduleBulkFillBaseSchema.extend({ extra: RequestScheduleBulkFillBaseSchema.shape.dry_run }).shape)).toContain("extra");
});

test("AB8: a submit reason must not be empty, and only a WARN rule can hold one", () => {
  expect(RequestScheduleRosterSubmitSchema.safeParse({ row_version: 1, warn_reasons: [{ rule_code: "MIN_REST", reason: "" }] }).success).toBe(false);
  expect(RequestScheduleRosterSubmitSchema.safeParse({ row_version: 1, warn_reasons: [{ rule_code: "OVERLAP", reason: "x" }] }).success).toBe(false);
  const body = toRequestScheduleRosterSubmit(RequestScheduleRosterSubmitSchema.parse({ row_version: 1, warn_reasons: [{ rule_code: "MIN_REST", reason: "Tutup toko lebih awal" }] }));
  expect(body.warn_reasons).toEqual([{ rule_code: "MIN_REST", reason: "Tutup toko lebih awal" }]);
});

test("AC36: a correction needs a reason", () => {
  const input = { idempotency_key: key, employee_id: id, work_date: "2027-03-03", value: { kind: "SHIFT", shift_code: "II" }, reason: "" };
  expect(RequestScheduleRosterCorrectionSchema.safeParse(input).success).toBe(false);
  const body = toRequestScheduleRosterCorrection(RequestScheduleRosterCorrectionSchema.parse({ ...input, reason: "Tukar shift" }));
  expect(body.value).toEqual({ kind: "SHIFT", shift_code: "II" });
});
