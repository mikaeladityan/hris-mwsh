// Display helpers of the permohonan screens. The server sends half-day units; the client divides by 2 for display only
// (S10, BR16). A calendar date (`YYYY-MM-DD`) is formatted in UTC so it never shifts by a time zone.
import { zoneLabel } from "@/features/attendance/today.logic";
import type { ResponsePermohonanPreviewDTO } from "@/lib/contract-types";
import { instantToLocal } from "@/lib/local-time";
import { formatQuantity } from "@/lib/utils";

const UNITS_PER_DAY = 2;

/** "3 hari", "0,5 hari". */
export const formatUnits = (units: number): string => `${formatQuantity(units / UNITS_PER_DAY, 1)} hari`;

const parts = (value: string) => {
    const date = new Date(`${value}T00:00:00Z`);
    return {
        day: date.toLocaleDateString("id-ID", { timeZone: "UTC", day: "numeric" }),
        month: date.toLocaleDateString("id-ID", { timeZone: "UTC", month: "short" }),
        year: date.toLocaleDateString("id-ID", { timeZone: "UTC", year: "numeric" }),
    };
};
const full = (value: string): string => {
    const { day, month, year } = parts(value);
    return `${day} ${month} ${year}`;
};

/** "11-15 Jan 2027", "5 Jan 2027", "30 Jan 2027 - 2 Feb 2027", "-". */
export function formatDateRange(start: string | null, end: string | null): string {
    if (!start) return "-";
    if (!end || end === start) return full(start);
    const from = parts(start);
    const to = parts(end);
    if (from.month === to.month && from.year === to.year) return `${from.day}-${to.day} ${to.month} ${to.year}`;
    return `${full(start)} - ${full(end)}`;
}

const longMonth = (value: string): string => new Date(`${value}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", month: "long" });
const longDate = (value: string): string => `${parts(value).day} ${longMonth(value)} ${parts(value).year}`;

/** "11 sampai 15 Januari 2027", "30 Januari sampai 2 Februari 2027", "5 Januari 2027": the dates inside a sentence. */
export function formatLongRange(start: string, end: string | null): string {
    if (!end || end === start) return longDate(start);
    const from = parts(start);
    const to = parts(end);
    if (from.month === to.month && from.year === to.year) return `${from.day} sampai ${longDate(end)}`;
    return `${longDate(start)} sampai ${longDate(end)}`;
}

/** "5 Jan 2027, 09.30" in the browser zone: a decision time of the trail is a moment, not a work date. */
export const formatInstant = (instant: string): string => {
    const date = new Date(instant);
    const day = date.toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" });
    const time = date.toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" });
    return `${day}, ${time}`;
};

/**
 * "5 Jan 2027, 11.30 WIT": a moment of another employee in the zone of the record (`time_zone` of the DTO), never the
 * browser zone. The approver may sit in another zone than the employee. A bad instant gives "-".
 */
export function formatInstantInZone(instant: string, timeZone: string): string {
    const local = instantToLocal(instant, timeZone);
    if (!local) return "-";
    return `${formatDateRange(local.date, null)}, ${local.time.replace(":", ".")} ${zoneLabel(timeZone, instant)}`;
}

/** The line under the date fields. The numbers come from the preview of the server. */
export function balanceHint(preview: ResponsePermohonanPreviewDTO): string {
    const used = formatUnits(preview.units);
    if (preview.available_units === null) return `Pengajuan ini memakai ${used}.`;
    const left = `Sisa saldo ${formatUnits(preview.available_units)}.`;
    return preview.hold_ok ? `${left} Pengajuan ini memakai ${used}.` : `${left} Pengajuan ini memakai ${used} dan melebihi saldo.`;
}
