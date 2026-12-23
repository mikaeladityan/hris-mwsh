import type { ResponseMeScheduleDayDTO } from "@/lib/contract-types";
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

/** `Jam kerja 10.00 - 19.00 WIB`, or `null` when the day has no start and end. */
export const workTimeLabel = (day: ResponseMeScheduleDayDTO): string | null => {
    const { local_start, local_end, time_zone } = day.planned;
    if (local_start === null || local_end === null) return null;
    const zone = time_zone === null ? "" : ` ${zoneLabel(time_zone)}`;
    return `${timeLabel(local_start)} - ${timeLabel(local_end)}${zone}`;
};

/** `Istirahat 60 menit`, or `null` when the day has no break. */
export const breakLabel = (day: ResponseMeScheduleDayDTO): string | null => {
    const minutes = day.planned.break_minutes;
    return minutes === null || minutes <= 0 ? null : `Istirahat ${minutes} menit`;
};

/** The calendar day type badges of one day: `Libur Nasional · Libur`. */
export const calendarBadges = (day: ResponseMeScheduleDayDTO): string[] =>
    day.calendar_days.map((entry) => `${entry.day_type_name} · ${CALENDAR_EFFECT_LABELS[entry.effect]}`);
