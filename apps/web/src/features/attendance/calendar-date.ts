// A real calendar date, checked by arithmetic. `Date.UTC` maps the years 0 to 99 to 1900 to 1999, and `toISOString()` throws
// for a date it cannot print, so neither may decide whether a URL value or a typed value is a date (FD04). An attendance date
// before 1970 is never real, so the bound is part of the rule. It also keeps every instant that `local-time.ts` builds (the
// day before and the day after included) inside years that `Date.UTC` does not remap.
const ISO_DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const MIN_YEAR = 1970;
const DAYS_IN_MONTH = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31] as const;

const isLeapYear = (year: number): boolean => (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;

export function isRealCalendarDate(year: number, month: number, day: number): boolean {
  if (!Number.isInteger(year) || !Number.isInteger(month) || !Number.isInteger(day)) return false;
  if (year < MIN_YEAR || year > 9999 || month < 1 || month > 12 || day < 1) return false;
  const days = month === 2 && isLeapYear(year) ? 29 : (DAYS_IN_MONTH[month - 1] ?? 0);
  return day <= days;
}

/** `YYYY-MM-DD` of a real date → its parts. Anything else is `null`, never a throw. */
export function parseIsoDate(value: string): { year: number; month: number; day: number } | null {
  const match = ISO_DATE.exec(value);
  if (!match) return null;
  const parts = { year: Number(match[1]), month: Number(match[2]), day: Number(match[3]) };
  return isRealCalendarDate(parts.year, parts.month, parts.day) ? parts : null;
}
