import { describe, expect, test } from "bun:test";
import { RequestMeReauthSchema, RequestMeUsernameSchema, toRequestMeReauth, toRequestMeUsername } from "./me.schema.js";

describe("RequestMeUsernameSchema (BR58)", () => {
  test("a valid username passes and the converter builds the wire body", () => {
    const values = RequestMeUsernameSchema.parse({ username: "man" });
    expect(toRequestMeUsername(values)).toEqual({ username: "man" });
    expect(RequestMeUsernameSchema.safeParse({ username: "ral" }).success).toBe(true);
    expect(RequestMeUsernameSchema.safeParse({ username: "kuj" }).success).toBe(true);
  });

  test("the browser refuses 2 or 4 letters, a digit, upper case, and a space with Indonesian text", () => {
    for (const bad of ["ab", "abcd", "a1b", "123", "Man", "ma n", "ma_", "", "é1é"]) {
      expect(RequestMeUsernameSchema.safeParse({ username: bad }).success, bad).toBe(false);
    }
    const result = RequestMeUsernameSchema.safeParse({ username: "ab1" });
    expect(result.success ? "" : result.error.issues[0]?.message).toBe("Username tepat 3 huruf kecil, a sampai z.");
  });
});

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
