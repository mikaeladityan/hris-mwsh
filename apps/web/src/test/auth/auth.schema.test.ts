import { describe, expect, it } from "vitest";
import { RequestLoginSchema } from "@/features/auth/auth.schema";

describe("RequestLoginSchema", () => {
  it("accepts a valid email + password", () => {
    const r = RequestLoginSchema.safeParse({ email: "a@b.com", password: "x" });
    expect(r.success).toBe(true);
  });

  it("rejects an invalid email", () => {
    const r = RequestLoginSchema.safeParse({ email: "not-an-email", password: "x" });
    expect(r.success).toBe(false);
  });

  it("rejects an empty password (min 1)", () => {
    const r = RequestLoginSchema.safeParse({ email: "a@b.com", password: "" });
    expect(r.success).toBe(false);
  });
});
