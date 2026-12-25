// Display helpers of the overtime screens. The server holds every rule; the client only shows its numbers (S10).
import { zoneLabel } from "@/features/attendance/today.logic";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponseOvertimeMyOrderDTO, ResponseOvertimePreviewDTO } from "@/lib/contract-types";
import { instantToLocal } from "@/lib/local-time";
import { formatQuantity } from "@/lib/utils";
import { DAY_TYPE_LABELS } from "./overtime.labels";

const MINUTES_PER_HOUR = 60;

/** "2 jam", "1 jam 30 menit", "45 menit". */
export function formatDuration(minutes: number): string {
    const hours = Math.floor(minutes / MINUTES_PER_HOUR);
    const rest = minutes % MINUTES_PER_HOUR;
    if (hours === 0) return `${rest} menit`;
    return rest === 0 ? `${hours} jam` : `${hours} jam ${rest} menit`;
}

const clock = (time: string): string => time.replace(":", ".");

/**
 * "8 Mar 2027, 18.00 sampai 20.00 WIB". A window across midnight names both dates. The zone is the work location of the
 * employee (`time_zone` of the DTO); a bad instant gives "-".
 */
export function formatWindowInZone(start: string, end: string, timeZone: string): string {
    const from = instantToLocal(start, timeZone);
    const to = instantToLocal(end, timeZone);
    if (!from || !to) return "-";
    const zone = zoneLabel(timeZone, start);
    if (from.date === to.date) return `${formatDateRange(from.date, null)}, ${clock(from.time)} sampai ${clock(to.time)} ${zone}`;
    return `${formatDateRange(from.date, null)}, ${clock(from.time)} sampai ${formatDateRange(to.date, null)}, ${clock(to.time)} ${zone}`;
}

/** "18.00-20.00 WIB", or "22.00-02.00 (+1) WIB" when the window ends on the next date. The list column shows the date apart. */
export function formatClockRangeInZone(start: string, end: string, timeZone: string): string {
    const from = instantToLocal(start, timeZone);
    const to = instantToLocal(end, timeZone);
    if (!from || !to) return "-";
    const nextDay = to.date > from.date ? " (+1)" : "";
    return `${clock(from.time)}-${clock(to.time)}${nextDay} ${zoneLabel(timeZone, start)}`;
}

/**
 * `Terima` and `Tolak` show for an `APPROVED` order whose window has not started (ui.md → Own order detail). The server tests
 * the same rule and answers 409 when the time has passed; this check only hides the buttons.
 */
export const canRespondToOrder = (order: Pick<ResponseOvertimeMyOrderDTO, "status" | "window_start">, now: Date): boolean =>
    order.status === "APPROVED" && Date.parse(order.window_start) > now.getTime();

export const ORDER_STARTED_MESSAGE = "Perintah sudah dimulai. Terima atau tolak tidak lagi tersedia.";
export const ORDER_CHANGED_MESSAGE = "Perintah sudah berubah. Data dimuat ulang.";

/**
 * The message of a 409 that means the order is no longer open to the answer of the employee (`ORDER_STARTED`,
 * `ORDER_NOT_APPROVED`, `STALE_VERSION`): the screen shows it and loads the order again. Any other error gives null.
 */
export function orderConflictMessage(error: unknown): string | null {
    if (!(error instanceof ApiClientError) || error.status !== 409) return null;
    const code = apiErrorCode(error);
    if (code === "ORDER_STARTED") return ORDER_STARTED_MESSAGE;
    return code === "ORDER_NOT_APPROVED" || code === "STALE_VERSION" ? ORDER_CHANGED_MESSAGE : null;
}

/** The credit of a holiday work record. `units` count half days (0 to 2): "1 hari", "0,5 hari", "0 hari". */
export const formatHolidayUnits = (units: number): string => `${formatQuantity(units / 2, 1)} hari`;

/**
 * The live check line of the create panel: "Hari Kerja. 8 Mar 2027 sampai 9 Mar 2027. Durasi 2 jam. Hari ini 3 jam dari 4 jam.
 * Minggu ini 12 jam dari 18 jam." The start and end dates of the form come from the panel (ui.md → Create as a side panel).
 * The used minutes of the server exclude this window, so the line adds it. The total shows with minute precision: 239 of 240
 * minutes never reads as full. A rest day or a holiday has no cap (null fields).
 */
export function previewLine(preview: ResponseOvertimePreviewDTO, dates?: { start_date: string; end_date: string }): string {
    const parts = [`${DAY_TYPE_LABELS[preview.day_type]}.`];
    if (dates?.start_date && dates.end_date) parts.push(`${formatDateRange(dates.start_date, null)} sampai ${formatDateRange(dates.end_date, null)}.`);
    parts.push(`Durasi ${formatDuration(preview.window_minutes)}.`);
    if (preview.day_minutes_used !== null && preview.day_minutes_max !== null) {
        parts.push(`Hari ini ${formatDuration(preview.day_minutes_used + preview.window_minutes)} dari ${formatDuration(preview.day_minutes_max)}.`);
    }
    if (preview.week_minutes_used !== null && preview.week_minutes_max !== null) {
        parts.push(`Minggu ini ${formatDuration(preview.week_minutes_used + preview.window_minutes)} dari ${formatDuration(preview.week_minutes_max)}.`);
    }
    return parts.join(" ");
}
