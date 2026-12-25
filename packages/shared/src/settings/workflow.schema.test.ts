import { expect, test } from "bun:test";
import {
  RequestSettingsWorkflowStepSchema,
  RequestSettingsWorkflowVersionBaseSchema,
  RequestSettingsWorkflowVersionSchema,
  toRequestSettingsWorkflowVersion,
} from "./workflow.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const companyId = "aaaaaaaa-0000-0000-0000-000000000002";
const step = {
  approver_permission: "settings:approve",
  condition: null,
  time_limit_hours: 72,
  escalation_permission: "company:access:all",
};
const body = {
  company_id: companyId,
  effective_from: "2027-02-01",
  reason: "Tambah langkah",
  steps: [step],
  idempotency_key: key,
};

test("workflow step: a valid step passes", () => {
  expect(RequestSettingsWorkflowStepSchema.safeParse(step).success).toBe(true);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, condition: "amount_over_limit" }).success).toBe(true);
});

test("workflow step: the time limit runs from 1 to 720 hours and must be a whole number", () => {
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, time_limit_hours: 1 }).success).toBe(true);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, time_limit_hours: 720 }).success).toBe(true);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, time_limit_hours: 0 }).success).toBe(false);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, time_limit_hours: 721 }).success).toBe(false);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, time_limit_hours: 1.5 }).success).toBe(false);
});

test("workflow step: an empty approver or escalation key fails on its field", () => {
  const approver = RequestSettingsWorkflowStepSchema.safeParse({ ...step, approver_permission: "" });
  expect(approver.success).toBe(false);
  if (!approver.success) expect(approver.error.issues[0]?.path).toEqual(["approver_permission"]);
  expect(RequestSettingsWorkflowStepSchema.safeParse({ ...step, escalation_permission: "" }).success).toBe(false);
});

test("workflow step kind: PERMISSION needs a key, ATASAN needs none (amendment A3)", () => {
  const parse = (value: unknown) => RequestSettingsWorkflowStepSchema.safeParse(value);
  expect(parse({ ...step, approver_kind: "PERMISSION" }).success).toBe(true);
  expect(parse({ ...step, approver_kind: "ATASAN", approver_permission: null }).success).toBe(true);
  expect(parse({ ...step, approver_permission: null }).success).toBe(false);
  expect(parse({ ...step, approver_kind: "PERMISSION", approver_permission: null }).success).toBe(false);
  const atasanWithKey = parse({ ...step, approver_kind: "ATASAN" });
  expect(atasanWithKey.success).toBe(false);
  if (!atasanWithKey.success) expect(atasanWithKey.error.issues[0]?.path).toEqual(["approver_permission"]);
  expect(parse({ ...step, approver_kind: "KEY" }).success).toBe(false);
});

test("workflow version: an ATASAN step is carried in the request", () => {
  const atasan = { ...step, approver_kind: "ATASAN" as const, approver_permission: null };
  const built = toRequestSettingsWorkflowVersion(RequestSettingsWorkflowVersionSchema.parse({ ...body, steps: [atasan] }));
  expect(built.steps[0]).toEqual(atasan);
});

test("workflow version: one company or all companies (null) passes", () => {
  expect(RequestSettingsWorkflowVersionSchema.safeParse(body).success).toBe(true);
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, company_id: null }).success).toBe(true);
});

test("workflow version: one to ten steps pass; none or eleven fail", () => {
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, steps: Array.from({ length: 10 }, () => step) }).success).toBe(true);
  const none = RequestSettingsWorkflowVersionSchema.safeParse({ ...body, steps: [] });
  expect(none.success).toBe(false);
  if (!none.success) expect(none.error.issues[0]?.message).toBe("Minimal satu langkah");
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, steps: Array.from({ length: 11 }, () => step) }).success).toBe(false);
});

test("workflow version: a step error names its row in the path", () => {
  const parsed = RequestSettingsWorkflowVersionSchema.safeParse({ ...body, steps: [step, { ...step, time_limit_hours: 0 }] });
  expect(parsed.success).toBe(false);
  if (!parsed.success) expect(parsed.error.issues[0]?.path).toEqual(["steps", 1, "time_limit_hours"]);
});

test("workflow version: a missing reason, a bad date, or an unknown key fails", () => {
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, reason: "" }).success).toBe(false);
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, effective_from: "2027-13-01" }).success).toBe(false);
  expect(RequestSettingsWorkflowVersionSchema.safeParse({ ...body, extra: 1 }).success).toBe(false);
});

test("workflow version: the base schema can be extended, and the converter builds the request", () => {
  expect(RequestSettingsWorkflowVersionBaseSchema.extend({ extra: RequestSettingsWorkflowVersionBaseSchema.shape.reason }).shape.extra).toBeDefined();
  expect(toRequestSettingsWorkflowVersion(RequestSettingsWorkflowVersionSchema.parse(body))).toEqual(body);
});
