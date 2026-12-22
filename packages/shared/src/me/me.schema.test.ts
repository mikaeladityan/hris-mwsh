import { describe, expect, test } from "bun:test";
import { RequestMeUsernameSchema, toRequestMeUsername } from "./me.schema.js";

describe("RequestMeUsernameSchema (BR58)", () => {
  test("a valid username passes and the converter builds the wire body", () => {
    const values = RequestMeUsernameSchema.parse({ username: "budi.santoso".replace(".", "") });
    expect(toRequestMeUsername(values)).toEqual({ username: "budisantoso" });
    expect(RequestMeUsernameSchema.safeParse({ username: "a1b" }).success).toBe(true);
  });

  test("the browser refuses a short, long, upper-case, or digit-first value with Indonesian text", () => {
    expect(RequestMeUsernameSchema.safeParse({ username: "ab" }).success).toBe(false);
    expect(RequestMeUsernameSchema.safeParse({ username: "a".repeat(31) }).success).toBe(false);
    expect(RequestMeUsernameSchema.safeParse({ username: "Budi" }).success).toBe(false);
    expect(RequestMeUsernameSchema.safeParse({ username: "1budi" }).success).toBe(false);
    expect(RequestMeUsernameSchema.safeParse({ username: "bu di" }).success).toBe(false);
    const result = RequestMeUsernameSchema.safeParse({ username: "1budi" });
    expect(result.success ? "" : result.error.issues[0]?.message).toBe("Username 3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.");
  });
});
