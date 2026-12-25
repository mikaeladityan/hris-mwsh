import { describe, expect, test } from "bun:test";
import { QueryEmployeeSchema, toEmployeeQuery } from "./employee-query.schema.ts";

const GUID = "11111111-1111-4111-8111-111111111111";

describe("QueryEmployeeSchema (URL filter of /employees, FD04)", () => {
  test("an empty URL gives the default page size 25", () => {
    const parsed = QueryEmployeeSchema.parse({});
    expect(parsed.take).toBe(25);
    expect(parsed.page ?? 1).toBe(1);
  });

  test("URL strings become numbers and the filters pass", () => {
    const parsed = QueryEmployeeSchema.parse({
      search: "budi",
      company_id: GUID,
      status: "ACTIVE",
      division_id: GUID,
      location_id: GUID,
      page: "2",
      take: "50",
      sortBy: "full_name",
      sortOrder: "desc",
    });
    expect(parsed).toMatchObject({ search: "budi", status: "ACTIVE", page: 2, take: 50, sortBy: "full_name", sortOrder: "desc" });
  });

  test("account_state takes the four states of the filter 'Status Akun' (AA-AC28)", () => {
    for (const account_state of ["NOT_ACTIVATED", "LINK_LIVE", "LINK_EXPIRED", "ACTIVATED"] as const) {
      expect(QueryEmployeeSchema.parse({ account_state }).account_state).toBe(account_state);
    }
    expect(QueryEmployeeSchema.parse({}).account_state).toBeUndefined();
    expect(QueryEmployeeSchema.safeParse({ account_state: "ACTIVE" }).success).toBe(false);
  });

  test("take above 100 fails (the employee list stays at 100)", () => {
    expect(QueryEmployeeSchema.safeParse({ take: "101" }).success).toBe(false);
    expect(QueryEmployeeSchema.safeParse({ take: "100" }).success).toBe(true);
    expect(QueryEmployeeSchema.safeParse({ take: "0" }).success).toBe(false);
  });

  test("an unknown status, sort column, or guid fails", () => {
    expect(QueryEmployeeSchema.safeParse({ status: "FIRED" }).success).toBe(false);
    expect(QueryEmployeeSchema.safeParse({ sortBy: "salary" }).success).toBe(false);
    expect(QueryEmployeeSchema.safeParse({ company_id: "x" }).success).toBe(false);
  });

  test("search over 100 characters fails", () => {
    expect(QueryEmployeeSchema.safeParse({ search: "a".repeat(101) }).success).toBe(false);
  });

  test("a window above 10,000 rows fails on page (ADR 0013)", () => {
    const result = QueryEmployeeSchema.safeParse({ page: "401", take: "25" });
    expect(result.success).toBe(false);
    if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "page")).toBe(true);
    expect(QueryEmployeeSchema.safeParse({ page: "400", take: "25" }).success).toBe(true);
  });
});

describe("toEmployeeQuery", () => {
  test("passes account_state to the contract query", () => {
    expect(toEmployeeQuery(QueryEmployeeSchema.parse({ account_state: "LINK_LIVE" })).account_state).toBe("LINK_LIVE");
  });

  test("copies only the contract query fields", () => {
    const filters = QueryEmployeeSchema.parse({ search: "budi", status: "ACTIVE", page: "3", sortOrder: "desc" });
    expect(toEmployeeQuery(filters)).toEqual({
      search: "budi",
      company_id: undefined,
      status: "ACTIVE",
      division_id: undefined,
      location_id: undefined,
      account_state: undefined,
      page: 3,
      take: 25,
      sortBy: undefined,
      sortOrder: "desc",
    });
  });
});
