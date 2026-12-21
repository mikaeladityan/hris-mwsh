import { describe, expect, test } from "bun:test";
import {
  PeriodMonthSchema,
  addPeriodMonths,
  currentPeriodMonth,
  latestClosedPeriod,
  periodMonthDiff,
  periodMonthRange,
  shiftYearMonth,
  yearMonthRange,
} from "./period-month.js";

describe("currentPeriodMonth", () => {
  test("uses the Asia/Jakarta calendar month, not UTC (#140)", () => {
    // 2026-10-31 17:30 UTC = 2026-11-01 00:30 WIB
    expect(currentPeriodMonth(new Date("2026-10-31T17:30:00Z"))).toBe("2026-11");
    // 2026-10-31 16:59 UTC = 2026-10-31 23:59 WIB
    expect(currentPeriodMonth(new Date("2026-10-31T16:59:00Z"))).toBe("2026-10");
  });
  test("crosses the year in Asia/Jakarta", () => {
    expect(currentPeriodMonth(new Date("2025-12-31T17:00:00Z"))).toBe("2026-01");
  });
});

describe("latestClosedPeriod", () => {
  test("returns the month before the current Asia/Jakarta month", () => {
    expect(latestClosedPeriod(new Date("2026-11-12T05:00:00Z"))).toEqual({ year: 2026, month: 10 });
  });
  test("returns December of the year before in January", () => {
    expect(latestClosedPeriod(new Date("2027-01-15T05:00:00Z"))).toEqual({ year: 2026, month: 12 });
  });
  test("uses the Jakarta month at the UTC month boundary", () => {
    // 2026-10-31 17:30 UTC = 2026-11-01 00:30 WIB, so October is closed
    expect(latestClosedPeriod(new Date("2026-10-31T17:30:00Z"))).toEqual({ year: 2026, month: 10 });
    // 2026-10-31 16:59 UTC = 2026-10-31 23:59 WIB, so September is the latest closed month
    expect(latestClosedPeriod(new Date("2026-10-31T16:59:00Z"))).toEqual({ year: 2026, month: 9 });
  });
});

describe("addPeriodMonths", () => {
  test("subtracts across a year", () => {
    expect(addPeriodMonths("2026-01", -6)).toBe("2025-07");
  });
  test("adds across a year and pads the month", () => {
    expect(addPeriodMonths("2026-11", 3)).toBe("2027-02");
    expect(addPeriodMonths("2026-03", 0)).toBe("2026-03");
  });
});

describe("periodMonthDiff", () => {
  test("counts months from `from` to `to` across a year", () => {
    expect(periodMonthDiff("2025-11", "2026-02")).toBe(3);
    expect(periodMonthDiff("2026-02", "2025-11")).toBe(-3);
    expect(periodMonthDiff("2026-05", "2026-05")).toBe(0);
  });
});

describe("periodMonthRange", () => {
  test("returns an ascending inclusive range of 7 months", () => {
    expect(periodMonthRange("2026-04", "2026-10")).toEqual([
      "2026-04", "2026-05", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10",
    ]);
  });
  test("returns one month when from equals to", () => {
    expect(periodMonthRange("2026-10", "2026-10")).toEqual(["2026-10"]);
  });
  test("returns an empty range when from is after to", () => {
    expect(periodMonthRange("2026-11", "2026-10")).toEqual([]);
  });
});

describe("shiftYearMonth", () => {
  test("shifts forward across a year end", () => {
    expect(shiftYearMonth({ year: 2026, month: 11 }, 2)).toEqual({ year: 2027, month: 1 });
  });
  test("shifts backward across a year start", () => {
    expect(shiftYearMonth({ year: 2026, month: 1 }, -1)).toEqual({ year: 2025, month: 12 });
  });
  test("returns the same month for a zero shift", () => {
    expect(shiftYearMonth({ year: 2026, month: 5 }, 0)).toEqual({ year: 2026, month: 5 });
  });
  test("shifts back six months within the same year", () => {
    expect(shiftYearMonth({ year: 2026, month: 11 }, -6)).toEqual({ year: 2026, month: 5 });
  });
});

describe("yearMonthRange", () => {
  test("returns an ascending inclusive range across a year end", () => {
    expect(yearMonthRange({ year: 2026, month: 10 }, { year: 2027, month: 1 })).toEqual([
      { year: 2026, month: 10 },
      { year: 2026, month: 11 },
      { year: 2026, month: 12 },
      { year: 2027, month: 1 },
    ]);
  });
  test("returns one month when from equals to", () => {
    expect(yearMonthRange({ year: 2026, month: 3 }, { year: 2026, month: 3 })).toEqual([
      { year: 2026, month: 3 },
    ]);
  });
  test("returns an empty range when from is after to", () => {
    expect(yearMonthRange({ year: 2027, month: 1 }, { year: 2026, month: 12 })).toEqual([]);
  });
});

describe("PeriodMonthSchema", () => {
  test("accepts YYYY-MM and rejects other shapes", () => {
    expect(PeriodMonthSchema.safeParse("2026-10").success).toBe(true);
    for (const bad of ["2026-13", "2026-1", "202610", "2026-00", "x"]) {
      expect(PeriodMonthSchema.safeParse(bad).success).toBe(false);
    }
  });
});
