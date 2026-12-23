import { describe, test, expect } from "bun:test";
import { RequestMeReauthSchema, toRequestMeReauth } from "./me.schema.ts";

describe("RequestMeReauthSchema (step-up password field)", () => {
  test("keeps the password as typed, spaces included", () => {
    expect(RequestMeReauthSchema.parse({ password: " Abc 123 " })).toEqual({ password: " Abc 123 " });
  });

  test("refuses an empty password and a password over 128 characters", () => {
    expect(RequestMeReauthSchema.safeParse({ password: "" }).success).toBe(false);
    expect(RequestMeReauthSchema.safeParse({ password: "x".repeat(129) }).success).toBe(false);
    expect(RequestMeReauthSchema.safeParse({ password: "x".repeat(128) }).success).toBe(true);
  });

  test("toRequestMeReauth builds the generated request from the parsed form", () => {
    const values = RequestMeReauthSchema.parse({ password: "secret" });

    expect(toRequestMeReauth(values)).toEqual({ password: "secret" });
  });
});
