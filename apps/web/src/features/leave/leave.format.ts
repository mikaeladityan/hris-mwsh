// Display helpers of the leave screens. The server sends half-day units; the client divides by 2 for display only (leave
// ui.md → Balance wording, BR2). A calendar date (`YYYY-MM-DD`) is formatted in UTC so it never shifts by a time zone.
import type { LeaveLedgerEntryDTO, LeaveNextExpiryDTO } from "@/lib/contract-types";
import { formatQuantity } from "@/lib/utils";

const UNITS_PER_DAY = 2;

/** "18 hari", "0,5 hari". */
export const formatDays = (units: number): string => `${formatQuantity(units / UNITS_PER_DAY, 1)} hari`;

/** "+12 hari" for a gain, "-3 hari" for a loss. */
export const formatSignedDays = (units: number): string => (units === 0 ? formatDays(0) : `${units > 0 ? "+" : "-"}${formatDays(Math.abs(units))}`);

/**
 * The change of the usable balance that one ledger row shows: the balance change minus the held change. A `HOLD` and a
 * `RELEASE` change only `held_units`, so a hold lowers the usable days. A `USE` that converts a hold changes both by the same
 * amount, so it shows no change: the hold already lowered the usable days (data.md → ledger).
 */
export const entryDisplayUnits = (entry: Pick<LeaveLedgerEntryDTO, "balance_units" | "held_units">): number =>
    entry.balance_units - entry.held_units;

const calendarDate = (value: string, month: "long" | "short"): string =>
    new Date(`${value}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", day: "numeric", month, year: "numeric" });

/** "10 Mar 2026". */
export const formatHistoryDate = (occurredOn: string): string => calendarDate(occurredOn, "short");

/** "6 hari hangus pada 10 September 2027", or null when no lot lapses (BR4). */
export const expiryLine = (nextExpiry: LeaveNextExpiryDTO | null): string | null =>
    nextExpiry ? `${formatDays(nextExpiry.units)} hangus pada ${calendarDate(nextExpiry.expires_on, "long")}` : null;
