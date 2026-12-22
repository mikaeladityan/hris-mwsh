import { expect, test } from "bun:test";
import { RequestCalendarChangeRejectSchema, toRequestCalendarChangeReject } from "./decision.schema.js";

test("calendar reject: the reason may be empty and has at most 500 characters", () => {
  expect(toRequestCalendarChangeReject(RequestCalendarChangeRejectSchema.parse({ reason: "" }))).toEqual({ reason: "" });
  expect(RequestCalendarChangeRejectSchema.safeParse({ reason: "a".repeat(500) }).success).toBe(true);
  expect(RequestCalendarChangeRejectSchema.safeParse({ reason: "a".repeat(501) }).success).toBe(false);
  expect(RequestCalendarChangeRejectSchema.safeParse({}).success).toBe(false);
  expect(RequestCalendarChangeRejectSchema.safeParse({ reason: "x", extra: 1 }).success).toBe(false);
});
