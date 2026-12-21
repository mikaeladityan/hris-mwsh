import { describe, expect, test } from "bun:test";
import { ResponseSignatureSchema } from "./signature.schema.js";

const valid = {
  id: "7f1c2a9e-4b7d-4f6a-9a51-0c3e2d1b8f00",
  url: "https://cdn.example.com/signatures/acc/uuid.webp?X-Amz-Signature=abc",
  created_at: "2026-10-13T08:00:00.000Z",
};

describe("ResponseSignatureSchema", () => {
  test("parses a valid wire payload and converts created_at to Date", () => {
    const parsed = ResponseSignatureSchema.parse(valid);
    expect(parsed.id).toBe(valid.id);
    expect(parsed.url).toBe(valid.url);
    expect(parsed.created_at).toBeInstanceOf(Date);
    expect(parsed.created_at.toISOString()).toBe(valid.created_at);
  });

  test("accepts a native Date for created_at", () => {
    const parsed = ResponseSignatureSchema.parse({ ...valid, created_at: new Date(valid.created_at) });
    expect(parsed.created_at.toISOString()).toBe(valid.created_at);
  });

  test("nullable variant accepts null (no active signature)", () => {
    expect(ResponseSignatureSchema.nullable().parse(null)).toBeNull();
  });

  test("rejects a non-uuid id", () => {
    expect(ResponseSignatureSchema.safeParse({ ...valid, id: "abc" }).success).toBe(false);
  });

  test("rejects an empty url", () => {
    expect(ResponseSignatureSchema.safeParse({ ...valid, url: "" }).success).toBe(false);
  });

  test("rejects an invalid date", () => {
    expect(ResponseSignatureSchema.safeParse({ ...valid, created_at: "not-a-date" }).success).toBe(false);
  });
});
