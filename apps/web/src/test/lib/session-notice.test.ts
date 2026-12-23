// T11 (session persistence): the fixed list that maps an API reason code to a login notice (SP-BR17, FS04).
import { describe, expect, it } from "vitest";
import { loginPathForSessionCode, noticeForSessionCode, SESSION_NOTICES } from "@/lib/session-notice";

describe("noticeForSessionCode", () => {
  it.each([
    ["SESSION_IDLE_EXPIRED", "idle"],
    ["SESSION_ABSOLUTE_EXPIRED", "expired"],
    ["SESSION_REMOTE_ENDED", "ended"],
    ["SESSION_PASSWORD_CHANGED", "password_changed"],
    ["SESSION_REUSE", "security"],
    ["SESSION_ENDED", "expired"],
  ])("maps %s to %s", (code, notice) => {
    expect(noticeForSessionCode(code)).toBe(notice);
  });

  it("returns undefined for an unknown code, an empty value, and a value that is not a string", () => {
    expect(noticeForSessionCode("UNAUTHORIZED")).toBeUndefined();
    expect(noticeForSessionCode("")).toBeUndefined();
    expect(noticeForSessionCode(undefined)).toBeUndefined();
    expect(noticeForSessionCode(42)).toBeUndefined();
  });

  it("never returns user text: every result is one of the five fixed enum values", () => {
    expect([...SESSION_NOTICES].sort()).toEqual(["ended", "expired", "idle", "password_changed", "security"]);
    expect(noticeForSessionCode("<script>")).toBeUndefined();
  });
});

describe("loginPathForSessionCode", () => {
  it("builds a fixed path with the notice enum, and no free text", () => {
    expect(loginPathForSessionCode("SESSION_IDLE_EXPIRED")).toBe("/login?notice=idle");
    expect(loginPathForSessionCode("SESSION_REUSE")).toBe("/login?notice=security");
  });

  it("returns undefined when the code has no notice", () => {
    expect(loginPathForSessionCode("whatever")).toBeUndefined();
  });
});
