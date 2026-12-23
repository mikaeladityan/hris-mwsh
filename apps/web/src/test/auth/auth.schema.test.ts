import { describe, expect, it } from "vitest";
import { RequestLoginSchema } from "@/features/auth/auth.schema";

describe("RequestLoginSchema", () => {
  it("accepts an email, an employee number, or a username with a password", () => {
    for (const identifier of ["a@b.com", "MDL202612220001", "budisantoso"]) {
      expect(RequestLoginSchema.safeParse({ identifier, password: "x" }).success).toBe(true);
    }
  });

  it("rejects an empty identifier", () => {
    expect(RequestLoginSchema.safeParse({ identifier: "", password: "x" }).success).toBe(false);
  });

  it("rejects an empty password (min 1)", () => {
    expect(RequestLoginSchema.safeParse({ identifier: "a@b.com", password: "" }).success).toBe(false);
  });
});
