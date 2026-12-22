import { expect, test } from "bun:test";
import { RequestMePrivacyNoticeAcknowledgementSchema, toRequestMePrivacyNoticeAcknowledgement } from "./acknowledgement.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";
const hash = "a".repeat(64);

test("acknowledgement: version id and a 64 hex hash pass", () => {
  expect(toRequestMePrivacyNoticeAcknowledgement(RequestMePrivacyNoticeAcknowledgementSchema.parse({ version_id: id, content_hash: hash }))).toEqual({
    version_id: id,
    content_hash: hash,
  });
});

test("acknowledgement: a bad hash, a missing field, or an employee id fails (BR12)", () => {
  const parse = (value: object) => RequestMePrivacyNoticeAcknowledgementSchema.safeParse(value).success;
  expect(parse({ version_id: id, content_hash: "A".repeat(64) })).toBe(false);
  expect(parse({ version_id: id, content_hash: "a".repeat(63) })).toBe(false);
  expect(parse({ content_hash: hash })).toBe(false);
  expect(parse({ version_id: "x", content_hash: hash })).toBe(false);
  expect(parse({ version_id: id, content_hash: hash, employee_id: id })).toBe(false);
});
