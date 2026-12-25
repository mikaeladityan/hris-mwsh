// URL state of the HR lists (attendance ui.md → List state in the URL, FD04). Each parser never throws, returns every known
// key, and gives `undefined` for a missing or invalid value (L324). Only ids, enum values, a month, a date, and a page go
// into a URL: no name, no employee number, no reason (FS11). A key that the parser does not know is dropped.
import type {
  AttendanceAnomalyKindDTO,
  AttendanceExceptionStatusDTO,
  QueryAttendanceRecordListDTO,
} from "@/lib/contract-types";
import { parseIsoDate } from "@/lib/calendar-date";

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

const ANOMALY_KINDS: readonly AttendanceAnomalyKindDTO[] = [
  "NOT_CLOCKED_IN",
  "MISSING_CLOCK_OUT",
  "OPEN_PAST_END",
  "LATE",
  "EARLY_LEAVE",
  "OUT_OF_ZONE",
  "BREAK_OVER",
  "BREAK_OPEN",
  "ABSENT",
  "PUNCH_ON_EXCUSED_DAY",
];
const EXCEPTION_STATUSES: readonly AttendanceExceptionStatusDTO[] = ["UPCOMING", "ACTIVE", "ENDED", "CANCELLED"];

const read = (search: unknown, key: string): unknown =>
  typeof search === "object" && search !== null && key in search ? (search as Record<string, unknown>)[key] : undefined;

const month = (value: unknown): string | undefined => (typeof value === "string" && MONTH.test(value) ? value : undefined);
const guid = (value: unknown): string | undefined => (typeof value === "string" && GUID.test(value) ? value : undefined);
const oneOf = <T extends string>(value: unknown, allowed: readonly T[]): T | undefined =>
  typeof value === "string" ? allowed.find((item) => item === value) : undefined;

/** A real calendar date `YYYY-MM-DD`. `2027-02-30` and `0000-01-01` are not one, and neither throws (FD04). */
function date(value: unknown): string | undefined {
  return typeof value === "string" && parseIsoDate(value) !== null ? value : undefined;
}

/** A page is a whole number of 1 or more. The URL may hold it as text or as a parsed number. */
function page(value: unknown): number | undefined {
  const number = typeof value === "string" && /^\d+$/.test(value) ? Number(value) : value;
  return typeof number === "number" && Number.isInteger(number) && number >= 1 ? number : undefined;
}

export type RecordsSearch = {
  month: string | undefined;
  employee_id: string | undefined;
  division_id: string | undefined;
  work_mode: NonNullable<QueryAttendanceRecordListDTO["work_mode"]> | undefined;
  location_id: string | undefined;
  page: number | undefined;
  sortBy: NonNullable<QueryAttendanceRecordListDTO["sortBy"]> | undefined;
  sortOrder: NonNullable<QueryAttendanceRecordListDTO["sortOrder"]> | undefined;
};

export const parseRecordsSearch = (search: unknown): RecordsSearch => ({
  month: month(read(search, "month")),
  employee_id: guid(read(search, "employee_id")),
  division_id: guid(read(search, "division_id")),
  work_mode: oneOf(read(search, "work_mode"), ["WFO", "WFA"] as const),
  location_id: guid(read(search, "location_id")),
  page: page(read(search, "page")),
  sortBy: oneOf(read(search, "sortBy"), ["work_date", "employee_number"] as const),
  sortOrder: oneOf(read(search, "sortOrder"), ["asc", "desc"] as const),
});

export type AnomaliesSearch = {
  kind: AttendanceAnomalyKindDTO | undefined;
  division_id: string | undefined;
  from: string | undefined;
  until: string | undefined;
  page: number | undefined;
};

export const parseAnomaliesSearch = (search: unknown): AnomaliesSearch => ({
  kind: oneOf(read(search, "kind"), ANOMALY_KINDS),
  division_id: guid(read(search, "division_id")),
  from: date(read(search, "from")),
  until: date(read(search, "until")),
  page: page(read(search, "page")),
});

export type GeofencesSearch = { company_id: string | undefined; page: number | undefined };

export const parseGeofencesSearch = (search: unknown): GeofencesSearch => ({
  company_id: guid(read(search, "company_id")),
  page: page(read(search, "page")),
});

export type ExceptionsSearch = { employee_id: string | undefined; status: AttendanceExceptionStatusDTO | undefined; page: number | undefined };

export const parseExceptionsSearch = (search: unknown): ExceptionsSearch => ({
  employee_id: guid(read(search, "employee_id")),
  status: oneOf(read(search, "status"), EXCEPTION_STATUSES),
  page: page(read(search, "page")),
});

export type CorrectionsReportSearch = { month: string | undefined; page: number | undefined };

export const parseCorrectionsReportSearch = (search: unknown): CorrectionsReportSearch => ({
  month: month(read(search, "month")),
  page: page(read(search, "page")),
});

/** The default range of the anomaly queue: the last 7 days in WIB, both ends counted (ui.md → List state in the URL). */
export function defaultAnomalyRange(nowMs: number): { from: string; until: string } {
  const day = (ms: number): string => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date(ms));
  return { from: day(nowMs - 6 * 86_400_000), until: day(nowMs) };
}
