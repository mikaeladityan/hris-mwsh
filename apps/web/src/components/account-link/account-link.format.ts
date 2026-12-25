// Pure text rules of the account-link components: dates, state lines (AA-BR18), and the WhatsApp message (AA-BR13).
// The wording is fixed Indonesian text from `auth/ui.md` → AA Elements. No component here: every rule has a unit test.
import type { AccountLinkPurposeDTO, AccountLinkStateDTO } from "@/lib/contract-types";

const ZONE = "Asia/Jakarta";

/** `31 Desember 2026`, in WIB. */
export function formatLinkDate(iso: string): string {
  return new Date(iso).toLocaleDateString("id-ID", { timeZone: ZONE, day: "numeric", month: "long", year: "numeric" });
}

/** `31 Desember 2026, 10.00`, in WIB. */
export function formatLinkDateTime(iso: string): string {
  const time = new Date(iso).toLocaleTimeString("id-ID", { timeZone: ZONE, hour: "2-digit", minute: "2-digit", hour12: false });
  return `${formatLinkDate(iso)}, ${time.replace(":", ".")}`;
}

/** The account facts that a state line reads. Every field is optional: an older reply omits them. */
export type AccountStateFacts = {
  activated_at?: string | null;
  link_state?: AccountLinkStateDTO | null;
  link_expires_at?: string | null;
};

/**
 * The state line of an account (AA-AC28). The text never names the purpose, so it is the same for an activation link
 * and a reset link. An activated account with a live or expired link gets a second line.
 */
export function accountStateLines(facts: AccountStateFacts): string[] {
  const linkLine =
    facts.link_state === "LIVE" && facts.link_expires_at
      ? `Tautan berlaku sampai ${formatLinkDate(facts.link_expires_at)}`
      : facts.link_state === "EXPIRED"
        ? "Tautan kedaluwarsa"
        : null;
  if (facts.activated_at) return linkLine ? [`Aktif sejak ${formatLinkDate(facts.activated_at)}`, linkLine] : [`Aktif sejak ${formatLinkDate(facts.activated_at)}`];
  return [linkLine ?? "Belum diaktivasi"];
}

const MESSAGE_INTRO: Record<AccountLinkPurposeDTO, string> = {
  ACTIVATE: "Ini tautan untuk mengatur kata sandi akun HRIS Anda:",
  RESET: "Ini tautan untuk mengatur ulang kata sandi akun HRIS Anda:",
};

/**
 * `https://wa.me/<digits>?text=<message>`, or null when there is no number. The API gives the digits with the country
 * code, so this code holds no country rule (AA-AC18). The URL holds only the number and the message.
 */
export function buildWhatsAppUrl(input: {
  number: string | null;
  purpose: AccountLinkPurposeDTO;
  name: string;
  link: string;
  expiresAt: string;
}): string | null {
  if (!input.number) return null;
  const text =
    `Halo ${input.name}. ${MESSAGE_INTRO[input.purpose]} ${input.link} ` +
    `Tautan berlaku sampai ${formatLinkDateTime(input.expiresAt)}. Jangan teruskan tautan ini kepada siapa pun.`;
  return `https://wa.me/${input.number}?text=${encodeURIComponent(text)}`;
}
