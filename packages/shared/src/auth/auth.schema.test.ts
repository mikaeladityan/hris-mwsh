import { describe, test, expect } from "bun:test";
import {
  RequestAuthLinkRedeemFieldsSchema,
  RequestAuthLinkRedeemSchema,
  RequestLoginSchema,
  toRequestAuthLinkRedeem,
  toRequestLogin,
} from "./auth.schema.ts";

describe("RequestAuthLinkRedeemSchema (activation page, AA-BR7)", () => {
  const valid = { password: "Abcdef1!", password_confirm: "Abcdef1!" };

  test("accepts a password that meets the policy and matches the confirm field", () => {
    expect(RequestAuthLinkRedeemSchema.safeParse(valid).success).toBe(true);
  });

  test("refuses each missing class: upper-case, lower-case, digit, special character, and length 7", () => {
    for (const password of ["abcdef1!", "ABCDEF1!", "Abcdefg!", "Abcdefg1", "Abcde1!"]) {
      expect(RequestAuthLinkRedeemSchema.safeParse({ password, password_confirm: password }).success).toBe(false);
    }
  });

  test("refuses a password over 128 characters", () => {
    const password = `Aa1!${"x".repeat(125)}`;
    expect(RequestAuthLinkRedeemSchema.safeParse({ password, password_confirm: password }).success).toBe(false);
  });

  test("refuses a confirm field that differs and reports it on password_confirm", () => {
    const result = RequestAuthLinkRedeemSchema.safeParse({ ...valid, password_confirm: "Abcdef1?" });
    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues[0]?.path).toEqual(["password_confirm"]);
  });

  test("the unrefined base still supports .pick", () => {
    expect(RequestAuthLinkRedeemFieldsSchema.pick({ password: true }).safeParse({ password: "Abcdef1!" }).success).toBe(true);
  });

  test("toRequestAuthLinkRedeem sends the fragment token and the password, never the confirm field", () => {
    const token = "a".repeat(43);
    expect(toRequestAuthLinkRedeem(token, RequestAuthLinkRedeemSchema.parse(valid))).toEqual({ token, password: "Abcdef1!" });
  });
});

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

  test("LF-AC1: refuses white space inside the identifier with a field message", () => {
    const message = "Email, nomor karyawan, atau username tidak boleh berisi spasi";
    for (const identifier of ["staff. name@example.com", "staff\tname@example.com", "staff\u00a0name@example.com", "a @b.co", "a@ b.co", "MDL 202612220001"]) {
      const result = RequestLoginSchema.safeParse({ identifier, password: "x" });
      expect(result.success).toBe(false);
      expect(result.error?.issues.map((issue) => issue.message)).toEqual([message]);
      expect(result.error?.issues[0]?.path).toEqual(["identifier"]);
    }
  });

  test("LF-AC2: white space at the edges is still trimmed and accepted (BR57)", () => {
    for (const identifier of ["  a@b.co  ", "\ta@b.co\n", "\u00a0a@b.co\u00a0"]) {
      expect(RequestLoginSchema.parse({ identifier, password: "x" }).identifier).toBe("a@b.co");
    }
  });

  test("toRequestLogin builds the generated request with identifier and no email", () => {
    const values = RequestLoginSchema.parse({ identifier: "A@B.co", password: "secret" });

    expect(toRequestLogin(values)).toEqual({ identifier: "a@b.co", password: "secret" });
  });
});
