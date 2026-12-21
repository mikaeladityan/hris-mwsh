import { describe, expect, it } from "vitest";
import { RequestLoginSchema, RequestRefreshSchema, ResponseAuthMeSchema } from "@/features/auth/auth.schema";

const ME_ACCOUNT = {
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "staff",
  permissions: ["item:rm-issuance:read"],
  profile: { first_name: "Mika", last_name: null, photo: null },
  created_at: "2026-11-30T00:00:00.000Z",
};

describe("ResponseAuthMeSchema (BR5, web side)", () => {
  it("keeps account.features.rm_issuance_enabled from the /me answer", () => {
    const parsed = ResponseAuthMeSchema.parse({ account: { ...ME_ACCOUNT, features: { rm_issuance_enabled: true } } });
    expect(parsed.account.features?.rm_issuance_enabled).toBe(true);
  });

  it("accepts an answer without features: the web reads a missing flag as false", () => {
    const parsed = ResponseAuthMeSchema.parse({ account: ME_ACCOUNT });
    expect(parsed.account.features?.rm_issuance_enabled === true).toBe(false);
  });

  it("rejects a flag that is not a boolean", () => {
    expect(ResponseAuthMeSchema.safeParse({ account: { ...ME_ACCOUNT, features: { rm_issuance_enabled: "yes" } } }).success).toBe(false);
  });
});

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

describe("RequestRefreshSchema", () => {
  it("accepts an empty object (refreshToken optional → cookie fallback)", () => {
    expect(RequestRefreshSchema.safeParse({}).success).toBe(true);
  });

  it("rejects an empty-string refreshToken (min 1 when present)", () => {
    expect(RequestRefreshSchema.safeParse({ refreshToken: "" }).success).toBe(false);
  });
});
