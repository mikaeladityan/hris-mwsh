import { test, expect } from "bun:test";
import {
  QueryActivityLogSchema,
  RequestActivityLogSchema,
  ParamActivityLogSchema,
} from "../../modules/application/activity-log/activity-log.schema.js";

test("Query applies defaults and parses boundary values", () => {
  const parsed = QueryActivityLogSchema.parse({ page: "2", take: "50", date_from: "2026-01-01" });
  expect(parsed.page).toBe(2);
  expect(parsed.take).toBe(50);
  expect(parsed.date_from).toBeInstanceOf(Date);
});

test("Query rejects take over 100", () => {
  expect(QueryActivityLogSchema.safeParse({ take: "999" }).success).toBe(false);
});

test("Query rejects unknown activity enum", () => {
  expect(QueryActivityLogSchema.safeParse({ activity: "NOPE" }).success).toBe(false);
});

test("Request accepts olderThan with 365 days", () => {
  expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 365 }).success).toBe(true);
});

test("Request rejects olderThan with days < 365", () => {
  expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 364 }).success).toBe(false);
  expect(RequestActivityLogSchema.safeParse({ mode: "olderThan", days: 0 }).success).toBe(false);
});

test("Request rejects all without days", () => {
  expect(RequestActivityLogSchema.safeParse({ mode: "all" }).success).toBe(false);
});

test("Request rejects unknown mode", () => {
  expect(RequestActivityLogSchema.safeParse({ mode: "wipe" }).success).toBe(false);
});

test("Param requires non-empty jobId", () => {
  expect(ParamActivityLogSchema.safeParse({ jobId: "" }).success).toBe(false);
  expect(ParamActivityLogSchema.safeParse({ jobId: "abc" }).success).toBe(true);
});
