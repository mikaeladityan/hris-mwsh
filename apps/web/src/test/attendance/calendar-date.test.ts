import { describe, expect, it } from "vitest";
import { instantToLocal, localToInstant } from "@/features/attendance/local-time";
import { isRealCalendarDate, parseIsoDate } from "@/features/attendance/calendar-date";
import { parseAnomaliesSearch } from "@/features/attendance/attendance.search";

describe("a real calendar date, checked by arithmetic and never by Date.UTC (the year 0 to 99 trap)", () => {
  it("accepts real dates, including 29 February of a leap year and the end of each month", () => {
    for (const [y, m, d] of [[2027, 1, 31], [2027, 4, 30], [2028, 2, 29], [2000, 2, 29], [2027, 12, 31]] as const) {
      expect(isRealCalendarDate(y, m, d)).toBe(true);
    }
  });

  it("refuses a day that the month does not have, and 29 February of a common year or a century year", () => {
    for (const [y, m, d] of [[2027, 2, 29], [2027, 2, 30], [2027, 2, 31], [2027, 4, 31], [1900, 2, 29], [2100, 2, 29], [2027, 6, 0], [2027, 1, 32]] as const) {
      expect(isRealCalendarDate(y, m, d)).toBe(false);
    }
  });

  it("refuses month 0 and 13, and every year before 1970 (an attendance date is never that old, and the zones of the company have a clean offset from then on)", () => {
    expect(isRealCalendarDate(2027, 0, 1)).toBe(false);
    expect(isRealCalendarDate(2027, 13, 1)).toBe(false);
    for (const year of [0, 1, 5, 99, 100, 999, 1000, 1899, 1969]) expect(isRealCalendarDate(year, 1, 1)).toBe(false);
    expect(isRealCalendarDate(1970, 1, 1)).toBe(true);
  });

  it("parses `YYYY-MM-DD` only, and returns null for anything else without a throw", () => {
    expect(parseIsoDate("2027-01-05")).toEqual({ year: 2027, month: 1, day: 5 });
    for (const bad of ["0000-01-01", "0099-01-05", "1969-12-31", "2027-02-31", "2027-1-5", "05-01-2027", "", "2027-01-05T00:00:00Z", " 2027-01-05"]) {
      expect(parseIsoDate(bad)).toBeNull();
    }
  });

  it("the URL parser never throws for `0000-01-01` and returns undefined for it (FD04)", () => {
    expect(() => parseAnomaliesSearch({ from: "0000-01-01", until: "0099-12-31" })).not.toThrow();
    expect(parseAnomaliesSearch({ from: "0000-01-01", until: "0099-12-31" })).toMatchObject({ from: undefined, until: undefined });
    expect(parseAnomaliesSearch({ from: "2027-02-31" }).from).toBeUndefined();
    expect(parseAnomaliesSearch({ from: "2028-02-29" }).from).toBe("2028-02-29");
  });

  it("the supported boundary of the offset calculation is tested at both ends, with no year remap of Date.UTC (r2-06-F1)", () => {
    // The first supported day: the helper looks one day back, into 1969, and the offset is still the fixed +7 of WIB.
    // The 1969 instant is right: the tz database has Asia/Jakarta at +07:00 since 1964 (r2-06 rejected after review).
    expect(localToInstant("1970-01-01", "07:00", "Asia/Jakarta")).toBe("1970-01-01T00:00:00.000Z");
    expect(localToInstant("1970-01-01", "00:30", "Asia/Jakarta")).toBe("1969-12-31T17:30:00.000Z");
    expect(instantToLocal("1969-12-31T17:30:00.000Z", "Asia/Jakarta")).toEqual({ date: "1970-01-01", time: "00:30" });
    // The last supported day: the helper looks one day ahead, into the year 10000.
    expect(localToInstant("9999-12-31", "23:30", "Asia/Jakarta")).toBe("9999-12-31T16:30:00.000Z");
    // Below the boundary no instant is built, so no small year can reach Date.UTC.
    for (const date of ["1969-12-31", "1000-01-01", "0099-12-31", "0005-01-01"]) expect(localToInstant(date, "09:00", "Asia/Jakarta")).toBeNull();
  });

  it("r3: an instant that does not parse gives null, never a throw (the documented fallback of the callers)", () => {
    for (const bad of ["not-a-date", "2027-13-45T99:99:99Z", "", "   "]) expect(instantToLocal(bad, "Asia/Jakarta")).toBeNull();
    expect(instantToLocal(null, "Asia/Jakarta")).toBeNull();
    expect(instantToLocal(undefined, "Asia/Jakarta")).toBeNull();
  });

  it("local time to instant refuses a year before 1970 and a day that the month does not have", () => {
    expect(localToInstant("0099-01-05", "09:00", "Asia/Jakarta")).toBeNull();
    expect(localToInstant("2027-02-29", "09:00", "Asia/Jakarta")).toBeNull();
    expect(localToInstant("2028-02-29", "09:00", "Asia/Jakarta")).toBe("2028-02-29T02:00:00.000Z");
  });
});

describe("a zone with a clock change (the policy of local-time.ts)", () => {
  const ZONE = "America/New_York";

  it("refuses a wall time that does not exist (the hour of a spring-forward gap)", () => {
    expect(localToInstant("2027-03-14", "02:30", ZONE)).toBeNull();
    expect(localToInstant("2027-03-14", "02:00", ZONE)).toBeNull();
  });

  it("takes a normal wall time on both sides of the gap", () => {
    expect(localToInstant("2027-03-14", "01:59", ZONE)).toBe("2027-03-14T06:59:00.000Z");
    expect(localToInstant("2027-03-14", "03:00", ZONE)).toBe("2027-03-14T07:00:00.000Z");
  });

  it("takes the first (earlier) of two instants for a wall time that happens twice, and says so (the fall-back hour)", () => {
    // 01:30 on 2027-11-07 is 05:30Z (EDT) and 06:30Z (EST). The policy: the earlier one.
    expect(localToInstant("2027-11-07", "01:30", ZONE)).toBe("2027-11-07T05:30:00.000Z");
  });

  it("round-trips every accepted result through the zone", () => {
    for (const [date, time] of [["2027-03-14", "01:59"], ["2027-03-14", "03:00"], ["2027-11-07", "01:30"], ["2027-11-07", "02:00"], ["2027-07-04", "12:00"]] as const) {
      const instant = localToInstant(date, time, ZONE);
      expect(instant).not.toBeNull();
      expect(instantToLocal(instant, ZONE)).toEqual({ date, time });
    }
  });

  it("keeps the fixed-offset zones of the company unchanged (WIB, WITA, WIT have no clock change)", () => {
    expect(localToInstant("2027-03-14", "02:30", "Asia/Jakarta")).toBe("2027-03-13T19:30:00.000Z");
    expect(localToInstant("2027-11-07", "01:30", "Asia/Makassar")).toBe("2027-11-06T17:30:00.000Z");
  });
});
