import { expect, test } from "bun:test";
import {
  RequestSettingsChangeApproveSchema,
  RequestSettingsChangeRejectSchema,
  toRequestSettingsChangeApprove,
  toRequestSettingsChangeReject,
} from "./change.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";

test("approve: a password and a key pass; the note is optional", () => {
  const body = { password: "rahasia-123", idempotency_key: key };
  expect(RequestSettingsChangeApproveSchema.safeParse(body).success).toBe(true);
  expect(RequestSettingsChangeApproveSchema.safeParse({ ...body, note: "Sudah dicek" }).success).toBe(true);
  expect(toRequestSettingsChangeApprove(RequestSettingsChangeApproveSchema.parse(body))).toMatchObject(body);
});

test("approve: an empty password fails with an Indonesian message on the field", () => {
  const parsed = RequestSettingsChangeApproveSchema.safeParse({ password: "", idempotency_key: key });
  expect(parsed.success).toBe(false);
  if (!parsed.success) {
    expect(parsed.error.issues[0]?.path).toEqual(["password"]);
    expect(parsed.error.issues[0]?.message).toBe("Password wajib diisi");
  }
});

test("approve: a 501-character note or a missing key fails", () => {
  expect(RequestSettingsChangeApproveSchema.safeParse({ password: "x", note: "a".repeat(501), idempotency_key: key }).success).toBe(false);
  expect(RequestSettingsChangeApproveSchema.safeParse({ password: "x" }).success).toBe(false);
});

test("reject: only the key is required", () => {
  expect(RequestSettingsChangeRejectSchema.safeParse({ idempotency_key: key }).success).toBe(true);
  expect(RequestSettingsChangeRejectSchema.safeParse({ note: "Tidak sesuai", idempotency_key: key }).success).toBe(true);
  expect(RequestSettingsChangeRejectSchema.safeParse({ note: "", idempotency_key: key }).success).toBe(false);
  expect(toRequestSettingsChangeReject(RequestSettingsChangeRejectSchema.parse({ idempotency_key: key }))).toEqual({
    note: undefined,
    idempotency_key: key,
  });
});
