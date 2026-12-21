import { describe, expect, test } from "bun:test";
import {
  QueryActivityLogSchema,
  RequestActivityLogSchema,
  toActivityLogCleanRequest,
  toActivityLogQuery,
} from "./activity-log.schema.js";

const parse = (value: unknown) => RequestActivityLogSchema.safeParse(value);

describe("RequestActivityLogSchema (BR5: only olderThan with days >= 365)", () => {
  test("accepts olderThan with 365 days", () => {
    expect(parse({ mode: "olderThan", days: 365 }).success).toBe(true);
  });

  test("refuses olderThan with 364 days and names the minimum", () => {
    const result = parse({ mode: "olderThan", days: 364 });

    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues[0]?.message).toBe("days minimal 365");
  });

  test("refuses olderThan with 0 days", () => {
    expect(parse({ mode: "olderThan", days: 0 }).success).toBe(false);
  });

  test("accepts olderThan with the maximum of 36500 days", () => {
    expect(parse({ mode: "olderThan", days: 36500 }).success).toBe(true);
  });

  test("refuses olderThan with 36501 days and names the maximum", () => {
    const result = parse({ mode: "olderThan", days: 36501 });

    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues[0]?.message).toBe("days maksimal 36500");
  });

  test("refuses mode all", () => {
    expect(parse({ mode: "all" }).success).toBe(false);
  });

  test("refuses a non-integer days", () => {
    expect(parse({ mode: "olderThan", days: 365.5 }).success).toBe(false);
  });

  test("refuses olderThan without days", () => {
    expect(parse({ mode: "olderThan" }).success).toBe(false);
  });
});

describe("QueryActivityLogSchema (S22: every filter string is bounded)", () => {
  for (const [field, message] of [
    ["search", "Pencarian maksimal 100 karakter"],
    ["email", "Email maksimal 100 karakter"],
  ] as const) {
    test(`${field} accepts 100 characters`, () => {
      expect(QueryActivityLogSchema.safeParse({ [field]: "a".repeat(100) }).success).toBe(true);
    });

    test(`${field} refuses 101 characters and names the maximum`, () => {
      const result = QueryActivityLogSchema.safeParse({ [field]: "a".repeat(101) });

      expect(result.success).toBe(false);
      if (!result.success) {
        expect(result.error.issues[0]?.path).toEqual([field]);
        expect(result.error.issues[0]?.message).toBe(message);
      }
    });
  }
});

describe("toActivityLogQuery (filter state → generated query)", () => {
  test("sends dates as ISO strings and omits empty text", () => {
    const filters = QueryActivityLogSchema.parse({ search: "", email: "a@b.co", date_from: "2026-01-02", page: "2" });

    expect(toActivityLogQuery(filters)).toEqual({
      email: "a@b.co",
      date_from: "2026-01-02T00:00:00.000Z",
      page: 2,
      take: 20,
    });
  });
});

describe("toActivityLogCleanRequest (form → generated request)", () => {
  test("keeps only mode and days", () => {
    const values = RequestActivityLogSchema.parse({ mode: "olderThan", days: 400 });

    expect(toActivityLogCleanRequest(values)).toEqual({ mode: "olderThan", days: 400 });
  });
});
