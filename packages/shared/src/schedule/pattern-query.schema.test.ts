import { describe, expect, test } from "bun:test";
import { hasListWindow } from "../lib/boundary.js";
import { QuerySchedulePatternSchema, toSchedulePatternQuery } from "./pattern-query.schema.js";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("QuerySchedulePatternSchema (URL filter of /schedule/patterns, FD04)", () => {
  test("an empty URL gives the default page size 25", () => {
    const parsed = QuerySchedulePatternSchema.parse({});
    expect(parsed.take).toBe(25);
    expect(parsed.page ?? 1).toBe(1);
  });

  test("URL strings become numbers and booleans, and the filters pass", () => {
    const parsed = QuerySchedulePatternSchema.parse({
      search: "kantor",
      pattern_type: "SHIFT",
      company_id: GUID,
      active: "false",
      page: "2",
      take: "50",
      sortBy: "created_at",
      sortOrder: "desc",
    });
    expect(parsed).toMatchObject({ search: "kantor", pattern_type: "SHIFT", active: false, page: 2, take: 50, sortBy: "created_at", sortOrder: "desc" });
  });

  test("take above 100 fails", () => {
    expect(QuerySchedulePatternSchema.safeParse({ take: "101" }).success).toBe(false);
    expect(QuerySchedulePatternSchema.safeParse({ take: "100" }).success).toBe(true);
    expect(QuerySchedulePatternSchema.safeParse({ take: "0" }).success).toBe(false);
  });

  test("an unknown type, sort column, or guid fails", () => {
    expect(QuerySchedulePatternSchema.safeParse({ pattern_type: "WEEKLY" }).success).toBe(false);
    expect(QuerySchedulePatternSchema.safeParse({ sortBy: "company" }).success).toBe(false);
    expect(QuerySchedulePatternSchema.safeParse({ company_id: "x" }).success).toBe(false);
  });

  test("a page past the list window fails", () => {
    expect(hasListWindow(QuerySchedulePatternSchema)).toBe(true);
    expect(QuerySchedulePatternSchema.safeParse({ page: "101", take: "100" }).success).toBe(false);
  });

  test("the filters map to the generated query", () => {
    expect(toSchedulePatternQuery({ search: "a", active: true, page: 1, take: 25 })).toMatchObject({ search: "a", active: true, page: 1, take: 25 });
  });
});
