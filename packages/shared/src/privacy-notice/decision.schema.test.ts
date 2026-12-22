import { expect, test } from "bun:test";
import { RequestPrivacyNoticeRejectSchema, toRequestPrivacyNoticeReject } from "./decision.schema.js";

test("privacy notice reject: the reason is required, 1 to 500 characters", () => {
  expect(toRequestPrivacyNoticeReject(RequestPrivacyNoticeRejectSchema.parse({ reason: "Redaksi kurang jelas" }))).toEqual({
    reason: "Redaksi kurang jelas",
  });
  expect(RequestPrivacyNoticeRejectSchema.safeParse({ reason: "" }).success).toBe(false);
  expect(RequestPrivacyNoticeRejectSchema.safeParse({}).success).toBe(false);
  expect(RequestPrivacyNoticeRejectSchema.safeParse({ reason: "a".repeat(501) }).success).toBe(false);
});
