import type { ResponseMeScheduleDayDTO, SchedulePlannedWorkDTO } from "@/lib/contract-types";
import { CALENDAR_EFFECT_LABELS } from "./schedule.labels";

// Indonesian time zone labels (ui.md → Jadwal Saya). A zone outside the three Indonesian ones shows its IANA name.
const ZONE_LABELS: Readonly<Record<string, string>> = {
    "Asia/Jakarta": "WIB",
    "Asia/Pontianak": "WIB",
    "Asia/Makassar": "WITA",
    "Asia/Jayapura": "WIT",
};

/** `Asia/Makassar` → `WITA`. */
export const zoneLabel = (timeZone: string): string => ZONE_LABELS[timeZone] ?? timeZone;

/** `10:00:00` or `10:00` → `10.00` (the Indonesian time style of the wireframe). */
export const timeLabel = (time: string): string => `${time.slice(0, 2)}.${time.slice(3, 5)}`;

// The date is a calendar date, not an instant: format it in UTC so the host zone never shifts the day.
const dayFormat = new Intl.DateTimeFormat("id-ID", { weekday: "long", day: "numeric", month: "short", timeZone: "UTC" });

/** `2026-03-09` → `Selasa 9 Mar`. The first card of the list is today and shows `Hari ini, ` before the date. */
export const dayHeading = (workDate: string, isToday: boolean): string => {
    const parts = dayFormat.formatToParts(new Date(`${workDate}T00:00:00Z`));
    const part = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
    const heading = `${part("weekday")} ${part("day")} ${part("month")}`;
    return isToday ? `Hari ini, ${heading}` : heading;
};

/** `Sel` and `9` of a calendar date, for the date strip. */
const weekdayFormat = new Intl.DateTimeFormat("id-ID", { weekday: "short", timeZone: "UTC" });
export const stripLabel = (workDate: string): { weekday: string; day: string } => {
    const date = new Date(`${workDate}T00:00:00Z`);
    return { weekday: weekdayFormat.format(date), day: String(date.getUTCDate()) };
};

/** `10:00 - 19:00`, as on Beranda and Absensi, or `null` when the period has no start and end. */
export const periodHours = ({ local_start, local_end }: SchedulePlannedWorkDTO): string | null =>
    local_start === null || local_end === null ? null : `${local_start.slice(0, 5)} - ${local_end.slice(0, 5)}`;

export interface DaySummary {
    /** The planned periods in time order: one, or two and three on a split day (BR62). Empty on a day off and without a plan. */
    periods: SchedulePlannedWorkDTO[];
    /** The first start to the last end. */
    range: string | null;
    zone: string | null;
}

/** The hours of one day. `planned` is the first period only, so a split day reads `occurrences`. */
export const daySummary = (day: ResponseMeScheduleDayDTO): DaySummary => {
    const periods = (day.occurrences ?? [day.planned]).filter((period) => period.status === "PLANNED");
    const timeZone = periods[0]?.time_zone ?? null;
    const local_start = periods[0]?.local_start ?? null;
    const local_end = periods.at(-1)?.local_end ?? null;
    return {
        periods,
        range: periods[0] ? periodHours({ ...periods[0], local_start, local_end }) : null,
        zone: timeZone === null ? null : zoneLabel(timeZone),
    };
};

/** `Istirahat 60 menit`, or `null` when the period has no break. */
export const breakLabel = ({ break_minutes: minutes }: SchedulePlannedWorkDTO): string | null =>
    minutes === null || minutes <= 0 ? null : `Istirahat ${minutes} menit`;

/** The calendar day type badges of one day: `Libur Nasional · Libur`. */
export const calendarBadges = (day: ResponseMeScheduleDayDTO): string[] =>
    day.calendar_days.map((entry) => `${entry.day_type_name} · ${CALENDAR_EFFECT_LABELS[entry.effect]}`);
