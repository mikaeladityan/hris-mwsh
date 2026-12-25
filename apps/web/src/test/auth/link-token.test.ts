import { describe, expect, it } from "vitest";
import { parseLinkToken } from "@/features/auth/link-token";
import { LOGIN_NOTICES, LINK_NOTICE_TEXT, isLinkNotice, LoginNoticeSchema } from "@/features/auth/login-notice";

const TOKEN = "Ab3_-".repeat(8) + "xyz"; // 43 URL-safe characters

describe("parseLinkToken (AA-AC26)", () => {
  it("reads the token of the fragment #t=<token>", () => {
    expect(TOKEN).toHaveLength(43);
    expect(parseLinkToken(`#t=${TOKEN}`)).toBe(TOKEN);
  });

  it("returns null for a missing, empty, or wrong fragment", () => {
    for (const hash of ["", "#", "#t=", "#x=" + TOKEN, "#" + TOKEN, `#t=${TOKEN}&x=1`]) {
      expect(parseLinkToken(hash)).toBeNull();
    }
  });

  it("returns null for a token with the wrong length or characters", () => {
    expect(parseLinkToken(`#t=${TOKEN.slice(1)}`)).toBeNull();
    expect(parseLinkToken(`#t=${TOKEN}A`)).toBeNull();
    expect(parseLinkToken(`#t=${TOKEN.slice(1)}!`)).toBeNull();
  });
});

describe("login notices link_done and link_done_pending (AA-AC5)", () => {
  it("join the fixed notice enum", () => {
    expect(LOGIN_NOTICES).toContain("link_done");
    expect(LOGIN_NOTICES).toContain("link_done_pending");
    expect(LoginNoticeSchema.safeParse("link_done").success).toBe(true);
    expect(LoginNoticeSchema.safeParse("<script>").success).toBe(false);
  });

  it("have the text of ui.md and show no date, email, or name", () => {
    expect(LINK_NOTICE_TEXT.link_done).toEqual({
      title: "Kata sandi disimpan",
      body: "Masuk dengan nomor karyawan atau email dan kata sandi baru.",
    });
    expect(LINK_NOTICE_TEXT.link_done_pending).toEqual({
      title: "Kata sandi disimpan",
      body: "Akun Anda aktif pada tanggal masuk. Setelah itu, masuk dengan nomor karyawan atau email.",
    });
  });

  it("isLinkNotice accepts only the two values", () => {
    expect(isLinkNotice("link_done")).toBe(true);
    expect(isLinkNotice("link_done_pending")).toBe(true);
    expect(isLinkNotice("idle")).toBe(false);
    expect(isLinkNotice(undefined)).toBe(false);
  });
});
