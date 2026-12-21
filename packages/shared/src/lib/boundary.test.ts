import { describe, expect, test } from "bun:test";
import { z } from "zod";
import {
  LIST_TAKE_DEFAULT,
  LIST_TAKE_MAX,
  LIST_WINDOW_MESSAGE,
  MAX_LIST_WINDOW,
  hasListWindow,
  isListWindowCapped,
  listPageCount,
  maxListPage,
  nextListPage,
  withListWindow,
  zDate,
  zListTake,
  zQueryBool,
  zQueryNumber,
} from "./boundary.js";

describe("explicit boundary schemas", () => {
  test("query number accepts numeric URL strings and native numbers", () => {
    expect(zQueryNumber.parse("25")).toBe(25);
    expect(zQueryNumber.parse(25)).toBe(25);
  });

  test("query number rejects blank, non-numeric, and boolean input", () => {
    expect(zQueryNumber.safeParse("").success).toBe(false);
    expect(zQueryNumber.safeParse("abc").success).toBe(false);
    expect(zQueryNumber.safeParse(true).success).toBe(false);
    expect(zQueryNumber.safeParse("0x10").success).toBe(false);
    expect(zQueryNumber.safeParse("1e2").success).toBe(false);
    expect(zQueryNumber.safeParse(Number.NaN).success).toBe(false);
    expect(zQueryNumber.safeParse(Number.POSITIVE_INFINITY).success).toBe(false);
  });

  test("query number accepts signed decimal values and surrounding whitespace", () => {
    expect(zQueryNumber.parse(" -1.25 ")).toBe(-1.25);
    expect(zQueryNumber.parse("+.5")).toBe(0.5);
  });

  test("optional query number accepts an omitted value", () => {
    const schema = z.object({ page: zQueryNumber.optional() });
    expect(schema.parse({})).toEqual({});
  });

  test("query boolean accepts only booleans and true/false URL strings", () => {
    expect(zQueryBool.parse("true")).toBe(true);
    expect(zQueryBool.parse("false")).toBe(false);
    expect(zQueryBool.parse(true)).toBe(true);
    expect(zQueryBool.safeParse("1").success).toBe(false);
  });

  test("date boundary accepts native and wire dates and rejects invalid strings", () => {
    const native = new Date("2026-08-21T00:00:00.000Z");
    expect(zDate.parse(native)).toEqual(native);
    expect(zDate.parse("2026-08-21T00:00:00.000Z")).toEqual(native);
    expect(zDate.safeParse("not-a-date").success).toBe(false);
    expect(zDate.safeParse(new Date("invalid")).success).toBe(false);
    expect(zDate.safeParse("2026-02-29").success).toBe(false);
    expect(zDate.safeParse("2026-02-30").success).toBe(false);
    expect(zDate.safeParse("2026-02-30T00:00:00Z").success).toBe(false);
    expect(zDate.parse("2028-02-29")).toEqual(new Date("2028-02-29"));
    expect(zDate.safeParse("08/21/2026").success).toBe(false);
    expect(zDate.safeParse("2026-08-21T10:00:00").success).toBe(false);
  });
});

describe("list window (end row page × take, ADR 0013)", () => {
  const listQuery = withListWindow(z.object({
    page: z.number().int().min(1).default(1),
    take: z.number().int().min(1).max(500).default(20),
  }));

  const windowIssue = (input: unknown) => {
    const result = listQuery.safeParse(input);
    return result.success ? undefined : result.error.issues.find((issue) => issue.message === LIST_WINDOW_MESSAGE);
  };

  test("bounds the end row at 10,000", () => {
    expect(MAX_LIST_WINDOW).toBe(10_000);
  });

  test("counts the rows of the first page (AC0)", () => {
    expect(listQuery.safeParse({ page: 1, take: 500 }).success).toBe(true);
  });

  test("accepts the last page inside the window and rejects the next one (AC1, AC2)", () => {
    expect(listQuery.safeParse({ page: 500, take: 20 }).success).toBe(true);

    const issue = windowIssue({ page: 501, take: 20 });

    expect(issue?.path).toEqual(["page"]);
    expect(issue?.code).toBe("custom");
  });

  test("applies the same window to the largest page size (AC3)", () => {
    expect(listQuery.safeParse({ page: 20, take: 500 }).success).toBe(true);
    expect(windowIssue({ page: 21, take: 500 })).toBeDefined();
  });

  test("bounds the window, not the page alone (AB3)", () => {
    expect(windowIssue({ page: 10_001, take: 1 })).toBeDefined();
    expect(listQuery.safeParse({ page: 10_000, take: 1 }).success).toBe(true);
  });

  test("rejects a page above the safe integer range and a huge page (AB2)", () => {
    expect(windowIssue({ page: 9007199254740993, take: 1 })).toBeDefined();
    expect(windowIssue({ page: 1e300, take: 1 })).toBeDefined();
  });

  test("uses the service default take when the schema leaves take optional", () => {
    const optionalTake = withListWindow(z.object({
      page: z.number().int().min(1).optional(),
      take: z.number().int().min(1).optional(),
    }), { defaultTake: 25 });

    expect(optionalTake.safeParse({}).success).toBe(true);
    expect(optionalTake.safeParse({ page: 400 }).success).toBe(true);
    expect(optionalTake.safeParse({ page: 401 }).success).toBe(false);
  });

  test("keeps the check through extend and marks the schema for the gate test", () => {
    const extended = listQuery.extend({ search: z.string().optional() });

    expect(extended.safeParse({ page: 501, take: 20 }).success).toBe(false);
    expect(hasListWindow(listQuery)).toBe(true);
    expect(hasListWindow(extended)).toBe(true);
    expect(hasListWindow(z.object({ page: z.number() }))).toBe(false);
  });

  test("gives the last reachable page per page size", () => {
    expect(maxListPage(20)).toBe(500);
    expect(maxListPage(30)).toBe(333);
    expect(maxListPage(500)).toBe(20);
    expect(maxListPage(20_000)).toBe(1);
  });

  test("caps the page count at the window (AC11, AC12)", () => {
    expect(listPageCount(25_000, 20)).toBe(500);
    expect(listPageCount(180, 20)).toBe(9);
    expect(listPageCount(0, 20)).toBe(1);
  });

  test("reports a capped list when pages above the window exist (AC11, AC12)", () => {
    expect(isListWindowCapped(25_000, 20)).toBe(true);
    expect(isListWindowCapped(180, 20)).toBe(false);
    expect(isListWindowCapped(10_000, 20)).toBe(false);
    expect(isListWindowCapped(10_000, 30)).toBe(true);
  });

  test("stops the next infinite page at the window (AC13, AC14)", () => {
    expect(nextListPage({ page: 399, take: 25, total: 12_000 })).toBe(400);
    expect(nextListPage({ page: 400, take: 25, total: 12_000 })).toBeUndefined();
    expect(nextListPage({ page: 99, take: 100, total: 10_050 })).toBe(100);
    expect(nextListPage({ page: 100, take: 100, total: 10_050 })).toBeUndefined();
    expect(nextListPage({ page: 1, take: 25, total: 20 })).toBeUndefined();
  });
});

describe("zListTake (ADR 0026)", () => {
  test("exports the cap and the default", () => {
    expect(LIST_TAKE_MAX).toBe(500);
    expect(LIST_TAKE_DEFAULT).toBe(25);
  });

  test("accepts 1 to 500 as numbers or strings and defaults to 25", () => {
    expect(zListTake.parse("1")).toBe(1);
    expect(zListTake.parse("500")).toBe(500);
    expect(zListTake.parse(250)).toBe(250);
    expect(zListTake.parse(undefined)).toBe(25);
  });

  test("rejects 0, 501, decimals, and text with an Indonesian message", () => {
    for (const bad of ["0", "501", 501, "1.5", "abc", -1]) {
      expect(zListTake.safeParse(bad).success, String(bad)).toBe(false);
    }
    const over = zListTake.safeParse("501");
    expect(over.success ? "" : over.error.issues[0]?.message).toBe("Jumlah per halaman maksimal 500");
  });
});
