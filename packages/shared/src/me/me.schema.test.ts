import { describe, expect, test } from "bun:test";
import { RequestMeUsernameSchema, toRequestMeUsername } from "./me.schema.js";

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
