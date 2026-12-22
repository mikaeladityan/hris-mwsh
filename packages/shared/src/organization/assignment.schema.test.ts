import { expect, test } from "bun:test";
import {
  RequestAssignmentCancelSchema,
  RequestAssignmentCreateSchema,
  toRequestAssignmentCancel,
  toRequestAssignmentCreate,
} from "./assignment.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";

const body = {
  assignment_type_id: id,
  start_date: "2026-12-22",
  division_id: id,
  position_id: id,
  location_id: id,
  employee_type_id: id,
  work_arrangement_id: id,
  idempotency_key: key,
};

test("assignment create: the required fields pass; the optional end date and manager become null", () => {
  expect(toRequestAssignmentCreate(RequestAssignmentCreateSchema.parse(body))).toEqual({ ...body, end_date: null, manager_id: null });
});

test("assignment create: an end date that is not after the start date fails", () => {
  const same = RequestAssignmentCreateSchema.safeParse({ ...body, end_date: "2026-12-22" });
  expect(same.success).toBe(false);
  if (!same.success) expect(same.error.issues[0]?.path).toEqual(["end_date"]);
  expect(RequestAssignmentCreateSchema.safeParse({ ...body, end_date: "2026-12-01" }).success).toBe(false);
  expect(RequestAssignmentCreateSchema.safeParse({ ...body, end_date: "2026-12-23" }).success).toBe(true);
});

test("assignment create: a priority key or a bad id fails", () => {
  expect(RequestAssignmentCreateSchema.safeParse({ ...body, priority: 1 }).success).toBe(false);
  expect(RequestAssignmentCreateSchema.safeParse({ ...body, division_id: "x" }).success).toBe(false);
  expect(RequestAssignmentCreateSchema.safeParse({ ...body, start_date: "2026-13-01" }).success).toBe(false);
});

test("assignment cancel: the reason is required, 1 to 500 characters", () => {
  expect(toRequestAssignmentCancel(RequestAssignmentCancelSchema.parse({ reason: "Salah input" }))).toEqual({ reason: "Salah input" });
  expect(RequestAssignmentCancelSchema.safeParse({ reason: "" }).success).toBe(false);
  expect(RequestAssignmentCancelSchema.safeParse({}).success).toBe(false);
  expect(RequestAssignmentCancelSchema.safeParse({ reason: "a".repeat(501) }).success).toBe(false);
});
