import { expect, test } from "bun:test";
import { RequestPrivacyNoticeSubmitSchema, toRequestPrivacyNoticeSubmit } from "./submit.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";

test("submit: the idempotency key is required and must be a GUID", () => {
  expect(toRequestPrivacyNoticeSubmit(RequestPrivacyNoticeSubmitSchema.parse({ idempotency_key: key }))).toEqual({ idempotency_key: key });
  expect(RequestPrivacyNoticeSubmitSchema.safeParse({}).success).toBe(false);
  expect(RequestPrivacyNoticeSubmitSchema.safeParse({ idempotency_key: "x" }).success).toBe(false);
  expect(RequestPrivacyNoticeSubmitSchema.safeParse({ idempotency_key: key, extra: 1 }).success).toBe(false);
});
