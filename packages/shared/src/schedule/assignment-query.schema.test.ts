import { describe, expect, test } from "bun:test";
import { hasListWindow } from "../lib/boundary.js";
import { QueryScheduleAssignmentSchema, toScheduleAssignmentQuery } from "./assignment-query.schema.js";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("QueryScheduleAssignmentSchema (URL filter of /schedule/assignments, FD04)", () => {
  test("an empty URL gives the default page size 25", () => {
    const parsed = QueryScheduleAssignmentSchema.parse({});
    expect(parsed.take).toBe(25);
    expect(parsed.page ?? 1).toBe(1);
  });

  test("URL strings become numbers and the filters pass", () => {
    const parsed = QueryScheduleAssignmentSchema.parse({ search: "kantor", pattern_id: GUID, target_level: "LOCATION", status: "ACTIVE", page: "2", take: "50" });
    expect(parsed).toMatchObject({ search: "kantor", pattern_id: GUID, target_level: "LOCATION", status: "ACTIVE", page: 2, take: 50 });
  });

  test("take above 100 fails", () => {
    expect(QueryScheduleAssignmentSchema.safeParse({ take: "101" }).success).toBe(false);
    expect(QueryScheduleAssignmentSchema.safeParse({ take: "100" }).success).toBe(true);
  });

  test("an unknown level, status, or guid fails", () => {
    expect(QueryScheduleAssignmentSchema.safeParse({ target_level: "STORE" }).success).toBe(false);
    expect(QueryScheduleAssignmentSchema.safeParse({ status: "OPEN" }).success).toBe(false);
    expect(QueryScheduleAssignmentSchema.safeParse({ pattern_id: "x" }).success).toBe(false);
  });

  test("a page past the list window fails", () => {
    expect(hasListWindow(QueryScheduleAssignmentSchema)).toBe(true);
    expect(QueryScheduleAssignmentSchema.safeParse({ page: "101", take: "100" }).success).toBe(false);
  });

  test("the filters map to the generated query", () => {
    expect(toScheduleAssignmentQuery({ status: "UPCOMING", page: 1, take: 25 })).toMatchObject({ status: "UPCOMING", page: 1, take: 25 });
  });
});
