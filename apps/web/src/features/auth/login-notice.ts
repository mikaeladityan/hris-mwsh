// The `notice` search value of `/login` (FS04): a fixed enum, never free text or a URL.
import { z } from "zod";
import { SESSION_NOTICES, type SessionNotice } from "@/lib/session-notice";

/** Existing notices (inactive account, rate limit, another tab signed in as another account) and the five session-ended reasons (SP-BR17). */
export const LOGIN_NOTICES = ["inactive", "rate_limited", "account_changed", ...SESSION_NOTICES, "link_done", "link_done_pending"] as const;
export const LoginNoticeSchema = z.enum(LOGIN_NOTICES);
export type LoginNotice = z.infer<typeof LoginNoticeSchema>;

export const isSessionNotice = (notice: unknown): notice is SessionNotice =>
  typeof notice === "string" && (SESSION_NOTICES as readonly string[]).includes(notice);

/** The two notices after a password was set with an account link (AA-BR8). Information only. */
export type LinkNotice = "link_done" | "link_done_pending";

export const isLinkNotice = (notice: unknown): notice is LinkNotice => notice === "link_done" || notice === "link_done_pending";

/** Text of auth/ui.md → `/login` notices. No date, email, or name: the page is public. */
export const LINK_NOTICE_TEXT: Readonly<Record<LinkNotice, { title: string; body: string }>> = {
  link_done: {
    title: "Kata sandi disimpan",
    body: "Masuk dengan nomor karyawan atau email dan kata sandi baru.",
  },
  link_done_pending: {
    title: "Kata sandi disimpan",
    body: "Akun Anda aktif pada tanggal masuk. Setelah itu, masuk dengan nomor karyawan atau email.",
  },
};

type SessionNoticeText = { title: string; body: string; severity: "information" | "warning" };

/**
 * Text of ui.md → Session-ended notice. No number of days, no email, no IP, no name of the other device:
 * the sign-in page is public (a visitor must not learn the idle limit).
 */
export const SESSION_NOTICE_TEXT: Readonly<Record<SessionNotice, SessionNoticeText>> = {
  idle: {
    title: "Sesi berakhir",
    body: "Sesi Anda berakhir karena lama tidak dipakai. Masuk lagi untuk melanjutkan.",
    severity: "information",
  },
  expired: {
    title: "Sesi berakhir",
    body: "Sesi Anda sudah mencapai batas waktu. Masuk lagi untuk melanjutkan.",
    severity: "information",
  },
  ended: {
    title: "Sesi diakhiri",
    body: "Sesi ini diakhiri dari perangkat lain. Masuk lagi untuk melanjutkan.",
    severity: "information",
  },
  password_changed: {
    title: "Kata sandi diubah",
    body: "Kata sandi Anda diubah. Masuk lagi dengan kata sandi baru.",
    severity: "information",
  },
  security: {
    title: "Sesi dihentikan demi keamanan",
    body: "Sesi Anda dihentikan demi keamanan. Masuk lagi. Jika bukan Anda yang memakai perangkat ini, ganti kata sandi Anda.",
    severity: "warning",
  },
};
