// Pure text and order rules of the card "Perangkat Aktif" (ui.md → Rules). Indonesian text, date-fns with the `id` locale.
import { format } from "date-fns";
import { id as idLocale } from "date-fns/locale";
import type { ResponseMeSessionDTO } from "@/lib/contract-types";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
/** A value older than this shows the absolute date (DS-T03). */
const RELATIVE_LIMIT = 7 * DAY;

/**
 * True when the dialog must ask for the password: the window was never opened, has passed, or is not a date. The window is
 * inclusive: a password entry at 10:00:00 still counts at 10:05:00 (SP-AC15), so only a time after the end needs a new
 * entry. The API stays the authority (403 `REAUTH_REQUIRED`).
 */
export function needsStepUp(stepUpValidUntil: string | null, now: Date): boolean {
  if (stepUpValidUntil === null) return true;
  const end = new Date(stepUpValidUntil).getTime();
  return Number.isNaN(end) || end < now.getTime();
}

/** "baru saja", "2 menit lalu", "3 jam lalu", "3 hari lalu"; older than 7 days: "16 Des 2026". */
export function lastUsedText(iso: string, now: Date): string {
  const at = new Date(iso);
  const age = now.getTime() - at.getTime();
  if (age < MINUTE) return "baru saja";
  if (age < HOUR) return `${Math.floor(age / MINUTE)} menit lalu`;
  if (age < DAY) return `${Math.floor(age / HOUR)} jam lalu`;
  if (age <= RELATIVE_LIMIT) return `${Math.floor(age / DAY)} hari lalu`;
  return format(at, "d MMM yyyy", { locale: idLocale });
}

/** The absolute end, short ("23 Mar 2027"), and long for a screen reader ("23 Maret 2027"). */
export const endsOnText = (iso: string): string => format(new Date(iso), "d MMM yyyy", { locale: idLocale });
export const endsOnLongText = (iso: string): string => format(new Date(iso), "d MMMM yyyy", { locale: idLocale });

export const devicesHeaderText = (count: number): string => `${count} perangkat masuk`;

/** The current session first, then the others by last use, newest first. Equal values keep the API order. */
export function orderSessions(items: readonly ResponseMeSessionDTO[]): ResponseMeSessionDTO[] {
  return items
    .map((item, index) => ({ item, index }))
    .sort((a, b) => {
      if (a.item.current !== b.item.current) return a.item.current ? -1 : 1;
      const byUse = new Date(b.item.last_seen_at).getTime() - new Date(a.item.last_seen_at).getTime();
      return byUse !== 0 ? byUse : a.index - b.index;
    })
    .map(({ item }) => item);
}
