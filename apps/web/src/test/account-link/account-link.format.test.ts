import { describe, expect, it } from "vitest";
import { accountLinkErrorMessage } from "@/components/account-link/account-link.messages";
import {
  accountStateLines,
  buildWhatsAppUrl,
  formatLinkDate,
  formatLinkDateTime,
} from "@/components/account-link/account-link.format";
import { ApiClientError } from "@/lib/api-error";

describe("formatLinkDate and formatLinkDateTime (WIB, Indonesian)", () => {
  it("writes the day, month name, and year; the time uses a dot", () => {
    expect(formatLinkDate("2026-12-31T03:00:00Z")).toBe("31 Desember 2026");
    expect(formatLinkDateTime("2026-12-31T03:00:00Z")).toBe("31 Desember 2026, 10.00");
  });
});

describe("accountStateLines (AA-AC28, equal for activation and reset)", () => {
  const live = { link_state: "LIVE" as const, link_expires_at: "2026-12-31T03:00:00Z" };

  it("shows the four states", () => {
    expect(accountStateLines({ link_state: "NONE", activated_at: null })).toEqual(["Belum diaktivasi"]);
    expect(accountStateLines({ ...live, activated_at: null })).toEqual(["Tautan berlaku sampai 31 Desember 2026"]);
    expect(accountStateLines({ link_state: "EXPIRED", activated_at: null })).toEqual(["Tautan kedaluwarsa"]);
    expect(accountStateLines({ link_state: "NONE", activated_at: "2026-12-20T03:00:00Z" })).toEqual(["Aktif sejak 20 Desember 2026"]);
  });

  it("adds a second line for an activated account with a live or expired reset link", () => {
    expect(accountStateLines({ ...live, activated_at: "2026-12-20T03:00:00Z" })).toEqual([
      "Aktif sejak 20 Desember 2026",
      "Tautan berlaku sampai 31 Desember 2026",
    ]);
    expect(accountStateLines({ link_state: "EXPIRED", activated_at: "2026-12-20T03:00:00Z" })).toEqual([
      "Aktif sejak 20 Desember 2026",
      "Tautan kedaluwarsa",
    ]);
  });

  it("does not name the purpose, and treats absent fields as no link and not activated", () => {
    expect(accountStateLines({ ...live, link_purpose: "RESET" } as never).join(" ")).not.toMatch(/aktivasi|reset/i);
    expect(accountStateLines({})).toEqual(["Belum diaktivasi"]);
  });
});

describe("buildWhatsAppUrl (AA-AC18)", () => {
  const base = { link: "https://hris.example/aktivasi#t=abc", name: "Budi", expiresAt: "2026-12-31T03:00:00Z" };

  it("returns null without a number", () => {
    expect(buildWhatsAppUrl({ ...base, number: null, purpose: "ACTIVATE" })).toBeNull();
    expect(buildWhatsAppUrl({ ...base, number: "", purpose: "ACTIVATE" })).toBeNull();
  });

  it("opens wa.me with the digits and the activation wording", () => {
    const url = buildWhatsAppUrl({ ...base, number: "628123456789", purpose: "ACTIVATE" });
    expect(url).not.toBeNull();
    const parsed = new URL(url ?? "");
    expect(parsed.origin + parsed.pathname).toBe("https://wa.me/628123456789");
    expect(parsed.searchParams.get("text")).toBe(
      "Halo Budi. Ini tautan untuk mengatur kata sandi akun HRIS Anda: https://hris.example/aktivasi#t=abc Tautan berlaku sampai 31 Desember 2026, 10.00. Jangan teruskan tautan ini kepada siapa pun.",
    );
  });

  it("uses the reset wording for a RESET link", () => {
    const url = buildWhatsAppUrl({ ...base, number: "628123456789", purpose: "RESET" });
    expect(new URL(url ?? "").searchParams.get("text")).toContain("Ini tautan untuk mengatur ulang kata sandi akun HRIS Anda:");
  });
});

describe("accountLinkErrorMessage (ui.md → AA States)", () => {
  const err = (status: number, code?: string) => new ApiClientError(status, "server text", code ? { code } : { code: "X" });

  it("maps 409 ACCOUNT_SUSPENDED", () => {
    expect(accountLinkErrorMessage(err(409, "ACCOUNT_SUSPENDED"), "Karyawan")).toBe(
      "Tautan tidak dapat dibuat. Akun ditangguhkan. Aktifkan akun lebih dulu.",
    );
  });

  it("maps 404 with the noun of the subject", () => {
    expect(accountLinkErrorMessage(err(404), "Karyawan")).toBe("Tautan tidak dapat dibuat. Karyawan tidak ditemukan.");
    expect(accountLinkErrorMessage(err(404), "Akun")).toBe("Tautan tidak dapat dibuat. Akun tidak ditemukan.");
  });

  it("maps 429 and 503 without the prefix", () => {
    expect(accountLinkErrorMessage(err(429), "Karyawan")).toBe("Terlalu banyak permintaan. Coba lagi beberapa menit lagi.");
    expect(accountLinkErrorMessage(err(503, "SERVICE_UNAVAILABLE"), "Karyawan")).toBe(
      "Layanan sedang terganggu. Tidak ada tautan yang dibuat.",
    );
  });

  it("never shows the server text", () => {
    expect(accountLinkErrorMessage(err(418, "TEAPOT"), "Karyawan")).toBe("Tautan tidak dapat dibuat. Coba lagi.");
  });
});
