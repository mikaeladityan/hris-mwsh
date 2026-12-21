import { describe, test, expect } from "bun:test";
import { RequestLoginSchema, toRequestLogin } from "./auth.schema.ts";

describe("RequestLoginSchema (sign-in form)", () => {
  test("lower-cases the email and keeps the password as typed", () => {
    expect(RequestLoginSchema.parse({ email: "Staff@Example.COM", password: "Abc 123" })).toEqual({
      email: "staff@example.com",
      password: "Abc 123",
    });
  });

  test("refuses a malformed email, an empty password, and a password over 128 characters", () => {
    expect(RequestLoginSchema.safeParse({ email: "nope", password: "x" }).success).toBe(false);
    expect(RequestLoginSchema.safeParse({ email: "a@b.co", password: "" }).success).toBe(false);
    expect(RequestLoginSchema.safeParse({ email: "a@b.co", password: "x".repeat(129) }).success).toBe(false);
  });

  test("toRequestLogin builds the generated request from the parsed form", () => {
    const values = RequestLoginSchema.parse({ email: "A@B.co", password: "secret" });

    expect(toRequestLogin(values)).toEqual({ email: "a@b.co", password: "secret" });
  });
});
