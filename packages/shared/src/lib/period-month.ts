import { z } from "zod";

/**
 * Period month helpers. A period month is a `YYYY-MM` string.
 *
 * The business month of the ERP is the Asia/Jakarta calendar month (user decision 2026-10-26,
 * issue #140). Stored `period_month` columns stay `DATE` = the first day of that month; only the
 * choice of the month uses this zone.
 */

export const BUSINESS_TIME_ZONE = "Asia/Jakarta";

const PERIOD_MONTH_RE = /^\d{4}-(0[1-9]|1[0-2])$/;

export const PeriodMonthSchema = z.string().regex(PERIOD_MONTH_RE, "Format bulan YYYY-MM");

const jakartaMonth = new Intl.DateTimeFormat("en-CA", {
  timeZone: BUSINESS_TIME_ZONE,
  year: "numeric",
  month: "2-digit",
});

/** A calendar month as a year and a month number (1 to 12). */
export type YearMonth = { year: number; month: number };

const split = (period: string): YearMonth => {
  const [y, m] = period.split("-");
  return { year: Number(y), month: Number(m) };
};

const format = (year: number, month: number): string => `${year}-${String(month).padStart(2, "0")}`;

/** The current business month (Asia/Jakarta) as `YYYY-MM`. */
export const currentPeriodMonth = (now: Date = new Date()): string => {
  const parts = jakartaMonth.formatToParts(now);
  const year = parts.find((p) => p.type === "year")?.value;
  const month = parts.find((p) => p.type === "month")?.value;
  return `${year}-${month}`;
};

/** `period` plus `months` (negative to go back), as a year and a month. */
export const shiftYearMonth = (period: YearMonth, months: number): YearMonth => {
  const index = period.year * 12 + (period.month - 1) + months;
  return { year: Math.floor(index / 12), month: (index % 12) + 1 };
};

/** `period` plus `months` (negative to go back), as `YYYY-MM`. */
export const addPeriodMonths = (period: string, months: number): string => {
  const { year, month } = shiftYearMonth(split(period), months);
  return format(year, month);
};

/**
 * The latest closed business month: the month before the current Asia/Jakarta month. Issuance
 * accepts entries only up to this period (user decision 2026-11-12).
 */
export const latestClosedPeriod = (now: Date = new Date()): YearMonth =>
  split(addPeriodMonths(currentPeriodMonth(now), -1));

/** Number of months from `from` to `to`; negative when `to` is before `from`. */
export const periodMonthDiff = (from: string, to: string): number => {
  const a = split(from);
  const b = split(to);
  return (b.year - a.year) * 12 + (b.month - a.month);
};

/** Every month from `from` to `to` inclusive, ascending. Empty when `from` is after `to`. */
export const periodMonthRange = (from: string, to: string): string[] => {
  const count = periodMonthDiff(from, to) + 1;
  if (count <= 0) return [];
  return Array.from({ length: count }, (_, i) => addPeriodMonths(from, i));
};

/** Every month from `from` to `to` inclusive, ascending. Empty when `from` is after `to`. */
export const yearMonthRange = (from: YearMonth, to: YearMonth): YearMonth[] => {
  const count = (to.year - from.year) * 12 + (to.month - from.month) + 1;
  if (count <= 0) return [];
  return Array.from({ length: count }, (_, i) => shiftYearMonth(from, i));
};
