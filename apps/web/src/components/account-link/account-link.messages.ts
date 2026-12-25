// The sentence for each way that an issue or a void can fail (`auth/ui.md` → AA States, DS-W09). The server text never
// shows: a message holds the cause in Indonesian words only.
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";

/** The noun of the object in a "not found" message: an employee account or an account with no employee. */
export type AccountLinkSubject = "Karyawan" | "Akun";

const PREFIX = "Tautan tidak dapat dibuat.";

const CONFLICT_REASONS: Record<string, string> = {
  ACCOUNT_SUSPENDED: "Akun ditangguhkan. Aktifkan akun lebih dulu.",
  EMPLOYEE_INACTIVE: "Karyawan sudah tidak aktif.",
  RESIGN_DATE_SET: "Karyawan sudah memiliki tanggal keluar.",
  ACCOUNT_MANAGED_BY_EMPLOYEE: "Akun ini dikelola dari data karyawan.",
};

/** The codes after which the page must reload the account state and ask again (AA-AC36). */
export const STATE_CHANGED_CODES: readonly string[] = ["LINK_CHANGED", "LINK_ALREADY_LIVE"];

export const isStateChanged = (error: unknown): boolean =>
  error instanceof ApiClientError && error.status === 409 && STATE_CHANGED_CODES.includes(apiErrorCode(error) ?? "");

/** 409 `LINK_NOT_LIVE` of a void: the link ended or expired since the page read it. */
export const isLinkNotLive = (error: unknown): boolean =>
  error instanceof ApiClientError && error.status === 409 && apiErrorCode(error) === "LINK_NOT_LIVE";

/** True when the answer was lost: a link may exist but cannot be read (DS-M07). A confirmed refusal is false. */
export const isLostAnswer = (error: unknown): boolean => classifyMutationOutcome(error) === "uncertain";

/** The sentence of a confirmed refusal of an issue. */
export function accountLinkErrorMessage(error: unknown, subject: AccountLinkSubject): string {
  if (error instanceof ApiClientError) {
    const code = apiErrorCode(error) ?? "";
    if (error.status === 429) return "Terlalu banyak permintaan. Coba lagi beberapa menit lagi.";
    if (error.status === 503) return "Layanan sedang terganggu. Tidak ada tautan yang dibuat.";
    if (error.status === 404) return `${PREFIX} ${subject} tidak ditemukan.`;
    if (error.status === 403) return `${PREFIX} Anda tidak punya akses untuk aksi ini.`;
    const reason = error.status === 409 ? CONFLICT_REASONS[code] : undefined;
    if (reason) return `${PREFIX} ${reason}`;
  }
  return `${PREFIX} Coba lagi.`;
}

/** The sentence of a refused void (AA-AC8, AA-AC39). */
export function accountLinkVoidErrorMessage(error: unknown): string {
  // A lost answer: the link may be void already. Do not say "failed" (DS-M07).
  if (isLostAnswer(error)) return "Pembatalan belum dapat dipastikan. Periksa status terbaru.";
  if (error instanceof ApiClientError) {
    const code = apiErrorCode(error);
    if (error.status === 409 && code === "LINK_CHANGED") return "Tautan sudah berubah. Periksa status terbaru.";
    if (error.status === 409 && code === "LINK_NOT_LIVE") return "Tautan sudah tidak berlaku. Periksa status terbaru.";
    if (error.status === 404) return "Tautan tidak dapat dibatalkan. Data tidak ditemukan.";
    if (error.status === 403) return "Tautan tidak dapat dibatalkan. Anda tidak punya akses untuk aksi ini.";
    if (error.status === 429) return "Terlalu banyak permintaan. Coba lagi beberapa menit lagi.";
    if (error.status === 503) return "Layanan sedang terganggu. Tautan tidak dibatalkan.";
  }
  return "Tautan tidak dapat dibatalkan. Coba lagi.";
}
