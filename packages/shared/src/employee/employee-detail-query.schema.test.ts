import { describe, expect, test } from "bun:test";
import { EmployeeDetailTabs, QueryEmployeeDetailSchema, toAssignmentsAsOfQuery } from "./employee-detail-query.schema.ts";

describe("QueryEmployeeDetailSchema (URL state of /employees/$id, FD04)", () => {
  test("an empty URL leaves both values unset", () => {
    expect(QueryEmployeeDetailSchema.parse({})).toEqual({});
  });

  test("the four tabs of the object page are the allowed values", () => {
    expect(EmployeeDetailTabs).toEqual(["ringkasan", "penempatan", "kontrak", "riwayat"]);
    for (const tab of EmployeeDetailTabs) expect(QueryEmployeeDetailSchema.parse({ tab }).tab).toBe(tab);
  });

  test("an unknown tab fails", () => {
    expect(QueryEmployeeDetailSchema.safeParse({ tab: "gaji" }).success).toBe(false);
  });

  test("as_of is a real calendar date (O-AC44)", () => {
    expect(QueryEmployeeDetailSchema.parse({ as_of: "2026-12-22" }).as_of).toBe("2026-12-22");
    expect(QueryEmployeeDetailSchema.safeParse({ as_of: "22-12-2026" }).success).toBe(false);
    expect(QueryEmployeeDetailSchema.safeParse({ as_of: "2026-02-30" }).success).toBe(false);
  });

  test("the assignment query carries as_of only, never the tab", () => {
    expect(toAssignmentsAsOfQuery({ tab: "penempatan", as_of: "2026-12-22" })).toEqual({ as_of: "2026-12-22" });
    expect(toAssignmentsAsOfQuery({ tab: "penempatan" })).toEqual({ as_of: undefined });
  });
});
