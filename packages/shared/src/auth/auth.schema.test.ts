import { describe, test, expect } from "bun:test";
import { RequestLoginSchema, toRequestLogin } from "./auth.schema.ts";

describe("RequestLoginSchema (sign-in form, BR43, BR58)", () => {
  test("trims and lower-cases the identifier and keeps the password as typed", () => {
    expect(RequestLoginSchema.parse({ identifier: "  Staff@Example.COM ", password: "Abc 123" })).toEqual({
      identifier: "staff@example.com",
      password: "Abc 123",
    });
  });

  test("accepts an email, an employee number, and a username", () => {
    for (const identifier of ["a@b.co", "MDL202612220001", "budisantoso"]) {
      expect(RequestLoginSchema.safeParse({ identifier, password: "x" }).success).toBe(true);
    }
  });

  test("refuses an empty identifier, an identifier over 100 characters, an empty password, and a password over 128 characters", () => {
    expect(RequestLoginSchema.safeParse({ identifier: "   ", password: "x" }).success).toBe(false);
    expect(RequestLoginSchema.safeParse({ identifier: "a".repeat(101), password: "x" }).success).toBe(false);
    expect(RequestLoginSchema.safeParse({ identifier: "a@b.co", password: "" }).success).toBe(false);
    expect(RequestLoginSchema.safeParse({ identifier: "a@b.co", password: "x".repeat(129) }).success).toBe(false);
  });

  test("toRequestLogin builds the generated request with identifier and no email", () => {
    const values = RequestLoginSchema.parse({ identifier: "A@B.co", password: "secret" });

    expect(toRequestLogin(values)).toEqual({ identifier: "a@b.co", password: "secret" });
  });
});
