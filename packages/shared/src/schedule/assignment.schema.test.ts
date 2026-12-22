import { expect, test } from "bun:test";
import {
  RequestScheduleAssignmentCancelSchema,
  RequestScheduleAssignmentCreateBaseSchema,
  RequestScheduleAssignmentCreateSchema,
  RequestScheduleAssignmentEndSchema,
  ScheduleAssignmentFormBaseSchema,
  ScheduleAssignmentFormSchema,
  toRequestScheduleAssignmentCreate,
} from "./assignment.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";

const body = { pattern_id: id, target_level: "LOCATION" as const, target_id: id, valid_from: "2027-03-11", idempotency_key: key };

test("a LOCATION assignment sends the target and a null end", () => {
  expect(toRequestScheduleAssignmentCreate(RequestScheduleAssignmentCreateSchema.parse(body))).toEqual({ ...body, valid_until: null });
});

test("a COMPANY assignment sends a null target and refuses one", () => {
  const company = toRequestScheduleAssignmentCreate(RequestScheduleAssignmentCreateSchema.parse({ ...body, target_level: "COMPANY", target_id: "" }));
  expect(company.target_id).toBeNull();
  expect(RequestScheduleAssignmentCreateSchema.safeParse({ ...body, target_level: "COMPANY" }).success).toBe(false);
});

test("every other level needs a target", () => {
  const result = RequestScheduleAssignmentCreateSchema.safeParse({ ...body, target_id: "" });
  expect(result.success).toBe(false);
  if (!result.success) expect(result.error.issues[0]?.path).toEqual(["target_id"]);
});

test("an end date that is not after the start date fails", () => {
  const result = RequestScheduleAssignmentCreateSchema.safeParse({ ...body, valid_until: "2027-03-11" });
  expect(result.success).toBe(false);
  if (!result.success) expect(result.error.issues[0]?.path).toEqual(["valid_until"]);
  expect(RequestScheduleAssignmentCreateSchema.safeParse({ ...body, valid_until: "2027-04-01" }).success).toBe(true);
});

test("the unrefined base stays exported and extendable (FF02)", () => {
  expect(Object.keys(RequestScheduleAssignmentCreateBaseSchema.extend({ extra: RequestScheduleAssignmentCreateBaseSchema.shape.target_id }).shape)).toContain("extra");
});

test("the assignment form schema has no idempotency key and keeps the target and date checks", () => {
  const form = { pattern_id: id, target_level: "LOCATION" as const, target_id: id, valid_from: "2027-03-11" };
  expect("idempotency_key" in ScheduleAssignmentFormBaseSchema.shape).toBe(false);
  expect(ScheduleAssignmentFormSchema.safeParse(form).success).toBe(true);
  expect(ScheduleAssignmentFormSchema.safeParse({ ...form, target_id: "" }).success).toBe(false);
  expect(ScheduleAssignmentFormSchema.safeParse({ ...form, valid_until: "2027-03-11" }).success).toBe(false);
  expect(Object.keys(ScheduleAssignmentFormBaseSchema.extend({ extra: ScheduleAssignmentFormBaseSchema.shape.pattern_id }).shape)).toContain("extra");
  expect(RequestScheduleAssignmentCreateSchema.safeParse(form).success).toBe(false);
});

test("end needs a date and cancel needs a reason", () => {
  expect(RequestScheduleAssignmentEndSchema.safeParse({ valid_until: "2027-13-01" }).success).toBe(false);
  expect(RequestScheduleAssignmentEndSchema.safeParse({ valid_until: "2027-04-01" }).success).toBe(true);
  expect(RequestScheduleAssignmentCancelSchema.safeParse({ reason: "" }).success).toBe(false);
});
