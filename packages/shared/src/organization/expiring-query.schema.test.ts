import { describe, expect, test } from "bun:test";
import { EXPIRING_PAGE_SIZE, QueryExpiringContractSchema, toExpiringContractQuery } from "./expiring-query.schema.ts";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("QueryExpiringContractSchema (URL filter of /contracts/expiring, FD04)", () => {
  test("an empty URL leaves every filter unset (the window comes from Settings)", () => {
    const parsed = QueryExpiringContractSchema.parse({});
    expect(parsed.within_days).toBeUndefined();
    expect(parsed.company_id).toBeUndefined();
    expect(parsed.page ?? 1).toBe(1);
  });

  test("URL strings become numbers", () => {
    expect(QueryExpiringContractSchema.parse({ within_days: "45", company_id: GUID, page: "2" })).toMatchObject({
      within_days: 45,
      company_id: GUID,
      page: 2,
    });
  });

  test("within_days outside 1 to 365 fails", () => {
    expect(QueryExpiringContractSchema.safeParse({ within_days: "0" }).success).toBe(false);
    expect(QueryExpiringContractSchema.safeParse({ within_days: "366" }).success).toBe(false);
    expect(QueryExpiringContractSchema.safeParse({ within_days: "365" }).success).toBe(true);
    expect(QueryExpiringContractSchema.safeParse({ within_days: "1.5" }).success).toBe(false);
  });

  test("a bad guid or a page below 1 fails", () => {
    expect(QueryExpiringContractSchema.safeParse({ company_id: "x" }).success).toBe(false);
    expect(QueryExpiringContractSchema.safeParse({ page: "0" }).success).toBe(false);
  });

  test("a window above 10,000 rows fails on page (ADR 0013)", () => {
    const limit = 10_000 / EXPIRING_PAGE_SIZE;
    expect(QueryExpiringContractSchema.safeParse({ page: String(limit) }).success).toBe(true);
    const result = QueryExpiringContractSchema.safeParse({ page: String(limit + 1) });
    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "page")).toBe(true);
  });
});

describe("toExpiringContractQuery", () => {
  test("sends the fixed page size 25 as page_size", () => {
    const filters = QueryExpiringContractSchema.parse({ within_days: "30", page: "2" });
    expect(toExpiringContractQuery(filters)).toEqual({
      within_days: 30,
      company_id: undefined,
      page: 2,
      page_size: 25,
    });
  });
});
