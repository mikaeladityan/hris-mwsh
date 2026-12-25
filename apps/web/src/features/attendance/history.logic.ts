// Pure helpers of `/me/attendance/history` (attendance ui.md → Month history, Day detail). Display only: the server decides
// every status, minute, and anomaly (BR19). Each day of the history names the IANA zone of its work location (`time_zone`),
// and the times show in that zone with its label (WIB, WITA, WIT), never in the zone of the browser.
import type {
  AttendanceAnomalyKindDTO,
  AttendanceDailyStatusDTO,
  AttendanceMyHistoryDayDTO,
  AttendanceMyHistoryPeriodDTO,
} from "@/lib/contract-types";
import { formatClock, zoneLabel } from "./today.logic";

// The zone of the arrows of the month select only (the default deployment). The times of a day use the zone of the API.
const ZONE = "Asia/Jakarta";

// ── Months ────────────────────────────────────────────────────────────────────
const parts = (month: string): [number, number] => {
  const [year, number] = month.split("-").map(Number);
  return [year ?? 1970, number ?? 1];
};

export function monthLabel(month: string): string {
  const [year, number] = parts(month);
  return new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(Date.UTC(year, number - 1, 1)));
}

export function shiftMonth(month: string, delta: number): string {
  const [year, number] = parts(month);
  const shifted = new Date(Date.UTC(year, number - 1 + delta, 1));
  return `${shifted.getUTCFullYear()}-${String(shifted.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** A month that is later than `maxMonth` is `maxMonth`: the history of a month that has not begun is never read or shown. */
export const clampMonth = (month: string, maxMonth: string): string => (month > maxMonth ? maxMonth : month);

/** The month of an instant in WIB. It only limits the arrows of the month select; the server picks the default month. */
export function currentMonth(nowMs: number): string {
  const result = new Intl.DateTimeFormat("en-CA", { timeZone: ZONE, year: "numeric", month: "2-digit" }).formatToParts(new Date(nowMs));
  const year = result.find((part) => part.type === "year")?.value ?? "1970";
  const month = result.find((part) => part.type === "month")?.value ?? "01";
  return `${year}-${month}`;
}

// ── Day rows ──────────────────────────────────────────────────────────────────
export function dayHeading(workDate: string): string {
  return new Intl.DateTimeFormat("id-ID", { weekday: "long", day: "numeric", month: "short", timeZone: "UTC" })
    .format(new Date(`${workDate}T00:00:00Z`))
    .replace(",", "");
}

const STATUS_TEXT: Record<AttendanceDailyStatusDTO, string> = {
  PLANNED: "Terjadwal",
  IN_PROGRESS: "Sedang Bekerja",
  COMPLETE: "Lengkap",
  MISSING_CLOCK_OUT: "Lupa Absen Pulang",
  NOT_CLOCKED_IN: "Belum Absen",
  ABSENT: "Tidak Hadir",
  EXCUSED: "Cuti",
};

export const statusText = (period: AttendanceMyHistoryPeriodDTO): string => STATUS_TEXT[period.daily_status];

function statusLine(period: AttendanceMyHistoryPeriodDTO): string {
  const late = period.late_minutes > 0 ? `Terlambat ${period.late_minutes} menit` : null;
  const early = period.early_leave_minutes > 0 ? `pulang cepat ${period.early_leave_minutes} menit` : null;
  if (late && early) return `${late}, ${early}`;
  if (early) return `Pulang cepat ${period.early_leave_minutes} menit`;
  return late ?? statusText(period);
}

export type DayLine = { prefix: string | null; status: string; times: string; /** The label of the zone of the day: WIB, WITA, or WIT. */ zone: string };

/** One line for each period. A date with one period has no period prefix (AC84). */
export function dayLines(day: AttendanceMyHistoryDayDTO): DayLine[] {
  const split = day.periods.length > 1;
  // The zone is the one that the API names for the day (the work location). Never the zone of the browser.
  const zone = day.time_zone;
  return day.periods.map((period) => ({
    prefix: split ? `P${period.occurrence_no}` : null,
    status: statusLine(period),
    times: `${formatClock(period.effective_in_at, zone)} - ${formatClock(period.effective_out_at, zone)}`,
    zone: zoneLabel(zone, period.effective_in_at ?? period.effective_out_at),
  }));
}

const EMPLOYEE_ANOMALY_NAMES: Partial<Record<AttendanceAnomalyKindDTO, string>> = {
  BREAK_OVER: "Istirahat Lebih",
  MISSING_CLOCK_OUT: "Lupa Absen Pulang",
};

/** Only these two kinds show to the employee (api.md, ui.md → Day row). Every other kind stays with HR. */
export function employeeAnomalyNames(period: AttendanceMyHistoryPeriodDTO): string[] {
  return period.anomalies.flatMap((kind) => EMPLOYEE_ANOMALY_NAMES[kind] ?? []);
}

export function monthSummary(days: AttendanceMyHistoryDayDTO[]): string | null {
  if (days.length === 0) return null;
  const periods = days.flatMap((day) => day.periods);
  const late = periods.reduce((total, period) => total + period.late_minutes, 0);
  const rest = periods.reduce((total, period) => total + period.break_minutes, 0);
  return [`${days.length} hari tercatat`, late > 0 ? `Terlambat ${late} menit` : null, rest > 0 ? `Istirahat ${rest} menit` : null]
    .filter((part): part is string => part !== null)
    .join(" | ");
}

// ── Evidence ──────────────────────────────────────────────────────────────────
/** The presigned URL goes into an `img` only after a protocol check: https, or http when the page is http (FS03). */
export function isSafeImageUrl(url: string, pageProtocol: string): boolean {
  try {
    const { protocol } = new URL(url);
    return protocol === "https:" || (protocol === "http:" && pageProtocol === "http:");
  } catch {
    return false;
  }
}

/** A link to an external map for the point. The link carries the point only, no name and no identifier. */
export const mapLink = (latitude: number, longitude: number): string =>
  `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=18/${latitude}/${longitude}`;
